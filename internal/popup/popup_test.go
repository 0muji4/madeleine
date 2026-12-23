package popup

import (
	"net/url"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

var jst = time.FixedZone("JST", 9*60*60)

// validForm returns a form that passes every check, as a browser sends it.
// The 5 behavior condition rows and the 5 event parameter condition rows are empty, and each select sends the value of its first option.
func validForm() url.Values {
	return url.Values{
		"headline":               {"Year-end sale now on"},
		"body":                   {"10% off everything. Until December 31."},
		"image_url":              {""},
		"button_label":           {"Shop the sale"},
		"button_url":             {"/sale"},
		"platform":               {"web"},
		"path":                   {"/items/"},
		"path_match":             {"prefix"},
		"ios_screen":             {""},
		"android_screen":         {""},
		"starts_at":              {"2026-12-20T00:00"},
		"ends_at":                {"2026-12-31T23:59"},
		"redisplay":              {"once"},
		"redisplay_days":         {""},
		"priority":               {"2"},
		"behavior_match":         {"all"},
		"condition_event_name":   {"", "", "", "", ""},
		"condition_path":         {"", "", "", "", ""},
		"condition_path_match":   {"exact", "exact", "exact", "exact", "exact"},
		"condition_times":        {"", "", "", "", ""},
		"condition_comparison":   {"at_least", "at_least", "at_least", "at_least", "at_least"},
		"condition_days":         {"", "", "", "", ""},
		"holdout_percent":        {"0"},
		"conversion_event_name":  {""},
		"conversion_window_days": {""},
		"first_used_from":        {""},
		"first_used_before":      {""},
		"languages":              {""},
		"countries":              {""},
		"app_version_from":       {""},
		"app_version_before":     {""},
		"property_name":          {"", "", ""},
		"property_comparison":    {"in", "in", "in"},
		"property_value":         {"", "", ""},
		"parameter_condition":    {"1", "1", "1", "1", "1"},
		"parameter_name":         {"", "", "", "", ""},
		"parameter_comparison":   {"in", "in", "in", "in", "in"},
		"parameter_value":        {"", "", "", "", ""},
	}
}

func TestParseForm(t *testing.T) {
	form := url.Values{
		"headline":               {"Year-end sale now on"},
		"body":                   {"10% off everything. Until December 31."},
		"image_url":              {""},
		"button_label":           {"Shop the sale"},
		"button_url":             {"/sale"},
		"platform":               {"web", "ios"},
		"path":                   {"/items/"},
		"path_match":             {"prefix"},
		"ios_screen":             {" HomeViewController "},
		"android_screen":         {""},
		"starts_at":              {"2026-12-20T00:00"},
		"ends_at":                {"2026-12-31T23:59"},
		"redisplay":              {"again"},
		"redisplay_days":         {" 7 "},
		"priority":               {"3"},
		"behavior_match":         {"all"},
		"condition_event_name":   {"", "", " add_to_cart ", "", ""},
		"condition_path":         {" /items/ ", "", "", "", ""},
		"condition_path_match":   {"prefix", "exact", "exact", "exact", "exact"},
		"condition_times":        {"3", "", "1", "", ""},
		"condition_comparison":   {"at_least", "at_least", "less_than", "at_least", "at_least"},
		"condition_days":         {"", "", " 1 ", "", ""},
		"holdout_percent":        {"20"},
		"conversion_event_name":  {" purchase "},
		"conversion_window_days": {"1"},
		"first_used_from":        {"2027-01-01T00:00"},
		"first_used_before":      {""},
		"languages":              {" ja, EN-us ,"},
		"countries":              {" jp, US "},
		"app_version_from":       {" 3.2.0 "},
		"app_version_before":     {""},
		"property_name":          {"plan", "", "points"},
		"property_comparison":    {"in", "in", "at_least"},
		"property_value":         {" free, trial ", "", " 100 "},
		"parameter_condition":    {"3", "1", "3", "3", "1"},
		"parameter_name":         {" category ", "", "price", "gift", ""},
		"parameter_comparison":   {"in", "in", "at_least", "is", "in"},
		"parameter_value":        {" sneakers, sandals ", "", " 10000 ", " true ", ""},
	}
	gift := true
	firstUsedFrom := time.Date(2027, 1, 1, 0, 0, 0, 0, jst)
	appVersionFrom, _ := ParseVersion("3.2")
	want := Popup{
		Headline:      "Year-end sale now on",
		Body:          "10% off everything. Until December 31.",
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/items/",
		PathMatch:     "prefix",
		IOSScreen:     "HomeViewController",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		RedisplayDays: 7,
		Priority:      3,
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{Path: "/items/", PathMatch: "prefix", Times: 3, Comparison: "at_least"},
			{EventName: "add_to_cart", Times: 1, Comparison: "less_than", Days: 1, ParameterConditions: []ParameterCondition{
				{Name: "category", Comparison: "in", StringValues: []string{"sneakers", "sandals"}},
				{Name: "price", Comparison: "at_least", Number: 10000},
				{Name: "gift", Comparison: "is", Bool: &gift},
			}},
		},
		HoldoutPercent:       20,
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
		FirstUsedFrom:        &firstUsedFrom,
		Languages:            []string{"ja", "en-us"},
		Countries:            []string{"JP", "US"},
		AppVersionFrom:       &appVersionFrom,
		UserPropertyConditions: []UserPropertyCondition{
			{Name: "plan", Comparison: "in", StringValues: []string{"free", "trial"}},
			{Name: "points", Comparison: "at_least", Number: 100},
		},
	}

	got, err := parseForm(form, jst)

	if err != nil {
		t.Fatalf("parseForm(%v) error = %v", form, err)
	}
	if diff := cmp.Diff(want, got, cmp.Comparer(func(v, w Version) bool { return v.Compare(w) == 0 })); diff != "" {
		t.Errorf("parseForm(%v) returned unexpected difference (-want +got):\n%s", form, diff)
	}
}

func TestParseFormReadsTheDaysBeforeShowingAgain(t *testing.T) {
	tests := []struct {
		redisplay string
		days      string
		want      int
	}{
		{redisplay: "once", days: "", want: 0},
		// A browser sends the days that the marketer entered before choosing to show the popup only once.
		{redisplay: "once", days: "7", want: 0},
		{redisplay: "again", days: "1", want: 1},
		{redisplay: "again", days: "365", want: 365},
	}
	for _, tt := range tests {
		form := validForm()
		form.Set("redisplay", tt.redisplay)
		form.Set("redisplay_days", tt.days)

		got, err := parseForm(form, jst)

		if err != nil {
			t.Fatalf("parseForm(form with redisplay=%q, redisplay_days=%q) error = %v", tt.redisplay, tt.days, err)
		}
		if got.RedisplayDays != tt.want {
			t.Errorf("parseForm(form with redisplay=%q, redisplay_days=%q).RedisplayDays = %d, want %d", tt.redisplay, tt.days, got.RedisplayDays, tt.want)
		}
	}
}

func TestParseFormRejectsInvalidPriorities(t *testing.T) {
	for _, value := range []string{"", "0", "4", "High"} {
		form := validForm()
		form.Set("priority", value)

		if _, err := parseForm(form, jst); err == nil {
			t.Errorf("parseForm(form with priority=%q) succeeded, want an error", value)
		}
	}
}

func TestParseFormRejectsInvalidDaysBeforeShowingAgain(t *testing.T) {
	tests := []struct {
		redisplay string
		days      string
	}{
		{redisplay: "again", days: ""},
		{redisplay: "again", days: "0"},
		{redisplay: "again", days: "366"},
		{redisplay: "again", days: "7.5"},
		{redisplay: "", days: "7"},
	}
	for _, tt := range tests {
		form := validForm()
		form.Set("redisplay", tt.redisplay)
		form.Set("redisplay_days", tt.days)

		if _, err := parseForm(form, jst); err == nil {
			t.Errorf("parseForm(form with redisplay=%q, redisplay_days=%q) succeeded, want an error", tt.redisplay, tt.days)
		}
	}
}

func TestParseFormReadsThePlacesOfTheCheckedPlatforms(t *testing.T) {
	type places struct{ path, pathMatch, iosScreen, androidScreen string }
	tests := []struct {
		name      string
		platforms []string
		want      places
	}{
		{name: "website", platforms: []string{"web"}, want: places{path: "/items/", pathMatch: "prefix"}},
		{name: "iOS app", platforms: []string{"ios"}, want: places{iosScreen: "HomeViewController"}},
		{name: "Android app", platforms: []string{"android"}, want: places{androidScreen: "HomeActivity"}},
		{
			name:      "all platforms",
			platforms: []string{"web", "ios", "android"},
			want:      places{path: "/items/", pathMatch: "prefix", iosScreen: "HomeViewController", androidScreen: "HomeActivity"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form["platform"] = tt.platforms
			form.Set("ios_screen", "HomeViewController")
			form.Set("android_screen", "HomeActivity")

			p, err := parseForm(form, jst)

			if err != nil {
				t.Fatalf("parseForm(form with platforms %v) error = %v", tt.platforms, err)
			}
			if got := (places{p.Path, p.PathMatch, p.IOSScreen, p.AndroidScreen}); got != tt.want {
				t.Errorf("parseForm(form with platforms %v) places = %+v, want %+v", tt.platforms, got, tt.want)
			}
		})
	}
}

func TestParseFormChecksPlaces(t *testing.T) {
	tests := []struct {
		name      string
		platforms []string
		field     string
		value     string
		wantErr   bool
	}{
		{name: "no platform", platforms: nil, wantErr: true},
		{name: "empty iOS screen", platforms: []string{"web", "ios"}, field: "ios_screen", value: "", wantErr: true},
		{name: "blank iOS screen", platforms: []string{"web", "ios"}, field: "ios_screen", value: "  ", wantErr: true},
		{name: "empty Android screen", platforms: []string{"web", "android"}, field: "android_screen", value: "", wantErr: true},
		{name: "relative path without the website", platforms: []string{"ios"}, field: "path", value: "items/", wantErr: false},
		{name: "empty iOS screen without the iOS app", platforms: []string{"web", "android"}, field: "ios_screen", value: "", wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form["platform"] = tt.platforms
			form.Set("ios_screen", "HomeViewController")
			form.Set("android_screen", "HomeActivity")
			if tt.field != "" {
				form.Set(tt.field, tt.value)
			}

			_, err := parseForm(form, jst)

			if (err != nil) != tt.wantErr {
				t.Errorf("parseForm(form with platforms %v and %s=%q) error = %v, wantErr %v", tt.platforms, tt.field, tt.value, err, tt.wantErr)
			}
		})
	}
}

func TestParseFormChecksValues(t *testing.T) {
	tests := []struct {
		field   string
		value   string
		wantErr bool
	}{
		{field: "headline", value: "", wantErr: true},
		{field: "headline", value: "  ", wantErr: true},
		{field: "body", value: "", wantErr: false},
		{field: "image_url", value: "https://cdn.example.com/sale.png", wantErr: false},
		{field: "image_url", value: " https://cdn.example.com/sale.png ", wantErr: false},
		{field: "image_url", value: "http://cdn.example.com/sale.png", wantErr: true},
		{field: "image_url", value: "/sale.png", wantErr: true},
		{field: "image_url", value: "javascript:alert(1)", wantErr: true},
		{field: "image_url", value: "https:///sale.png", wantErr: true},
		{field: "button_label", value: "", wantErr: true},
		{field: "button_url", value: "/sale?from=popup#top", wantErr: false},
		{field: "button_url", value: "https://www.example.com/sale", wantErr: false},
		{field: "button_url", value: "", wantErr: true},
		{field: "button_url", value: "javascript:alert(1)", wantErr: true},
		{field: "button_url", value: "JavaScript:alert(1)", wantErr: true},
		{field: "button_url", value: "//evil.example/", wantErr: true},
		{field: "button_url", value: `/\evil.example/`, wantErr: true},
		{field: "button_url", value: "/\t/evil.example/", wantErr: true},
		{field: "button_url", value: "http://www.example.com/sale", wantErr: true},
		{field: "button_url", value: "https:///sale", wantErr: true},
		{field: "button_url", value: "sale", wantErr: true},
		{field: "path", value: "/", wantErr: false},
		{field: "path", value: "items/", wantErr: true},
		{field: "path", value: "https://www.example.com/items/", wantErr: true},
		{field: "path_match", value: "exact", wantErr: false},
		{field: "path_match", value: "suffix", wantErr: true},
		{field: "starts_at", value: "2026-12-20", wantErr: true},
		{field: "ends_at", value: "2026-12-20T00:01", wantErr: false},
		{field: "ends_at", value: "2026-12-20T00:00", wantErr: true},
		{field: "behavior_match", value: "any", wantErr: false},
		{field: "behavior_match", value: "", wantErr: true},
		{field: "holdout_percent", value: "50", wantErr: false},
		{field: "holdout_percent", value: "51", wantErr: true},
		{field: "holdout_percent", value: "-1", wantErr: true},
		{field: "holdout_percent", value: "12.5", wantErr: true},
		{field: "holdout_percent", value: "", wantErr: true},
	}
	for _, tt := range tests {
		form := validForm()
		form.Set(tt.field, tt.value)

		_, err := parseForm(form, jst)

		if (err != nil) != tt.wantErr {
			t.Errorf("parseForm(form with %s=%q) error = %v, wantErr %v", tt.field, tt.value, err, tt.wantErr)
		}
	}
}

func TestParseFormChecksTheDeliveryPeriodOfAControlGroup(t *testing.T) {
	tests := []struct {
		name    string
		holdout string
		endsAt  string
		wantErr bool
	}{
		{name: "7_days_with_a_control_group", holdout: "20", endsAt: "2026-12-27T00:00", wantErr: false},
		{name: "a_minute_short_of_7_days_with_a_control_group", holdout: "20", endsAt: "2026-12-26T23:59", wantErr: true},
		{name: "a_minute_without_a_control_group", holdout: "0", endsAt: "2026-12-20T00:01", wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form.Set("holdout_percent", tt.holdout)
			form.Set("ends_at", tt.endsAt)

			_, err := parseForm(form, jst)

			if (err != nil) != tt.wantErr {
				t.Errorf("parseForm(form with %s%% held out until %s) error = %v, wantErr %v", tt.holdout, tt.endsAt, err, tt.wantErr)
			}
		})
	}
}

func TestParseFormChecksBehaviorConditions(t *testing.T) {
	tests := []struct {
		name    string
		row     map[string]string
		wantErr bool
	}{
		{name: "custom_event", row: map[string]string{"event_name": "add_to_cart", "times": "1", "comparison": "less_than"}},
		{name: "page_view", row: map[string]string{"path": "/items/", "path_match": "prefix", "times": "3", "comparison": "at_least"}},
		{name: "largest_times", row: map[string]string{"event_name": "add_to_cart", "times": "2147483647", "comparison": "at_least"}},
		{name: "event_name_and_path", row: map[string]string{"event_name": "add_to_cart", "path": "/items/", "path_match": "prefix", "times": "1", "comparison": "at_least"}, wantErr: true},
		{name: "times_only", row: map[string]string{"times": "1", "comparison": "at_least"}, wantErr: true},
		{name: "relative_path", row: map[string]string{"path": "items/", "path_match": "prefix", "times": "1", "comparison": "at_least"}, wantErr: true},
		{name: "unknown_path_match", row: map[string]string{"path": "/items/", "path_match": "suffix", "times": "1", "comparison": "at_least"}, wantErr: true},
		{name: "zero_times", row: map[string]string{"event_name": "add_to_cart", "times": "0", "comparison": "at_least"}, wantErr: true},
		{name: "empty_times", row: map[string]string{"event_name": "add_to_cart", "comparison": "at_least"}, wantErr: true},
		{name: "fractional_times", row: map[string]string{"event_name": "add_to_cart", "times": "1.5", "comparison": "at_least"}, wantErr: true},
		{name: "times_over_32_bits", row: map[string]string{"event_name": "add_to_cart", "times": "2147483648", "comparison": "at_least"}, wantErr: true},
		{name: "unknown_comparison", row: map[string]string{"event_name": "add_to_cart", "times": "1", "comparison": "equal"}, wantErr: true},
		{name: "past_1_day", row: map[string]string{"event_name": "add_to_cart", "times": "1", "comparison": "at_least", "days": "1"}},
		{name: "past_30_days", row: map[string]string{"path": "/items/", "path_match": "prefix", "times": "3", "comparison": "at_least", "days": "30"}},
		{name: "zero_days", row: map[string]string{"event_name": "add_to_cart", "times": "1", "comparison": "at_least", "days": "0"}, wantErr: true},
		{name: "31_days", row: map[string]string{"event_name": "add_to_cart", "times": "1", "comparison": "at_least", "days": "31"}, wantErr: true},
		{name: "fractional_days", row: map[string]string{"event_name": "add_to_cart", "times": "1", "comparison": "at_least", "days": "1.5"}, wantErr: true},
		{name: "days_only", row: map[string]string{"comparison": "at_least", "days": "1"}, wantErr: true},
	}
	for _, tt := range tests {
		form := validForm()
		for name, value := range tt.row {
			form["condition_"+name][0] = value
		}

		_, err := parseForm(form, jst)

		if (err != nil) != tt.wantErr {
			t.Errorf("parseForm(form with the %s condition) error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
	}
}

func TestParseFormChecksConversionEvents(t *testing.T) {
	tests := []struct {
		name    string
		event   string
		days    string
		wantErr bool
	}{
		{name: "no_conversion_event", event: "", days: "", wantErr: false},
		{name: "30_days", event: "purchase", days: "30", wantErr: false},
		{name: "no_days", event: "purchase", days: "", wantErr: true},
		{name: "0_days", event: "purchase", days: "0", wantErr: true},
		{name: "31_days", event: "purchase", days: "31", wantErr: true},
		{name: "days_without_an_event", event: "", days: "7", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form.Set("conversion_event_name", tt.event)
			form.Set("conversion_window_days", tt.days)

			_, err := parseForm(form, jst)

			if (err != nil) != tt.wantErr {
				t.Errorf("parseForm(form with the conversion event %q within %q days) error = %v, wantErr %v", tt.event, tt.days, err, tt.wantErr)
			}
		})
	}
}

func TestParseFormChecksFirstUseRanges(t *testing.T) {
	tests := []struct {
		name    string
		from    string
		before  string
		wantErr bool
	}{
		{name: "no_range", from: "", before: "", wantErr: false},
		{name: "only_from", from: "2027-01-01T00:00", before: "", wantErr: false},
		{name: "only_before", from: "", before: "2026-10-01T00:00", wantErr: false},
		{name: "from_and_before", from: "2026-01-01T00:00", before: "2026-10-01T00:00", wantErr: false},
		{name: "same_from_and_before", from: "2026-10-01T00:00", before: "2026-10-01T00:00", wantErr: true},
		{name: "before_earlier_than_from", from: "2026-10-01T00:00", before: "2026-01-01T00:00", wantErr: true},
		{name: "from_without_a_time", from: "2027-01-01", before: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form.Set("first_used_from", tt.from)
			form.Set("first_used_before", tt.before)

			_, err := parseForm(form, jst)

			if (err != nil) != tt.wantErr {
				t.Errorf("parseForm(form with the first-use range %q to %q) error = %v, wantErr %v", tt.from, tt.before, err, tt.wantErr)
			}
		})
	}
}

func TestParseFormChecksLanguagesCountriesAndVersions(t *testing.T) {
	tests := []struct {
		name      string
		languages string
		countries string
		from      string
		before    string
		wantErr   bool
	}{
		{name: "no_conditions", wantErr: false},
		{name: "language_with_a_script_and_a_region", languages: "zh-Hant-TW", wantErr: false},
		{name: "language_with_an_underscore", languages: "en_US", wantErr: true},
		{name: "languages_separated_by_spaces", languages: "ja en", wantErr: true},
		{name: "country_of_three_letters", countries: "JPN", wantErr: true},
		{name: "country_with_a_digit", countries: "J1", wantErr: true},
		{name: "range_of_versions", from: "3.9", before: "3.10", wantErr: false},
		{name: "versions_that_are_the_same", from: "3.2", before: "3.2.0", wantErr: true},
		{name: "upper_version_below_the_lower", from: "3.2.1", before: "3.2", wantErr: true},
		{name: "version_with_a_suffix", from: "3.2.0-beta", wantErr: true},
		{name: "version_with_an_empty_part", from: "3..2", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form.Set("languages", tt.languages)
			form.Set("countries", tt.countries)
			form.Set("app_version_from", tt.from)
			form.Set("app_version_before", tt.before)

			_, err := parseForm(form, jst)

			if (err != nil) != tt.wantErr {
				t.Errorf("parseForm(form with languages %q, countries %q and versions %q to %q) error = %v, wantErr %v", tt.languages, tt.countries, tt.from, tt.before, err, tt.wantErr)
			}
		})
	}
}

func TestParseFormChecksUserPropertyConditions(t *testing.T) {
	tests := []struct {
		name       string
		property   string
		comparison string
		value      string
		wantErr    bool
	}{
		{name: "strings", property: "plan", comparison: "in", value: "free", wantErr: false},
		{name: "number", property: "points", comparison: "less_than", value: "-1.5", wantErr: false},
		{name: "no_property", property: "", comparison: "in", value: "free", wantErr: true},
		{name: "no_strings", property: "plan", comparison: "in", value: " , ", wantErr: true},
		{name: "no_number", property: "points", comparison: "at_most", value: "", wantErr: true},
		{name: "not_a_number", property: "points", comparison: "at_most", value: "100 points", wantErr: true},
		{name: "infinity", property: "points", comparison: "at_most", value: "Inf", wantErr: true},
		{name: "unknown_comparison", property: "points", comparison: "equal", value: "100", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form["property_name"][0] = tt.property
			form["property_comparison"][0] = tt.comparison
			form["property_value"][0] = tt.value

			_, err := parseForm(form, jst)

			if (err != nil) != tt.wantErr {
				t.Errorf("parseForm(form with the condition %q %s %q) error = %v, wantErr %v", tt.property, tt.comparison, tt.value, err, tt.wantErr)
			}
		})
	}
}

func TestParseFormChecksParameterConditions(t *testing.T) {
	tests := []struct {
		name string
		// condition is the number of the behavior condition row that the parameter condition belongs to.
		// Row 1 counts add_to_cart, row 2 counts page views, and row 3 is empty.
		condition  string
		parameter  string
		comparison string
		value      string
		wantErr    bool
	}{
		{name: "strings", condition: "1", parameter: "category", comparison: "in", value: "sneakers", wantErr: false},
		{name: "number", condition: "1", parameter: "price", comparison: "greater_than", value: "9999.5", wantErr: false},
		{name: "true", condition: "1", parameter: "gift", comparison: "is", value: "true", wantErr: false},
		{name: "false", condition: "1", parameter: "gift", comparison: "is", value: "false", wantErr: false},
		{name: "not_a_boolean", condition: "1", parameter: "gift", comparison: "is", value: "yes", wantErr: true},
		{name: "no_parameter", condition: "1", parameter: "", comparison: "in", value: "sneakers", wantErr: true},
		{name: "no_strings", condition: "1", parameter: "category", comparison: "in", value: " , ", wantErr: true},
		{name: "not_a_number", condition: "1", parameter: "price", comparison: "at_least", value: "10000 yen", wantErr: true},
		{name: "infinity", condition: "1", parameter: "price", comparison: "at_least", value: "Inf", wantErr: true},
		{name: "unknown_comparison", condition: "1", parameter: "price", comparison: "equal", value: "10000", wantErr: true},
		{name: "page_view_condition", condition: "2", parameter: "category", comparison: "in", value: "sneakers", wantErr: true},
		{name: "empty_condition", condition: "3", parameter: "category", comparison: "in", value: "sneakers", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form["condition_event_name"][0], form["condition_times"][0] = "add_to_cart", "1"
			form["condition_path"][1], form["condition_path_match"][1], form["condition_times"][1] = "/items/", "prefix", "3"
			form["parameter_condition"][0] = tt.condition
			form["parameter_name"][0] = tt.parameter
			form["parameter_comparison"][0] = tt.comparison
			form["parameter_value"][0] = tt.value

			_, err := parseForm(form, jst)

			if (err != nil) != tt.wantErr {
				t.Errorf("parseForm(form with the condition %q %s %q on row %s) error = %v, wantErr %v", tt.parameter, tt.comparison, tt.value, tt.condition, err, tt.wantErr)
			}
		})
	}
}

func TestHoldoutBucket(t *testing.T) {
	// The buckets are the first 8 bytes of the SHA-256 of the popup ID and the user key modulo 100, computed separately.
	tests := []struct {
		popupID string
		userKey string
		want    int
	}{
		{popupID: "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21", userKey: "u:u-1001", want: 86},
		{popupID: "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21", userKey: "v:QZ7LMB3XKD2W4PRTNVHYJ6CEFG", want: 34},
		{popupID: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", userKey: "u:u-1001", want: 75},
	}
	for _, tt := range tests {
		got := holdoutBucket(tt.popupID, tt.userKey)

		if got != tt.want {
			t.Errorf("holdoutBucket(%q, %q) = %d, want %d", tt.popupID, tt.userKey, got, tt.want)
		}
	}
}
