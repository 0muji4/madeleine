package popup

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

var jst = time.FixedZone("JST", 9*60*60)

// validPopup returns a popup on the website that passes every check. Its audience has no conditions.
func validPopup() enteredPopup {
	return enteredPopup{
		Headline:    "Year-end sale now on",
		Body:        "10% off everything. Until December 31.",
		ButtonLabel: "Shop the sale",
		ButtonURL:   "/sale",
		ButtonColor: "#1f3a93",
		Path:        "/items/",
		PathMatch:   "prefix",
		StartsAt:    "2026-12-20T00:00",
		EndsAt:      "2026-12-31T23:59",
		Priority:    "Medium",
		Audience:    enteredAudience{Shared: []enteredCondition{}, Groups: [][]enteredCondition{}},
	}
}

// mustParse returns the popup of entered.
func mustParse(t *testing.T, entered enteredPopup) Popup {
	t.Helper()
	p, err := entered.parse(jst)
	if err != nil {
		t.Fatalf("%+v.parse() error = %v", entered, err)
	}
	return p
}

func TestParsePopup(t *testing.T) {
	entered := enteredPopup{
		Headline:             " Year-end sale now on ",
		Body:                 " 10% off everything.\nUntil December 31. ",
		ImageURL:             " https://cdn.example.com/sale.png ",
		ButtonLabel:          " Shop the sale ",
		ButtonURL:            " /sale ",
		ButtonColor:          "#1f3a93",
		Path:                 " /items/ ",
		PathMatch:            "prefix",
		IOSScreen:            " HomeViewController ",
		AndroidScreen:        " HomeActivity ",
		StartsAt:             "2026-12-20T00:00",
		EndsAt:               "2026-12-31T23:59",
		ShowsAgain:           true,
		RedisplayDays:        " 7 ",
		Priority:             "High",
		Audience:             enteredAudience{Shared: []enteredCondition{{Item: "country", Comparison: "in", Value: "JP"}}},
		Compares:             true,
		TreatmentPercent:     " 20 ",
		ConversionEventName:  " purchase ",
		ConversionWindowDays: " 1 ",
	}
	want := Popup{
		Headline:             "Year-end sale now on",
		Body:                 "10% off everything.\nUntil December 31.",
		ImageURL:             "https://cdn.example.com/sale.png",
		ButtonLabel:          "Shop the sale",
		ButtonURL:            "/sale",
		ButtonColor:          "#1f3a93",
		Path:                 "/items/",
		PathMatch:            "prefix",
		IOSScreen:            "HomeViewController",
		AndroidScreen:        "HomeActivity",
		StartsAt:             time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:               time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		RedisplayDays:        7,
		Priority:             3,
		Audience:             Audience{Shared: []Condition{{Item: "country", Comparison: "in", StringValues: []string{"JP"}}}},
		TreatmentPercent:     20,
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
	}

	got, err := entered.parse(jst)

	if err != nil {
		t.Fatalf("%+v.parse() error = %v", entered, err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("%+v.parse() returned unexpected difference (-want +got):\n%s", entered, diff)
	}
}

func TestParsePopupIgnoresTheInputsOfOtherChoices(t *testing.T) {
	want := validPopup()
	want.Path, want.PathMatch = "", ""
	want.IOSScreen = "HomeViewController"
	entered := want
	// The form keeps these values after the marketer makes another choice.
	entered.PathMatch = "prefix"
	entered.RedisplayDays = "7"
	entered.TreatmentPercent = "20"

	got := mustParse(t, entered)

	if diff := cmp.Diff(mustParse(t, want), got); diff != "" {
		t.Errorf("%+v.parse() returned unexpected difference (-want +got):\n%s", entered, diff)
	}
}

func TestParsePopupAcceptsValidValues(t *testing.T) {
	tests := []struct {
		name  string
		enter func(p *enteredPopup)
	}{
		{name: "no_body", enter: func(p *enteredPopup) { p.Body = "" }},
		{name: "button_path_with_a_query", enter: func(p *enteredPopup) { p.ButtonURL = "/sale?from=popup#top" }},
		{name: "button_url", enter: func(p *enteredPopup) { p.ButtonURL = "https://www.example.com/sale" }},
		{name: "no_button_color", enter: func(p *enteredPopup) { p.ButtonColor = "" }},
		{name: "root_path", enter: func(p *enteredPopup) { p.Path = "/" }},
		{name: "exact_match", enter: func(p *enteredPopup) { p.PathMatch = "exact" }},
		{name: "android_app_only", enter: func(p *enteredPopup) { p.Path, p.AndroidScreen = "", "HomeActivity" }},
		{name: "period_of_a_minute", enter: func(p *enteredPopup) { p.EndsAt = "2026-12-20T00:01" }},
		{name: "again_after_1_day", enter: func(p *enteredPopup) { p.ShowsAgain, p.RedisplayDays = true, "1" }},
		{name: "again_after_365_days", enter: func(p *enteredPopup) { p.ShowsAgain, p.RedisplayDays = true, "365" }},
		{name: "treatment_group_of_1_percent", enter: func(p *enteredPopup) { p.Compares, p.TreatmentPercent = true, "1" }},
		{name: "treatment_group_of_50_percent", enter: func(p *enteredPopup) { p.Compares, p.TreatmentPercent = true, "50" }},
		{name: "comparison_for_7_days", enter: func(p *enteredPopup) { p.Compares, p.TreatmentPercent, p.EndsAt = true, "20", "2026-12-27T00:00" }},
		{name: "conversion_window_of_30_days", enter: func(p *enteredPopup) { p.ConversionEventName, p.ConversionWindowDays = "purchase", "30" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entered := validPopup()
			tt.enter(&entered)

			if _, err := entered.parse(jst); err != nil {
				t.Errorf("%+v.parse() error = %v", entered, err)
			}
		})
	}
}

func TestParsePopupRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name  string
		enter func(p *enteredPopup)
		// wantField is the field at which the form shows the reason.
		wantField string
	}{
		{name: "no_headline", enter: func(p *enteredPopup) { p.Headline = "" }, wantField: "headline"},
		{name: "blank_headline", enter: func(p *enteredPopup) { p.Headline = "  " }, wantField: "headline"},
		{name: "invalid_image_hash", enter: func(p *enteredPopup) { p.ImageHash = "0a" }, wantField: "image"},
		{name: "http_image_url", enter: func(p *enteredPopup) { p.ImageURL = "http://cdn.example.com/sale.png" }, wantField: "image_url"},
		{name: "image_path", enter: func(p *enteredPopup) { p.ImageURL = "/sale.png" }, wantField: "image_url"},
		{name: "script_as_image_url", enter: func(p *enteredPopup) { p.ImageURL = "javascript:alert(1)" }, wantField: "image_url"},
		{name: "image_url_without_a_host", enter: func(p *enteredPopup) { p.ImageURL = "https:///sale.png" }, wantField: "image_url"},
		{name: "no_button_label", enter: func(p *enteredPopup) { p.ButtonLabel = "" }, wantField: "button_label"},
		{name: "no_button_url", enter: func(p *enteredPopup) { p.ButtonURL = "" }, wantField: "button_url"},
		{name: "script_as_button_url", enter: func(p *enteredPopup) { p.ButtonURL = "javascript:alert(1)" }, wantField: "button_url"},
		{name: "script_in_mixed_case_as_button_url", enter: func(p *enteredPopup) { p.ButtonURL = "JavaScript:alert(1)" }, wantField: "button_url"},
		{name: "button_url_of_another_host", enter: func(p *enteredPopup) { p.ButtonURL = "//evil.example/" }, wantField: "button_url"},
		{name: "button_url_of_another_host_with_a_backslash", enter: func(p *enteredPopup) { p.ButtonURL = `/\evil.example/` }, wantField: "button_url"},
		{name: "button_url_of_another_host_with_a_tab", enter: func(p *enteredPopup) { p.ButtonURL = "/\t/evil.example/" }, wantField: "button_url"},
		{name: "http_button_url", enter: func(p *enteredPopup) { p.ButtonURL = "http://www.example.com/sale" }, wantField: "button_url"},
		{name: "button_url_without_a_host", enter: func(p *enteredPopup) { p.ButtonURL = "https:///sale" }, wantField: "button_url"},
		{name: "button_color_without_a_hash", enter: func(p *enteredPopup) { p.ButtonColor = "1f3a93" }, wantField: "button_color"},
		{name: "button_color_of_3_digits", enter: func(p *enteredPopup) { p.ButtonColor = "#fff" }, wantField: "button_color"},
		{name: "relative_button_url", enter: func(p *enteredPopup) { p.ButtonURL = "sale" }, wantField: "button_url"},
		{name: "no_place", enter: func(p *enteredPopup) { p.Path = "" }, wantField: "path"},
		{name: "blank_places", enter: func(p *enteredPopup) { p.Path, p.IOSScreen, p.AndroidScreen = " ", " ", " " }, wantField: "path"},
		{name: "relative_path", enter: func(p *enteredPopup) { p.Path = "items/" }, wantField: "path"},
		{name: "url_as_path", enter: func(p *enteredPopup) { p.Path = "https://www.example.com/items/" }, wantField: "path"},
		{name: "relative_path_with_an_app", enter: func(p *enteredPopup) { p.Path, p.IOSScreen = "items/", "HomeViewController" }, wantField: "path"},
		{name: "unknown_path_match", enter: func(p *enteredPopup) { p.PathMatch = "suffix" }, wantField: "path_match"},
		{name: "start_without_a_time", enter: func(p *enteredPopup) { p.StartsAt = "2026-12-20" }, wantField: "starts_at"},
		{name: "no_end", enter: func(p *enteredPopup) { p.EndsAt = "" }, wantField: "ends_at"},
		{name: "end_at_the_start", enter: func(p *enteredPopup) { p.EndsAt = "2026-12-20T00:00" }, wantField: "ends_at"},
		{name: "again_without_days", enter: func(p *enteredPopup) { p.ShowsAgain = true }, wantField: "redisplay_days"},
		{name: "again_after_0_days", enter: func(p *enteredPopup) { p.ShowsAgain, p.RedisplayDays = true, "0" }, wantField: "redisplay_days"},
		{name: "again_after_366_days", enter: func(p *enteredPopup) { p.ShowsAgain, p.RedisplayDays = true, "366" }, wantField: "redisplay_days"},
		{name: "again_after_7.5_days", enter: func(p *enteredPopup) { p.ShowsAgain, p.RedisplayDays = true, "7.5" }, wantField: "redisplay_days"},
		{name: "no_priority", enter: func(p *enteredPopup) { p.Priority = "" }, wantField: "priority"},
		{name: "unknown_priority", enter: func(p *enteredPopup) { p.Priority = "Highest" }, wantField: "priority"},
		{name: "treatment_group_of_51_percent", enter: func(p *enteredPopup) { p.Compares, p.TreatmentPercent = true, "51" }, wantField: "treatment_percent"},
		{name: "treatment_group_of_0_percent", enter: func(p *enteredPopup) { p.Compares, p.TreatmentPercent = true, "0" }, wantField: "treatment_percent"},
		{name: "treatment_group_of_12.5_percent", enter: func(p *enteredPopup) { p.Compares, p.TreatmentPercent = true, "12.5" }, wantField: "treatment_percent"},
		{name: "no_treatment_group_percentage", enter: func(p *enteredPopup) { p.Compares = true }, wantField: "treatment_percent"},
		{name: "comparison_a_minute_short_of_7_days", enter: func(p *enteredPopup) { p.Compares, p.TreatmentPercent, p.EndsAt = true, "20", "2026-12-26T23:59" }, wantField: "ends_at"},
		{name: "conversion_event_without_days", enter: func(p *enteredPopup) { p.ConversionEventName = "purchase" }, wantField: "conversion_window_days"},
		{name: "conversion_window_of_0_days", enter: func(p *enteredPopup) { p.ConversionEventName, p.ConversionWindowDays = "purchase", "0" }, wantField: "conversion_window_days"},
		{name: "conversion_window_of_31_days", enter: func(p *enteredPopup) { p.ConversionEventName, p.ConversionWindowDays = "purchase", "31" }, wantField: "conversion_window_days"},
		{name: "conversion_window_without_an_event", enter: func(p *enteredPopup) { p.ConversionWindowDays = "7" }, wantField: "conversion_event_name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entered := validPopup()
			tt.enter(&entered)

			_, err := entered.parse(jst)

			if invalid, ok := errors.AsType[*formError](err); !ok || invalid.field != tt.wantField {
				t.Errorf("%+v.parse() error = %v, want a formError with the field %q", entered, err, tt.wantField)
			}
		})
	}
}

func TestUserValue(t *testing.T) {
	// The values are the first 8 bytes of the SHA-256 of the user key modulo 100, computed separately.
	tests := []struct {
		userKey string
		want    int
	}{
		{userKey: "u:u-1001", want: 58},
		{userKey: "v:QZ7LMB3XKD2W4PRTNVHYJ6CEFG", want: 17},
	}
	for _, tt := range tests {
		got := userValue(tt.userKey)

		if got != tt.want {
			t.Errorf("userValue(%q) = %d, want %d", tt.userKey, got, tt.want)
		}
	}
}

func TestInControlGroup(t *testing.T) {
	// The groups are the first 8 bytes of the SHA-256 of the popup ID and the user key modulo 2, computed separately.
	tests := []struct {
		popupID string
		userKey string
		want    bool
	}{
		{popupID: "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21", userKey: "u:u-1001", want: false},
		{popupID: "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21", userKey: "v:QZ7LMB3XKD2W4PRTNVHYJ6CEFG", want: false},
		{popupID: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", userKey: "u:u-1001", want: true},
		{popupID: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", userKey: "v:QZ7LMB3XKD2W4PRTNVHYJ6CEFG", want: false},
	}
	for _, tt := range tests {
		got := inControlGroup(tt.popupID, tt.userKey)

		if got != tt.want {
			t.Errorf("inControlGroup(%q, %q) = %v, want %v", tt.popupID, tt.userKey, got, tt.want)
		}
	}
}
