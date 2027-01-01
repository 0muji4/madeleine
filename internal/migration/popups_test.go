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
		t.Fatalf("storing an image: %v", err)
	}
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO popups VALUES (
			'4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 'Year-end sale now on', '10% off everything.', NULL, NULL,
			'Shop the sale', '/sale', '/items/', 'prefix',
			'2026-12-20 00:00+09', '2026-12-31 23:59+09', '2026-12-14 12:00+09')`); err != nil {
		t.Fatalf("storing a popup: %v", err)
	}

	tests := []struct {
		name    string
		set     string
		args    []any
		wantErr bool
	}{
		{name: "image_hash", set: "image_hash = $1", args: []any{hash}, wantErr: false},
		{name: "image_url", set: "image_url = 'https://cdn.example.com/sale.png'", wantErr: false},
		{name: "image_hash_and_url", set: "image_hash = $1, image_url = 'https://cdn.example.com/sale.png'", args: []any{hash}, wantErr: true},
		{name: "empty_headline", set: "headline = ''", wantErr: true},
		{name: "empty_button_label", set: "button_label = ''", wantErr: true},
		{name: "empty_button_url", set: "button_url = ''", wantErr: true},
		{name: "button_color", set: "button_color = '#1f3a93'", wantErr: false},
		{name: "empty_button_color", set: "button_color = ''", wantErr: true},
		{name: "empty_body", set: "body = ''", wantErr: false},
		{name: "relative_path", set: "path = 'items/'", wantErr: true},
		{name: "unknown_path_match", set: "path_match = 'suffix'", wantErr: true},
		{name: "empty_period", set: "ends_at = starts_at", wantErr: true},
		{name: "comparison_at_50_percent", set: "treatment_percent = 50, reserved_values = ARRAY(SELECT generate_series(0, 99))", wantErr: false},
		{name: "comparison_at_51_percent", set: "treatment_percent = 51, reserved_values = ARRAY(SELECT value % 100 FROM generate_series(0, 101) AS value)", wantErr: true},
		{name: "comparison_at_0_percent", set: "treatment_percent = 0, reserved_values = '{}'", wantErr: true},
		{name: "comparison_without_values", set: "treatment_percent = 1", wantErr: true},
		{name: "comparison_with_half_of_the_values", set: "treatment_percent = 1, reserved_values = '{0}'", wantErr: true},
		{name: "values_without_a_comparison", set: "reserved_values = '{0, 1}'", wantErr: true},
		{name: "value_100", set: "treatment_percent = 1, reserved_values = '{0, 100}'", wantErr: true},
		{name: "negative_value", set: "treatment_percent = 1, reserved_values = '{-1, 0}'", wantErr: true},
		{name: "conversion_event", set: "conversion_event_name = 'purchase', conversion_window_days = 30", wantErr: false},
		{name: "conversion_event_without_days", set: "conversion_event_name = 'purchase'", wantErr: true},
		{name: "days_without_a_conversion_event", set: "conversion_window_days = 1", wantErr: true},
		{name: "conversion_window_of_31_days", set: "conversion_event_name = 'purchase', conversion_window_days = 31", wantErr: true},
		{name: "shown_again_every_day", set: "redisplay_days = 1", wantErr: false},
		{name: "shown_again_every_year", set: "redisplay_days = 365", wantErr: false},
		{name: "shown_again_after_no_days", set: "redisplay_days = 0", wantErr: true},
		{name: "shown_again_after_366_days", set: "redisplay_days = 366", wantErr: true},
		{name: "low_priority", set: "priority = 1", wantErr: false},
		{name: "high_priority", set: "priority = 3", wantErr: false},
		{name: "priority_0", set: "priority = 0", wantErr: true},
		{name: "priority_4", set: "priority = 4", wantErr: true},
		{name: "app_screens", set: "ios_screen = 'HomeViewController', android_screen = 'HomeActivity'", wantErr: false},
		{name: "apps_only", set: "path = NULL, path_match = NULL, ios_screen = 'HomeViewController'", wantErr: false},
		{name: "path_without_match", set: "path_match = NULL", wantErr: true},
		{name: "no_platform", set: "path = NULL, path_match = NULL", wantErr: true},
		{name: "empty_ios_screen", set: "ios_screen = ''", wantErr: true},
		{name: "empty_android_screen", set: "android_screen = ''", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatalf("beginning a transaction: %v", err)
			}
			defer tx.Rollback(t.Context())

			_, err = tx.Exec(t.Context(), "UPDATE popups SET "+tt.set, tt.args...)

			if (err != nil) != tt.wantErr {
				t.Errorf("UPDATE popups SET %s: error = %v, wantErr %v", tt.set, err, tt.wantErr)
			}
		})
	}
}

func TestPopupsRegisteredWithoutAPriorityHaveTheMediumPriority(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	const want = 2
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO popups VALUES (
			'4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 'Year-end sale now on', '10% off everything.', NULL, NULL,
			'Shop the sale', '/sale', '/items/', 'prefix',
			'2026-12-20 00:00+09', '2026-12-31 23:59+09', '2026-12-14 12:00+09')`); err != nil {
		t.Fatalf("storing a popup: %v", err)
	}

	var got int
	if err := pool.QueryRow(t.Context(), "SELECT priority FROM popups").Scan(&got); err != nil {
		t.Fatalf("reading the priority: %v", err)
	}

	if got != want {
		t.Errorf("priority of a popup registered without one = %d, want %d", got, want)
	}
}
