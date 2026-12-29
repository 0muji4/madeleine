package popup

import (
	"net/url"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestAudienceInForm(t *testing.T) {
	form := url.Values{"group": {"1", "2", "3"}}
	enterCondition(form, 1, map[string]string{"item": "language", "place": "0", "comparison": "in", "value": " ja, EN-us ,", "no_value": "1"})
	enterCondition(form, 2, map[string]string{"item": "country", "place": "0", "comparison": "not_in", "value": "jp"})
	// The second group has only an empty row.
	enterCondition(form, 3, map[string]string{"item": "behavior", "place": "2", "comparison": "at_least", "path_match": "exact"})
	enterCondition(form, 4, map[string]string{"item": "behavior", "place": "1", "comparison": "less_than", "event_name": " add_to_cart ", "path_match": "exact", "times": "1", "past_days": " 7 "})
	enterCondition(form, 5, map[string]string{"item": "behavior", "place": "1", "comparison": "at_least", "path": "/items/", "path_match": "prefix", "times": "3"})
	enterCondition(form, 6, map[string]string{"item": "first_use", "place": "3", "comparison": "from", "time": "2027-01-01T00:00", "value": "14"})
	enterCondition(form, 7, map[string]string{"item": "first_use", "place": "3", "comparison": "days_at_least", "time": "2027-01-01T00:00", "value": "14"})
	enterCondition(form, 8, map[string]string{"item": "app_version", "place": "3", "comparison": "before", "value": " 3.10.0 "})
	enterCondition(form, 9, map[string]string{"item": "user_property", "place": "3", "comparison": "greater_than", "property_name": "points", "value": "-1.5"})
	enterCondition(form, 10, map[string]string{"item": "user_property", "place": "3", "comparison": "no_value", "property_name": "plan", "value": "free"})
	enterParameter(form, 1, map[string]string{"condition": "4", "name": " category ", "comparison": "not_in", "value": " sneakers, sandals "})
	enterParameter(form, 2, map[string]string{"condition": "4", "name": "", "comparison": "in", "value": ""})
	enterParameter(form, 3, map[string]string{"condition": "4", "name": "gift", "comparison": "is", "value": "false"})
	enterParameter(form, 4, map[string]string{"condition": "4", "name": "price", "comparison": "at_most", "value": "10000"})
	from := time.Date(2027, 1, 1, 0, 0, 0, 0, jst)
	want := Audience{
		Shared: []Condition{
			{Item: "language", Comparison: "in", StringValues: []string{"ja", "en-us"}, IncludesNoValue: true},
			{Item: "country", Comparison: "not_in", StringValues: []string{"JP"}},
		},
		Groups: [][]Condition{
			{
				{Item: "behavior", Comparison: "less_than", EventName: "add_to_cart", Times: 1, PastDays: 7, ParameterConditions: []ParameterCondition{
					{Name: "category", Comparison: "not_in", StringValues: []string{"sneakers", "sandals"}},
					{Name: "gift", Comparison: "is", Bool: new(false)},
					{Name: "price", Comparison: "at_most", Number: new(10000.0)},
				}},
				{Item: "behavior", Comparison: "at_least", Path: "/items/", PathMatch: "prefix", Times: 3},
			},
			{
				{Item: "first_use", Comparison: "from", Time: &from},
				{Item: "first_use", Comparison: "days_at_least", Days: 14},
				{Item: "app_version", Comparison: "before", Version: "3.10.0"},
				{Item: "user_property", Comparison: "greater_than", PropertyName: "points", Number: new(-1.5)},
				{Item: "user_property", Comparison: "no_value", PropertyName: "plan"},
			},
		},
	}

	got, err := audienceInForm(form, jst).entered()

	if err != nil {
		t.Fatalf("audienceInForm(%v).entered() error = %v", form, err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("audienceInForm(%v).entered() returned unexpected difference (-want +got):\n%s", form, diff)
	}
}

func TestEnteredChecksConditions(t *testing.T) {
	tests := []struct {
		name    string
		row     map[string]string
		wantErr bool
	}{
		{name: "custom_event", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "1", "comparison": "less_than"}},
		{name: "page_view", row: map[string]string{"item": "behavior", "path": "/items/", "path_match": "prefix", "times": "3", "comparison": "at_least"}},
		{name: "largest_times", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "2147483647", "comparison": "at_least"}},
		{name: "event_name_and_path", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "path": "/items/", "path_match": "prefix", "times": "1", "comparison": "at_least"}, wantErr: true},
		{name: "times_only", row: map[string]string{"item": "behavior", "times": "1", "comparison": "at_least"}, wantErr: true},
		{name: "relative_path", row: map[string]string{"item": "behavior", "path": "items/", "path_match": "prefix", "times": "1", "comparison": "at_least"}, wantErr: true},
		{name: "unknown_path_match", row: map[string]string{"item": "behavior", "path": "/items/", "path_match": "suffix", "times": "1", "comparison": "at_least"}, wantErr: true},
		{name: "zero_times", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "0", "comparison": "at_least"}, wantErr: true},
		{name: "empty_times", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "comparison": "at_least"}, wantErr: true},
		{name: "fractional_times", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "1.5", "comparison": "at_least"}, wantErr: true},
		{name: "times_over_32_bits", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "2147483648", "comparison": "at_least"}, wantErr: true},
		{name: "unknown_comparison_of_times", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "1", "comparison": "at_most"}, wantErr: true},
		{name: "past_30_days", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "1", "comparison": "at_least", "past_days": "30"}},
		{name: "past_31_days", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "1", "comparison": "at_least", "past_days": "31"}, wantErr: true},
		{name: "past_0_days", row: map[string]string{"item": "behavior", "event_name": "add_to_cart", "times": "1", "comparison": "at_least", "past_days": "0"}, wantErr: true},
		{name: "past_days_only", row: map[string]string{"item": "behavior", "comparison": "at_least", "past_days": "1"}, wantErr: true},
		{name: "first_use_time", row: map[string]string{"item": "first_use", "comparison": "before", "time": "2026-10-01T00:00"}},
		{name: "first_use_date_without_a_time", row: map[string]string{"item": "first_use", "comparison": "from", "time": "2027-01-01"}, wantErr: true},
		{name: "days_since_the_first_use", row: map[string]string{"item": "first_use", "comparison": "days_at_least", "value": "1000"}},
		{name: "0_days_since_the_first_use", row: map[string]string{"item": "first_use", "comparison": "days_less_than", "value": "0"}, wantErr: true},
		{name: "days_instead_of_a_time", row: map[string]string{"item": "first_use", "comparison": "from", "value": "14"}, wantErr: true},
		{name: "time_instead_of_days", row: map[string]string{"item": "first_use", "comparison": "days_less_than", "time": "2026-10-01T00:00"}, wantErr: true},
		{name: "language_with_a_script_and_a_region", row: map[string]string{"item": "language", "comparison": "in", "value": "zh-Hant-TW"}},
		{name: "language_with_an_underscore", row: map[string]string{"item": "language", "comparison": "in", "value": "en_US"}, wantErr: true},
		{name: "languages_separated_by_spaces", row: map[string]string{"item": "language", "comparison": "in", "value": "ja en"}, wantErr: true},
		{name: "country_without_a_value", row: map[string]string{"item": "country", "comparison": "not_in", "no_value": "1"}},
		{name: "country_of_three_letters", row: map[string]string{"item": "country", "comparison": "in", "value": "JPN"}, wantErr: true},
		{name: "country_with_a_digit", row: map[string]string{"item": "country", "comparison": "in", "value": "J1"}, wantErr: true},
		{name: "number_comparison_of_a_country", row: map[string]string{"item": "country", "comparison": "at_least", "value": "1"}, wantErr: true},
		{name: "website", row: map[string]string{"item": "app_version", "comparison": "no_value"}},
		{name: "version_with_a_suffix", row: map[string]string{"item": "app_version", "comparison": "from", "value": "3.2.0-beta"}, wantErr: true},
		{name: "version_with_an_empty_part", row: map[string]string{"item": "app_version", "comparison": "from", "value": "3..2"}, wantErr: true},
		{name: "strings", row: map[string]string{"item": "user_property", "property_name": "plan", "comparison": "in", "value": "free"}},
		{name: "number", row: map[string]string{"item": "user_property", "property_name": "points", "comparison": "less_than", "value": "-1.5"}},
		{name: "no_property", row: map[string]string{"item": "user_property", "comparison": "in", "value": "free"}, wantErr: true},
		{name: "no_strings", row: map[string]string{"item": "user_property", "property_name": "plan", "comparison": "in", "value": " , "}, wantErr: true},
		{name: "no_number", row: map[string]string{"item": "user_property", "property_name": "points", "comparison": "at_most", "value": ""}, wantErr: true},
		{name: "not_a_number", row: map[string]string{"item": "user_property", "property_name": "points", "comparison": "at_most", "value": "100 points"}, wantErr: true},
		{name: "infinity", row: map[string]string{"item": "user_property", "property_name": "points", "comparison": "at_most", "value": "Inf"}, wantErr: true},
		{name: "unknown_item", row: map[string]string{"item": "region", "comparison": "in", "value": "JP-13"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := url.Values{}
			enterCondition(form, 1, tt.row)

			_, err := audienceInForm(form, jst).entered()

			if (err != nil) != tt.wantErr {
				t.Errorf("audienceInForm(form with %v).entered() error = %v, wantErr %v", tt.row, err, tt.wantErr)
			}
		})
	}
}

func TestEnteredChecksParameterConditions(t *testing.T) {
	tests := []struct {
		name string
		// row is the event parameter condition. Audience row 1 counts add_to_cart, row 2 counts page views, row 3 is empty, and row 4 is on the country.
		row     map[string]string
		wantErr bool
	}{
		{name: "strings", row: map[string]string{"condition": "1", "name": "category", "comparison": "in", "value": "sneakers"}},
		{name: "number", row: map[string]string{"condition": "1", "name": "price", "comparison": "greater_than", "value": "9999.5"}},
		{name: "boolean", row: map[string]string{"condition": "1", "name": "gift", "comparison": "is", "value": "true"}},
		{name: "no_value", row: map[string]string{"condition": "1", "name": "gift", "comparison": "no_value", "value": ""}},
		{name: "not_a_boolean", row: map[string]string{"condition": "1", "name": "gift", "comparison": "is", "value": "yes"}, wantErr: true},
		{name: "no_parameter", row: map[string]string{"condition": "1", "name": "", "comparison": "in", "value": "sneakers"}, wantErr: true},
		{name: "no_strings", row: map[string]string{"condition": "1", "name": "category", "comparison": "in", "value": " , "}, wantErr: true},
		{name: "not_a_number", row: map[string]string{"condition": "1", "name": "price", "comparison": "at_least", "value": "10000 yen"}, wantErr: true},
		{name: "infinity", row: map[string]string{"condition": "1", "name": "price", "comparison": "at_least", "value": "Inf"}, wantErr: true},
		{name: "unknown_comparison", row: map[string]string{"condition": "1", "name": "price", "comparison": "equal", "value": "10000"}, wantErr: true},
		{name: "page_views", row: map[string]string{"condition": "2", "name": "category", "comparison": "in", "value": "sneakers"}, wantErr: true},
		{name: "empty_audience_row", row: map[string]string{"condition": "3", "name": "category", "comparison": "in", "value": "sneakers"}, wantErr: true},
		{name: "country", row: map[string]string{"condition": "4", "name": "category", "comparison": "in", "value": "sneakers"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := url.Values{}
			enterCondition(form, 1, map[string]string{"item": "behavior", "comparison": "at_least", "event_name": "add_to_cart", "times": "1"})
			enterCondition(form, 2, map[string]string{"item": "behavior", "comparison": "at_least", "path": "/items/", "path_match": "prefix", "times": "3"})
			enterCondition(form, 3, map[string]string{"item": "behavior", "comparison": "at_least"})
			enterCondition(form, 4, map[string]string{"item": "country", "comparison": "in", "value": "JP"})
			enterParameter(form, 1, tt.row)

			_, err := audienceInForm(form, jst).entered()

			if (err != nil) != tt.wantErr {
				t.Errorf("audienceInForm(form with the event parameter condition %v).entered() error = %v, wantErr %v", tt.row, err, tt.wantErr)
			}
		})
	}
}

func TestEnteredChecksRanges(t *testing.T) {
	firstUse := func(comparison string, month time.Month) Condition {
		at := time.Date(2026, month, 1, 0, 0, 0, 0, jst)
		return Condition{Item: "first_use", Comparison: comparison, Time: &at}
	}
	days := func(comparison string, n int) Condition {
		return Condition{Item: "first_use", Comparison: comparison, Days: n}
	}
	version := func(comparison, v string) Condition {
		return Condition{Item: "app_version", Comparison: comparison, Version: v}
	}
	tests := []struct {
		name     string
		audience Audience
		wantErr  bool
	}{
		{name: "times", audience: Audience{Shared: []Condition{firstUse("from", time.January), firstUse("before", time.October)}}},
		{name: "same_time", audience: Audience{Shared: []Condition{firstUse("from", time.October), firstUse("before", time.October)}}, wantErr: true},
		{name: "times_in_reverse_rows", audience: Audience{Shared: []Condition{firstUse("before", time.January), firstUse("from", time.October)}}, wantErr: true},
		{name: "days", audience: Audience{Shared: []Condition{days("days_at_least", 7), days("days_less_than", 14)}}},
		{name: "same_days", audience: Audience{Shared: []Condition{days("days_less_than", 14), days("days_at_least", 14)}}, wantErr: true},
		{name: "versions", audience: Audience{Shared: []Condition{version("from", "3.9"), version("before", "3.10")}}},
		{name: "same_version", audience: Audience{Shared: []Condition{version("from", "3.2"), version("before", "3.2.0")}}, wantErr: true},
		{name: "versions_in_a_group", audience: Audience{Groups: [][]Condition{{version("from", "3.2.1"), version("before", "3.2")}}}, wantErr: true},
		{name: "versions_in_different_groups", audience: Audience{Groups: [][]Condition{{version("from", "3.2.1")}, {version("before", "3.2")}}}},
		{name: "website_and_version", audience: Audience{Shared: []Condition{version("no_value", ""), version("before", "3.2")}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.audience.entered()

			if (err != nil) != tt.wantErr {
				t.Errorf("%+v.entered() error = %v, wantErr %v", tt.audience, err, tt.wantErr)
			}
		})
	}
}
