package live

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/0muji4/madeleine/internal/collect"
)

// exampleEvents are the events of 4 visitors. Only the last event of the first visitor occurred more than 30 minutes before exampleNow.
var (
	exampleNow    = time.Date(2026, 12, 16, 10, 30, 0, 0, time.UTC)
	exampleEvents = []collect.Event{
		{ID: "6513270e-269e-4d37-b2a7-4de452e6b438", VisitorID: "6QCWHJK67HLUJW4D76MCMXVKYZ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/", OccurredAt: time.Date(2026, 12, 16, 9, 50, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 9, 50, 11, 0, time.UTC)},
		{ID: "d23f0824-128b-4f33-8c5c-7fd0a6a3a450", VisitorID: "WF2YBKUP2I6YWBNMTJIBBWB6TU", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 10, 2, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 2, 11, 0, time.UTC)},
		{ID: "9531985d-5d9d-49f8-9818-e811892f902b", VisitorID: "WF2YBKUP2I6YWBNMTJIBBWB6TU", Name: "add_to_cart", Params: map[string]any{"item_id": "123"}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 10, 3, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 3, 11, 0, time.UTC)},
		{ID: "36f675cc-81e7-4ef5-a8e2-5d940ed90475", VisitorID: "WF2YBKUP2I6YWBNMTJIBBWB6TU", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/cart", OccurredAt: time.Date(2026, 12, 16, 10, 5, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 5, 11, 0, time.UTC)},
		{ID: "6b0d549b-6f03-475a-9600-a35a099950d8", VisitorID: "VMQ35RCR5ZJXBA7KKKUGFSPWHF", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/", OccurredAt: time.Date(2026, 12, 16, 10, 20, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 20, 11, 0, time.UTC)},
		{ID: "8d116ece-1738-47d9-bd9c-172411e20b8f", VisitorID: "VMQ35RCR5ZJXBA7KKKUGFSPWHF", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/456?utm_source=mail", OccurredAt: time.Date(2026, 12, 16, 10, 21, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 21, 11, 0, time.UTC)},
		{ID: "90c192cf-d3ac-44af-8f21-ddb66cad4a26", VisitorID: "FISTMIBBW4YGKL3NXCJHBDCGLZ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/456", OccurredAt: time.Date(2026, 12, 16, 10, 28, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 28, 11, 0, time.UTC)},
		{ID: "a170b338-3926-4059-b28c-105d1fb17c23", VisitorID: "FISTMIBBW4YGKL3NXCJHBDCGLZ", Name: "add_to_cart", Params: map[string]any{"item_id": "456"}, URL: "https://www.example.com/items/456", OccurredAt: time.Date(2026, 12, 16, 10, 29, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 29, 11, 0, time.UTC)},
	}
	exampleSnapshot = Snapshot{
		ActiveUsers:    3,
		FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
		UsersPerMinute: [windowMinutes]int{1: 1, 2: 1, 4: 1, 19: 1, 20: 1, 27: 1, 28: 1},
		Pages:          map[string]int{"/cart": 1, "/items/456": 2},
		Events:         map[string]int{"page_view": 5, "add_to_cart": 2},
		Popups:         map[string]PopupCounts{},
	}

	// popupEvents are the events of two popups, a popup_holdout of another popup, and a popup_click without a popup ID.
	popupEvents = []collect.Event{
		{ID: "3d1f7a52-90c4-4b7e-8a63-5e2c9d0b1f41", VisitorID: "WF2YBKUP2I6YWBNMTJIBBWB6TU", Name: "popup_impression", Params: map[string]any{"popup_id": saleID}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 10, 2, 15, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 2, 16, 0, time.UTC)},
		{ID: "7c5e2b90-1f3a-4d68-b0c7-94a8e6d2f352", VisitorID: "WF2YBKUP2I6YWBNMTJIBBWB6TU", Name: "popup_close", Params: map[string]any{"popup_id": saleID}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 10, 2, 20, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 2, 21, 0, time.UTC)},
		{ID: "b84d6f13-52e7-4c09-9e1b-3f7a0c8d5e63", VisitorID: "VMQ35RCR5ZJXBA7KKKUGFSPWHF", Name: "popup_impression", Params: map[string]any{"popup_id": saleID}, URL: "https://www.example.com/items/456", OccurredAt: time.Date(2026, 12, 16, 10, 21, 15, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 21, 16, 0, time.UTC)},
		{ID: "e20a9c74-6b18-4f5d-a3e2-c1d7b4f08974", VisitorID: "VMQ35RCR5ZJXBA7KKKUGFSPWHF", Name: "popup_click", Params: map[string]any{"popup_id": saleID}, URL: "https://www.example.com/items/456", OccurredAt: time.Date(2026, 12, 16, 10, 21, 25, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 21, 26, 0, time.UTC)},
		{ID: "59f3e1d8-a7c2-4096-8d4f-0b6e2a9c7185", VisitorID: "FISTMIBBW4YGKL3NXCJHBDCGLZ", Name: "popup_impression", Params: map[string]any{"popup_id": couponID}, URL: "https://www.example.com/cart", OccurredAt: time.Date(2026, 12, 16, 10, 28, 15, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 28, 16, 0, time.UTC)},
		{ID: "0a7b4c2e-d95f-4e31-b682-7f1c3d8e5a96", VisitorID: "FISTMIBBW4YGKL3NXCJHBDCGLZ", Name: "popup_holdout", Params: map[string]any{"popup_id": "c61e8f05-2d9b-4a73-9f40-8b5d1e7a3c26"}, URL: "https://www.example.com/", OccurredAt: time.Date(2026, 12, 16, 10, 29, 15, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 29, 16, 0, time.UTC)},
		{ID: "46d8b0f7-3e1c-4a95-8c27-e5f9a2b6d0a7", VisitorID: "FISTMIBBW4YGKL3NXCJHBDCGLZ", Name: "popup_click", Params: map[string]any{}, URL: "https://www.example.com/", OccurredAt: time.Date(2026, 12, 16, 10, 29, 20, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 29, 21, 0, time.UTC)},
	}
	popupSnapshot = Snapshot{
		ActiveUsers:    3,
		FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
		UsersPerMinute: [windowMinutes]int{1: 1, 20: 1, 27: 1, 28: 1},
		Pages:          map[string]int{},
		Events:         map[string]int{"popup_impression": 3, "popup_click": 2, "popup_close": 1, "popup_holdout": 1},
		Popups: map[string]PopupCounts{
			saleID:   {Displays: 2, Clicks: 1, Closes: 1},
			couponID: {Displays: 1},
		},
	}
)

const (
	saleID   = "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"
	couponID = "4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a"
)

func TestSnapshotCountsTheAddedEvents(t *testing.T) {
	tests := []struct {
		name string
		// events are in the order in which they are passed to Add.
		events []collect.Event
		want   Snapshot
	}{
		{name: "four visitors", events: exampleEvents, want: exampleSnapshot},
		{name: "displays, clicks and closes of two popups", events: popupEvents, want: popupSnapshot},
		{
			name: "a page view arriving late",
			events: []collect.Event{
				{ID: "0fd630f1-f29d-4da9-953f-48f1a09f76b5", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/cart", OccurredAt: time.Date(2026, 12, 16, 10, 20, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 20, 11, 0, time.UTC)},
				{ID: "0cb1e29c-658c-4a14-95e6-0af593bd04cf", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 10, 10, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 10, 11, 0, time.UTC)},
			},
			want: Snapshot{
				ActiveUsers:    1,
				FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				UsersPerMinute: [windowMinutes]int{9: 1, 19: 1},
				Pages:          map[string]int{"/cart": 1},
				Events:         map[string]int{"page_view": 2},
				Popups:         map[string]PopupCounts{},
			},
		},
		{
			name: "a percent-encoded path",
			events: []collect.Event{
				{ID: "8e81973e-0bec-47b0-b898-d190f9ebdacc", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/caf%C3%A9/?utm_source=mail#coupon", OccurredAt: time.Date(2026, 12, 16, 10, 20, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 20, 11, 0, time.UTC)},
			},
			want: Snapshot{
				ActiveUsers:    1,
				FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				UsersPerMinute: [windowMinutes]int{19: 1},
				Pages:          map[string]int{"/café/": 1},
				Events:         map[string]int{"page_view": 1},
				Popups:         map[string]PopupCounts{},
			},
		},
		{
			name: "events before the first minute",
			events: []collect.Event{
				{ID: "6b4cb242-4a23-4596-a217-beaddbc496cb", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: map[string]any{"item_id": "123"}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 9, 50, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 9, 50, 11, 0, time.UTC)},
				{ID: "92276658-1e27-41c0-8a6a-63ec24ede6a4", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/", OccurredAt: time.Date(2026, 12, 16, 10, 0, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 0, 11, 0, time.UTC)},
				{ID: "ae97ba94-d0ed-482f-8f6d-05584ef8aa38", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 10, 25, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 25, 11, 0, time.UTC)},
				{ID: "923a7369-94e3-4f91-9a61-dbe22e44158b", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: map[string]any{"item_id": "123"}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 9, 55, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 9, 55, 11, 0, time.UTC)},
			},
			want: Snapshot{
				ActiveUsers:    1,
				FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				UsersPerMinute: [windowMinutes]int{24: 1},
				Pages:          map[string]int{"/items/123": 1},
				Events:         map[string]int{"page_view": 1},
				Popups:         map[string]PopupCounts{},
			},
		},
		{
			name: "events in the same minute",
			events: []collect.Event{
				{ID: "18f135d2-5f55-4203-b018-50c5a38fd547", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: map[string]any{"item_id": "123"}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 10, 20, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 20, 11, 0, time.UTC)},
				{ID: "907a70c3-1012-4037-b64c-e4228c38fb29", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: map[string]any{"item_id": "456"}, URL: "https://www.example.com/items/456", OccurredAt: time.Date(2026, 12, 16, 10, 20, 40, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 20, 41, 0, time.UTC)},
			},
			want: Snapshot{
				ActiveUsers:    1,
				FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				UsersPerMinute: [windowMinutes]int{19: 1},
				Pages:          map[string]int{},
				Events:         map[string]int{"add_to_cart": 2},
				Popups:         map[string]PopupCounts{},
			},
		},
		{
			name: "a page view before the past 30 minutes",
			events: []collect.Event{
				{ID: "7f150524-34b9-45df-9e77-69b10f4205b4", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 9, 58, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 9, 58, 11, 0, time.UTC)},
				{ID: "c6f87718-6d76-407e-881e-d162ae2eb154", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: map[string]any{"item_id": "123"}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 16, 10, 10, 10, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 16, 10, 10, 11, 0, time.UTC)},
			},
			want: Snapshot{
				ActiveUsers:    1,
				FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				UsersPerMinute: [windowMinutes]int{9: 1},
				Pages:          map[string]int{},
				Events:         map[string]int{"add_to_cart": 1},
				Popups:         map[string]PopupCounts{},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAggregation()
			a.Add(tt.events)

			if diff := cmp.Diff(tt.want, a.Snapshot(exampleNow)); diff != "" {
				t.Errorf("Snapshot() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestExpireRemovesInactiveVisitors(t *testing.T) {
	a := NewAggregation()
	a.Add(exampleEvents)

	a.Expire(exampleNow)

	if got, want := len(a.visitors), 3; got != want {
		t.Errorf("the aggregation has %d visitors, want %d", got, want)
	}
	if diff := cmp.Diff(exampleSnapshot, a.Snapshot(exampleNow)); diff != "" {
		t.Errorf("Snapshot() mismatch (-want +got):\n%s", diff)
	}
}

func TestExpireRemovesOldEventCounts(t *testing.T) {
	a := NewAggregation()
	a.Add(popupEvents)

	// Only the popup_close occurred more than 30 minutes before.
	a.Expire(time.Date(2026, 12, 16, 10, 50, 0, 0, time.UTC))

	if got, want := len(a.events), 5; got != want {
		t.Errorf("the aggregation has %d event counts, want %d", got, want)
	}
}
