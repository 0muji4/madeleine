//go:build integration

package popup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/export"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

func TestResultsCountConversionsPerUser(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	coupon := Popup{
		Headline:             "A coupon for the items in your cart",
		ButtonLabel:          "Get the coupon",
		ButtonURL:            "/coupons/cart",
		Path:                 "/",
		PathMatch:            "prefix",
		StartsAt:             time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:               time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		TreatmentPercent:     20,
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
	}
	coupon.ID = registerPopup(t, pool, coupon)
	popupID := map[string]any{"popup_id": coupon.ID}
	recordEvents(t, pool, []collect.Event{
		// u-1001 saw the popup on a PC and purchased on a smartphone the same day.
		{VisitorID: "v-7f3a", UserID: "u-1001", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, jst)},
		{VisitorID: "v-5e21", UserID: "u-1001", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 20, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 20, 0, 0, 0, jst)},
		// v-2b8c saw the popup in two tabs and purchased more than 1 day after the first.
		{VisitorID: "v-2b8c", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 11, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 11, 0, 0, 0, jst)},
		{VisitorID: "v-2b8c", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 11, 5, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 11, 5, 0, 0, jst)},
		{VisitorID: "v-2b8c", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 22, 11, 3, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 22, 11, 3, 0, 0, jst)},
		// v-4d6e purchased only before seeing the popup.
		{VisitorID: "v-4d6e", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 9, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 9, 0, 0, 0, jst)},
		{VisitorID: "v-4d6e", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 12, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 12, 0, 0, 0, jst)},
		// v-2c9d was held out and purchased an hour later.
		{VisitorID: "v-2c9d", Name: "popup_holdout", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 13, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 13, 0, 0, 0, jst)},
		{VisitorID: "v-2c9d", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 14, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 14, 0, 0, 0, jst)},
		// u-2002 was held out and logged out, and someone else purchased on the same computer.
		{VisitorID: "v-8f1a", UserID: "u-2002", Name: "popup_holdout", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 15, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 15, 0, 0, 0, jst)},
		{VisitorID: "v-8f1a", Name: "page_view", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 16, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 16, 0, 0, 0, jst)},
		{VisitorID: "v-8f1a", Name: "purchase", Params: map[string]any{}, URL: "/cart", OccurredAt: time.Date(2026, 12, 21, 16, 10, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 16, 10, 0, 0, jst)},
	})
	// In the order of matching: u-1001, v-2b8c, v-4d6e, v-2c9d and u-2002.
	wantUsers := []record.ExposedUser{
		{Holdout: false, Converted: true},
		{Holdout: false, Converted: false},
		{Holdout: false, Converted: false},
		{Holdout: true, Converted: true},
		{Holdout: true, Converted: false},
	}
	wantResults := results{
		Headline:             "A coupon for the items in your cart",
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
		Groups: []groupResult{
			{Name: "Treatment group", Users: 3, Converted: 1, Rate: "33.3%"},
			{Name: "Control group", Users: 2, Converted: 1, Rate: "50.0%"},
		},
		Difference: "-16.7 points",
		VerdictAt:  "2027-01-05 00:00",
	}
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, jst)
	pages.now = func() time.Time { return now }

	users, err := pages.exposures.ListUsers(t.Context(), pages.Storage, coupon.delivery())

	if err != nil {
		t.Fatalf("ListUsers() failed: %v", err)
	}
	if !slices.Equal(users, wantUsers) {
		t.Errorf("ListUsers() = %+v, want %+v", users, wantUsers)
	}
	if diff := cmp.Diff(wantResults, getResults(t, pages, coupon.ID)); diff != "" {
		t.Errorf("results mismatch (-want +got):\n%s", diff)
	}
}

// requestResults returns the response of pages to a request for the results of the popup with ID id.
func requestResults(pages *Pages, id string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/popups/"+id+"/results", nil)
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	pages.Results(rec, req)
	return rec
}

// getResults returns the results of the popup with ID id.
func getResults(t *testing.T, pages *Pages, id string) results {
	t.Helper()
	rec := requestResults(pages, id)
	var res results
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decoding the results %q: %v", rec.Body, err)
	}
	return res
}

func TestResultsShowADrift(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	coupon := Popup{
		Headline:         "A coupon for the items in your cart",
		ButtonLabel:      "Get the coupon",
		ButtonURL:        "/coupons/cart",
		Path:             "/",
		PathMatch:        "prefix",
		StartsAt:         time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:           time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		TreatmentPercent: 20,
	}
	coupon.ID = registerPopup(t, pool, coupon)
	var events []collect.Event
	for i := range 50 {
		at := time.Date(2026, 12, 21, 10, i, 0, 0, jst)
		events = append(events, collect.Event{VisitorID: fmt.Sprintf("v-%d", i), Name: "popup_holdout", Params: map[string]any{"popup_id": coupon.ID}, URL: "/cart", OccurredAt: at, ReceivedAt: at})
	}
	recordEvents(t, pool, events)
	want := results{
		Headline:       "A coupon for the items in your cart",
		Groups:         []groupResult{{Name: "Treatment group", Rate: "–"}, {Name: "Control group", Users: 50, Rate: "0.0%"}},
		TreatmentShare: "0.0%",
		ControlShare:   "100.0%",
	}

	got := getResults(t, NewPages(pool, jst), coupon.ID)

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("results mismatch (-want +got):\n%s", diff)
	}
}

func TestResultsOfAPopupForEveryUser(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	coupon := Popup{
		Headline:             "A coupon for the items in your cart",
		ButtonLabel:          "Get the coupon",
		ButtonURL:            "/coupons/cart",
		Path:                 "/",
		PathMatch:            "prefix",
		StartsAt:             time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:               time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
	}
	coupon.ID = registerPopup(t, pool, coupon)
	shownAt := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	recordEvents(t, pool, []collect.Event{
		{VisitorID: "v-2b8c", Name: "popup_impression", Params: map[string]any{"popup_id": coupon.ID}, URL: "/cart", OccurredAt: shownAt, ReceivedAt: shownAt},
	})
	want := results{
		Headline:             "A coupon for the items in your cart",
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
		Groups:               []groupResult{{Name: "Users shown the popup", Users: 1, Rate: "0.0%"}},
	}

	got := getResults(t, NewPages(pool, jst), coupon.ID)

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("results mismatch (-want +got):\n%s", diff)
	}
}

// fileStorage keeps the stored files in memory.
type fileStorage struct {
	files map[string][]byte
	// opened is called before each file is opened, if it is given.
	opened func()
}

func (s *fileStorage) Put(_ context.Context, key string, body io.Reader) error {
	content, err := io.ReadAll(body)
	s.files[key] = content
	return err
}

func (s *fileStorage) Open(_ context.Context, key string) (io.ReaderAt, int64, error) {
	if s.opened != nil {
		s.opened()
	}
	content, ok := s.files[key]
	if !ok {
		return nil, 0, errors.New("no such file")
	}
	return bytes.NewReader(content), int64(len(content)), nil
}

func TestResultsStayTheSameAfterMonthsAreDropped(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	storage := &fileStorage{files: map[string][]byte{}}
	exporter := &record.Exporter{Pool: pool, Storage: storage}
	pages := NewPages(pool, jst)
	pages.Storage = storage
	coupon := Popup{
		Headline:             "A coupon for the items in your cart",
		ButtonLabel:          "Get the coupon",
		ButtonURL:            "/coupons/cart",
		Path:                 "/",
		PathMatch:            "prefix",
		StartsAt:             time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC),
		EndsAt:               time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC),
		TreatmentPercent:     20,
		ConversionEventName:  "purchase",
		ConversionWindowDays: 7,
	}
	sale := coupon
	coupon.ID = registerPopup(t, pool, coupon)
	sale.ID = registerPopup(t, pool, sale)
	event := func(visitorID, userID, name, popupID string, at time.Time) collect.Event {
		params := map[string]any{}
		if popupID != "" {
			params["popup_id"] = popupID
		}
		return collect.Event{VisitorID: visitorID, UserID: userID, Name: name, Params: params, URL: "/cart", OccurredAt: at, ReceivedAt: at}
	}
	recordEvents(t, pool, []collect.Event{
		// u-1001 saw the popup on a PC in January and purchased on a smartphone in February.
		event("v-7f3a", "u-1001", "popup_impression", coupon.ID, time.Date(2027, 1, 30, 10, 0, 0, 0, time.UTC)),
		event("v-5e21", "u-1001", "purchase", "", time.Date(2027, 2, 2, 10, 0, 0, 0, time.UTC)),
		// v-2c9d was held out in January, and first purchased 8 days later.
		event("v-2c9d", "", "popup_holdout", coupon.ID, time.Date(2027, 1, 30, 11, 0, 0, 0, time.UTC)),
		event("v-2c9d", "", "purchase", "", time.Date(2027, 2, 7, 11, 0, 0, 0, time.UTC)),
		// v-4d6e purchased before and after it was held out.
		event("v-4d6e", "", "purchase", "", time.Date(2027, 1, 30, 12, 0, 0, 0, time.UTC)),
		event("v-4d6e", "", "popup_holdout", coupon.ID, time.Date(2027, 1, 30, 13, 0, 0, 0, time.UTC)),
		event("v-4d6e", "", "purchase", "", time.Date(2027, 1, 30, 14, 0, 0, 0, time.UTC)),
		event("v-4d6e", "", "purchase", "", time.Date(2027, 1, 30, 15, 0, 0, 0, time.UTC)),
		// v-2b8c saw the popup in February and March, and purchased only after the second time.
		event("v-2b8c", "", "popup_impression", coupon.ID, time.Date(2027, 2, 10, 10, 0, 0, 0, time.UTC)),
		event("v-2b8c", "", "popup_impression", coupon.ID, time.Date(2027, 3, 5, 10, 0, 0, 0, time.UTC)),
		event("v-2b8c", "", "purchase", "", time.Date(2027, 3, 5, 11, 0, 0, 0, time.UTC)),
		// v-9a4f saw the popup in the last minute of the delivery period, and v-3e7b after it.
		event("v-9a4f", "", "popup_impression", coupon.ID, time.Date(2027, 3, 10, 0, 0, 59, 0, time.UTC)),
		event("v-9a4f", "", "purchase", "", time.Date(2027, 3, 16, 0, 0, 0, 0, time.UTC)),
		event("v-3e7b", "", "popup_impression", coupon.ID, time.Date(2027, 3, 10, 0, 1, 0, 0, time.UTC)),
		// v-6c1d saw another popup.
		event("v-6c1d", "", "popup_impression", sale.ID, time.Date(2027, 1, 30, 10, 0, 0, 0, time.UTC)),
	})
	// In the order of matching: u-1001, v-2c9d, v-4d6e, v-2b8c and v-9a4f.
	want := []record.ExposedUser{
		{Holdout: false, Converted: true},
		{Holdout: true, Converted: false},
		{Holdout: true, Converted: true},
		{Holdout: false, Converted: false},
		{Holdout: false, Converted: true},
	}
	tests := []struct {
		name string
		// dropped is the number of the months from January that are dropped before the results are computed.
		dropped int
		// dropping is whether the exporter drops the next month while the results are computed.
		dropping bool
	}{
		{name: "no_month", dropped: 0},
		{name: "january", dropped: 1},
		{name: "january_and_then_february", dropped: 1, dropping: true},
		{name: "january_to_march", dropped: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := func(dropped int) error {
				return exporter.Run(t.Context(), time.Date(2027, time.Month(3+dropped), 1, 0, 0, 0, 0, time.UTC))
			}
			if err := run(tt.dropped); err != nil {
				t.Fatalf("exporting: %v", err)
			}
			dropped := make(chan error, 1)
			if tt.dropping {
				var once sync.Once
				storage.opened = func() {
					once.Do(func() {
						finished := make(chan struct{})
						go func() {
							dropped <- run(tt.dropped + 1)
							close(finished)
						}()
						// The exporter waits for the transaction of the results. If it does not, let it drop the month first.
						select {
						case <-finished:
						case <-time.After(500 * time.Millisecond):
						}
					})
				}
			}

			users, err := pages.exposures.ListUsers(t.Context(), pages.Storage, coupon.delivery())

			if err != nil {
				t.Fatalf("ListUsers() failed: %v", err)
			}
			if !slices.Equal(users, want) {
				t.Errorf("ListUsers() = %+v, want %+v", users, want)
			}
			if tt.dropping {
				if err := <-dropped; err != nil {
					t.Errorf("dropping a month while the results are computed: %v", err)
				}
				storage.opened = nil
			}
		})
	}
}

func TestResultsNameTheDaysThatCannotBeRead(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	storage := &fileStorage{files: map[string][]byte{}}
	pages := NewPages(pool, jst)
	coupon := Popup{
		Headline:             "A coupon for the items in your cart",
		ButtonLabel:          "Get the coupon",
		ButtonURL:            "/coupons/cart",
		Path:                 "/",
		PathMatch:            "prefix",
		StartsAt:             time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC),
		EndsAt:               time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC),
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
	}
	coupon.ID = registerPopup(t, pool, coupon)
	recordEvents(t, pool, []collect.Event{impression("v-7f3a", coupon.ID, time.Date(2027, 1, 10, 10, 0, 0, 0, time.UTC))})
	exporter := &record.Exporter{Pool: pool, Storage: storage}
	if err := exporter.Run(t.Context(), time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("exporting: %v", err)
	}
	delete(storage.files, "events/year=2027/month=01/day=12.parquet")
	storage.files["events/year=2027/month=01/day=10.parquet"] = []byte("not a Parquet file")
	tests := []struct {
		name    string
		storage export.Storage
		want    string
	}{
		{name: "a_missing_and_a_broken_file", storage: storage, want: "cannot be read: 2027-01-10, 2027-01-12\n"},
		{name: "no_storage", storage: nil, want: "cannot be read: 2027-01-10, 2027-01-11, 2027-01-12, 2027-01-13\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages.Storage = tt.storage

			rec := requestResults(pages, coupon.ID)

			if rec.Code != http.StatusInternalServerError || !strings.HasSuffix(rec.Body.String(), tt.want) {
				t.Errorf("GET /api/popups/%s/results: status = %d, body = %q, want %d and a body that ends with %q",
					coupon.ID, rec.Code, rec.Body, http.StatusInternalServerError, tt.want)
			}
		})
	}
}

func TestResultsShowTheVerdictWhenTheResultsNoLongerChange(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	coupon := Popup{
		Headline:             "A coupon for the items in your cart",
		ButtonLabel:          "Get the coupon",
		ButtonURL:            "/coupons/cart",
		Path:                 "/",
		PathMatch:            "prefix",
		StartsAt:             time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:               time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		TreatmentPercent:     20,
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
	}
	coupon.ID = registerPopup(t, pool, coupon)
	popupID := map[string]any{"popup_id": coupon.ID}
	recordEvents(t, pool, []collect.Event{
		{VisitorID: "v-7f3a", Name: "popup_impression", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 31, 23, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 31, 23, 0, 0, 0, jst)},
		{VisitorID: "v-2c9d", Name: "popup_holdout", Params: popupID, URL: "/cart", OccurredAt: time.Date(2026, 12, 31, 23, 30, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 31, 23, 30, 0, 0, jst)},
	})
	// The delivery period ends at 2026-12-31 23:59, the conversion window adds 1 day, and late events arrive up to 72 hours and 1 minute later.
	tests := []struct {
		name          string
		now           time.Time
		wantVerdict   string
		wantVerdictAt string
	}{
		{name: "a_minute_before", now: time.Date(2027, 1, 4, 23, 59, 0, 0, jst), wantVerdictAt: "2027-01-05 00:00"},
		{name: "on_time", now: time.Date(2027, 1, 5, 0, 0, 0, 0, jst), wantVerdict: "No difference found. The popup may still have an effect that this number of users could not confirm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages.now = func() time.Time { return tt.now }

			got := getResults(t, pages, coupon.ID)

			if got.Verdict != tt.wantVerdict || got.VerdictAt != tt.wantVerdictAt {
				t.Errorf("results at %v: verdict = %q at %q, want %q at %q", tt.now, got.Verdict, got.VerdictAt, tt.wantVerdict, tt.wantVerdictAt)
			}
		})
	}
}
