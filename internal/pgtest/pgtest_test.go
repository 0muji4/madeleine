//go:build integration

package pgtest

import "testing"

func TestNewPoolCreatesSeparateDatabases(t *testing.T) {
	a := NewPool(t)
	b := NewPool(t)

	if _, err := a.Exec(t.Context(), `
		INSERT INTO events VALUES (
			'1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90', 'N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ', 'page_view', '{}', '/items/123',
			'2026-12-13 10:01:10+00', '2026-12-13 10:05:00+00'
		)`); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := b.QueryRow(t.Context(), "SELECT count(*) FROM events").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("the other database has %d rows, want 0", count)
	}
}
