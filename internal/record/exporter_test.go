//go:build integration

package record

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/parquet-go/parquet-go"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/export"
	"github.com/0muji4/madeleine/internal/pgtest"
)

// memoryStorage keeps the stored files in memory, and fails to store the file of failKey.
type memoryStorage struct {
	files   map[string][]byte
	puts    []string
	failKey string
	// read is the number of bytes read from the files.
	read atomic.Int64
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

func (s *memoryStorage) Open(_ context.Context, key string) (io.ReaderAt, int64, error) {
	content, ok := s.files[key]
	if !ok {
		return nil, 0, errors.New("no such file")
	}
	return &countingReader{reader: bytes.NewReader(content), read: &s.read}, int64(len(content)), nil
}

// countingReader adds the number of bytes that it reads to read.
type countingReader struct {
	reader io.ReaderAt
	read   *atomic.Int64
}

func (r *countingReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.reader.ReadAt(p, off)
	r.read.Add(int64(n))
	return n, err
}

// newPool returns a database with the tables of January and February 2027 and the given events.
func newPool(t *testing.T, events []collect.Event) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.NewPool(t)
	recorder := &Recorder{Pool: pool}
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
func exportedEvents(t *testing.T, content []byte) []export.Row {
	t.Helper()
	events, err := parquet.Read[export.Row](bytes.NewReader(content), int64(len(content)))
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
	wantDay5 := []export.Row{{
		Event: export.Event{
			VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "add_to_cart", Params: `{"item_id": "A-1001"}`,
			OccurredAt: time.Date(2027, 1, 5, 23, 59, 59, 123456000, time.UTC),
		},
		EventID: uuid.MustParse("1f0c4a52-7d3e-4b8a-9c61-2e5f8d7a3b90"), URL: "/items/123", ReceivedAt: time.Date(2027, 1, 6, 0, 0, 1, 0, time.UTC),
	}}
	wantDay6 := []export.Row{{
		Event: export.Event{
			VisitorID: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ", Name: "screen_view", Params: `{}`,
			OccurredAt: time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC),
		},
		EventID: uuid.MustParse("8b2e6d14-3a5f-4c7e-b9d0-6f1a2c3e4d5b"), ScreenName: "HomeViewController", ReceivedAt: time.Date(2027, 1, 6, 0, 0, 1, 0, time.UTC),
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
	// The event arrives between the daily runs on February 3 and 4.
	for day := 1; day <= 3; day++ {
		if err := exporter.Run(t.Context(), time.Date(2027, 2, day, 12, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	if err := (&Recorder{Pool: pool}).Record(t.Context(), []collect.Event{late}); err != nil {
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

func TestReadEventsReadsOnlyTheRowGroupsWithTheNames(t *testing.T) {
	t.Parallel()
	pool := newPool(t, nil)
	// The names share more than 16 bytes, and their events are spread over the day.
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO events (event_id, visitor_id, name, params, url, screen_name, occurred_at, received_at)
		SELECT gen_random_uuid(), 'v-' || i, CASE WHEN i % 50000 = 0 THEN 'campaign_banner_click' ELSE 'campaign_banner_view' END,
			jsonb_build_object('n', i), '/', '', timestamptz '2027-01-05 00:00:00Z' + i * interval '100 milliseconds', now()
		FROM generate_series(1, 400000) AS i`); err != nil {
		t.Fatal(err)
	}
	storage := &memoryStorage{files: map[string][]byte{}}
	if err := (&Exporter{Pool: pool, Storage: storage}).Run(t.Context(), time.Date(2027, 2, 5, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	emptyDay := day.AddDate(0, 0, 1)
	size := int64(len(storage.files["events/year=2027/month=01/day=05.parquet"]))
	var want []export.Event
	for i := 100000; i <= 400000; i += 50000 {
		want = append(want, export.Event{
			VisitorID: fmt.Sprintf("v-%d", i), Name: "campaign_banner_click", Params: fmt.Sprintf(`{"n": %d}`, i),
			OccurredAt: day.Add(time.Duration(i) * 100 * time.Millisecond),
		})
	}
	events := make(chan export.Event, 100)

	err := export.ReadEvents(t.Context(), storage, []time.Time{day, emptyDay}, []string{"campaign_banner_click"}, func(ev export.Event) bool { return ev.VisitorID != "v-50000" }, events)

	if err != nil {
		t.Fatalf("ReadEvents() failed: %v", err)
	}
	close(events)
	var got []export.Event
	for ev := range events {
		got = append(got, ev)
	}
	slices.SortFunc(got, func(a, b export.Event) int { return a.OccurredAt.Compare(b.OccurredAt) })
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ReadEvents() mismatch (-want +got):\n%s", diff)
	}
	// The events are in 1 of the 4 row groups, and the footers are small.
	if read := storage.read.Load(); read > size/2 {
		t.Errorf("ReadEvents() read %d of the %d bytes of the file, want at most half", read, size)
	}
}
