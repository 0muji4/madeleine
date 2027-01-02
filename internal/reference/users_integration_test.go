//go:build integration

package reference

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

var jst = time.FixedZone("JST", 9*60*60)

// now is the time of the requests. Events that occurred before 10:00 on October 21, 2026 in Japan time are more than 2 months old.
var now = time.Date(2026, 12, 21, 10, 0, 0, 0, jst)

func TestUsersHandlerListsOnlyUsersWithEventsInThePeriod(t *testing.T) {
	t.Parallel()
	// December 7, 2026 in Japan time runs from 15:00 on December 6 to 15:00 on December 7 in UTC.
	inside := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "INSIDE",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC),
		ReceivedAt: time.Date(2026, 12, 7, 15, 0, 1, 0, time.UTC),
	}
	before := inside
	before.ID = "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"
	before.VisitorID = "BEFORE"
	before.OccurredAt = time.Date(2026, 12, 6, 14, 59, 59, 0, time.UTC)
	after := inside
	after.ID = "c3d9e2f1-6b4a-4e8d-a7c5-9f0b1e2d3c4a"
	after.VisitorID = "AFTER"
	after.OccurredAt = time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	handler := newHandler(t, []collect.Event{before, inside, after})

	got := getUsers(t, handler, "from=2026-12-07&to=2026-12-07")

	want := userList{From: "2026-12-07", To: "2026-12-07", Users: []shownUser{{VisitorID: "INSIDE", Events: 1, LastEventAt: "2026-12-07 00:00:00"}}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GET /api/users mismatch (-want +got):\n%s", diff)
	}
}

func TestUsersHandlerListsUsersOfTheLast7DaysByDefault(t *testing.T) {
	t.Parallel()
	first := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "FIRST",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 12, 15, 0, 0, 0, 0, jst),
		ReceivedAt: time.Date(2026, 12, 15, 0, 0, 1, 0, jst),
	}
	before := first
	before.ID = "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"
	before.VisitorID = "BEFORE"
	before.OccurredAt = time.Date(2026, 12, 14, 23, 59, 59, 0, jst)
	middle := first
	middle.ID = "c3d9e2f1-6b4a-4e8d-a7c5-9f0b1e2d3c4a"
	middle.OccurredAt = time.Date(2026, 12, 18, 12, 30, 0, 0, jst)
	latest := first
	latest.ID = "5a7b9c1d-2e4f-4a6b-8c0d-1e3f5a7b9c2d"
	latest.VisitorID = "LATEST"
	latest.OccurredAt = now
	handler := newHandler(t, []collect.Event{before, middle, first, latest})

	got := getUsers(t, handler, "")

	want := userList{From: "2026-12-15", To: "2026-12-21", Users: []shownUser{
		{VisitorID: "FIRST", Events: 2, LastEventAt: "2026-12-18 12:30:00"},
		{VisitorID: "LATEST", Events: 1, LastEventAt: "2026-12-21 10:00:00"},
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GET /api/users mismatch (-want +got):\n%s", diff)
	}
}

func TestUsersHandlerShowsUsersInPagesOf100(t *testing.T) {
	t.Parallel()
	var events []collect.Event
	for i := range 101 {
		events = append(events, collect.Event{
			ID:         fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			VisitorID:  fmt.Sprintf("VISITOR%03d", i),
			Name:       "page_view",
			Params:     map[string]any{},
			URL:        "/items/123",
			OccurredAt: time.Date(2026, 12, 7, 0, 0, 0, 0, jst),
			ReceivedAt: time.Date(2026, 12, 7, 0, 0, 1, 0, jst),
		})
	}
	handler := newHandler(t, events)

	first := getUsers(t, handler, "from=2026-12-07&to=2026-12-07")
	if got := first.Users; len(got) != 100 || got[0].VisitorID != "VISITOR000" || got[99].VisitorID != "VISITOR099" {
		t.Errorf("the first page lists %d users from %v, want 100 from VISITOR000 to VISITOR099", len(got), got[:min(len(got), 1)])
	}

	second := getUsers(t, handler, first.Next)
	want := userList{From: "2026-12-07", To: "2026-12-07", Users: []shownUser{{VisitorID: "VISITOR100", Events: 1, LastEventAt: "2026-12-07 00:00:00"}}}
	if diff := cmp.Diff(want, second); diff != "" {
		t.Errorf("the second page mismatch (-want +got):\n%s", diff)
	}
}

func TestEventsHandlerShowsNewestEventsFirst(t *testing.T) {
	type recorded struct {
		name                   string
		occurredAt, receivedAt time.Time
	}
	tests := []struct {
		name string
		// recorded is the events in the order in which they are recorded.
		recorded  []recorded
		wantNames []string
	}{
		{
			name: "resent event is shown at its occurrence",
			recorded: []recorded{
				{"page_view", time.Date(2026, 12, 7, 10, 0, 0, 0, jst), time.Date(2026, 12, 7, 10, 0, 1, 0, jst)},
				{"page_view", time.Date(2026, 12, 7, 10, 0, 42, 0, jst), time.Date(2026, 12, 7, 10, 0, 43, 0, jst)},
				{"page_view", time.Date(2026, 12, 7, 10, 3, 50, 0, jst), time.Date(2026, 12, 7, 10, 3, 51, 0, jst)},
				{"add_to_cart", time.Date(2026, 12, 7, 10, 1, 15, 0, jst), time.Date(2026, 12, 7, 10, 4, 30, 0, jst)},
			},
			wantNames: []string{"page_view", "add_to_cart", "page_view", "page_view"},
		},
		{
			name: "event received last is first among events at the same time",
			recorded: []recorded{
				{"add_to_cart", time.Date(2026, 12, 7, 10, 0, 0, 0, jst), time.Date(2026, 12, 7, 10, 0, 2, 0, jst)},
				{"page_view", time.Date(2026, 12, 7, 10, 0, 0, 0, jst), time.Date(2026, 12, 7, 10, 0, 1, 0, jst)},
			},
			wantNames: []string{"add_to_cart", "page_view"},
		},
		{
			name: "event of a clock that is ahead is shown",
			recorded: []recorded{
				{"page_view", now.Add(-time.Second), now.Add(-time.Second)},
				{"add_to_cart", now.Add(collect.MaxAhead - time.Second), now.Add(-time.Second)},
			},
			wantNames: []string{"add_to_cart", "page_view"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var events []collect.Event
			for i, r := range tt.recorded {
				events = append(events, collect.Event{
					ID:         fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
					VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
					Name:       r.name,
					Params:     map[string]any{},
					URL:        "/items/123",
					OccurredAt: r.occurredAt,
					ReceivedAt: r.receivedAt,
				})
			}
			handler := newHandler(t, events)

			list := getEvents(t, handler, "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", "")

			if got := eventNames(list); !slices.Equal(got, tt.wantNames) {
				t.Errorf("shown events %v, want %v", got, tt.wantNames)
			}
		})
	}
}

func TestEventsHandlerShowsEventsInPagesOf100(t *testing.T) {
	t.Parallel()
	// Check that no event is repeated or missing between pages even when all occurrence and reception times are the same.
	var events []collect.Event
	for i := range 101 {
		events = append(events, collect.Event{
			ID:         fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
			Name:       fmt.Sprintf("event_%03d", i),
			Params:     map[string]any{},
			URL:        "/items/123",
			OccurredAt: time.Date(2026, 12, 7, 10, 0, 0, 0, jst),
			ReceivedAt: time.Date(2026, 12, 7, 10, 0, 1, 0, jst),
		})
	}
	handler := newHandler(t, events)

	first := getEvents(t, handler, "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", "")
	if got := eventNames(first); len(got) != 100 || got[0] != "event_100" || got[99] != "event_001" {
		t.Errorf("the first page shows %d events from %v, want 100 from event_100 to event_001", len(got), got[:min(len(got), 1)])
	}

	second := getEvents(t, handler, "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", first.Next)
	if got := eventNames(second); !slices.Equal(got, []string{"event_000"}) {
		t.Errorf("the second page shows %v, want [event_000]", got)
	}
	if second.Next != "" {
		t.Errorf("the second page has the next page %q, want none", second.Next)
	}
}

func TestPagesShowOnlyEventsWithin2Months(t *testing.T) {
	t.Parallel()
	old := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 10, 21, 9, 59, 59, 0, jst),
		ReceivedAt: time.Date(2026, 10, 21, 10, 0, 0, 0, jst),
	}
	recent := old
	recent.ID = "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"
	recent.Name = "add_to_cart"
	recent.OccurredAt = time.Date(2026, 10, 21, 10, 0, 0, 0, jst)
	oldOnly := old
	oldOnly.ID = "c3d9e2f1-6b4a-4e8d-a7c5-9f0b1e2d3c4a"
	oldOnly.VisitorID = "A2B3C4D5E6F7G8H9J0K1L2M3N4"
	handler := newHandler(t, []collect.Event{old, recent, oldOnly})

	list := getUsers(t, handler, "from=2026-10-21&to=2026-10-21")
	events := getEvents(t, handler, "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", "")

	want := []shownUser{{VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Events: 1, LastEventAt: "2026-10-21 10:00:00"}}
	if diff := cmp.Diff(want, list.Users); diff != "" {
		t.Errorf("users mismatch (-want +got):\n%s", diff)
	}
	if got := eventNames(events); !slices.Equal(got, []string{"add_to_cart"}) {
		t.Errorf("shown events %v, want [add_to_cart]", got)
	}
}

func TestEventsHandlerShowsTheValuesOfAnEvent(t *testing.T) {
	t.Parallel()
	handler := newHandler(t, []collect.Event{{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "add_to_cart",
		Params:     map[string]any{"item_id": "123"},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 12, 7, 10, 1, 15, 0, jst),
		ReceivedAt: time.Date(2026, 12, 7, 10, 4, 30, 0, jst),
	}})
	want := eventList{Events: []shownEvent{{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "add_to_cart",
		URL:        "/items/123",
		Params:     `{"item_id": "123"}`,
		OccurredAt: "2026-12-07 10:01:15",
		ReceivedAt: "2026-12-07 10:04:30",
	}}}

	got := getEvents(t, handler, "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", "")

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GET /api/users/visitors/{id} mismatch (-want +got):\n%s", diff)
	}
}

// familyEvents are the events of the example in Table 3 of the PRD on linking user IDs.
func familyEvents() []collect.Event {
	var events []collect.Event
	for i, e := range []struct {
		visitorID, userID, name string
		occurredAt              time.Time
	}{
		{"v-7f3a", "u-1001", "add_to_cart", time.Date(2026, 12, 19, 15, 0, 0, 0, jst)},
		{"v-5e21", "", "page_view", time.Date(2026, 12, 20, 10, 0, 0, 0, jst)},
		{"v-5e21", "u-1001", "login", time.Date(2026, 12, 20, 10, 2, 0, 0, jst)},
		{"v-7f3a", "u-1001", "purchase", time.Date(2026, 12, 20, 20, 0, 0, 0, jst)},
		{"v-7f3a", "", "search", time.Date(2026, 12, 21, 9, 0, 0, 0, jst)},
	} {
		events = append(events, collect.Event{
			ID:         fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			VisitorID:  e.visitorID,
			UserID:     e.userID,
			Name:       e.name,
			Params:     map[string]any{},
			URL:        "/items/123",
			OccurredAt: e.occurredAt,
			ReceivedAt: e.occurredAt.Add(time.Second),
		})
	}
	return events
}

func TestUsersHandlerShowsEachUserOfAVisitorID(t *testing.T) {
	t.Parallel()
	handler := newHandler(t, familyEvents())

	got := getUsers(t, handler, "from=2026-12-19&to=2026-12-21").Users

	want := []shownUser{
		{VisitorID: "v-5e21", UserID: "u-1001", Events: 2, LastEventAt: "2026-12-20 10:02:00"},
		{VisitorID: "v-7f3a", UserID: "u-1001", Events: 2, LastEventAt: "2026-12-20 20:00:00"},
		{VisitorID: "v-7f3a", Events: 1, LastEventAt: "2026-12-21 09:00:00"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GET /api/users mismatch (-want +got):\n%s", diff)
	}
}

func TestUsersHandlerShowsAllUsersOfAVisitorIDOnOnePage(t *testing.T) {
	t.Parallel()
	var events []collect.Event
	for i := range 102 {
		events = append(events, collect.Event{
			ID:         fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			VisitorID:  fmt.Sprintf("VISITOR%03d", min(i, 99)),
			Name:       "page_view",
			Params:     map[string]any{},
			URL:        "/items/123",
			OccurredAt: time.Date(2026, 12, 7, 10, i%60, 0, 0, jst),
			ReceivedAt: time.Date(2026, 12, 7, 12, 0, 0, 0, jst),
		})
	}
	events[99].UserID, events[100].UserID = "MEMBER1", "MEMBER2"
	handler := newHandler(t, events)

	list := getUsers(t, handler, "from=2026-12-07&to=2026-12-07")

	if got := list.Users; len(got) != 102 || got[99].UserID != "MEMBER1" || got[100].UserID != "MEMBER2" || got[101].UserID != "" || list.Next != "" {
		t.Errorf("the page lists %d users and has the next page %q, want 102 and none: %v", len(got), list.Next, got)
	}
}

func TestEventsHandlersShowEventsOfTheUserOrTheVisitor(t *testing.T) {
	t.Parallel()
	handler := newHandler(t, familyEvents())
	tests := []struct {
		name, target string
		want         []shownEvent
	}{
		{
			name:   "user ID",
			target: "/api/users/u-1001",
			want: []shownEvent{
				{VisitorID: "v-7f3a", UserID: "u-1001", Name: "purchase"},
				{VisitorID: "v-5e21", UserID: "u-1001", Name: "login"},
				{VisitorID: "v-5e21", UserID: "u-1001", Name: "page_view"},
				{VisitorID: "v-7f3a", UserID: "u-1001", Name: "add_to_cart"},
			},
		},
		{
			name:   "visitor ID of a shared PC",
			target: "/api/users/visitors/v-7f3a",
			want: []shownEvent{
				{VisitorID: "v-7f3a", Name: "search"},
				{VisitorID: "v-7f3a", UserID: "u-1001", Name: "purchase"},
				{VisitorID: "v-7f3a", UserID: "u-1001", Name: "add_to_cart"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got eventList
			get(t, handler, tt.target, &got)

			if diff := cmp.Diff(tt.want, got.Events, cmpopts.IgnoreFields(shownEvent{}, "ID", "URL", "Params", "OccurredAt", "ReceivedAt")); diff != "" {
				t.Errorf("GET %s mismatch (-want +got):\n%s", tt.target, diff)
			}
		})
	}
}

func TestEventsHandlerShowsEventsOfSeveralPeriodsInPages(t *testing.T) {
	t.Parallel()
	var events []collect.Event
	for i := range 101 {
		occurredAt := time.Date(2026, 12, 7, 10, i, 0, 0, jst)
		events = append(events, collect.Event{
			ID:         fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			VisitorID:  fmt.Sprintf("VISITOR%d", i%3),
			UserID:     "MEMBER",
			Name:       fmt.Sprintf("event_%03d", i),
			Params:     map[string]any{},
			URL:        "/items/123",
			OccurredAt: occurredAt,
			ReceivedAt: occurredAt,
		})
	}
	handler := newHandler(t, events)

	var first, second eventList
	get(t, handler, "/api/users/MEMBER", &first)
	get(t, handler, "/api/users/MEMBER?"+first.Next, &second)

	got := append(eventNames(first), eventNames(second)...)
	slices.Reverse(got)
	if len(first.Events) != 100 || len(got) != 101 || !slices.IsSorted(got) {
		t.Errorf("the pages show %d and %d events, want 100 and 1 from the newest; from the oldest they are %v", len(first.Events), len(second.Events), got)
	}
}

func TestUsersHandlerListsOnlyUsersWithTheID(t *testing.T) {
	t.Parallel()
	handler := newHandler(t, familyEvents())
	phone := shownUser{VisitorID: "v-5e21", UserID: "u-1001", Events: 2, LastEventAt: "2026-12-20 10:02:00"}
	pc := shownUser{VisitorID: "v-7f3a", UserID: "u-1001", Events: 2, LastEventAt: "2026-12-20 20:00:00"}
	family := shownUser{VisitorID: "v-7f3a", Events: 1, LastEventAt: "2026-12-21 09:00:00"}
	tests := []struct {
		name, query string
		want        []shownUser
	}{
		{name: "empty IDs", query: "from=2026-12-19&to=2026-12-21&visitor_id=&user_id=", want: []shownUser{phone, pc, family}},
		{name: "visitor ID", query: "from=2026-12-19&to=2026-12-21&visitor_id=v-7f3a", want: []shownUser{pc, family}},
		{name: "user ID", query: "from=2026-12-19&to=2026-12-21&user_id=u-1001", want: []shownUser{phone, pc}},
		{name: "both IDs", query: "from=2026-12-19&to=2026-12-21&visitor_id=v-7f3a&user_id=u-1001", want: []shownUser{pc}},
		{name: "IDs with spaces around them", query: "from=2026-12-19&to=2026-12-21&visitor_id=+v-7f3a+&user_id=+u-1001+", want: []shownUser{pc}},
		{name: "user ID in the default period", query: "user_id=u-1001", want: []shownUser{phone, pc}},
		// Only the family member used v-7f3a on this day.
		{name: "no events of the user in the period", query: "from=2026-12-21&to=2026-12-21&user_id=u-1001", want: []shownUser{}},
		{name: "no events of the visitor in the period", query: "from=2026-12-21&to=2026-12-21&visitor_id=v-5e21", want: []shownUser{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := getUsers(t, handler, tt.query).Users

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("GET /api/users?%s mismatch (-want +got):\n%s", tt.query, diff)
			}
		})
	}
}

func TestUsersHandlerKeepsTheUserIDBetweenPages(t *testing.T) {
	t.Parallel()
	var events []collect.Event
	for i := range 103 {
		events = append(events, collect.Event{
			ID:         fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			VisitorID:  fmt.Sprintf("VISITOR%03d", i%102),
			UserID:     "MEMBER",
			Name:       "page_view",
			Params:     map[string]any{},
			URL:        "/items/123",
			OccurredAt: time.Date(2026, 12, 7, 10, 0, i, 0, jst),
			ReceivedAt: time.Date(2026, 12, 7, 10, 0, i, 0, jst),
		})
	}
	// In the period, only another user used VISITOR000.
	events[102].UserID = "OTHER"
	events[0].OccurredAt = time.Date(2026, 12, 1, 10, 0, 0, 0, jst)
	events[0].ReceivedAt = events[0].OccurredAt
	handler := newHandler(t, events)

	first := getUsers(t, handler, "from=2026-12-07&to=2026-12-07&user_id=MEMBER")
	second := getUsers(t, handler, first.Next)

	if len(first.Users) != 100 || first.Users[0].VisitorID != "VISITOR001" {
		t.Errorf("the first page lists %d users from %v, want 100 from VISITOR001", len(first.Users), first.Users[:min(len(first.Users), 1)])
	}
	if got := second.Users; len(got) != 1 || got[0].VisitorID != "VISITOR101" || second.Next != "" {
		t.Errorf("the second page lists %v and has the next page %q, want only VISITOR101 and none", got, second.Next)
	}
}

func TestUsersHandlerRejectsUnknownIDs(t *testing.T) {
	t.Parallel()
	handler := newHandler(t, familyEvents())
	for query, wantField := range map[string]string{
		"visitor_id=v-0000":                "visitor_id",
		"user_id=u-1002":                   "user_id",
		"visitor_id=v-7f3a&user_id=u-1002": "user_id",
	} {
		t.Run(query, func(t *testing.T) {
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/users?"+query, nil))

			var got struct{ Field string }
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decoding the response %q: %v", rec.Body, err)
			}
			if rec.Code != http.StatusBadRequest || got.Field != wantField {
				t.Errorf("GET /api/users?%s: status = %d, field = %q, want %d and %q", query, rec.Code, got.Field, http.StatusBadRequest, wantField)
			}
		})
	}
}

func TestEventsHandlerShowsUsersWithoutRecentEvents(t *testing.T) {
	t.Parallel()
	occurredAt := time.Date(2026, 10, 20, 10, 0, 0, 0, jst)
	handler := newHandler(t, []collect.Event{{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "v-7f3a",
		UserID:     "u-1001",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: occurredAt,
		ReceivedAt: occurredAt,
	}})

	var got eventList
	get(t, handler, "/api/users/u-1001", &got)

	if diff := cmp.Diff(eventList{Events: []shownEvent{}}, got); diff != "" {
		t.Errorf("GET /api/users/u-1001 mismatch (-want +got):\n%s", diff)
	}
}

// newHandler records events one by one in a database and returns a handler that returns them in Japan time.
func newHandler(t *testing.T, events []collect.Event) http.Handler {
	t.Helper()
	pool := pgtest.NewPool(t)
	recorder := &record.Recorder{Pool: pool}
	for _, month := range []time.Time{time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)} {
		if err := recorder.CreateEventPartitions(t.Context(), month); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range events {
		if err := recorder.Record(t.Context(), []collect.Event{e}); err != nil {
			t.Fatal(err)
		}
	}
	pages := NewPages(pool, jst)
	pages.now = func() time.Time { return now }
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/users", pages.Users)
	mux.HandleFunc("GET /api/users/{id}", pages.UserEvents)
	mux.HandleFunc("GET /api/users/visitors/{id}", pages.VisitorEvents)
	return mux
}

// get requests target and decodes the response into v.
func get(t *testing.T, handler http.Handler, target string, v any) {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d", target, rec.Code, http.StatusOK)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("GET %s: decoding %q: %v", target, rec.Body, err)
	}
}

func getUsers(t *testing.T, handler http.Handler, query string) userList {
	t.Helper()
	var list userList
	get(t, handler, "/api/users?"+query, &list)
	return list
}

func getEvents(t *testing.T, handler http.Handler, visitorID, query string) eventList {
	t.Helper()
	var list eventList
	get(t, handler, "/api/users/visitors/"+visitorID+"?"+query, &list)
	return list
}

func eventNames(list eventList) []string {
	var names []string
	for _, e := range list.Events {
		names = append(names, e.Name)
	}
	return names
}
