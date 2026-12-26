//go:build integration

package migration_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"

	"github.com/0muji4/madeleine/internal/migration"
	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestExportLateEventsAgainForgetsTheDaysExportedTooEarly(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// The table of December is dropped, and that of November is detached but not yet dropped.
	if _, err := pool.Exec(t.Context(), `
		CREATE TABLE events_2026_11 (LIKE events);
		CREATE TABLE events_2027_01 PARTITION OF events FOR VALUES FROM ('2027-01-01 00:00+00') TO ('2027-02-01 00:00+00');
		CREATE TABLE events_2027_02 PARTITION OF events FOR VALUES FROM ('2027-02-01 00:00+00') TO ('2027-03-01 00:00+00');
		INSERT INTO exported_event_days VALUES
			('2026-11-30', '2026-12-02 00:00+00'),
			('2026-12-31', '2027-01-02 00:00+00'),
			('2027-01-28', '2027-02-02 00:00+00'),
			('2027-01-29', '2027-02-02 00:00+00'),
			('2027-01-30', '2027-02-04 23:59+00'),
			('2027-01-31', '2027-02-05 00:00+00'),
			('2027-02-25', '2027-03-02 00:00+00'),
			('2027-02-26', '2027-03-02 00:00+00')`); err != nil {
		t.Fatalf("storing the exported days: %v", err)
	}
	sql, err := migration.Files.ReadFile("00031_export_late_events_again.sql")
	if err != nil {
		t.Fatalf("reading the migration: %v", err)
	}
	want := []string{"2026-11-30", "2026-12-31", "2027-01-28", "2027-01-31", "2027-02-25"}

	if _, err := pool.Exec(t.Context(), string(sql)); err != nil {
		t.Fatalf("running the migration: %v", err)
	}

	rows, err := pool.Query(t.Context(), "SELECT day::text FROM exported_event_days ORDER BY day")
	if err != nil {
		t.Fatalf("reading the exported days: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("reading the exported days: %v", err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("exported days after the migration mismatch (-want +got):\n%s", diff)
	}
}
