//go:build integration

package pgtest

import "testing"

func TestNewPoolCreatesSeparateDatabases(t *testing.T) {
	a := NewPool(t)
	b := NewPool(t)

	if _, err := a.Exec(t.Context(), "CREATE TABLE items (id int)"); err != nil {
		t.Fatal(err)
	}

	var exists bool
	if err := b.QueryRow(t.Context(), "SELECT to_regclass('items') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Error("the other database has the table items")
	}
}
