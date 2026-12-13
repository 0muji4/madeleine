//go:build integration

package record

import (
	"os"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// newPool は、テスト用のデータベースに接続し、events テーブルを空にする。
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("MADELEINE_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://madeleine:madeleine@localhost:5432/madeleine_test"
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := CreateSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE events"); err != nil {
		t.Fatal(err)
	}
	return pool
}

// recorded は、記録されたイベントを発生日時の順に返す。
func recorded(t *testing.T, pool *pgxpool.Pool) []collect.Event {
	t.Helper()
	rows, err := pool.Query(t.Context(), `
		SELECT event_id::text, visitor_id, name, params, url, occurred_at, received_at
		FROM events ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (collect.Event, error) {
		var e collect.Event
		err := row.Scan(&e.ID, &e.VisitorID, &e.Name, &e.Params, &e.URL, &e.OccurredAt, &e.ReceivedAt)
		return e, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestRecorderRecordsEvents(t *testing.T) {
	pool := newPool(t)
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

	// jsonb から読み込んだ数値は float64 になる。
	events[1].Params["price"] = float64(2980)
	if diff := cmp.Diff(events, recorded(t, pool)); diff != "" {
		t.Errorf("recorded events mismatch (-want +got):\n%s", diff)
	}
}

func TestRecorderRecordsNoEventsWhenOneFails(t *testing.T) {
	pool := newPool(t)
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

	if got := recorded(t, pool); len(got) != 0 {
		t.Errorf("recorded %d events, want none", len(got))
	}
}
