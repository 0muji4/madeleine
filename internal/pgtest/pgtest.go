// Package pgtest prepares a new database for each test that connects to PostgreSQL.
//
// Tests connect to the PostgreSQL at MADELEINE_TEST_DATABASE_URL. If it is not set, they connect to the PostgreSQL started with compose.yaml.
// The connecting user needs the privilege to create databases.
package pgtest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/migration"
)

const defaultURL = "postgres://madeleine:madeleine@localhost:5432/postgres"

var (
	mu sync.Mutex
	// templates holds the names of the template databases that this process has finished preparing.
	templates = map[string]bool{}
)

// NewPool creates a new database with the migrations applied for a test, and returns a pool connected to it.
// It drops the database if the test passes and keeps it for investigation if the test fails.
func NewPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	url := os.Getenv("MADELEINE_TEST_DATABASE_URL")
	if url == "" {
		url = defaultURL
	}

	template, err := prepareTemplate(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	name := "madeleine_test_" + strings.ToLower(rand.Text())
	if err := execute(ctx, url, "CREATE DATABASE "+quote(name)+" TEMPLATE "+quote(template)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("kept database %s for inspection", name)
			return
		}
		// t.Context() is canceled before Cleanup.
		if err := execute(context.Background(), url, "DROP DATABASE "+quote(name)+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})

	pool, err := connect(ctx, url, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// prepareTemplate creates the template database with the migrations applied if it does not exist, and returns its name.
func prepareTemplate(ctx context.Context, url string) (string, error) {
	sum, err := hashMigrations()
	if err != nil {
		return "", err
	}
	// Changing the migrations creates a new template with another name.
	name := fmt.Sprintf("madeleine_template_%x", sum[:8])

	mu.Lock()
	defer mu.Unlock()
	if templates[name] {
		return name, nil
	}

	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)
	// go test runs the tests of several packages in parallel in separate processes, so a PostgreSQL lock prevents creating the template at the same time.
	// The lock is released when the connection is closed.
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtext($1))", name); err != nil {
		return "", err
	}
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		// Create the database under another name and rename it when it is complete, so that a half-created database is never used as a template.
		building := name + "_building"
		for _, sql := range []string{"DROP DATABASE IF EXISTS " + quote(building), "CREATE DATABASE " + quote(building)} {
			if _, err := conn.Exec(ctx, sql); err != nil {
				return "", err
			}
		}
		pool, err := connect(ctx, url, building)
		if err != nil {
			return "", err
		}
		err = migration.Apply(ctx, pool)
		pool.Close()
		if err != nil {
			return "", err
		}
		if _, err := conn.Exec(ctx, "ALTER DATABASE "+quote(building)+" RENAME TO "+quote(name)); err != nil {
			return "", err
		}
	}
	templates[name] = true
	return name, nil
}

// hashMigrations computes a SHA-256 hash from the names and contents of the migration files.
func hashMigrations() ([]byte, error) {
	h := sha256.New()
	err := fs.WalkDir(migration.Files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(migration.Files, path)
		if err != nil {
			return err
		}
		// Separate entries by name and content length, so that different sets of files do not produce the same hash.
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(b))
		h.Write(b)
		return nil
	})
	return h.Sum(nil), err
}

// connect connects to url with only the database changed to database.
func connect(ctx context.Context, url, database string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	config.ConnConfig.Database = database
	return pgxpool.NewWithConfig(ctx, config)
}

// execute opens a new connection to the PostgreSQL at url and runs sql.
func execute(ctx context.Context, url, sql string) error {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, sql)
	return err
}

func quote(name string) string {
	return pgx.Identifier{name}.Sanitize()
}
