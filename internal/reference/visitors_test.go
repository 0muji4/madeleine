package reference

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVisitorsHandlerRejectsInvalidPeriods(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{name: "from is missing", query: "to=2026-12-07"},
		{name: "to is not a date", query: "from=2026-12-01&to=2026-12-32"},
		{name: "to is before from", query: "from=2026-12-07&to=2026-12-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			(&visitorsHandler{location: time.UTC}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/visitors?"+tt.query, nil))

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
		})
	}
}
