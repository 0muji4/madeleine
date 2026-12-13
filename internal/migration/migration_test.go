//go:build integration

package migration_test

import (
	"testing"

	"github.com/0muji4/madeleine/internal/migration"
	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestApplyKeepsDataWhenAppliedAgain(t *testing.T) {
	t.Parallel()
	// pgtest は、マイグレーションを適用したデータベースを作る。
	pool := pgtest.NewPool(t)
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO events VALUES (
			'1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90', 'N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ', 'page_view', '{}', '/items/123',
			'2026-12-13 10:01:10+00', '2026-12-13 10:05:00+00'
		)`); err != nil {
		t.Fatal(err)
	}

	if err := migration.Apply(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM events").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("events has %d rows after applying migrations again, want 1", count)
	}
}
