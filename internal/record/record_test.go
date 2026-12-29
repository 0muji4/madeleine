//go:build integration

package record

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/userproperty"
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

	// Recorder records user IDs in user_periods, not in events.
	rows, err := recorder.Pool.Query(t.Context(), `
		SELECT event_id::text, visitor_id, name, params, url, screen_name, occurred_at, received_at, '' AS user_id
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

func TestCreateEventPartitionsSetsAutovacuumOnInserts(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	recorder := &Recorder{Pool: pgtest.NewPool(t)}
	options := []string{"autovacuum_vacuum_insert_scale_factor=0", "autovacuum_vacuum_insert_threshold=1000000"}
	want := map[string][]string{"events_2026_12": options, "events_2027_01": options}

	if err := recorder.CreateEventPartitions(t.Context(), now); err != nil {
		t.Fatal(err)
	}

	rows, err := recorder.Pool.Query(t.Context(), `SELECT relname, reloptions FROM pg_class WHERE relname IN ('events_2026_12', 'events_2027_01')`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for rows.Next() {
		var name string
		var reloptions []string
		if err := rows.Scan(&name, &reloptions); err != nil {
			t.Fatal(err)
		}
		got[name] = reloptions
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("partitions' reloptions after CreateEventPartitions mismatch (-want +got):\n%s", diff)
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

// storedProperty is a row of user_properties. A cleared value has none of a string, a number and a time.
type storedProperty struct {
	UserKey     string
	Name        string
	StringValue *string
	NumberValue *float64
	TimeValue   *time.Time
}

func storedProperties(t *testing.T, recorder *Recorder) []storedProperty {
	t.Helper()
	rows, err := recorder.Pool.Query(t.Context(), `SELECT user_key, name, string_value, number_value, time_value FROM user_properties ORDER BY user_key, name`)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := pgx.CollectRows(rows, pgx.RowToStructByPos[storedProperty])
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestRecorderKeepsTheLatestValueOfEachUserProperty(t *testing.T) {
	t.Parallel()
	recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	const visitorID = "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"
	at := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	// The second request is a resend of an older value, and the third sets two values of points in one request.
	requests := [][]collect.UserProperty{
		{{Name: "plan", Value: "premium", SetAt: at.Add(2 * time.Minute)}, {Name: "coupon", Value: "WINTER", SetAt: at}},
		{{Name: "plan", Value: "free", SetAt: at.Add(time.Minute)}},
		{{Name: "points", Value: 100.0, SetAt: at.Add(3 * time.Minute)}, {Name: "points", Value: 120.0, SetAt: at.Add(4 * time.Minute)}, {Name: "coupon", Value: nil, SetAt: at.Add(5 * time.Minute)}, {Name: "registered_at", Value: at, SetAt: at}},
	}
	premium, points := "premium", 120.0
	want := []storedProperty{
		{UserKey: "v:" + visitorID, Name: "coupon"},
		{UserKey: "v:" + visitorID, Name: "plan", StringValue: &premium},
		{UserKey: "v:" + visitorID, Name: "points", NumberValue: &points},
		{UserKey: "v:" + visitorID, Name: "registered_at", TimeValue: &at},
	}

	for _, properties := range requests {
		if err := recorder.SetUserProperties(t.Context(), visitorID, properties); err != nil {
			t.Fatal(err)
		}
	}

	if diff := cmp.Diff(want, storedProperties(t, recorder)); diff != "" {
		t.Errorf("stored user properties mismatch (-want +got):\n%s", diff)
	}
}

func TestRecorderStoresUserPropertiesUnderTheUserIDOfTheLatestPeriod(t *testing.T) {
	t.Parallel()
	recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	const visitorID = "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"
	at := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	login := collect.Event{ID: "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90", VisitorID: visitorID, Name: "page_view", Params: map[string]any{}, URL: "/mypage", OccurredAt: at, ReceivedAt: at, UserID: "u-1001"}
	if err := recorder.Record(t.Context(), []collect.Event{login}); err != nil {
		t.Fatal(err)
	}
	free := "free"
	want := []storedProperty{{UserKey: "u:u-1001", Name: "plan", StringValue: &free}}

	if err := recorder.SetUserProperties(t.Context(), visitorID, []collect.UserProperty{{Name: "plan", Value: "free", SetAt: at}}); err != nil {
		t.Fatal(err)
	}

	if diff := cmp.Diff(want, storedProperties(t, recorder)); diff != "" {
		t.Errorf("stored user properties mismatch (-want +got):\n%s", diff)
	}
}

func TestRecorderAcceptsUpTo25NamesOfUserProperties(t *testing.T) {
	t.Parallel()
	recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	at := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	var first, second []collect.UserProperty
	for i := range 24 {
		first = append(first, collect.UserProperty{Name: fmt.Sprintf("p%02d", i), Value: "x", SetAt: at})
	}
	// Of the two new names, only the first in order of name is accepted. A value of an accepted name is still stored.
	second = []collect.UserProperty{{Name: "p25", Value: "x", SetAt: at}, {Name: "p24", Value: "x", SetAt: at}, {Name: "p00", Value: "y", SetAt: at.Add(time.Minute)}}
	if err := recorder.SetUserProperties(t.Context(), "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", first); err != nil {
		t.Fatal(err)
	}

	if err := recorder.SetUserProperties(t.Context(), "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", second); err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, p := range storedProperties(t, recorder) {
		names = append(names, p.Name)
	}
	if len(names) != 25 || names[24] != "p24" || slices.Contains(names, "p25") {
		t.Errorf("stored the names %v, want p00 to p24", names)
	}
	if got := *storedProperties(t, recorder)[0].StringValue; got != "y" {
		t.Errorf("stored p00 = %q, want %q", got, "y")
	}
}

func TestRecorderStoresUserPropertiesByUserID(t *testing.T) {
	t.Parallel()
	recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	at := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	calls := []struct {
		values []userproperty.Value
		setAt  time.Time
	}{
		// The second value of rank for u-1001 is the last one in the same call.
		{setAt: at, values: []userproperty.Value{
			{UserID: "u-2002", Name: "rank", Value: "silver"},
			{UserID: "u-1001", Name: "rank", Value: "silver"},
			{UserID: "u-1001", Name: "points", Value: 100.0},
			{UserID: "u-1001", Name: "rank", Value: "gold"},
			{UserID: "u-1001", Name: "registered_at", Value: at},
		}},
		// A value set at the same time replaces the stored one, and a value set earlier does not.
		{setAt: at, values: []userproperty.Value{{UserID: "u-1001", Name: "points", Value: 120.0}}},
		{setAt: at.Add(-time.Minute), values: []userproperty.Value{{UserID: "u-1001", Name: "rank", Value: "bronze"}}},
		{setAt: at.Add(time.Minute), values: []userproperty.Value{{UserID: "u-2002", Name: "rank"}}},
	}
	gold, points := "gold", 120.0
	want := []storedProperty{
		{UserKey: "u:u-1001", Name: "points", NumberValue: &points},
		{UserKey: "u:u-1001", Name: "rank", StringValue: &gold},
		{UserKey: "u:u-1001", Name: "registered_at", TimeValue: &at},
		{UserKey: "u:u-2002", Name: "rank"},
	}

	if err := recorder.AcceptUserPropertyNames(t.Context(), []string{"points", "rank", "registered_at"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range calls {
		if err := recorder.SetUserPropertiesByUserID(t.Context(), c.values, c.setAt); err != nil {
			t.Fatal(err)
		}
	}

	if diff := cmp.Diff(want, storedProperties(t, recorder)); diff != "" {
		t.Errorf("stored user properties mismatch (-want +got):\n%s", diff)
	}
}

func TestRecorderKeepsTheLaterOfTheValuesFromTheSDKAndByUserID(t *testing.T) {
	t.Parallel()
	const visitorID = "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"
	at := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		sdkSetAt time.Time
		want     string
	}{
		{name: "sdk_later", sdkSetAt: at.Add(time.Second), want: "from_sdk"},
		{name: "by_user_id_later", sdkSetAt: at.Add(-time.Second), want: "by_user_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
			login := collect.Event{ID: "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90", VisitorID: visitorID, Name: "page_view", Params: map[string]any{}, URL: "/mypage", OccurredAt: at, ReceivedAt: at, UserID: "u-1001"}
			if err := recorder.Record(t.Context(), []collect.Event{login}); err != nil {
				t.Fatal(err)
			}
			want := []storedProperty{{UserKey: "u:u-1001", Name: "rank", StringValue: &tt.want}}

			if err := recorder.SetUserProperties(t.Context(), visitorID, []collect.UserProperty{{Name: "rank", Value: "from_sdk", SetAt: tt.sdkSetAt}}); err != nil {
				t.Fatal(err)
			}
			if err := recorder.SetUserPropertiesByUserID(t.Context(), []userproperty.Value{{UserID: "u-1001", Name: "rank", Value: "by_user_id"}}, at); err != nil {
				t.Fatal(err)
			}

			if diff := cmp.Diff(want, storedProperties(t, recorder)); diff != "" {
				t.Errorf("stored user properties mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRecorderAcceptsNoNameWhenOneIsBeyondTheLimit(t *testing.T) {
	t.Parallel()
	recorder := newRecorder(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	var names []string
	for i := range 24 {
		names = append(names, fmt.Sprintf("p%02d", i))
	}
	if err := recorder.AcceptUserPropertyNames(t.Context(), names); err != nil {
		t.Fatal(err)
	}

	err := recorder.AcceptUserPropertyNames(t.Context(), []string{"p00", "p24", "p25"})

	rejected, ok := errors.AsType[*userproperty.NamesError](err)
	if !ok || !slices.Equal(rejected.Names, []string{"p25"}) {
		t.Errorf("AcceptUserPropertyNames(p00, p24, p25) = %v, want a NamesError with p25", err)
	}
	// The failed call did not accept p24 either, so one more name still fits.
	if err := recorder.AcceptUserPropertyNames(t.Context(), []string{"p25"}); err != nil {
		t.Errorf("AcceptUserPropertyNames(p25) = %v, want no error", err)
	}
}
