package collect

import (
	"net/http"
	"net/http/httptest"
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
