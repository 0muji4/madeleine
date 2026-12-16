// Package migration holds the migrations that change the schema of the delivery server's database.
package migration

import (
	"context"
	"embed"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Files holds the migration files.
//
//go:embed *.sql
var Files embed.FS

// Apply applies to the database of pool the migrations that are not applied yet, in order of number.
func Apply(ctx context.Context, pool *pgxpool.Pool) error {
	// db only borrows a connection from pool for each SQL statement, so closing db does not close pool, which the delivery server uses to record events.
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, Files)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
