//go:build integration

package reference

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

var jst = time.FixedZone("JST", 9*60*60)

// now is the time at which the pages are opened. Events that occurred before 10:00 on October 21, 2026 in Japan time are more than 2 months old.
var now = time.Date(2026, 12, 21, 10, 0, 0, 0, jst)

func TestVisitorsHandlerListsOnlyVisitorsWithEventsInThePeriod(t *testing.T) {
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

	body := get(t, handler, "/visitors?from=2026-12-07&to=2026-12-07")

	if got := visitorIDs(body); len(got) != 1 || got[0] != "INSIDE" {
		t.Errorf("listed %v, want [INSIDE]", got)
	}
}

func TestVisitorsHandlerShowsVisitorsInPagesOf100(t *testing.T) {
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

	first := get(t, handler, "/visitors?from=2026-12-07&to=2026-12-07")
	if got := visitorIDs(first); len(got) != 100 || got[0] != "VISITOR000" || got[99] != "VISITOR099" {
		t.Errorf("the first page lists %d visitors from %v, want 100 from VISITOR000 to VISITOR099", len(got), got[:min(len(got), 1)])
	}
	next := regexp.MustCompile(`href="(/visitors\?[^"]+)"`).FindStringSubmatch(first)
	if next == nil {
		t.Fatal("the first page has no link to the next page")
	}

	second := get(t, handler, html.UnescapeString(next[1]))
	if got := visitorIDs(second); len(got) != 1 || got[0] != "VISITOR100" {
		t.Errorf("the second page lists %v, want [VISITOR100]", got)
	}
	if strings.Contains(second, `href="/visitors?`) {
		t.Error("the second page has a link to the next page")
	}
}

func TestEventsHandlerShowsEventsInOccurrenceOrder(t *testing.T) {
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
			wantNames: []string{"page_view", "page_view", "add_to_cart", "page_view"},
		},
		{
			name: "events at the same time are shown in reception order",
			recorded: []recorded{
				{"add_to_cart", time.Date(2026, 12, 7, 10, 0, 0, 0, jst), time.Date(2026, 12, 7, 10, 0, 2, 0, jst)},
				{"page_view", time.Date(2026, 12, 7, 10, 0, 0, 0, jst), time.Date(2026, 12, 7, 10, 0, 1, 0, jst)},
			},
			wantNames: []string{"page_view", "add_to_cart"},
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

			body := get(t, handler, "/visitors/N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ")

			if got := eventNames(body); !slices.Equal(got, tt.wantNames) {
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

	first := get(t, handler, "/visitors/N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ")
	if got := eventNames(first); len(got) != 100 || got[0] != "event_000" || got[99] != "event_099" {
		t.Errorf("the first page shows %d events from %v, want 100 from event_000 to event_099", len(got), got[:min(len(got), 1)])
	}
	next := regexp.MustCompile(`href="(/visitors/[^"]+\?[^"]+)"`).FindStringSubmatch(first)
	if next == nil {
		t.Fatal("the first page has no link to the next page")
	}

	second := get(t, handler, html.UnescapeString(next[1]))
	if got := eventNames(second); !slices.Equal(got, []string{"event_100"}) {
		t.Errorf("the second page shows %v, want [event_100]", got)
	}
	if strings.Contains(second, "href=") {
		t.Error("the second page has a link to the next page")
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

	list := get(t, handler, "/visitors?from=2026-10-21&to=2026-10-21")
	events := get(t, handler, "/visitors/N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ")

	if got := visitorIDs(list); !slices.Equal(got, []string{"N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"}) {
		t.Errorf("listed %v, want [N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ]", got)
	}
	if got := eventNames(events); !slices.Equal(got, []string{"add_to_cart"}) {
		t.Errorf("shown events %v, want [add_to_cart]", got)
	}
}

func TestVisitorsHandlerLinksToEventsOfEachVisitor(t *testing.T) {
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
	list := get(t, handler, "/visitors?from=2026-12-07&to=2026-12-07")
	link := regexp.MustCompile(`href="(/visitors/[^"]+)"`).FindStringSubmatch(list)
	if link == nil {
		t.Fatal("the list has no link to the events of the visitor")
	}

	events := get(t, handler, html.UnescapeString(link[1]))

	if want := "<td>2026-12-07 10:01:15</td><td>add_to_cart</td><td>/items/123</td>"; !strings.Contains(events, want) {
		t.Errorf("the events page does not contain %q:\n%s", want, events)
	}
}

// newHandler records events one by one in a database and returns a handler that shows its pages in Japan time.
func newHandler(t *testing.T, events []collect.Event) http.Handler {
	t.Helper()
	pool := pgtest.NewPool(t)
	recorder := &record.Recorder{Pool: pool}
	for _, month := range []time.Time{time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)} {
		if err := recorder.PrepareEventPartitions(t.Context(), month); err != nil {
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
	mux.HandleFunc("GET /visitors", pages.Visitors)
	mux.HandleFunc("GET /visitors/{id}", pages.Events)
	return mux
}

func get(t *testing.T, handler http.Handler, target string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d", target, rec.Code, http.StatusOK)
	}
	return rec.Body.String()
}

func visitorIDs(body string) []string {
	var ids []string
	for _, m := range regexp.MustCompile(`<li><a href="/visitors/[0-9A-Z]+">([0-9A-Z]+)</a></li>`).FindAllStringSubmatch(body, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

func eventNames(body string) []string {
	var names []string
	for _, m := range regexp.MustCompile(`<tr><td>[^<]*</td><td>([^<]*)</td>`).FindAllStringSubmatch(body, -1) {
		names = append(names, m[1])
	}
	return names
}
