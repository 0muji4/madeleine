//go:build integration

package pgtest

import "testing"

func TestNewPoolCreatesSeparateDatabases(t *testing.T) {
	a := NewPool(t)
	b := NewPool(t)

	if _, err := a.Exec(t.Context(), "INSERT INTO recent_event_ids VALUES ('1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90', '2026-12-13 10:05:00+00')"); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := b.QueryRow(t.Context(), "SELECT count(*) FROM recent_event_ids").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("the other database has %d rows, want 0", count)
	}
}
