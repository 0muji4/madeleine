// Package pgtest は、PostgreSQL に接続するテストに、テストごとの新しいデータベースを用意する。
//
// テストは MADELEINE_TEST_DATABASE_URL の PostgreSQL に接続する。指定がなければ、compose.yaml で起動する PostgreSQL に接続する。
// 接続するユーザーには、データベースを作る権限が要る。
package pgtest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultURL = "postgres://madeleine:madeleine@localhost:5432/postgres"

var (
	mu sync.Mutex
	// templates は、このプロセスで用意し終えたテンプレートのデータベースの名前である。
	templates = map[string]bool{}
)

// NewPool は、schema を適用した新しいデータベースをテストのために作り、そのデータベースに接続したプールを返す。
// テストが成功するとデータベースを削除し、失敗すると調べられるように残す。
func NewPool(t testing.TB, schema string) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	url := os.Getenv("MADELEINE_TEST_DATABASE_URL")
	if url == "" {
		url = defaultURL
	}

	template, err := prepareTemplate(ctx, url, schema)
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
		// t.Context() は Cleanup の前に取り消される。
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

// prepareTemplate は、schema を適用したテンプレートのデータベースがなければ作り、その名前を返す。
func prepareTemplate(ctx context.Context, url, schema string) (string, error) {
	sum := sha256.Sum256([]byte(schema))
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
	// go test は複数のパッケージのテストを別のプロセスで並行して動かすので、PostgreSQL のロックで同時に作らないようにする。
	// ロックは、接続を閉じると解放される。
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtext($1))", name); err != nil {
		return "", err
	}
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		// 別の名前で作り終えてから名前を変え、作りかけのデータベースをテンプレートとして使わないようにする。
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
		_, err = pool.Exec(ctx, schema)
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

// connect は、url の接続先のうちデータベースだけを database に変えて接続する。
func connect(ctx context.Context, url, database string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	config.ConnConfig.Database = database
	return pgxpool.NewWithConfig(ctx, config)
}

// execute は、url の PostgreSQL に新しく接続して sql を実行する。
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
