//go:build integration

package popup

import (
	"net/http"
	"net/http/httptest"
	"slices"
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
	// In the order of matching: u-1001, v-2b8c, v-4d6e, v-2c9d and u-2002.
	wantUsers := []exposedUser{
		{holdout: false, converted: true},
		{holdout: false, converted: false},
		{holdout: false, converted: false},
		{holdout: true, converted: true},
		{holdout: true, converted: false},
	}
	wantPage := []string{
		"The table counts the users who matched the delivery conditions in the last 2 months.",
		"<tr><td>Shown group</td><td>3</td><td>1</td><td>33.3%</td></tr>",
		"<tr><td>Control group</td><td>2</td><td>1</td><td>50.0%</td></tr>",
		"Difference: -16.7 points.",
		"The verdict appears at 2027-01-05 00:00,",
	}
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, jst)
	pages.now = func() time.Time { return now }
	req := httptest.NewRequest(http.MethodGet, "/popups/"+coupon.ID+"/results", nil)
	req.SetPathValue("id", coupon.ID)
	rec := httptest.NewRecorder()

	users, err := listExposedUsers(t.Context(), pool, coupon, now)
	pages.Results(rec, req)

	if err != nil {
		t.Fatalf("listExposedUsers() failed: %v", err)
	}
	if !slices.Equal(users, wantUsers) {
		t.Errorf("listExposedUsers() = %+v, want %+v", users, wantUsers)
	}
	for _, want := range wantPage {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET /popups/%s/results: body does not contain %q:\n%s", coupon.ID, want, rec.Body)
		}
	}
}

func TestResultsCountOnlyUsersWhoMatchedWithin2Months(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	coupon := Popup{
		Headline:             "A coupon for the items in your cart",
		ButtonLabel:          "Get the coupon",
		ButtonURL:            "/coupons/cart",
		Path:                 "/",
		PathMatch:            "prefix",
		StartsAt:             time.Date(2026, 9, 1, 0, 0, 0, 0, jst),
		EndsAt:               time.Date(2027, 3, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:        "all",
		HoldoutPercent:       20,
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
	}
	coupon.ID = registerPopup(t, pool, coupon)
	popupID := map[string]any{"popup_id": coupon.ID}
	// 2 months before now is 2026-10-21 10:00.
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	recordEvents(t, pool, []collect.Event{
		// v-7f3a matched a second before the 2 months and purchased.
		{VisitorID: "v-7f3a", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 10, 21, 9, 59, 59, 0, jst), ReceivedAt: time.Date(2026, 10, 21, 9, 59, 59, 0, jst)},
		{VisitorID: "v-7f3a", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 10, 21, 12, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 10, 21, 12, 0, 0, 0, jst)},
		// v-2c9d was held out at the start of the 2 months.
		{VisitorID: "v-2c9d", Name: "popup_holdout", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 10, 21, 10, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 10, 21, 10, 0, 0, 0, jst)},
		// v-2b8c saw the popup before and within the 2 months, and purchased within 1 day of the second time.
		{VisitorID: "v-2b8c", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 10, 10, 10, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 10, 10, 10, 0, 0, 0, jst)},
		{VisitorID: "v-2b8c", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 11, 1, 10, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 11, 1, 10, 0, 0, 0, jst)},
		{VisitorID: "v-2b8c", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 11, 1, 20, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 11, 1, 20, 0, 0, 0, jst)},
	})
	// In the order of matching: v-2c9d and v-2b8c.
	want := []exposedUser{
		{holdout: true, converted: false},
		{holdout: false, converted: true},
	}

	users, err := listExposedUsers(t.Context(), pool, coupon, now)

	if err != nil {
		t.Fatalf("listExposedUsers() failed: %v", err)
	}
	if !slices.Equal(users, want) {
		t.Errorf("listExposedUsers() = %+v, want %+v", users, want)
	}
}

func TestResultsShowTheVerdictWhenTheResultsNoLongerChange(t *testing.T) {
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
		{VisitorID: "v-7f3a", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 31, 23, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 31, 23, 0, 0, 0, jst)},
		{VisitorID: "v-2c9d", Name: "popup_holdout", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 31, 23, 30, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 31, 23, 30, 0, 0, jst)},
	})
	// The delivery period ends at 2026-12-31 23:59, the conversion window adds 1 day, and late events arrive up to 72 hours and 1 minute later.
	tests := []struct {
		name     string
		now      time.Time
		want     string
		dontWant string
	}{
		{name: "a_minute_before", now: time.Date(2027, 1, 4, 23, 59, 0, 0, jst), want: "The verdict appears at 2027-01-05 00:00,", dontWant: "Verdict:"},
		{name: "on_time", now: time.Date(2027, 1, 5, 0, 0, 0, 0, jst), want: "Verdict: No difference found.", dontWant: "The verdict appears"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages.now = func() time.Time { return tt.now }
			req := httptest.NewRequest(http.MethodGet, "/popups/"+coupon.ID+"/results", nil)
			req.SetPathValue("id", coupon.ID)
			rec := httptest.NewRecorder()

			pages.Results(rec, req)

			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("GET /popups/%s/results at %v: body does not contain %q:\n%s", coupon.ID, tt.now, tt.want, rec.Body)
			}
			if strings.Contains(rec.Body.String(), tt.dontWant) {
				t.Errorf("GET /popups/%s/results at %v: body contains %q:\n%s", coupon.ID, tt.now, tt.dontWant, rec.Body)
			}
		})
	}
}
