package collect

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

const visitorCookieAttributes = "; Path=/madeleine/; Max-Age=34560000; HttpOnly; Secure; SameSite=Lax"

// visitorIDPattern is the format of the visitor IDs that rand.Text returns. The test checks it independently instead of using validVisitorID.
var visitorIDPattern = regexp.MustCompile(`^[A-Z2-7]{26}$`)

func TestSetVisitorIDIssuesNewID(t *testing.T) {
	tests := []struct {
		name   string
		cookie []string
	}{
		{name: "no cookie"},
		{name: "script", cookie: []string{visitorCookie + "=<script>"}},
		{name: "25 characters", cookie: []string{visitorCookie + "=N7Q3Z5KXJ2M4R6TBWYCDEFGHI"}},
		{name: "27 characters", cookie: []string{visitorCookie + "=N7Q3Z5KXJ2M4R6TBWYCDEFGHIJK"}},
		{name: "lowercase", cookie: []string{visitorCookie + "=n7q3z5kxj2m4r6tbwycdefghij"}},
		{name: "digit 1", cookie: []string{visitorCookie + "=N7Q3Z5KXJ2M4R6TBWYCDEFGHI1"}},
		{name: "digit 8", cookie: []string{visitorCookie + "=N7Q3Z5KXJ2M4R6TBWYCDEFGHI8"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil)
			req.Header["Cookie"] = tt.cookie
			rec := httptest.NewRecorder()

			got := setVisitorID(rec, req)

			if !visitorIDPattern.MatchString(got) {
				t.Errorf("setVisitorID() = %q, want a new visitor ID", got)
			}
			want := visitorCookie + "=" + got + visitorCookieAttributes
			if c := rec.Header().Get("Set-Cookie"); c != want {
				t.Errorf("Set-Cookie = %q, want %q", c, want)
			}
		})
	}
}

func TestSetVisitorIDKeepsExistingID(t *testing.T) {
	const existing = "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil)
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
