//go:build integration

package pgtest

import "testing"

func TestNewPoolCreatesSeparateDatabases(t *testing.T) {
	const schema = "CREATE TABLE items (id int)"
	a := NewPool(t, schema)
	b := NewPool(t, schema)

	if _, err := a.Exec(t.Context(), "INSERT INTO items VALUES (1)"); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := b.QueryRow(t.Context(), "SELECT count(*) FROM items").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("the other database has %d rows, want 0", count)
	}
}
