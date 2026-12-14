//go:build integration

package migration_test

import (
	"strings"
	"testing"

	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestPopupConstraints(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	hash := []byte(strings.Repeat("h", 32))
	if _, err := pool.Exec(t.Context(), `INSERT INTO images VALUES ($1, 'image/png', '\x89504e47', 960, 540)`, hash); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		set     string
		args    []any
		wantErr bool
	}{
		{name: "image hash", set: "image_hash = $1", args: []any{hash}, wantErr: false},
		{name: "image URL", set: "image_url = 'https://cdn.example.com/sale.png'", wantErr: false},
		{name: "image hash and URL", set: "image_hash = $1, image_url = 'https://cdn.example.com/sale.png'", args: []any{hash}, wantErr: true},
		{name: "empty headline", set: "headline = ''", wantErr: true},
		{name: "empty button label", set: "button_label = ''", wantErr: true},
		{name: "empty button URL", set: "button_url = ''", wantErr: true},
		{name: "empty body", set: "body = ''", wantErr: false},
		{name: "path without leading slash", set: "path = 'items/'", wantErr: true},
		{name: "unknown path match", set: "path_match = 'suffix'", wantErr: true},
		{name: "period ending at its start", set: "ends_at = starts_at", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(t.Context())
			if _, err := tx.Exec(t.Context(), `
				INSERT INTO popups VALUES (
					'4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', '年末セール開催中', '全品10%オフ。', NULL, NULL,
					'セール会場へ', '/sale', '/items/', 'prefix',
					'2026-12-20 00:00+09', '2026-12-31 23:59+09', '2026-12-14 12:00+09')`); err != nil {
				t.Fatal(err)
			}

			_, err = tx.Exec(t.Context(), "UPDATE popups SET "+tt.set, tt.args...)

			if (err != nil) != tt.wantErr {
				t.Errorf("UPDATE popups SET %s: err = %v, wantErr %v", tt.set, err, tt.wantErr)
			}
		})
	}
}
