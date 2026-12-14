package popup

import (
	"net/url"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

var jst = time.FixedZone("JST", 9*60*60)

// validForm は、どの検査も通るフォームを返す。
func validForm() url.Values {
	return url.Values{
		"headline":     {"年末セール開催中"},
		"body":         {"全品10%オフ。12月31日まで。"},
		"button_label": {"セール会場へ"},
		"button_url":   {"/sale"},
		"path":         {"/items/"},
		"path_match":   {"prefix"},
		"starts_at":    {"2026-12-20T00:00"},
		"ends_at":      {"2026-12-31T23:59"},
	}
}

func TestParseForm(t *testing.T) {
	form := url.Values{
		"headline":     {"年末セール開催中"},
		"body":         {"全品10%オフ。12月31日まで。"},
		"button_label": {"セール会場へ"},
		"button_url":   {"/sale"},
		"path":         {"/items/"},
		"path_match":   {"prefix"},
		"starts_at":    {"2026-12-20T00:00"},
		"ends_at":      {"2026-12-31T23:59"},
	}
	want := Popup{
		Headline:    "年末セール開催中",
		Body:        "全品10%オフ。12月31日まで。",
		ButtonLabel: "セール会場へ",
		ButtonURL:   "/sale",
		Path:        "/items/",
		PathMatch:   "prefix",
		StartsAt:    time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:      time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
	}

	got, err := parseForm(form, jst)

	if err != nil {
		t.Fatalf("parseForm(%v) error = %v", form, err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("parseForm(%v) returned unexpected difference (-want +got):\n%s", form, diff)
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
