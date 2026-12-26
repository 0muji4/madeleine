//go:build integration

package export

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/parquet-go/parquet-go"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

// memoryStorage keeps the stored files in memory, and fails to store the file of failKey.
type memoryStorage struct {
	files   map[string][]byte
	puts    []string
	failKey string
}

func (s *memoryStorage) Put(_ context.Context, key string, body io.Reader) error {
	s.puts = append(s.puts, key)
	if key == s.failKey {
		return errors.New("the storage is unavailable")
	}
	content, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	s.files[key] = content
	return nil
}

// newPool returns a database with the tables of January and February 2027 and the given events.
func newPool(t *testing.T, events []collect.Event) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.NewPool(t)
	recorder := &record.Recorder{Pool: pool}
	if err := recorder.CreateEventPartitions(t.Context(), time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if err := recorder.Record(t.Context(), events); err != nil {
		t.Fatal(err)
	}
	return pool
}

// tableExists reports whether the monthly table name exists.
func tableExists(t *testing.T, pool *pgxpool.Pool, name string) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(t.Context(), `SELECT to_regclass($1) IS NOT NULL`, name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

// exportedEvents returns the events in the Parquet file content.
func exportedEvents(t *testing.T, content []byte) []event {
	t.Helper()
	events, err := parquet.Read[event](bytes.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestRunExportsEachDayOfAFinishedMonth(t *testing.T) {
	t.Parallel()
	lastOfDay5 := collect.Event{
		ID: "1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart",
		Params: map[string]any{"item_id": "A-1001"}, URL: "/items/123",
		OccurredAt: time.Date(2027, 1, 5, 23, 59, 59, 123456000, time.UTC), ReceivedAt: time.Date(2027, 1, 6, 0, 0, 1, 0, time.UTC),
	}
	firstOfDay6 := collect.Event{
		ID: "8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "screen_view",
		Params: map[string]any{}, ScreenName: "HomeViewController",
		OccurredAt: time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC), ReceivedAt: time.Date(2027, 1, 6, 0, 0, 1, 0, time.UTC),
	}
	pool := newPool(t, []collect.Event{lastOfDay5, firstOfDay6})
	storage := &memoryStorage{files: map[string][]byte{}}
	exporter := &Exporter{Pool: pool, Storage: storage}
	wantDay5 := []event{{
		EventID: uuid.MustParse("1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90"), VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart",
		Params: `{"item_id": "A-1001"}`, URL: "/items/123",
		OccurredAt: time.Date(2027, 1, 5, 23, 59, 59, 123456000, time.UTC), ReceivedAt: time.Date(2027, 1, 6, 0, 0, 1, 0, time.UTC),
	}}
	wantDay6 := []event{{
		EventID: uuid.MustParse("8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"), VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "screen_view",
		Params: `{}`, ScreenName: "HomeViewController",
		OccurredAt: time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC), ReceivedAt: time.Date(2027, 1, 6, 0, 0, 1, 0, time.UTC),
	}}

	if err := exporter.Run(t.Context(), time.Date(2027, 2, 4, 23, 59, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if len(storage.puts) != 0 {
		t.Errorf("Run() before 4 days after the month stored %v, want nothing", storage.puts)
	}
	if err := exporter.Run(t.Context(), time.Date(2027, 2, 5, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}

	if len(storage.files) != 31 || !strings.HasPrefix(storage.puts[0], "events/year=2027/month=01/day=01.parquet") {
		t.Errorf("Run() stored %d files starting with %v, want the 31 days of January", len(storage.files), storage.puts[:1])
	}
	if diff := cmp.Diff(wantDay5, exportedEvents(t, storage.files["events/year=2027/month=01/day=05.parquet"])); diff != "" {
		t.Errorf("events of 2027-01-05 mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantDay6, exportedEvents(t, storage.files["events/year=2027/month=01/day=06.parquet"])); diff != "" {
		t.Errorf("events of 2027-01-06 mismatch (-want +got):\n%s", diff)
	}
	if !tableExists(t, pool, "events_2027_01") {
		t.Error("Run() dropped events_2027_01 before 2 months passed")
	}
}

func TestRunExportsAnEventThatArrivesAtTheMaximumAge(t *testing.T) {
	t.Parallel()
	lastOfJanuary := time.Date(2027, 1, 31, 23, 59, 59, 0, time.UTC)
	late := collect.Event{
		ID: "3c9a7e10-5b2d-4f68-8e41-7d0c9b6a2f15", VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "screen_view",
		Params: map[string]any{}, ScreenName: "HomeViewController",
		OccurredAt: lastOfJanuary, ReceivedAt: lastOfJanuary.Add(collect.MaxAge),
	}
	pool := newPool(t, nil)
	storage := &memoryStorage{files: map[string][]byte{}}
	exporter := &Exporter{Pool: pool, Storage: storage}
	// The delivery server runs the exporter once a day, and receives the event between the runs on February 3 and 4.
	for day := 1; day <= 3; day++ {
		if err := exporter.Run(t.Context(), time.Date(2027, 2, day, 12, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	if err := (&record.Recorder{Pool: pool}).Record(t.Context(), []collect.Event{late}); err != nil {
		t.Fatal(err)
	}

	for day := 4; day <= 5; day++ {
		if err := exporter.Run(t.Context(), time.Date(2027, 2, day, 12, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}

	got := exportedEvents(t, storage.files["events/year=2027/month=01/day=31.parquet"])
	if len(got) != 1 || got[0].EventID != uuid.MustParse(late.ID) {
		t.Errorf("events of 2027-01-31 = %+v, want only the event %s", got, late.ID)
	}
}

func TestRunDropsAMonth2MonthsAfterItEnds(t *testing.T) {
	t.Parallel()
	pool := newPool(t, nil)
	storage := &memoryStorage{files: map[string][]byte{}}
	exporter := &Exporter{Pool: pool, Storage: storage}
	tests := []struct {
		now          time.Time
		wantJanuary  bool
		wantFebruary bool
		wantPuts     int
	}{
		{now: time.Date(2027, 3, 31, 23, 59, 0, 0, time.UTC), wantJanuary: true, wantFebruary: true, wantPuts: 31 + 28},
		{now: time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC), wantJanuary: false, wantFebruary: true, wantPuts: 31 + 28},
		{now: time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), wantJanuary: false, wantFebruary: false, wantPuts: 31 + 28},
	}
	for _, tt := range tests {
		if err := exporter.Run(t.Context(), tt.now); err != nil {
			t.Fatal(err)
		}

		if got := tableExists(t, pool, "events_2027_01"); got != tt.wantJanuary {
			t.Errorf("after Run(%v), events_2027_01 exists = %t, want %t", tt.now, got, tt.wantJanuary)
		}
		if got := tableExists(t, pool, "events_2027_02"); got != tt.wantFebruary {
			t.Errorf("after Run(%v), events_2027_02 exists = %t, want %t", tt.now, got, tt.wantFebruary)
		}
		if len(storage.puts) != tt.wantPuts {
			t.Errorf("after Run(%v), stored %d files in all, want %d", tt.now, len(storage.puts), tt.wantPuts)
		}
	}
}

func TestRunKeepsAMonthUntilAllDaysAreExported(t *testing.T) {
	t.Parallel()
	pool := newPool(t, nil)
	storage := &memoryStorage{files: map[string][]byte{}, failKey: "events/year=2027/month=01/day=10.parquet"}
	exporter := &Exporter{Pool: pool, Storage: storage}
	now := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)

	if err := exporter.Run(t.Context(), now); err == nil {
		t.Error("Run() with a failing storage succeeded, want an error")
	}
	if !tableExists(t, pool, "events_2027_01") {
		t.Error("Run() dropped events_2027_01 before exporting all its days")
	}
	storage.failKey, storage.puts = "", nil
	if err := exporter.Run(t.Context(), now); err != nil {
		t.Fatal(err)
	}

	// The second run stores the days from 10 that the first run did not.
	if got := storage.puts[0]; got != "events/year=2027/month=01/day=10.parquet" || slices.Contains(storage.puts, "events/year=2027/month=01/day=09.parquet") {
		t.Errorf("the second Run() stored %v first, want only the days from 2027-01-10", got)
	}
	if tableExists(t, pool, "events_2027_01") {
		t.Error("Run() kept events_2027_01 after exporting all its days")
	}
}
