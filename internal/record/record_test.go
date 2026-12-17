//go:build integration

package record

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestRecorderRecordsEvents(t *testing.T) {
	t.Parallel()
	recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	receivedAt := time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC)
	events := []collect.Event{
		{
			ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
			VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
			Name:       "page_view",
			Params:     map[string]any{},
			URL:        "/items/123",
			OccurredAt: time.Date(2026, 12, 13, 10, 1, 10, 0, time.UTC),
			ReceivedAt: receivedAt,
		},
		{
			ID:         "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b",
			VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
			Name:       "add_to_cart",
			Params:     map[string]any{"item_id": "123", "price": int64(2980), "gift": true},
			URL:        "/items/123",
			OccurredAt: time.Date(2026, 12, 13, 10, 1, 15, 0, time.UTC),
			ReceivedAt: receivedAt,
		},
		{
			ID:         "c3a9e1f7-5b2d-4e8a-a6f0-9d4b7c1e2a38",
			VisitorID:  "QH4X7KD2MZB6JW3RNT5YPVLC2E",
			Name:       "screen_view",
			Params:     map[string]any{},
			ScreenName: "HomeViewController",
			OccurredAt: time.Date(2026, 12, 13, 10, 1, 20, 0, time.UTC),
			ReceivedAt: receivedAt,
		},
	}

	if err := recorder.Record(t.Context(), events); err != nil {
		t.Fatal(err)
	}

	// Recorder records user IDs in user_periods, not in events, and does not record the platform.
	rows, err := recorder.Pool.Query(t.Context(), `
		SELECT event_id::text, visitor_id, name, params, url, screen_name, 0 AS platform, occurred_at, received_at, '' AS user_id
		FROM events ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[collect.Event])
	if err != nil {
		t.Fatal(err)
	}
	// Numbers read from jsonb become float64.
	events[1].Params["price"] = float64(2980)
	if diff := cmp.Diff(events, got); diff != "" {
		t.Errorf("recorded events mismatch (-want +got):\n%s", diff)
	}
}

func TestRecorderRecordsNoEventsWhenOneFails(t *testing.T) {
	t.Parallel()
	recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	event := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 12, 13, 10, 1, 10, 0, time.UTC),
		ReceivedAt: time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC),
	}
	// PostgreSQL text cannot store strings that contain NUL.
	broken := event
	broken.ID = "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"
	broken.Name = "add\x00to_cart"

	if err := recorder.Record(t.Context(), []collect.Event{event, broken}); err == nil {
		t.Fatal("Record() succeeded, want an error")
	}

	var events, ids int
	if err := recorder.Pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM events), (SELECT count(*) FROM recent_event_ids)").Scan(&events, &ids); err != nil {
		t.Fatal(err)
	}
	if events != 0 {
		t.Errorf("recorded %d events, want none", events)
	}
	// If only the event IDs remained, a retried event would be dropped as the same event and never recorded.
	if ids != 0 {
		t.Errorf("kept %d event IDs, want none", ids)
	}
}

func TestRecorderRecordsEachEventOnce(t *testing.T) {
	event := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 12, 13, 10, 1, 10, 0, time.UTC),
		ReceivedAt: time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC),
	}
	resent := event
	resent.ReceivedAt = time.Date(2026, 12, 13, 10, 6, 0, 0, time.UTC)

	tests := []struct {
		name     string
		requests [][]collect.Event
	}{
		{name: "resent in another request", requests: [][]collect.Event{{event}, {resent}}},
		{name: "twice in one request", requests: [][]collect.Event{{event, event}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))

			for _, events := range tt.requests {
				if err := recorder.Record(t.Context(), events); err != nil {
					t.Fatal(err)
				}
			}

			var count int
			if err := recorder.Pool.QueryRow(t.Context(), "SELECT count(*) FROM events").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 1 {
				t.Errorf("recorded %d events, want 1", count)
			}
		})
	}
}

func TestRecorderPassesNewlyRecordedEventsToRecorded(t *testing.T) {
	event := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "https://www.example.com/items/123",
		OccurredAt: time.Date(2026, 12, 13, 10, 1, 10, 0, time.UTC),
		ReceivedAt: time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC),
	}
	resent := event
	resent.ReceivedAt = time.Date(2026, 12, 13, 10, 6, 0, 0, time.UTC)
	other := collect.Event{
		ID:         "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "add_to_cart",
		Params:     map[string]any{"item_id": "123"},
		URL:        "https://www.example.com/items/123",
		OccurredAt: time.Date(2026, 12, 13, 10, 1, 15, 0, time.UTC),
		ReceivedAt: time.Date(2026, 12, 13, 10, 6, 0, 0, time.UTC),
	}
	sameID := other
	sameID.Name = "view_item"

	tests := []struct {
		name     string
		requests [][]collect.Event
		// want is the events that Recorded receives for each request.
		want [][]collect.Event
	}{
		{
			name:     "resent with a new event",
			requests: [][]collect.Event{{event}, {resent, other}},
			want:     [][]collect.Event{{event}, {other}},
		},
		{
			name:     "twice in one request",
			requests: [][]collect.Event{{other, sameID}},
			want:     [][]collect.Event{{other}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
			var got [][]collect.Event
			recorder.Recorded = func(events []collect.Event) { got = append(got, events) }

			for _, events := range tt.requests {
				if err := recorder.Record(t.Context(), events); err != nil {
					t.Fatal(err)
				}
			}

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("events passed to Recorded mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRecorderRecordsFirstOfEventsWithSameIDInOneRequest(t *testing.T) {
	t.Parallel()
	recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	ids := []string{"1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90", "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"}
	// Interleave 8 events with 2 event IDs, so that sorting makes PostgreSQL change the input order.
	var events []collect.Event
	for i := range 8 {
		events = append(events, collect.Event{
			ID:         ids[i%2],
			VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
			Name:       fmt.Sprintf("event_%d", i),
			Params:     map[string]any{},
			URL:        "/items/123",
			OccurredAt: time.Date(2026, 12, 13, 10, 1, i, 0, time.UTC),
			ReceivedAt: time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC),
		})
	}

	if err := recorder.Record(t.Context(), events); err != nil {
		t.Fatal(err)
	}

	rows, err := recorder.Pool.Query(t.Context(), "SELECT name FROM events ORDER BY event_id")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"event_0", "event_1"}; !slices.Equal(got, want) {
		t.Errorf("recorded event names %v, want %v", got, want)
	}
}

func TestRecorderDeletesExpiredEventIDs(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 10, 20, 0, 0, time.UTC)
	recorder := newRecorder(t, now)
	expired := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 12, 13, 10, 4, 50, 0, time.UTC),
		ReceivedAt: now.Add(-15*time.Minute - time.Second),
	}
	kept := expired
	kept.ID = "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"
	kept.ReceivedAt = now.Add(-15 * time.Minute)
	if err := recorder.Record(t.Context(), []collect.Event{expired, kept}); err != nil {
		t.Fatal(err)
	}

	if err := recorder.DeleteExpiredEventIDs(t.Context(), now); err != nil {
		t.Fatal(err)
	}

	rows, err := recorder.Pool.Query(t.Context(), "SELECT event_id::text FROM recent_event_ids")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{kept.ID}; !slices.Equal(got, want) {
		t.Errorf("kept event IDs %v, want %v", got, want)
	}
}

func TestRecorderRecordsEventsInPartitionsOfTheirMonths(t *testing.T) {
	t.Parallel()
	// It is January 2027 in Japan time but December 2026 in UTC.
	recorder := newRecorder(t, time.Date(2027, 1, 1, 8, 0, 0, 0, time.FixedZone("JST", 9*60*60)))
	december := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC),
		ReceivedAt: time.Date(2027, 1, 1, 0, 0, 1, 0, time.UTC),
	}
	january := december
	january.ID = "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"
	january.OccurredAt = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := recorder.Record(t.Context(), []collect.Event{december, january}); err != nil {
		t.Fatal(err)
	}

	rows, err := recorder.Pool.Query(t.Context(), "SELECT tableoid::regclass::text FROM events ORDER BY occurred_at")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"events_2026_12", "events_2027_01"}; !slices.Equal(got, want) {
		t.Errorf("recorded events in %v, want %v", got, want)
	}
}

func TestCreateEventPartitionsSucceedsWhenPartitionsExist(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	recorder := newRecorder(t, now)

	if err := recorder.CreateEventPartitions(t.Context(), now); err != nil {
		t.Fatal(err)
	}
}

// newRecorder creates partitions for the month of now and the next month in the test database, and returns a Recorder that records in that database.
func newRecorder(t *testing.T, now time.Time) *Recorder {
	t.Helper()
	recorder := &Recorder{Pool: pgtest.NewPool(t)}
	if err := recorder.CreateEventPartitions(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	return recorder
}

func TestRecorderRecordsALateEventOnce(t *testing.T) {
	// The app's SDK sent the event, but the response did not reach it, so it resends the event later.
	occurredAt := time.Date(2026, 12, 13, 10, 1, 10, 0, time.UTC)
	event := collect.Event{
		ID:         "c3a9e1f7-5b2d-4e8a-a6f0-9d4b7c1e2a38",
		VisitorID:  "QH4X7KD2MZB6JW3RNT5YPVLC2E",
		Name:       "add_to_cart",
		Params:     map[string]any{"item_id": "123"},
		ScreenName: "ItemViewController",
		OccurredAt: occurredAt,
	}

	tests := []struct {
		name      string
		arrivals  []time.Time
		wantCount int
	}{
		{
			name:      "first copy at once, second copy 3 hours later",
			arrivals:  []time.Time{occurredAt.Add(time.Second), occurredAt.Add(3 * time.Hour)},
			wantCount: 1,
		},
		{
			name:      "first copy 2 hours later, second copy 72 hours later",
			arrivals:  []time.Time{occurredAt.Add(2 * time.Hour), occurredAt.Add(72 * time.Hour)},
			wantCount: 1,
		},
		{
			name:      "only copy 72 hours later",
			arrivals:  []time.Time{occurredAt.Add(72 * time.Hour)},
			wantCount: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			recorder := newRecorder(t, occurredAt)

			for _, receivedAt := range tt.arrivals {
				// The delivery server deletes the expired event IDs every minute.
				if err := recorder.DeleteExpiredEventIDs(t.Context(), receivedAt); err != nil {
					t.Fatal(err)
				}
				arrived := event
				arrived.ReceivedAt = receivedAt
				if err := recorder.Record(t.Context(), []collect.Event{arrived}); err != nil {
					t.Fatal(err)
				}
			}

			var count int
			if err := recorder.Pool.QueryRow(t.Context(), "SELECT count(*) FROM events").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != tt.wantCount {
				t.Errorf("recorded %d events, want %d", count, tt.wantCount)
			}
		})
	}
}
