package operator

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtectRequiresLoopbackHost(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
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
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tt.host
			rec := httptest.NewRecorder()

			Protect(next).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("GET / with Host %q: status = %d, want %d", tt.host, rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestProtectRejectsCrossOriginPosts(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	tests := []struct {
		name       string
		method     string
		header     map[string]string
		wantStatus int
	}{
		{name: "same_origin", method: http.MethodPost, header: map[string]string{"Origin": "http://127.0.0.1:8081"}, wantStatus: http.StatusNoContent},
		{name: "same_origin_by_sec_fetch_site", method: http.MethodPost, header: map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://127.0.0.1:8081"}, wantStatus: http.StatusNoContent},
		{name: "no_origin", method: http.MethodPost, header: map[string]string{}, wantStatus: http.StatusNoContent},
		{name: "cross_origin", method: http.MethodPost, header: map[string]string{"Origin": "https://attacker.example"}, wantStatus: http.StatusForbidden},
		{name: "cross_site_by_sec_fetch_site", method: http.MethodPost, header: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://attacker.example"}, wantStatus: http.StatusForbidden},
		{name: "another_loopback_port", method: http.MethodPost, header: map[string]string{"Origin": "http://127.0.0.1:3000"}, wantStatus: http.StatusForbidden},
		{name: "cross_origin_get", method: http.MethodGet, header: map[string]string{"Origin": "https://attacker.example"}, wantStatus: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/popups", nil)
			req.Host = "127.0.0.1:8081"
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()

			Protect(next).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("%s /popups with %v: status = %d, want %d", tt.method, tt.header, rec.Code, tt.wantStatus)
			}
		})
	}
}
