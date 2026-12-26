//go:build integration

package popup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/export"
	"github.com/0muji4/madeleine/internal/pgtest"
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
		BehaviorMatch:        "all",
		HoldoutPercent:       20,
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
	wantUsers := []exposedUser{
		{holdout: false, converted: true},
		{holdout: false, converted: false},
		{holdout: false, converted: false},
		{holdout: true, converted: true},
		{holdout: true, converted: false},
	}
	wantPage := []string{
		"The table counts the users who matched the delivery conditions during the delivery period.",
		"<tr><td>Shown group</td><td>3</td><td>1</td><td>33.3%</td></tr>",
		"<tr><td>Control group</td><td>2</td><td>1</td><td>50.0%</td></tr>",
		"Difference: -16.7 points.",
		"The verdict appears at 2027-01-05 00:00,",
	}
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, jst)
	pages.now = func() time.Time { return now }
	req := httptest.NewRequest(http.MethodGet, "/popups/"+coupon.ID+"/results", nil)
	req.SetPathValue("id", coupon.ID)
	rec := httptest.NewRecorder()

	users, err := pages.listExposedUsers(t.Context(), coupon)
	pages.Results(rec, req)

	if err != nil {
		t.Fatalf("listExposedUsers() failed: %v", err)
	}
	if !slices.Equal(users, wantUsers) {
		t.Errorf("listExposedUsers() = %+v, want %+v", users, wantUsers)
	}
	for _, want := range wantPage {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET /popups/%s/results: body does not contain %q:\n%s", coupon.ID, want, rec.Body)
		}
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
	exporter := &export.Exporter{Pool: pool, Storage: storage}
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
		BehaviorMatch:        "all",
		HoldoutPercent:       20,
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
	want := []exposedUser{
		{holdout: false, converted: true},
		{holdout: true, converted: false},
		{holdout: true, converted: true},
		{holdout: false, converted: false},
		{holdout: false, converted: true},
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

			users, err := pages.listExposedUsers(t.Context(), coupon)

			if err != nil {
				t.Fatalf("listExposedUsers() failed: %v", err)
			}
			if !slices.Equal(users, want) {
				t.Errorf("listExposedUsers() = %+v, want %+v", users, want)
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
		BehaviorMatch:        "all",
		ConversionEventName:  "purchase",
		ConversionWindowDays: 1,
	}
	coupon.ID = registerPopup(t, pool, coupon)
	recordEvents(t, pool, []collect.Event{impression("v-7f3a", coupon.ID, time.Date(2027, 1, 10, 10, 0, 0, 0, time.UTC))})
	exporter := &export.Exporter{Pool: pool, Storage: storage}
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
			req := httptest.NewRequest(http.MethodGet, "/popups/"+coupon.ID+"/results", nil)
			req.SetPathValue("id", coupon.ID)
			rec := httptest.NewRecorder()

			pages.Results(rec, req)

			if rec.Code != http.StatusInternalServerError || !strings.HasSuffix(rec.Body.String(), tt.want) {
				t.Errorf("GET /popups/%s/results: status = %d, body = %q, want %d and a body that ends with %q",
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
		BehaviorMatch:        "all",
		HoldoutPercent:       20,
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
		name     string
		now      time.Time
		want     string
		dontWant string
	}{
		{name: "a_minute_before", now: time.Date(2027, 1, 4, 23, 59, 0, 0, jst), want: "The verdict appears at 2027-01-05 00:00,", dontWant: "Verdict:"},
		{name: "on_time", now: time.Date(2027, 1, 5, 0, 0, 0, 0, jst), want: "Verdict: No difference found.", dontWant: "The verdict appears"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages.now = func() time.Time { return tt.now }
			req := httptest.NewRequest(http.MethodGet, "/popups/"+coupon.ID+"/results", nil)
			req.SetPathValue("id", coupon.ID)
			rec := httptest.NewRecorder()

			pages.Results(rec, req)

			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("GET /popups/%s/results at %v: body does not contain %q:\n%s", coupon.ID, tt.now, tt.want, rec.Body)
			}
			if strings.Contains(rec.Body.String(), tt.dontWant) {
				t.Errorf("GET /popups/%s/results at %v: body contains %q:\n%s", coupon.ID, tt.now, tt.dontWant, rec.Body)
			}
		})
	}
}

func TestPagesLockTheDeliveryPeriodAfterTheVerdictAppears(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	registered := validForm()
	registered.Set("holdout_percent", "20")
	registered.Set("conversion_event_name", "purchase")
	registered.Set("conversion_window_days", "1")
	popup, err := parseForm(registered, jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	extended := maps.Clone(registered)
	extended.Set("ends_at", "2027-01-20T00:00")
	renamed := maps.Clone(registered)
	renamed.Set("headline", "Year-end sale is over")
	const wantMessage = "The delivery period cannot change after the verdict appears."
	// The verdict appears at 2027-01-05 00:00.
	tests := []struct {
		name       string
		now        time.Time
		form       url.Values
		wantStatus int
	}{
		{name: "period_a_minute_before", now: time.Date(2027, 1, 4, 23, 59, 0, 0, jst), form: extended, wantStatus: http.StatusSeeOther},
		{name: "period_on_time", now: time.Date(2027, 1, 5, 0, 0, 0, 0, jst), form: extended, wantStatus: http.StatusBadRequest},
		{name: "headline_on_time", now: time.Date(2027, 1, 5, 0, 0, 0, 0, jst), form: renamed, wantStatus: http.StatusSeeOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := registerPopup(t, pool, popup)
			pages.now = func() time.Time { return tt.now }
			update := formRequest("/popups/"+id, tt.form)
			update.SetPathValue("id", id)
			rec := httptest.NewRecorder()

			pages.Update(rec, update)

			if rec.Code != tt.wantStatus {
				t.Errorf("POST /popups/%s: status = %d, want %d", id, rec.Code, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusBadRequest {
				return
			}
			body := rec.Body.String()
			if !strings.Contains(body, wantMessage) {
				t.Errorf("POST /popups/%s: body does not contain %q:\n%s", id, wantMessage, body)
			}
			if got, want := submittedValues(t, strings.NewReader(body)).Get("ends_at"), registered.Get("ends_at"); got != want {
				t.Errorf("POST /popups/%s: the form shows the end %q, want the registered %q", id, got, want)
			}
		})
	}
}
