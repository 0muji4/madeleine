package record

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/0muji4/madeleine/internal/collect"
)

func TestSplitStartsPeriodsAtLogoutsAndSwitches(t *testing.T) {
	const (
		member = "3f8c2a91-6d4e-4b7a-9e15-0c2d8f6a1b74"
		other  = "b27e5d40-9a1c-4f63-8d2e-71c4a5f0e9b3"
	)
	tests := []struct {
		name   string
		latest period
		events []collect.Event
		want   []period
	}{
		{
			name:   "login",
			latest: period{},
			events: []collect.Event{
				{ID: "db5b5fab-8f4d-4e27-9da1-494c73cf256d", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 0, 1, 0, time.UTC)},
				{ID: "73ab4876-7734-47c1-87fd-e805ec99108d", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: map[string]any{"item_id": "123"}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 2, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 2, 1, 0, time.UTC), UserID: member},
			},
			want: []period{{userID: member}},
		},
		{
			name:   "logout",
			latest: period{userID: member},
			events: []collect.Event{
				{ID: "309d6b79-965e-4a32-9ae4-45508201e2bd", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 0, 1, 0, time.UTC), UserID: member},
				{ID: "79cb9e86-830c-41c2-8dcc-69292f45e678", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 2, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 2, 1, 0, time.UTC)},
			},
			want: []period{{userID: member}, {startedAt: time.Date(2026, 12, 21, 10, 2, 0, 0, time.UTC)}},
		},
		{
			name:   "login with another user ID",
			latest: period{userID: member},
			events: []collect.Event{
				{ID: "2fa91425-cb00-4853-9d2c-67eda13ffe79", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 1, 1, 0, time.UTC), UserID: other},
			},
			want: []period{{userID: member}, {startedAt: time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC), userID: other}},
		},
		{
			name:   "logout and login with another user ID",
			latest: period{userID: member},
			events: []collect.Event{
				{ID: "244caf9c-4dab-4481-b253-edc618187993", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 1, 1, 0, time.UTC)},
				{ID: "e3eff9c0-cf44-4d3f-89e7-d15f17362f25", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: map[string]any{"item_id": "123"}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 2, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 2, 1, 0, time.UTC)},
				{ID: "986e86cb-0ab8-4b67-a26b-7f62b1852f27", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 3, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 3, 1, 0, time.UTC), UserID: other},
			},
			want: []period{{userID: member}, {startedAt: time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC), userID: other}},
		},
		{
			name:   "events in a different order",
			latest: period{userID: member},
			events: []collect.Event{
				{ID: "73f778aa-f6fa-4db8-a56a-bd72fb710734", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 2, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 2, 1, 0, time.UTC)},
				{ID: "a66b0d38-9d95-447e-bd29-9753a7677796", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 1, 1, 0, time.UTC), UserID: member},
			},
			want: []period{{userID: member}, {startedAt: time.Date(2026, 12, 21, 10, 2, 0, 0, time.UTC)}},
		},
		{
			name:   "an event of an ended period",
			latest: period{startedAt: time.Date(2026, 12, 21, 10, 5, 0, 0, time.UTC)},
			events: []collect.Event{
				{ID: "d4ea65d0-03d7-4684-9f85-58a628518867", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 3, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 3, 1, 0, time.UTC), UserID: member},
			},
			want: []period{{startedAt: time.Date(2026, 12, 21, 10, 5, 0, 0, time.UTC)}},
		},
		{
			name:   "two user IDs at the same time",
			latest: period{userID: member},
			events: []collect.Event{
				{ID: "09208a65-0f3e-4dd3-902b-938b8743feb6", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "page_view", Params: map[string]any{}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 1, 1, 0, time.UTC), UserID: other},
				{ID: "99809225-3def-4a38-a12b-2b8f30b17d0b", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: map[string]any{"item_id": "123"}, URL: "https://www.example.com/items/123", OccurredAt: time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC), ReceivedAt: time.Date(2026, 12, 21, 10, 1, 1, 0, time.UTC), UserID: member},
			},
			want: []period{{userID: member}, {startedAt: time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC), userID: member}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := split(tt.latest, tt.events)

			if diff := cmp.Diff(tt.want, got, cmp.AllowUnexported(period{})); diff != "" {
				t.Errorf("split() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
