package live

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestNewView(t *testing.T) {
	// The numbers of users are 0 in the minutes that usersPerMinute leaves out.
	usersPerMinute := func(users map[string]int) []minuteUsers {
		var minutes []minuteUsers
		for i := range windowMinutes {
			minute := time.Date(2026, 12, 16, 10, 1+i, 0, 0, time.UTC).Format("15:04")
			minutes = append(minutes, minuteUsers{Minute: minute, Users: users[minute]})
		}
		return minutes
	}
	tests := []struct {
		name      string
		snapshot  Snapshot
		headlines map[string]string
		want      view
	}{
		{
			name:     "four visitors",
			snapshot: exampleSnapshot,
			want: view{
				At:             "10:30:00",
				ActiveUsers:    3,
				UsersPerMinute: usersPerMinute(map[string]int{"10:02": 1, "10:03": 1, "10:05": 1, "10:20": 1, "10:21": 1, "10:28": 1, "10:29": 1}),
				Pages:          []count{{"/items/456", 2}, {"/cart", 1}},
				Events:         []count{{"page_view", 5}, {"add_to_cart", 2}},
				Popups:         []popupRow{},
			},
		},
		{
			name: "pages of the same count",
			snapshot: Snapshot{
				ActiveUsers:    5,
				FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				UsersPerMinute: [windowMinutes]int{0: 4, 29: 1},
				Pages:          map[string]int{"/": 3, "/items/123": 1, "/cart": 1},
				Events:         map[string]int{"page_view": 6},
			},
			want: view{
				At:             "10:30:00",
				ActiveUsers:    5,
				UsersPerMinute: usersPerMinute(map[string]int{"10:01": 4, "10:30": 1}),
				Pages:          []count{{"/", 3}, {"/cart", 1}, {"/items/123", 1}},
				Events:         []count{{"page_view", 6}},
				Popups:         []popupRow{},
			},
		},
		{
			name: "popups with different and equal displays, and an ID that no popup has",
			snapshot: Snapshot{
				ActiveUsers: 5,
				FirstMinute: time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				Events:      map[string]int{"popup_impression": 6, "popup_click": 2, "popup_close": 3},
				Popups: map[string]PopupCounts{
					saleID:                                 {Displays: 1, Clicks: 1},
					couponID:                               {Displays: 3, Clicks: 1, Closes: 2},
					"c61e8f05-2d9b-4a73-9f40-8b5d1e7a3c26": {Displays: 1, Closes: 1},
					"unknown":                              {Displays: 1},
				},
			},
			headlines: map[string]string{
				saleID:                                 "Year-end sale now on",
				couponID:                               "10% off your cart",
				"c61e8f05-2d9b-4a73-9f40-8b5d1e7a3c26": "Free shipping",
			},
			want: view{
				At:             "10:30:00",
				ActiveUsers:    5,
				UsersPerMinute: usersPerMinute(nil),
				Pages:          []count{},
				Events:         []count{{"popup_impression", 6}, {"popup_close", 3}, {"popup_click", 2}},
				Popups: []popupRow{
					{couponID, "10% off your cart", PopupCounts{Displays: 3, Clicks: 1, Closes: 2}},
					{"c61e8f05-2d9b-4a73-9f40-8b5d1e7a3c26", "Free shipping", PopupCounts{Displays: 1, Closes: 1}},
					{saleID, "Year-end sale now on", PopupCounts{Displays: 1, Clicks: 1}},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newView(tt.snapshot, tt.headlines, exampleNow)

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("newView() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
