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
	pool := pgtest.NewPool(t)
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
	}

	if err := (&Recorder{Pool: pool}).Record(t.Context(), events); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(t.Context(), `
		SELECT event_id::text, visitor_id, name, params, url, occurred_at, received_at
		FROM events ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[collect.Event])
	if err != nil {
		t.Fatal(err)
	}
	// jsonb から読み込んだ数値は float64 になる。
	events[1].Params["price"] = float64(2980)
	if diff := cmp.Diff(events, got); diff != "" {
		t.Errorf("recorded events mismatch (-want +got):\n%s", diff)
	}
}

func TestRecorderRecordsNoEventsWhenOneFails(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	event := collect.Event{
		ID:         "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90",
		VisitorID:  "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ",
		Name:       "page_view",
		Params:     map[string]any{},
		URL:        "/items/123",
		OccurredAt: time.Date(2026, 12, 13, 10, 1, 10, 0, time.UTC),
		ReceivedAt: time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC),
	}
	// PostgreSQL の text は NUL を含む文字列を保存できない。
	broken := event
	broken.ID = "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"
	broken.Name = "add\x00to_cart"

	if err := (&Recorder{Pool: pool}).Record(t.Context(), []collect.Event{event, broken}); err == nil {
		t.Fatal("Record() succeeded, want an error")
	}

	var events, ids int
	if err := pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM events), (SELECT count(*) FROM recent_event_ids)").Scan(&events, &ids); err != nil {
		t.Fatal(err)
	}
	if events != 0 {
		t.Errorf("recorded %d events, want none", events)
	}
	// イベント ID だけが残ると、再送されたイベントが同じイベントとして除かれ、記録されない。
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
			pool := pgtest.NewPool(t)
			recorder := &Recorder{Pool: pool}

			for _, events := range tt.requests {
				if err := recorder.Record(t.Context(), events); err != nil {
					t.Fatal(err)
				}
			}

			var count int
			if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM events").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 1 {
				t.Errorf("recorded %d events, want 1", count)
			}
		})
	}
}

func TestRecorderRecordsFirstOfEventsWithSameIDInOneRequest(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	ids := []string{"1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90", "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"}
	// 並べ替えで PostgreSQL が入力の順を変えるように、2 つのイベント ID を交互に 8 件並べる。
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

	if err := (&Recorder{Pool: pool}).Record(t.Context(), events); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(t.Context(), "SELECT name FROM events ORDER BY event_id")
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
	pool := pgtest.NewPool(t)
	recorder := &Recorder{Pool: pool}
	now := time.Date(2026, 12, 13, 10, 20, 0, 0, time.UTC)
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

	rows, err := pool.Query(t.Context(), "SELECT event_id::text FROM recent_event_ids")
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
