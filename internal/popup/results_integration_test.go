//go:build integration

package popup

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestResultsCountConversionsPerUser(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	coupon := Popup{
		Headline:             "A coupon for the items in your cart",
		ButtonLabel:          "Get the coupon",
		ButtonURL:            "/coupons/cart",
		Path:                 "/",
		PathMatch:            "prefix",
		StartsAt:             time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:               time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:        "all",
		HoldoutPercent:       20,
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
	}
	coupon.ID = registerPopup(t, pool, coupon)
	popupID := map[string]any{"popup_id": coupon.ID}
	recordEvents(t, pool, []collect.Event{
		// u-1001 saw the popup on a PC and purchased on a smartphone the same day.
		{VisitorID: "v-7f3a", UserID: "u-1001", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, jst)},
		{VisitorID: "v-5e21", UserID: "u-1001", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 20, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 20, 0, 0, 0, jst)},
		// v-2b8c saw the popup in two tabs and purchased more than 1 day after the first.
		{VisitorID: "v-2b8c", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 11, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 11, 0, 0, 0, jst)},
		{VisitorID: "v-2b8c", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 11, 5, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 11, 5, 0, 0, jst)},
		{VisitorID: "v-2b8c", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 22, 11, 3, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 22, 11, 3, 0, 0, jst)},
		// v-4d6e purchased only before seeing the popup.
		{VisitorID: "v-4d6e", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 9, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 9, 0, 0, 0, jst)},
		{VisitorID: "v-4d6e", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 12, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 12, 0, 0, 0, jst)},
		// v-2c9d was held out and purchased an hour later.
		{VisitorID: "v-2c9d", Name: "popup_holdout", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 13, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 13, 0, 0, 0, jst)},
		{VisitorID: "v-2c9d", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 14, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 14, 0, 0, 0, jst)},
		// u-2002 was held out and logged out, and someone else purchased on the same computer.
		{VisitorID: "v-8f1a", UserID: "u-2002", Name: "popup_holdout", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 15, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 15, 0, 0, 0, jst)},
		{VisitorID: "v-8f1a", Name: "page_view", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 16, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 16, 0, 0, 0, jst)},
		{VisitorID: "v-8f1a", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 16, 10, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 16, 10, 0, 0, jst)},
	})
	wantShown, wantControl := groupCount{users: 3, converted: 1}, groupCount{users: 2, converted: 1}
	wantPage := []string{
		"<tr><td>Shown group</td><td>3</td><td>1</td><td>33.3%</td></tr>",
		"<tr><td>Control group</td><td>2</td><td>1</td><td>50.0%</td></tr>",
		"Difference: -16.7 points. Confidence: 63%.",
	}
	req := httptest.NewRequest(http.MethodGet, "/popups/"+coupon.ID+"/results", nil)
	req.SetPathValue("id", coupon.ID)
	rec := httptest.NewRecorder()

	shown, control, err := countConversions(t.Context(), pool, coupon)
	pages.Results(rec, req)

	if err != nil {
		t.Fatalf("countConversions() failed: %v", err)
	}
	if shown != wantShown || control != wantControl {
		t.Errorf("countConversions() = (%+v, %+v), want (%+v, %+v)", shown, control, wantShown, wantControl)
	}
	for _, want := range wantPage {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET /popups/%s/results: body does not contain %q:\n%s", coupon.ID, want, rec.Body)
		}
	}
}
