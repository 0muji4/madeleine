package collect

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestVisitorID(t *testing.T) {
	issued := regexp.MustCompile(`^[A-Z2-7]{26}$`)

	tests := []struct {
		name   string
		cookie string // リクエストの Cookie のビジター ID。空のときは Cookie を付けない。
	}{
		{name: "browser without a visitor ID"},
		{name: "browser with a visitor ID", cookie: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, Path, nil)
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: visitorCookie, Value: tt.cookie})
			}
			rec := httptest.NewRecorder()

			got := visitorID(rec, req)

			switch {
			case tt.cookie != "" && got != tt.cookie:
				t.Errorf("visitorID() = %q, want %q", got, tt.cookie)
			case tt.cookie == "" && !issued.MatchString(got):
				t.Errorf("visitorID() = %q, want 26 characters of base32", got)
			}
			cookies := rec.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("Set-Cookie has %d cookies, want 1", len(cookies))
			}
			c := cookies[0]
			if c.Name != visitorCookie || c.Value != got || c.Path != "/madeleine/" ||
				c.MaxAge != 400*24*60*60 || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
				t.Errorf("Set-Cookie = %v, want %s=%s; Path=/madeleine/; Max-Age=34560000; HttpOnly; Secure; SameSite=Lax", c, visitorCookie, got)
			}
		})
	}
}
