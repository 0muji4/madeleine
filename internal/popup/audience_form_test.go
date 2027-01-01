package popup

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestParseAudience(t *testing.T) {
	entered := enteredAudience{
		Shared: []enteredCondition{
			{Item: "language", Comparison: "in", Value: " ja, EN-us ,", IncludesNoValue: true},
			{Item: "country", Comparison: "not_in", Value: "jp"},
		},
		Groups: [][]enteredCondition{
			{
				{Item: "behavior", Comparison: "at_most", EventName: " add_to_cart ", PathMatch: "exact", Times: "0", PastDays: " 7 ", Parameters: []enteredParameter{
					{Name: " category ", Comparison: "not_in", Value: " sneakers, sandals "},
					{Name: "gift", Comparison: "is", Value: "false"},
					{Name: "price", Comparison: "at_most", Value: "10000"},
				}},
				{Item: "behavior", Comparison: "at_least", Path: " /items/ ", PathMatch: "prefix", Times: "3"},
			},
			// This group has only an empty condition.
			{{Item: "behavior", Comparison: "at_least", PathMatch: "exact"}},
			{
				{Item: "first_use", Comparison: "from", Value: "2027-01-01T00:00"},
				{Item: "first_use", Comparison: "days_at_least", Value: "14"},
				{Item: "app_version", Comparison: "before", Value: " 3.10.0 "},
				{Item: "user_property", Comparison: "greater_than", PropertyName: "points", Value: "-1.5"},
				{Item: "user_property", Comparison: "no_value", PropertyName: "plan"},
			},
		},
	}
	from := time.Date(2027, 1, 1, 0, 0, 0, 0, jst)
	want := Audience{
		Shared: []Condition{
			{Item: "language", Comparison: "in", StringValues: []string{"ja", "en-us"}, IncludesNoValue: true},
			{Item: "country", Comparison: "not_in", StringValues: []string{"JP"}},
		},
		Groups: [][]Condition{
			{
				{Item: "behavior", Comparison: "at_most", EventName: "add_to_cart", Times: 0, PastDays: 7, ParameterConditions: []ParameterCondition{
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

	got, err := entered.parse(jst)

	if err != nil {
		t.Fatalf("%+v.parse() error = %v", entered, err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("%+v.parse() returned unexpected difference (-want +got):\n%s", entered, diff)
	}
}

func TestParseAudienceReturnsTheFieldOfTheRejectedCondition(t *testing.T) {
	empty := enteredCondition{Item: "country", Comparison: "in"}
	valid := enteredCondition{Item: "country", Comparison: "in", Value: "JP"}
	invalid := enteredCondition{Item: "country", Comparison: "in", Value: "JPN"}
	from := enteredCondition{Item: "app_version", Comparison: "from", Value: "3.2"}
	before := enteredCondition{Item: "app_version", Comparison: "before", Value: "3.2"}
	tests := []struct {
		name      string
		audience  enteredAudience
		wantField string
	}{
		{name: "shared_condition", audience: enteredAudience{Shared: []enteredCondition{empty, invalid}}, wantField: "shared.1"},
		{name: "condition_of_a_group", audience: enteredAudience{Groups: [][]enteredCondition{{empty}, {valid, invalid}}}, wantField: "groups.1.1"},
		{name: "range_of_shared_conditions", audience: enteredAudience{Shared: []enteredCondition{from, before}}, wantField: "shared"},
		{name: "range_of_a_group", audience: enteredAudience{Groups: [][]enteredCondition{{from}, {from, before}}}, wantField: "groups.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.audience.parse(jst)

			if invalid, ok := errors.AsType[*formError](err); !ok || invalid.field != tt.wantField {
				t.Errorf("%+v.parse() error = %v, want a formError with the field %q", tt.audience, err, tt.wantField)
			}
		})
	}
}

func TestParseConditionAcceptsValidValues(t *testing.T) {
	tests := []struct {
		name      string
		condition enteredCondition
	}{
		{name: "custom_event", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "0", Comparison: "at_most"}},
		{name: "page_view", condition: enteredCondition{Item: "behavior", Path: "/items/", PathMatch: "prefix", Times: "3", Comparison: "at_least"}},
		{name: "largest_times", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "2147483647", Comparison: "at_least"}},
		{name: "past_30_days", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "1", Comparison: "at_least", PastDays: "30"}},
		{name: "first_use_time", condition: enteredCondition{Item: "first_use", Comparison: "before", Value: "2026-10-01T00:00"}},
		{name: "days_since_the_first_use", condition: enteredCondition{Item: "first_use", Comparison: "days_at_least", Value: "1000"}},
		{name: "language_with_a_script_and_a_region", condition: enteredCondition{Item: "language", Comparison: "in", Value: "zh-Hant-TW"}},
		{name: "country_without_a_value", condition: enteredCondition{Item: "country", Comparison: "not_in", IncludesNoValue: true}},
		{name: "website", condition: enteredCondition{Item: "app_version", Comparison: "no_value"}},
		{name: "strings", condition: enteredCondition{Item: "user_property", PropertyName: "plan", Comparison: "in", Value: "free"}},
		{name: "number", condition: enteredCondition{Item: "user_property", PropertyName: "points", Comparison: "less_than", Value: "-1.5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.condition.parse(jst); err != nil {
				t.Errorf("%+v.parse() error = %v", tt.condition, err)
			}
		})
	}
}

func TestParseConditionRejectsInvalidValues(t *testing.T) {
	parameters := []enteredParameter{{Name: "category", Comparison: "in", Value: "sneakers"}}
	tests := []struct {
		name      string
		condition enteredCondition
	}{
		{name: "event_name_and_path", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Path: "/items/", PathMatch: "prefix", Times: "1", Comparison: "at_least"}},
		{name: "times_only", condition: enteredCondition{Item: "behavior", Times: "1", Comparison: "at_least"}},
		{name: "relative_path", condition: enteredCondition{Item: "behavior", Path: "items/", PathMatch: "prefix", Times: "1", Comparison: "at_least"}},
		{name: "unknown_path_match", condition: enteredCondition{Item: "behavior", Path: "/items/", PathMatch: "suffix", Times: "1", Comparison: "at_least"}},
		{name: "zero_times", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "0", Comparison: "at_least"}},
		{name: "empty_times", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Comparison: "at_least"}},
		{name: "fractional_times", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "1.5", Comparison: "at_least"}},
		{name: "times_over_32_bits", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "2147483648", Comparison: "at_least"}},
		{name: "negative_times", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "-1", Comparison: "at_most"}},
		{name: "unknown_comparison_of_times", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "1", Comparison: "less_than"}},
		{name: "past_31_days", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "1", Comparison: "at_least", PastDays: "31"}},
		{name: "past_0_days", condition: enteredCondition{Item: "behavior", EventName: "add_to_cart", Times: "1", Comparison: "at_least", PastDays: "0"}},
		{name: "past_days_only", condition: enteredCondition{Item: "behavior", Comparison: "at_least", PastDays: "1"}},
		{name: "first_use_date_without_a_time", condition: enteredCondition{Item: "first_use", Comparison: "from", Value: "2027-01-01"}},
		{name: "0_days_since_the_first_use", condition: enteredCondition{Item: "first_use", Comparison: "days_less_than", Value: "0"}},
		{name: "days_instead_of_a_time", condition: enteredCondition{Item: "first_use", Comparison: "from", Value: "14"}},
		{name: "time_instead_of_days", condition: enteredCondition{Item: "first_use", Comparison: "days_less_than", Value: "2026-10-01T00:00"}},
		{name: "language_with_an_underscore", condition: enteredCondition{Item: "language", Comparison: "in", Value: "en_US"}},
		{name: "languages_separated_by_spaces", condition: enteredCondition{Item: "language", Comparison: "in", Value: "ja en"}},
		{name: "country_of_three_letters", condition: enteredCondition{Item: "country", Comparison: "in", Value: "JPN"}},
		{name: "country_with_a_digit", condition: enteredCondition{Item: "country", Comparison: "in", Value: "J1"}},
		{name: "number_comparison_of_a_country", condition: enteredCondition{Item: "country", Comparison: "at_least", Value: "1"}},
		{name: "version_with_a_suffix", condition: enteredCondition{Item: "app_version", Comparison: "from", Value: "3.2.0-beta"}},
		{name: "version_with_an_empty_part", condition: enteredCondition{Item: "app_version", Comparison: "from", Value: "3..2"}},
		{name: "no_property", condition: enteredCondition{Item: "user_property", Comparison: "in", Value: "free"}},
		{name: "no_strings", condition: enteredCondition{Item: "user_property", PropertyName: "plan", Comparison: "in", Value: " , "}},
		{name: "no_number", condition: enteredCondition{Item: "user_property", PropertyName: "points", Comparison: "at_most"}},
		{name: "not_a_number", condition: enteredCondition{Item: "user_property", PropertyName: "points", Comparison: "at_most", Value: "100 points"}},
		{name: "infinity", condition: enteredCondition{Item: "user_property", PropertyName: "points", Comparison: "at_most", Value: "Inf"}},
		{name: "unknown_item", condition: enteredCondition{Item: "region", Comparison: "in", Value: "JP-13"}},
		{name: "event_parameter_of_a_page_view", condition: enteredCondition{Item: "behavior", Path: "/items/", PathMatch: "prefix", Times: "3", Comparison: "at_least", Parameters: parameters}},
		{name: "event_parameter_without_an_event", condition: enteredCondition{Item: "behavior", Comparison: "at_least", Parameters: parameters}},
		{name: "event_parameter_of_a_country", condition: enteredCondition{Item: "country", Comparison: "in", Value: "JP", Parameters: parameters}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if c, err := tt.condition.parse(jst); err == nil {
				t.Errorf("%+v.parse() = %+v, want an error", tt.condition, c)
			}
		})
	}
}

func TestParseParameterAcceptsValidValues(t *testing.T) {
	tests := []struct {
		name      string
		parameter enteredParameter
	}{
		{name: "strings", parameter: enteredParameter{Name: "category", Comparison: "in", Value: "sneakers"}},
		{name: "number", parameter: enteredParameter{Name: "price", Comparison: "greater_than", Value: "9999.5"}},
		{name: "boolean", parameter: enteredParameter{Name: "gift", Comparison: "is", Value: "true"}},
		{name: "no_value", parameter: enteredParameter{Name: "gift", Comparison: "no_value"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.parameter.parse(); err != nil {
				t.Errorf("%+v.parse() error = %v", tt.parameter, err)
			}
		})
	}
}

func TestParseParameterRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name      string
		parameter enteredParameter
	}{
		{name: "not_a_boolean", parameter: enteredParameter{Name: "gift", Comparison: "is", Value: "yes"}},
		{name: "no_parameter", parameter: enteredParameter{Comparison: "in", Value: "sneakers"}},
		{name: "no_strings", parameter: enteredParameter{Name: "category", Comparison: "in", Value: " , "}},
		{name: "not_a_number", parameter: enteredParameter{Name: "price", Comparison: "at_least", Value: "10000 yen"}},
		{name: "infinity", parameter: enteredParameter{Name: "price", Comparison: "at_least", Value: "Inf"}},
		{name: "unknown_comparison", parameter: enteredParameter{Name: "price", Comparison: "equal", Value: "10000"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if c, err := tt.parameter.parse(); err == nil {
				t.Errorf("%+v.parse() = %+v, want an error", tt.parameter, c)
			}
		})
	}
}

func TestCheckRanges(t *testing.T) {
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
		name       string
		conditions []Condition
		wantErr    bool
	}{
		{name: "times", conditions: []Condition{firstUse("from", time.January), firstUse("before", time.October)}},
		{name: "same_time", conditions: []Condition{firstUse("from", time.October), firstUse("before", time.October)}, wantErr: true},
		{name: "times_in_reverse_rows", conditions: []Condition{firstUse("before", time.January), firstUse("from", time.October)}, wantErr: true},
		{name: "days", conditions: []Condition{days("days_at_least", 7), days("days_less_than", 14)}},
		{name: "same_days", conditions: []Condition{days("days_less_than", 14), days("days_at_least", 14)}, wantErr: true},
		{name: "versions", conditions: []Condition{version("from", "3.9"), version("before", "3.10")}},
		{name: "same_version", conditions: []Condition{version("from", "3.2"), version("before", "3.2.0")}, wantErr: true},
		{name: "website_and_version", conditions: []Condition{version("no_value", ""), version("before", "3.2")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkRanges(tt.conditions)

			if (err != nil) != tt.wantErr {
				t.Errorf("checkRanges(%+v) error = %v, wantErr %v", tt.conditions, err, tt.wantErr)
			}
		})
	}
}
