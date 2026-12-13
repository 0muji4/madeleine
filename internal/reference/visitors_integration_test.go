//go:build integration

package reference

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

var jst = time.FixedZone("JST", 9*60*60)

func TestVisitorsHandlerListsOnlyVisitorsWithEventsInThePeriod(t *testing.T) {
	t.Parallel()
	// 2026 年 12 月 7 日は、日本時間では UTC の 12 月 6 日 15 時から 12 月 7 日 15 時までである。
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
	handler := newVisitorsHandler(t, []collect.Event{before, inside, after})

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
	handler := newVisitorsHandler(t, events)

	first := get(t, handler, "/visitors?from=2026-12-07&to=2026-12-07")
	if got := visitorIDs(first); len(got) != 100 || got[0] != "VISITOR000" || got[99] != "VISITOR099" {
		t.Errorf("the first page lists %d visitors from %v, want 100 from VISITOR000 to VISITOR099", len(got), got[:min(len(got), 1)])
	}
	next := regexp.MustCompile(`href="([^"]+)"`).FindStringSubmatch(first)
	if next == nil {
		t.Fatal("the first page has no link to the next page")
	}

	second := get(t, handler, html.UnescapeString(next[1]))
	if got := visitorIDs(second); len(got) != 1 || got[0] != "VISITOR100" {
		t.Errorf("the second page lists %v, want [VISITOR100]", got)
	}
	if strings.Contains(second, "href=") {
		t.Error("the second page has a link to the next page")
	}
}

// newVisitorsHandler は、events を記録したデータベースから、日本時間の日付で一覧を示すハンドラーを返す。
func newVisitorsHandler(t *testing.T, events []collect.Event) http.Handler {
	t.Helper()
	pool := pgtest.NewPool(t)
	recorder := &record.Recorder{Pool: pool}
	if err := recorder.CreateEventPartitions(t.Context(), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if err := recorder.Record(t.Context(), events); err != nil {
		t.Fatal(err)
	}
	return &visitorsHandler{pool: pool, location: jst}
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
	for _, m := range regexp.MustCompile(`<li>([0-9A-Z]+)</li>`).FindAllStringSubmatch(body, -1) {
		ids = append(ids, m[1])
	}
	return ids
}
