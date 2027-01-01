//go:build integration

package migration_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/pgtest"
)

// storeCondition stores a popup with one condition, which counts add_to_cart.
func storeCondition(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO popups (popup_id, headline, body, button_label, button_url, path, path_match, starts_at, ends_at, registered_at)
		VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 'A coupon for sneakers', '', 'Get the coupon', '/coupons/sneakers', '/', 'prefix',
			'2026-12-20 00:00+09', '2026-12-31 23:59+09', '2026-12-14 12:00+09');
		INSERT INTO popup_conditions (popup_id, group_number, ordinal, item, comparison, event_name, times, includes_no_value)
		VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 0, 1, 'behavior', 'at_least', 'add_to_cart', 1, false);
		INSERT INTO user_property_names VALUES ('plan')`); err != nil {
		t.Fatalf("storing a popup with a condition: %v", err)
	}
}

func TestPopupConditionConstraints(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	storeCondition(t, pool)

	tests := []struct {
		name    string
		columns string
		values  string
		wantErr bool
	}{
		{name: "custom_event", columns: "item, comparison, event_name, times", values: "'behavior', 'at_most', 'add_to_cart', 0"},
		{name: "page_view", columns: "item, comparison, path, path_match, times, past_days", values: "'behavior', 'at_least', '/items/', 'prefix', 3, 30"},
		{name: "event_name_and_path", columns: "item, comparison, event_name, path, path_match, times", values: "'behavior', 'at_least', 'add_to_cart', '/items/', 'prefix', 1", wantErr: true},
		{name: "neither_event_name_nor_path", columns: "item, comparison, times", values: "'behavior', 'at_least', 1", wantErr: true},
		{name: "empty_event_name", columns: "item, comparison, event_name, times", values: "'behavior', 'at_least', '', 1", wantErr: true},
		{name: "path_without_path_match", columns: "item, comparison, path, times", values: "'behavior', 'at_least', '/items/', 3", wantErr: true},
		{name: "relative_path", columns: "item, comparison, path, path_match, times", values: "'behavior', 'at_least', 'items/', 'prefix', 3", wantErr: true},
		{name: "no_times", columns: "item, comparison, event_name", values: "'behavior', 'at_least', 'add_to_cart'", wantErr: true},
		{name: "at_least_zero_times", columns: "item, comparison, event_name, times", values: "'behavior', 'at_least', 'add_to_cart', 0", wantErr: true},
		{name: "negative_times", columns: "item, comparison, event_name, times", values: "'behavior', 'at_most', 'add_to_cart', -1", wantErr: true},
		{name: "past_31_days", columns: "item, comparison, event_name, times, past_days", values: "'behavior', 'at_least', 'add_to_cart', 1, 31", wantErr: true},
		{name: "behavior_with_a_list", columns: "item, comparison, event_name, times, string_values", values: "'behavior', 'in', 'add_to_cart', 1, '{ja}'", wantErr: true},
		{name: "first_use_time", columns: "item, comparison, time", values: "'first_use', 'from', '2027-01-01 00:00+09'"},
		{name: "first_use_time_without_a_time", columns: "item, comparison", values: "'first_use', 'from'", wantErr: true},
		{name: "days_since_the_first_use", columns: "item, comparison, days", values: "'first_use', 'days_less_than', 14"},
		{name: "0_days_since_the_first_use", columns: "item, comparison, days", values: "'first_use', 'days_less_than', 0", wantErr: true},
		{name: "languages", columns: "item, comparison, string_values", values: "'language', 'not_in', '{ja}'"},
		{name: "empty_list", columns: "item, comparison, string_values", values: "'language', 'in', '{}'", wantErr: true},
		{name: "list_of_only_no_value", columns: "item, comparison, string_values, includes_no_value", values: "'country', 'in', '{}', true"},
		{name: "country_with_times", columns: "item, comparison, string_values, times", values: "'country', 'in', '{JP}', 1", wantErr: true},
		{name: "version", columns: "item, comparison, version", values: "'app_version', 'before', '4'"},
		{name: "website", columns: "item, comparison", values: "'app_version', 'no_value'"},
		{name: "website_with_a_version", columns: "item, comparison, version", values: "'app_version', 'no_value', '4'", wantErr: true},
		{name: "number_property", columns: "item, comparison, property_name, number", values: "'user_property', 'at_least', 'plan', 100"},
		{name: "number_property_without_a_number", columns: "item, comparison, property_name", values: "'user_property', 'at_least', 'plan'", wantErr: true},
		{name: "property_without_a_value", columns: "item, comparison, property_name", values: "'user_property', 'no_value', 'plan'"},
		{name: "no_property_name", columns: "item, comparison", values: "'user_property', 'no_value'", wantErr: true},
		{name: "unknown_property_name", columns: "item, comparison, property_name", values: "'user_property', 'no_value', 'rank'", wantErr: true},
		{name: "unknown_item", columns: "item, comparison, string_values", values: "'region', 'in', '{JP-13}'", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatalf("beginning a transaction: %v", err)
			}
			defer tx.Rollback(t.Context())
			// includes_no_value has no default, so that no writer forgets it.
			columns, values := tt.columns, tt.values
			if !strings.Contains(columns, "includes_no_value") {
				columns, values = columns+", includes_no_value", values+", false"
			}

			_, err = tx.Exec(t.Context(), "INSERT INTO popup_conditions (popup_id, group_number, ordinal, "+columns+") VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 1, 1, "+values+")")

			if (err != nil) != tt.wantErr {
				t.Errorf("INSERT INTO popup_conditions (%s) VALUES (%s): error = %v, wantErr %v", columns, values, err, tt.wantErr)
			}
		})
	}
}

func TestPopupParameterConditionConstraints(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	storeCondition(t, pool)

	tests := []struct {
		name string
		// values are the values from condition_ordinal.
		values  string
		wantErr bool
	}{
		{name: "strings", values: "1, 1, 'category', 'in', '{sneakers,sandals}', false, NULL, NULL"},
		{name: "strings_and_no_value", values: "1, 1, 'category', 'not_in', '{sneakers}', true, NULL, NULL"},
		{name: "number", values: "1, 1, 'price', 'at_least', NULL, false, 10000, NULL"},
		{name: "boolean", values: "1, 1, 'gift', 'is', NULL, false, NULL, true"},
		{name: "no_value", values: "1, 1, 'gift', 'no_value', NULL, false, NULL, NULL"},
		{name: "no_condition", values: "2, 1, 'category', 'in', '{sneakers}', false, NULL, NULL", wantErr: true},
		{name: "empty_name", values: "1, 1, '', 'in', '{sneakers}', false, NULL, NULL", wantErr: true},
		{name: "unknown_comparison", values: "1, 1, 'price', 'equal', NULL, false, 10000, NULL", wantErr: true},
		{name: "strings_without_values", values: "1, 1, 'category', 'in', '{}', false, NULL, NULL", wantErr: true},
		{name: "strings_with_a_number", values: "1, 1, 'category', 'in', '{sneakers}', false, 10000, NULL", wantErr: true},
		{name: "number_without_a_number", values: "1, 1, 'price', 'at_least', NULL, false, NULL, NULL", wantErr: true},
		{name: "number_with_a_boolean", values: "1, 1, 'price', 'at_least', NULL, false, 10000, true", wantErr: true},
		{name: "number_with_no_value", values: "1, 1, 'price', 'at_least', NULL, true, 10000, NULL", wantErr: true},
		{name: "boolean_without_a_boolean", values: "1, 1, 'gift', 'is', NULL, false, NULL, NULL", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatalf("beginning a transaction: %v", err)
			}
			defer tx.Rollback(t.Context())

			_, err = tx.Exec(t.Context(), "INSERT INTO popup_parameter_conditions VALUES ('4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a', 0, "+tt.values+")")

			if (err != nil) != tt.wantErr {
				t.Errorf("INSERT INTO popup_parameter_conditions VALUES (..., %s): error = %v, wantErr %v", tt.values, err, tt.wantErr)
			}
		})
	}
}

func TestUserPropertyHasAtMostOneValue(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	storeCondition(t, pool)
	tests := []struct {
		name    string
		values  string
		wantErr bool
	}{
		{name: "time", values: "NULL, NULL, '2026-12-01 09:00+09'"},
		{name: "cleared", values: "NULL, NULL, NULL"},
		{name: "string_and_time", values: "'free', NULL, '2026-12-01 09:00+09'", wantErr: true},
		{name: "number_and_time", values: "NULL, 100, '2026-12-01 09:00+09'", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(t.Context(), `
				INSERT INTO user_properties (user_key, name, set_at, string_value, number_value, time_value)
				VALUES ('u:`+tt.name+`', 'plan', now(), `+tt.values+`)`)

			if (err != nil) != tt.wantErr {
				t.Errorf("INSERT INTO user_properties with values (%s): error = %v, wantErr %v", tt.values, err, tt.wantErr)
			}
		})
	}
}
