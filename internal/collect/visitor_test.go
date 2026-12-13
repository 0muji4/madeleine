package collect

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSetVisitorID(t *testing.T) {
	tests := []struct {
		name   string
		cookie string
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

			got := setVisitorID(rec, req)

			if tt.cookie != "" {
				if got != tt.cookie {
					t.Errorf("setVisitorID() = %q, want %q", got, tt.cookie)
				}
			} else if got == "" {
				t.Error(`setVisitorID() = "", want a new visitor ID`)
			}
			want := visitorCookie + "=" + got + "; Path=/madeleine/; Max-Age=34560000; HttpOnly; Secure; SameSite=Lax"
			if c := rec.Header().Get("Set-Cookie"); c != want {
				t.Errorf("Set-Cookie = %q, want %q", c, want)
			}
		})
	}
}
