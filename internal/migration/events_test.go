//go:build integration

package migration_test

import (
	"testing"

	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestEventsByNameIncludesURLAndParams(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	const want = "CREATE INDEX events_by_name ON ONLY public.events USING btree (visitor_id, name, occurred_at) INCLUDE (url, params)"

	var got string
	err := pool.QueryRow(t.Context(), "SELECT indexdef FROM pg_indexes WHERE indexname = 'events_by_name'").Scan(&got)

	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("events_by_name = %q, want %q", got, want)
	}
}
