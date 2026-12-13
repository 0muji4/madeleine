package collect

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

const visitorCookieAttributes = "; Path=/madeleine/; Max-Age=34560000; HttpOnly; Secure; SameSite=Lax"

func TestSetVisitorIDIssuesNewID(t *testing.T) {
	rec := httptest.NewRecorder()

	got := setVisitorID(rec, httptest.NewRequest(http.MethodPost, Path, nil))

	if got == "" {
		t.Fatal(`setVisitorID() = "", want a new visitor ID`)
	}
	want := visitorCookie + "=" + got + visitorCookieAttributes
	if c := rec.Header().Get("Set-Cookie"); c != want {
		t.Errorf("Set-Cookie = %q, want %q", c, want)
	}
}

func TestSetVisitorIDKeepsExistingID(t *testing.T) {
	const existing = "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"
	req := httptest.NewRequest(http.MethodPost, Path, nil)
	req.AddCookie(&http.Cookie{Name: visitorCookie, Value: existing})
	rec := httptest.NewRecorder()

	got := setVisitorID(rec, req)

	if got != existing {
		t.Errorf("setVisitorID() = %q, want %q", got, existing)
	}
	want := visitorCookie + "=" + existing + visitorCookieAttributes
	if c := rec.Header().Get("Set-Cookie"); c != want {
		t.Errorf("Set-Cookie = %q, want %q", c, want)
	}
}

func TestSetVisitorIDIssuesNewIDForMalformedValues(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "script", value: "<script>"},
		{name: "25 characters", value: "N7Q3Z5KXJ2M4R6TBWYCDEFGHI"},
		{name: "27 characters", value: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJK"},
		{name: "lowercase", value: "n7q3z5kxj2m4r6tbwycdefghij"},
		{name: "digit 1", value: "N7Q3Z5KXJ2M4R6TBWYCDEFGHI1"},
		{name: "digit 8", value: "N7Q3Z5KXJ2M4R6TBWYCDEFGHI8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, Path, nil)
			req.AddCookie(&http.Cookie{Name: visitorCookie, Value: tt.value})
			rec := httptest.NewRecorder()

			got := setVisitorID(rec, req)

			if got == tt.value || !regexp.MustCompile(`^[A-Z2-7]{26}$`).MatchString(got) {
				t.Errorf("setVisitorID() = %q, want a new visitor ID", got)
			}
			want := visitorCookie + "=" + got + visitorCookieAttributes
			if c := rec.Header().Get("Set-Cookie"); c != want {
				t.Errorf("Set-Cookie = %q, want %q", c, want)
			}
		})
	}
}
