package reference

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireLoopbackHost(t *testing.T) {
	tests := []struct {
		host       string
		wantStatus int
	}{
		{host: "127.0.0.1:8081", wantStatus: http.StatusNoContent},
		{host: "localhost:8081", wantStatus: http.StatusNoContent},
		{host: "LOCALHOST:8081", wantStatus: http.StatusNoContent},
		{host: "[::1]:8081", wantStatus: http.StatusNoContent},
		{host: "127.0.0.1", wantStatus: http.StatusNoContent},
		{host: "attacker.example:8081", wantStatus: http.StatusForbidden},
		{host: "localhost.attacker.example:8081", wantStatus: http.StatusForbidden},
		{host: "127.0.0.1.attacker.example:8081", wantStatus: http.StatusForbidden},
		{host: "192.0.2.1:8081", wantStatus: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tt.host
			rec := httptest.NewRecorder()

			requireLoopbackHost(next).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}
