//go:build integration

package live

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestShowReturnsTheCountsOfRegisteredPopups(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO popups (popup_id, headline, body, button_label, button_url, path, path_match, starts_at, ends_at, registered_at)
		VALUES
			($1, 'Year-end sale now on', '', 'Shop the sale', '/sale', '/items/', 'prefix', '2026-12-10', '2026-12-31', '2026-12-09'),
			($2, '10% off your cart', '', 'Use the coupon', '/cart', '/cart', 'exact', '2026-12-10', '2026-12-31', '2026-12-09')`,
		saleID, couponID); err != nil {
		t.Fatal(err)
	}
	a := NewAggregation()
	now := time.Now()
	a.Add([]collect.Event{
		{ID: "3d1f7a52-90c4-4b7e-8a63-5e2c9d0b1f41", VisitorID: "WF2YBKUP2I6YWBNMTJIBBWB6TU", Name: "popup_impression", Params: map[string]any{"popup_id": saleID}, URL: "https://www.example.com/items/123", OccurredAt: now, ReceivedAt: now},
		{ID: "7c5e2b90-1f3a-4d68-b0c7-94a8e6d2f352", VisitorID: "VMQ35RCR5ZJXBA7KKKUGFSPWHF", Name: "popup_impression", Params: map[string]any{"popup_id": "not a UUID"}, URL: "https://www.example.com/items/123", OccurredAt: now, ReceivedAt: now},
	})
	response := httptest.NewRecorder()

	NewPages(a, pool, time.UTC).Show(response, httptest.NewRequest(http.MethodGet, "/api/live", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
	}
	var got view
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding %s: %v", response.Body, err)
	}
	want := []popupRow{{saleID, "Year-end sale now on", PopupCounts{Displays: 1}}}
	if diff := cmp.Diff(want, got.Popups); diff != "" {
		t.Errorf("the popups mismatch (-want +got):\n%s", diff)
	}
}
