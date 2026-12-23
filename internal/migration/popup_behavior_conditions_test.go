//go:build integration

package migration_test

import (
	"testing"

	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestPopupBehaviorConditionConstraints(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO popups VALUES (
			'4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 'Year-end sale now on', '10% off everything.', NULL, NULL,
			'Shop the sale', '/sale', '/items/', 'prefix',
			'2026-12-20 00:00+09', '2026-12-31 23:59+09', '2026-12-14 12:00+09')`); err != nil {
		t.Fatalf("storing a popup: %v", err)
	}

	tests := []struct {
		name    string
		values  string
		wantErr bool
	}{
		{name: "custom_event", values: "'add_to_cart', NULL, NULL, 1, 'less_than'", wantErr: false},
		{name: "page_view", values: "NULL, '/items/', 'prefix', 3, 'at_least'", wantErr: false},
		{name: "event_name_and_path", values: "'add_to_cart', '/items/', 'prefix', 1, 'at_least'", wantErr: true},
		{name: "neither_event_name_nor_path", values: "NULL, NULL, NULL, 1, 'at_least'", wantErr: true},
		{name: "zero_times", values: "'add_to_cart', NULL, NULL, 0, 'at_least'", wantErr: true},
		{name: "empty_event_name", values: "'', NULL, NULL, 1, 'at_least'", wantErr: true},
		{name: "path_without_path_match", values: "NULL, '/items/', NULL, 3, 'at_least'", wantErr: true},
		{name: "relative_path", values: "NULL, 'items/', 'prefix', 3, 'at_least'", wantErr: true},
		{name: "unknown_path_match", values: "NULL, '/items/', 'suffix', 3, 'at_least'", wantErr: true},
		{name: "unknown_comparison", values: "'add_to_cart', NULL, NULL, 1, 'equal'", wantErr: true},
		{name: "this_session", values: "'add_to_cart', NULL, NULL, 1, 'at_least', NULL", wantErr: false},
		{name: "past_1_day", values: "'add_to_cart', NULL, NULL, 1, 'at_least', 1", wantErr: false},
		{name: "past_30_days", values: "NULL, '/items/', 'prefix', 3, 'at_least', 30", wantErr: false},
		{name: "past_0_days", values: "'add_to_cart', NULL, NULL, 1, 'at_least', 0", wantErr: true},
		{name: "past_31_days", values: "'add_to_cart', NULL, NULL, 1, 'at_least', 31", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatalf("beginning a transaction: %v", err)
			}
			defer tx.Rollback(t.Context())

			_, err = tx.Exec(t.Context(), "INSERT INTO popup_behavior_conditions VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 1, "+tt.values+")")

			if (err != nil) != tt.wantErr {
				t.Errorf("INSERT INTO popup_behavior_conditions VALUES (..., %s): error = %v, wantErr %v", tt.values, err, tt.wantErr)
			}
		})
	}
}

func TestPopupsRegisteredBeforeBehaviorConditionsMatchAll(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// Register without behavior_match, as the delivery server before the migration did.
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO popups (popup_id, headline, body, button_label, button_url, path, path_match, starts_at, ends_at, registered_at)
		VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 'Year-end sale now on', '', 'Shop the sale', '/sale', '/items/', 'prefix',
			'2026-12-20 00:00+09', '2026-12-31 23:59+09', '2026-12-14 12:00+09')`); err != nil {
		t.Fatalf("storing a popup: %v", err)
	}
	const wantMatch = "all"
	const wantConditions = 0

	var gotMatch string
	var gotConditions int
	err := pool.QueryRow(t.Context(), `
		SELECT behavior_match, (SELECT count(*) FROM popup_behavior_conditions c WHERE c.popup_id = p.popup_id)
		FROM popups p`).Scan(&gotMatch, &gotConditions)

	if err != nil {
		t.Fatalf("reading the popup: %v", err)
	}
	if gotMatch != wantMatch || gotConditions != wantConditions {
		t.Errorf("popup registered without behavior_match = (%q, %d conditions), want (%q, %d conditions)", gotMatch, gotConditions, wantMatch, wantConditions)
	}
}

func TestPopupBehaviorParameterConditionConstraints(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO popups (popup_id, headline, body, button_label, button_url, path, path_match, starts_at, ends_at, registered_at)
		VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 'A coupon for sneakers', '', 'Get the coupon', '/coupons/sneakers', '/', 'prefix',
			'2026-12-20 00:00+09', '2026-12-31 23:59+09', '2026-12-14 12:00+09');
		INSERT INTO popup_behavior_conditions (popup_id, ordinal, event_name, times, comparison, days)
		VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 1, 'add_to_cart', 1, 'at_least', 7)`); err != nil {
		t.Fatalf("storing a popup with a behavior condition: %v", err)
	}

	tests := []struct {
		name    string
		values  string
		wantErr bool
	}{
		{name: "strings", values: "1, 1, 'category', 'in', '{sneakers,sandals}', NULL, NULL", wantErr: false},
		{name: "number", values: "1, 1, 'price', 'at_least', NULL, 10000, NULL", wantErr: false},
		{name: "boolean", values: "1, 1, 'gift', 'is', NULL, NULL, true", wantErr: false},
		{name: "no_behavior_condition", values: "2, 1, 'category', 'in', '{sneakers}', NULL, NULL", wantErr: true},
		{name: "empty_name", values: "1, 1, '', 'in', '{sneakers}', NULL, NULL", wantErr: true},
		{name: "unknown_comparison", values: "1, 1, 'price', 'equal', NULL, 10000, NULL", wantErr: true},
		{name: "strings_without_values", values: "1, 1, 'category', 'in', '{}', NULL, NULL", wantErr: true},
		{name: "strings_with_a_number", values: "1, 1, 'category', 'in', '{sneakers}', 10000, NULL", wantErr: true},
		{name: "number_without_a_number", values: "1, 1, 'price', 'at_least', NULL, NULL, NULL", wantErr: true},
		{name: "number_with_a_boolean", values: "1, 1, 'price', 'at_least', NULL, 10000, true", wantErr: true},
		{name: "boolean_without_a_boolean", values: "1, 1, 'gift', 'is', NULL, NULL, NULL", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatalf("beginning a transaction: %v", err)
			}
			defer tx.Rollback(t.Context())

			_, err = tx.Exec(t.Context(), "INSERT INTO popup_behavior_parameter_conditions VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', "+tt.values+")")

			if (err != nil) != tt.wantErr {
				t.Errorf("INSERT INTO popup_behavior_parameter_conditions VALUES (..., %s): error = %v, wantErr %v", tt.values, err, tt.wantErr)
			}
		})
	}
}
