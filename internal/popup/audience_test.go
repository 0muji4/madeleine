package popup

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestAudienceUnmarshalJSONSkipsMissingGroupNumbers(t *testing.T) {
	const rows = `[
		{"group_number": 0, "item": "app_version", "comparison": "no_value"},
		{"group_number": 2, "item": "language", "comparison": "in", "string_values": ["ja"]},
		{"group_number": 2, "item": "country", "comparison": "in", "string_values": ["JP"]},
		{"group_number": 4, "item": "language", "comparison": "in", "string_values": ["en"]}
	]`
	want := Audience{
		Shared: []Condition{{Item: "app_version", Comparison: "no_value"}},
		Groups: [][]Condition{
			{{Item: "language", Comparison: "in", StringValues: []string{"ja"}}, {Item: "country", Comparison: "in", StringValues: []string{"JP"}}},
			{{Item: "language", Comparison: "in", StringValues: []string{"en"}}},
		},
	}

	var got Audience
	if err := json.Unmarshal([]byte(rows), &got); err != nil {
		t.Fatalf("json.Unmarshal(%s) = %v", rows, err)
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("json.Unmarshal(%s) mismatch (-want +got):\n%s", rows, diff)
	}
}

func TestConditionMetBy(t *testing.T) {
	at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
	const day = 24 * time.Hour
	usedFor := func(d time.Duration) user {
		firstUsedAt := at.Add(-d)
		return user{firstUsedAt: &firstUsedAt}
	}
	withPlan := func(value any) user { return user{properties: map[string]any{"plan": value}} }
	inApp := func(v string) user {
		appVersion, _ := parseVersion(v)
		return user{appVersion: appVersion}
	}
	lessThan14Days := Condition{Item: "first_use", Comparison: "days_less_than", Days: 14}
	atLeast14Days := Condition{Item: "first_use", Comparison: "days_at_least", Days: 14}
	from := Condition{Item: "first_use", Comparison: "from", Time: &at}
	notJapanese := Condition{Item: "language", Comparison: "not_in", StringValues: []string{"ja"}}
	notJapaneseNorUnknown := Condition{Item: "language", Comparison: "not_in", StringValues: []string{"ja"}, IncludesNoValue: true}
	fromVersion := Condition{Item: "app_version", Comparison: "from", Version: "3.10"}
	website := Condition{Item: "app_version", Comparison: "no_value"}
	notPremium := Condition{Item: "user_property", PropertyName: "plan", Comparison: "not_in", StringValues: []string{"premium"}}
	atLeast100 := Condition{Item: "user_property", PropertyName: "plan", Comparison: "at_least", Number: new(100.0)}
	planLessThan14Days := Condition{Item: "user_property", PropertyName: "plan", Comparison: "days_less_than", Days: 14}
	planAtLeast14Days := Condition{Item: "user_property", PropertyName: "plan", Comparison: "days_at_least", Days: 14}
	noPlan := Condition{Item: "user_property", PropertyName: "plan", Comparison: "no_value"}
	tests := []struct {
		name      string
		condition Condition
		user      user
		want      bool
	}{
		{name: "a_minute_under_14_days_is_less_than_14_days", condition: lessThan14Days, user: usedFor(14*day - time.Minute), want: true},
		{name: "14_days_are_not_less_than_14_days", condition: lessThan14Days, user: usedFor(14 * day), want: false},
		{name: "14_days_are_at_least_14_days", condition: atLeast14Days, user: usedFor(14 * day), want: true},
		{name: "unknown_first_use_is_not_less_than_14_days", condition: lessThan14Days, user: user{}, want: false},
		{name: "unknown_first_use_is_not_at_least_14_days", condition: atLeast14Days, user: user{}, want: false},
		{name: "same_time_is_from_the_time", condition: from, user: usedFor(0), want: true},
		{name: "earlier_time_is_not_from_the_time", condition: from, user: usedFor(time.Microsecond), want: false},
		{name: "region_of_an_excluded_language", condition: notJapanese, user: user{language: "ja-jp"}, want: false},
		{name: "language_that_starts_with_an_excluded_one", condition: notJapanese, user: user{language: "jav"}, want: true},
		{name: "unknown_language_is_none_of_a_list", condition: notJapanese, user: user{}, want: true},
		{name: "unknown_language_is_in_a_list_with_no_value", condition: notJapaneseNorUnknown, user: user{}, want: false},
		{name: "same_version", condition: fromVersion, user: inApp("3.10.0"), want: true},
		{name: "earlier_version", condition: fromVersion, user: inApp("3.9"), want: false},
		{name: "website_has_no_version", condition: website, user: user{onWebsite: true}, want: true},
		{name: "website_is_not_from_a_version", condition: fromVersion, user: user{onWebsite: true}, want: false},
		{name: "version_with_a_suffix_is_not_no_value", condition: website, user: inApp("3.2.0-beta"), want: false},
		{name: "another_plan", condition: notPremium, user: withPlan("free"), want: true},
		{name: "excluded_plan", condition: notPremium, user: withPlan("premium"), want: false},
		{name: "no_plan_is_none_of_a_list", condition: notPremium, user: user{}, want: true},
		{name: "number_is_none_of_strings", condition: notPremium, user: withPlan(1.0), want: true},
		{name: "number", condition: atLeast100, user: withPlan(100.0), want: true},
		{name: "string_is_not_a_number", condition: atLeast100, user: withPlan("100"), want: false},
		{name: "time_under_14_days_ago", condition: planLessThan14Days, user: withPlan(at.Add(-14*day + time.Second)), want: true},
		{name: "time_over_292_years_ago", condition: planAtLeast14Days, user: withPlan(time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)), want: true},
		{name: "future_time_is_not_less_than_14_days", condition: planLessThan14Days, user: withPlan(at.Add(time.Second)), want: false},
		{name: "string_is_not_a_time", condition: planLessThan14Days, user: withPlan("2027-01-10T00:00:00+09:00"), want: false},
		{name: "no_plan_has_no_value", condition: noPlan, user: user{}, want: true},
		{name: "plan_has_a_value", condition: noPlan, user: withPlan("free"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.condition.metBy(tt.user, at); got != tt.want {
				t.Errorf("%+v.metBy(%+v) = %t, want %t", tt.condition, tt.user, got, tt.want)
			}
		})
	}
}

func TestAudienceSentence(t *testing.T) {
	added := Condition{Item: "behavior", EventName: "add_to_cart", Times: 1, Comparison: "less_than"}
	viewed := Condition{Item: "behavior", Path: "/items/", PathMatch: "prefix", Times: 3, Comparison: "at_least"}
	searched := Condition{Item: "behavior", EventName: "search", Times: 2, Comparison: "at_least"}
	from := time.Date(2027, 1, 1, 0, 0, 0, 0, jst)
	tests := []struct {
		audience Audience
		want     string
	}{
		{audience: Audience{}, want: "Every user"},
		{
			// This is the example of R4 in PRD: In-session delivery conditions.
			audience: Audience{Shared: []Condition{added}, Groups: [][]Condition{{viewed}, {searched}}},
			want:     "Users who had add_to_cart fewer than 1 time in this session, and either who had at least 3 page views of paths starting with /items/ in this session, or who had search at least 2 times in this session",
		},
		{
			audience: Audience{Groups: [][]Condition{{viewed}, {searched, added}}},
			want:     "Users either who had at least 3 page views of paths starting with /items/ in this session, or who had search at least 2 times in this session and who had add_to_cart fewer than 1 time in this session",
		},
		{
			audience: Audience{Shared: []Condition{{Item: "country", Comparison: "in", StringValues: []string{"JP"}}}, Groups: [][]Condition{{searched}}},
			want:     "Users whose country is JP and who had search at least 2 times in this session",
		},
		{
			audience: Audience{Shared: []Condition{{Item: "behavior", EventName: "add_to_cart", Times: 1, Comparison: "at_least", PastDays: 7, ParameterConditions: []ParameterCondition{
				{Name: "category", Comparison: "in", StringValues: []string{"sneakers"}},
				{Name: "price", Comparison: "at_least", Number: new(10000.0)},
				{Name: "gift", Comparison: "is", Bool: new(true)},
				{Name: "coupon", Comparison: "no_value"},
			}}}},
			want: "Users who had add_to_cart (category is sneakers, price is at least 10000, gift is true, coupon has no value) at least 1 time in the past 7 days",
		},
		{
			audience: Audience{Shared: []Condition{{Item: "behavior", Path: "/cart", PathMatch: "exact", Times: 1, Comparison: "at_least", PastDays: 1}}},
			want:     "Users who had at least 1 page view of /cart in the past 1 day",
		},
		{
			audience: Audience{Shared: []Condition{{Item: "first_use", Comparison: "from", Time: &from}, {Item: "first_use", Comparison: "days_less_than", Days: 14}}},
			want:     "Users who first used the website or the app at or after 2027-01-01 00:00 and whose first use was less than 14 days ago",
		},
		{
			audience: Audience{Shared: []Condition{{Item: "language", Comparison: "in", StringValues: []string{"ja", "en"}, IncludesNoValue: true}, {Item: "country", Comparison: "not_in", StringValues: []string{"JP", "US"}, IncludesNoValue: true}}},
			want:     "Users whose language is ja or en or has no value and whose country is none of JP, US and has a value",
		},
		{
			audience: Audience{Shared: []Condition{{Item: "language", Comparison: "in", IncludesNoValue: true}, {Item: "country", Comparison: "not_in", IncludesNoValue: true}}},
			want:     "Users whose language has no value and whose country has a value",
		},
		{
			audience: Audience{Groups: [][]Condition{{{Item: "app_version", Comparison: "from", Version: "3.2.0"}, {Item: "app_version", Comparison: "before", Version: "4"}}, {{Item: "app_version", Comparison: "no_value"}}}},
			want:     "Users either whose app version is 3.2.0 or above and whose app version is below 4, or whose app version has no value",
		},
		{
			audience: Audience{Shared: []Condition{
				{Item: "user_property", PropertyName: "plan", Comparison: "not_in", StringValues: []string{"premium"}},
				{Item: "user_property", PropertyName: "points", Comparison: "greater_than", Number: new(99.5)},
				{Item: "user_property", PropertyName: "registered_at", Comparison: "days_at_least", Days: 1},
				{Item: "user_property", PropertyName: "rank", Comparison: "no_value"},
			}},
			want: "Users whose plan is not premium and whose points is greater than 99.5 and whose registered_at was 1 day ago or more and whose rank has no value",
		},
	}
	for _, tt := range tests {
		if got := tt.audience.Sentence(jst); got != tt.want {
			t.Errorf("%+v.Sentence(JST) = %q, want %q", tt.audience, got, tt.want)
		}
	}
}
