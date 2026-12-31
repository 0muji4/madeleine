package reference

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVisitorsHandlerRejectsInvalidPeriods(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		wantField string
	}{
		{name: "from is missing", query: "to=2026-12-07", wantField: "from"},
		{name: "to is not a date", query: "from=2026-12-01&to=2026-12-32", wantField: "to"},
		{name: "to is before from", query: "from=2026-12-07&to=2026-12-01", wantField: "to"},
		{name: "from is more than 2 months ago", query: "from=2026-10-20&to=2026-12-07", wantField: "from"},
	}
	pages := &Pages{location: time.UTC, now: func() time.Time { return time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC) }}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			pages.Visitors(rec, httptest.NewRequest(http.MethodGet, "/api/visitors?"+tt.query, nil))

			var got struct{ Field string }
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decoding the response %q: %v", rec.Body, err)
			}
			if rec.Code != http.StatusBadRequest || got.Field != tt.wantField {
				t.Errorf("GET /api/visitors?%s: status = %d, field = %q, want %d and %q", tt.query, rec.Code, got.Field, http.StatusBadRequest, tt.wantField)
			}
		})
	}
}
