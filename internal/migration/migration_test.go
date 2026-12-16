//go:build integration

package migration_test

import (
	"testing"

	"github.com/0muji4/madeleine/internal/migration"
	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestApplyAppliesNothingWhenAppliedAgain(t *testing.T) {
	t.Parallel()
	// pgtest creates a database with the migrations applied.
	pool := pgtest.NewPool(t)
	var before int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM goose_db_version").Scan(&before); err != nil {
		t.Fatal(err)
	}

	if err := migration.Apply(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	var after int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM goose_db_version").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("goose_db_version has %d rows after applying migrations again, want %d", after, before)
	}
}
