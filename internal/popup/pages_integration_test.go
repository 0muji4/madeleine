//go:build integration

package popup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

// send returns the response of handle to a request with body as JSON. id is the popup ID in the path, or empty if the path has none.
func send(t *testing.T, handle http.HandlerFunc, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b))
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	handle(rec, req)
	return rec
}

// mustSend sends body as send does, and fails the test unless the response has status 204.
func mustSend(t *testing.T, handle http.HandlerFunc, id string, body any) {
	t.Helper()
	if rec := send(t, handle, id, body); rec.Code != http.StatusNoContent {
		t.Fatalf("sending %+v: status = %d, want %d\n%s", body, rec.Code, http.StatusNoContent, rec.Body)
	}
}

// decode returns the JSON in rec, which must have the status wantStatus.
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d\n%s", rec.Code, wantStatus, rec.Body)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding a response: %v\n%s", err, rec.Body)
	}
	return v
}

// rejection is the reason why the delivery server rejects a value, as the script receives it.
type rejection struct{ Field, Message string }

// listed returns the popups that pages lists.
func listed(t *testing.T, pages *Pages) []listedPopup {
	t.Helper()
	return decode[[]listedPopup](t, send(t, pages.List, "", nil), http.StatusOK)
}

// formOf returns the form for changing the popup whose ID is id.
func formOf(t *testing.T, pages *Pages, id string) popupForm {
	t.Helper()
	return decode[popupForm](t, send(t, pages.Get, id, nil), http.StatusOK)
}

// onlyPopup returns the popup in the database, which must have exactly one.
func onlyPopup(t *testing.T, pool *pgxpool.Pool) Popup {
	t.Helper()
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 1 {
		t.Fatalf("the database has %d popups, want 1", len(popups))
	}
	return popups[0]
}

func TestPagesListNoPopups(t *testing.T) {
	t.Parallel()
	pages := NewPages(pgtest.NewPool(t), jst)

	got := listed(t, pages)

	// The page repeats over an empty array, and fails on null.
	if got == nil || len(got) != 0 {
		t.Errorf("GET /api/popups without popups = %#v, want an empty array", got)
	}
}

func TestPagesRegisterAPopupAndListIt(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)

	mustSend(t, pages.Create, "", validPopup())

	stored := onlyPopup(t, pool)
	if want := time.Date(2026, 12, 20, 0, 0, 0, 0, jst); !stored.StartsAt.Equal(want) {
		t.Errorf("POST /api/popups: stored start = %v, want %v", stored.StartsAt, want)
	}
	want := []listedPopup{{
		ID:           stored.ID,
		Headline:     "Year-end sale now on",
		Path:         "/items/",
		PathMatch:    "prefix",
		StartsAt:     "2026-12-20T00:00",
		EndsAt:       "2026-12-31T23:59",
		RegisteredAt: stored.RegisteredAt.In(jst).Format(datetimeLayout),
		Priority:     "Medium",
		Audience:     "Every user",
	}}
	if diff := cmp.Diff(want, listed(t, pages)); diff != "" {
		t.Errorf("GET /api/popups mismatch (-want +got):\n%s", diff)
	}
}

func TestPagesReturnTheFormOfANewPopup(t *testing.T) {
	t.Parallel()
	pages := NewPages(pgtest.NewPool(t), jst)
	want := popupForm{
		Popup: enteredPopup{
			PathMatch: "exact",
			Priority:  "Medium",
			// The script repeats over the empty arrays, and fails on null.
			Audience: enteredAudience{Shared: []enteredCondition{}, Groups: [][]enteredCondition{}},
		},
		PropertyNames:        []string{},
		CountriesUnavailable: true,
	}

	got := decode[popupForm](t, send(t, pages.New, "", nil), http.StatusOK)

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GET /api/popups/new mismatch (-want +got):\n%s", diff)
	}
}

// setUserProperties makes names selectable as user properties.
func setUserProperties(t *testing.T, pool *pgxpool.Pool, names ...string) {
	t.Helper()
	var properties []collect.UserProperty
	for _, name := range names {
		properties = append(properties, collect.UserProperty{Name: name, Value: "free", SetAt: time.Now()})
	}
	if err := (&record.Recorder{Pool: pool}).SetUserProperties(t.Context(), "v-7f3a", properties); err != nil {
		t.Fatal(err)
	}
}

func TestPagesReturnTheRegisteredPopup(t *testing.T) {
	t.Parallel()
	onApps := validPopup()
	onApps.Path, onApps.PathMatch = "", "exact"
	onApps.IOSScreen, onApps.AndroidScreen = "HomeViewController", "HomeActivity"
	withResults := validPopup()
	withResults.ImageURL = "https://cdn.example.com/sale.png"
	withResults.ShowsAgain, withResults.RedisplayDays = true, "7"
	withResults.Priority = "High"
	withResults.Compares, withResults.TreatmentPercent = true, "20"
	withResults.ConversionEventName, withResults.ConversionWindowDays = "purchase", "1"
	withAudience := validPopup()
	withAudience.Audience = enteredAudience{
		Shared: []enteredCondition{
			{Item: "language", Comparison: "not_in", PathMatch: "exact", Parameters: []enteredParameter{}, Value: "ja, en-us", IncludesNoValue: true},
			{Item: "first_use", Comparison: "from", PathMatch: "exact", Parameters: []enteredParameter{}, Value: "2026-01-01T00:00"},
		},
		Groups: [][]enteredCondition{
			{
				{Item: "behavior", Comparison: "at_least", Path: "/items/", PathMatch: "prefix", Times: "3", Parameters: []enteredParameter{}},
				{Item: "behavior", Comparison: "less_than", EventName: "add_to_cart", PathMatch: "exact", Times: "1", PastDays: "7", Parameters: []enteredParameter{
					{Name: "category", Comparison: "in", Value: "sneakers, sandals", IncludesNoValue: true},
					{Name: "price", Comparison: "at_least", Value: "10000"},
					{Name: "gift", Comparison: "is", Value: "false"},
					{Name: "coupon", Comparison: "no_value"},
				}},
				{Item: "app_version", Comparison: "before", PathMatch: "exact", Parameters: []enteredParameter{}, Value: "3.10.0"},
			},
			{
				{Item: "first_use", Comparison: "days_less_than", PathMatch: "exact", Parameters: []enteredParameter{}, Value: "14"},
				{Item: "country", Comparison: "in", PathMatch: "exact", Parameters: []enteredParameter{}, IncludesNoValue: true},
				{Item: "user_property", Comparison: "at_most", PathMatch: "exact", Parameters: []enteredParameter{}, PropertyName: "points", Value: "99.5"},
				{Item: "user_property", Comparison: "days_at_least", PathMatch: "exact", Parameters: []enteredParameter{}, PropertyName: "registered_at", Value: "30"},
				{Item: "user_property", Comparison: "no_value", PathMatch: "exact", Parameters: []enteredParameter{}, PropertyName: "plan"},
			},
		},
	}
	tests := []struct {
		name  string
		popup enteredPopup
	}{
		{name: "website", popup: validPopup()},
		{name: "apps", popup: onApps},
		{name: "results", popup: withResults},
		{name: "audience", popup: withAudience},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := pgtest.NewPool(t)
			pages := NewPages(pool, jst)
			setUserProperties(t, pool, "plan", "points", "registered_at")

			mustSend(t, pages.Create, "", tt.popup)

			got := formOf(t, pages, onlyPopup(t, pool).ID).Popup
			if diff := cmp.Diff(tt.popup, got); diff != "" {
				t.Errorf("GET /api/popups/{id} after registering mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPagesChangeAPopup(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	// The delivery period starts at 2026-12-20 00:00.
	pages.now = func() time.Time { return time.Date(2026, 12, 19, 10, 0, 0, 0, jst) }
	registered := validPopup()
	registered.ShowsAgain, registered.RedisplayDays = true, "1"
	registered.Audience.Groups = [][]enteredCondition{{{Item: "app_version", Comparison: "no_value"}}}
	mustSend(t, pages.Create, "", registered)
	before := onlyPopup(t, pool)
	want := validPopup()
	want.Headline = "Last day of the sale"
	want.Path, want.PathMatch, want.IOSScreen = "", "exact", "HomeViewController"
	want.StartsAt, want.EndsAt = "2026-12-21T00:00", "2026-12-30T23:59"
	want.Priority = "Low"
	want.Audience.Shared = []enteredCondition{{Item: "country", Comparison: "in", PathMatch: "exact", Parameters: []enteredParameter{}, Value: "JP"}}
	want.Compares, want.TreatmentPercent = true, "20"
	want.ConversionEventName, want.ConversionWindowDays = "purchase", "1"

	mustSend(t, pages.Update, before.ID, want)

	if diff := cmp.Diff(want, formOf(t, pages, before.ID).Popup); diff != "" {
		t.Errorf("GET /api/popups/{id} after changing mismatch (-want +got):\n%s", diff)
	}
	if after := onlyPopup(t, pool); !after.RegisteredAt.Equal(before.RegisteredAt) {
		t.Errorf("PUT /api/popups/{id}: registered_at = %v, want %v", after.RegisteredAt, before.RegisteredAt)
	}
}

func TestPagesReturnTheNamesOfUserProperties(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	setUserProperties(t, pool, "points", "plan")

	got := decode[popupForm](t, send(t, NewPages(pool, jst).New, "", nil), http.StatusOK).PropertyNames

	if diff := cmp.Diff([]string{"plan", "points"}, got); diff != "" {
		t.Errorf("GET /api/popups/new: property names mismatch (-want +got):\n%s", diff)
	}
}

func TestPagesGiveThePreviewTheOriginOfTheWebsite(t *testing.T) {
	t.Parallel()
	pages := NewPages(nil, jst)
	pages.WebsiteOrigin = "https://www.example.com"
	rec := httptest.NewRecorder()

	pages.Preview(rec, httptest.NewRequest(http.MethodGet, "/popups/preview", nil))

	if want := `data-website-origin="https://www.example.com"`; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("GET /popups/preview: body does not contain %s:\n%s", want, rec.Body)
	}
}

// loadedDatabase is a database of countries with a loaded file.
type loadedDatabase struct{}

func (loadedDatabase) Loaded() bool { return true }

func TestPagesFindTheCountriesOfUsersWithADatabase(t *testing.T) {
	t.Parallel()
	pages := NewPages(pgtest.NewPool(t), jst)
	pages.CountryDatabase = loadedDatabase{}

	got := decode[popupForm](t, send(t, pages.New, "", nil), http.StatusOK)

	if got.CountriesUnavailable {
		t.Error("GET /api/popups/new with a database of countries: CountriesUnavailable = true, want false")
	}
}

func TestPagesDescribeAnAudience(t *testing.T) {
	t.Parallel()
	pages := NewPages(nil, jst)
	audience := enteredAudience{Shared: []enteredCondition{
		{Item: "country", Comparison: "in", Value: "jp"},
		{Item: "language", Comparison: "in"},
	}}

	got := decode[map[string]string](t, send(t, pages.DescribeAudience, "", audience), http.StatusOK)

	if diff := cmp.Diff(map[string]string{"sentence": "Users whose country is JP"}, got); diff != "" {
		t.Errorf("POST /api/audience-sentence mismatch (-want +got):\n%s", diff)
	}
}

func TestPagesRejectAnInvalidAudience(t *testing.T) {
	t.Parallel()
	pages := NewPages(nil, jst)
	audience := enteredAudience{Shared: []enteredCondition{{Item: "country", Comparison: "in", Value: "JPN"}}}
	want := rejection{Field: "shared.0", Message: "Enter two-letter country codes such as JP, separated by commas."}

	got := decode[rejection](t, send(t, pages.DescribeAudience, "", audience), http.StatusBadRequest)

	if got != want {
		t.Errorf("POST /api/audience-sentence = %+v, want %+v", got, want)
	}
}

func TestPagesListAudiences(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	popup := mustParse(t, validPopup())
	registerPopup(t, pool, popup)
	popup.Audience = Audience{Shared: []Condition{{Item: "behavior", EventName: "add_to_cart", Times: 1, Comparison: "less_than"}}}
	registerPopup(t, pool, popup)
	// The newest popup comes first.
	want := []string{
		"Users who had add_to_cart fewer than 1 time in this session",
		"Every user",
	}

	var got []string
	for _, p := range listed(t, pages) {
		got = append(got, p.Audience)
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GET /api/popups: audiences mismatch (-want +got):\n%s", diff)
	}
}

func TestPagesRejectInvalidPopups(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	popup := validPopup()
	popup.ButtonURL = "javascript:alert(1)"
	want := rejection{Field: "button_url", Message: "Enter a button URL: a path that starts with / or a URL that starts with https."}

	got := decode[rejection](t, send(t, pages.Create, "", popup), http.StatusBadRequest)

	if got != want {
		t.Errorf("POST /api/popups with a script as the button URL = %+v, want %+v", got, want)
	}
	if popups := listed(t, pages); len(popups) != 0 {
		t.Errorf("POST /api/popups with a script as the button URL registered %d popups, want 0", len(popups))
	}
}

func TestPagesRejectInvalidJSON(t *testing.T) {
	t.Parallel()
	pages := NewPages(nil, jst)

	rec := send(t, pages.Create, "", "a string in place of a popup")

	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /api/popups with a string: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestPagesLockValuesAfterTheDeliveryStarts(t *testing.T) {
	t.Parallel()
	registered := validPopup()
	registered.Compares, registered.TreatmentPercent = true, "20"
	registered.ConversionEventName, registered.ConversionWindowDays = "purchase", "1"
	toEveryone := registered
	toEveryone.Compares, toEveryone.TreatmentPercent = false, ""
	// The delivery period starts at 2026-12-20 00:00, and the verdict appears at 2027-01-05 00:00.
	beforeStart := time.Date(2026, 12, 19, 23, 59, 0, 0, jst)
	start := time.Date(2026, 12, 20, 0, 0, 0, 0, jst)
	beforeVerdict := time.Date(2027, 1, 4, 23, 59, 0, 0, jst)
	verdict := time.Date(2027, 1, 5, 0, 0, 0, 0, jst)
	changePercentage := func(p *enteredPopup) { p.TreatmentPercent = "10" }
	changeEvent := func(p *enteredPopup) { p.ConversionEventName = "add_to_cart" }
	extend := func(p *enteredPopup) { p.EndsAt = "2027-01-20T00:00" }
	type locks struct{ Comparison, Conversion, Period bool }

	t.Run("allowed", func(t *testing.T) {
		tests := []struct {
			name   string
			popup  enteredPopup
			now    time.Time
			change func(*enteredPopup)
			want   locks
		}{
			{name: "percentage_before_the_start", popup: registered, now: beforeStart, change: changePercentage},
			{name: "event_before_the_start", popup: registered, now: beforeStart, change: changeEvent},
			{name: "event_without_a_comparison", popup: toEveryone, now: start, change: changeEvent, want: locks{Comparison: true}},
			{name: "period_before_the_verdict", popup: registered, now: beforeVerdict, change: extend, want: locks{Comparison: true, Conversion: true}},
			{name: "headline_after_the_verdict", popup: registered, now: verdict, change: func(p *enteredPopup) { p.Headline = "The sale is over" }, want: locks{Comparison: true, Conversion: true, Period: true}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				pool := pgtest.NewPool(t)
				pages := NewPages(pool, jst)
				pages.now = func() time.Time { return tt.now }
				id := registerPopup(t, pool, mustParse(t, tt.popup))
				form := formOf(t, pages, id)
				want := form.Popup
				tt.change(&want)

				mustSend(t, pages.Update, id, want)

				if got := (locks{form.ComparisonLocked, form.ConversionLocked, form.PeriodLocked}); got != tt.want {
					t.Errorf("GET /api/popups/{id} at %v: locks = %+v, want %+v", tt.now, got, tt.want)
				}
				if diff := cmp.Diff(want, formOf(t, pages, id).Popup); diff != "" {
					t.Errorf("GET /api/popups/{id} after changing mismatch (-want +got):\n%s", diff)
				}
			})
		}
	})

	t.Run("rejected", func(t *testing.T) {
		tests := []struct {
			name   string
			now    time.Time
			change func(*enteredPopup)
			want   rejection
		}{
			{
				name: "percentage_at_the_start", now: start, change: changePercentage,
				want: rejection{Field: "treatment_percent", Message: "The choice to compare the effect and the percentage of the treatment group cannot change after the delivery starts."},
			},
			{
				name: "no_comparison_at_the_start", now: start, change: func(p *enteredPopup) { p.Compares = false },
				want: rejection{Field: "treatment_percent", Message: "The choice to compare the effect and the percentage of the treatment group cannot change after the delivery starts."},
			},
			{
				name: "event_at_the_start", now: start, change: changeEvent,
				want: rejection{Field: "conversion_event_name", Message: "The conversion event and the conversion window cannot change after the delivery of a popup whose effect is compared starts."},
			},
			{
				name: "period_at_the_verdict", now: verdict, change: extend,
				want: rejection{Field: "ends_at", Message: "The delivery period cannot change after the verdict appears."},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				pool := pgtest.NewPool(t)
				pages := NewPages(pool, jst)
				pages.now = func() time.Time { return tt.now }
				id := registerPopup(t, pool, mustParse(t, registered))
				before := formOf(t, pages, id)
				changed := before.Popup
				tt.change(&changed)

				got := decode[rejection](t, send(t, pages.Update, id, changed), http.StatusBadRequest)

				if got != tt.want {
					t.Errorf("PUT /api/popups/{id} at %v = %+v, want %+v", tt.now, got, tt.want)
				}
				if diff := cmp.Diff(before, formOf(t, pages, id)); diff != "" {
					t.Errorf("PUT /api/popups/{id} at %v changed the popup (-before +after):\n%s", tt.now, diff)
				}
			})
		}
	})
}

func TestListPopupsPutsTheNewestFirst(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	older := storePopup(t, pool, nil, "")
	newer := storePopup(t, pool, nil, "")
	want := []string{newer, older}

	popups, err := listPopups(t.Context(), pool)

	if err != nil {
		t.Fatalf("listPopups() failed: %v", err)
	}
	var got []string
	for _, p := range popups {
		got = append(got, p.ID)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("listPopups() IDs mismatch (-want +got):\n%s", diff)
	}
}

func TestPagesReturnNotFoundForUnknownPopups(t *testing.T) {
	t.Parallel()
	pages := NewPages(pgtest.NewPool(t), jst)
	tests := []struct {
		name   string
		handle http.HandlerFunc
		id     string
	}{
		{name: "get_unknown_id", handle: pages.Get, id: "00000000-0000-4000-8000-000000000000"},
		{name: "get_invalid_id", handle: pages.Get, id: "not-a-uuid"},
		{name: "update_unknown_id", handle: pages.Update, id: "00000000-0000-4000-8000-000000000000"},
		{name: "update_invalid_id", handle: pages.Update, id: "not-a-uuid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := send(t, tt.handle, tt.id, validPopup()); rec.Code != http.StatusNotFound {
				t.Errorf("%s with id %q: status = %d, want %d", tt.name, tt.id, rec.Code, http.StatusNotFound)
			}
		})
	}
}

// upload returns the response of pages to the image content.
func upload(pages *Pages, content io.Reader) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	pages.AddImage(rec, httptest.NewRequest(http.MethodPost, "/api/images", content))
	return rec
}

func TestPagesRegisterPopupsWithTheSameImage(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	img := encode(t, "png", 960, 540)
	sum := sha256.Sum256(img)
	want := hex.EncodeToString(sum[:])

	for range 2 {
		popup := validPopup()
		popup.ImageHash = decode[struct{ Hash string }](t, upload(pages, bytes.NewReader(img)), http.StatusOK).Hash
		mustSend(t, pages.Create, "", popup)
	}

	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 2 || popups[0].ImageHash != want || popups[1].ImageHash != want {
		t.Errorf("POST /api/popups twice with the same image: popups = %+v, want 2 popups with the image hash %s", popups, want)
	}
	if _, err := getImage(t.Context(), pool, want); err != nil {
		t.Errorf("POST /api/images twice with the same image: getting the image: %v", err)
	}
}

func TestPagesRejectImagesOverTheLimits(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	tests := []struct {
		name        string
		content     []byte
		wantMessage string
	}{
		{
			name:        "961_wide",
			content:     encode(t, "png", 961, 540),
			wantMessage: "The image must be 960 pixels wide or less. This image is 961 pixels wide.",
		},
		{
			name:        "200001_bytes",
			content:     pad(encode(t, "png", 10, 10), 200_001),
			wantMessage: "The image must be 200KB (200000 bytes) or smaller. Saving photos as JPEG or WebP makes them smaller. This image is 200001 bytes.",
		},
		{
			name:        "over_the_limit_of_the_request",
			content:     pad(encode(t, "png", 10, 10), 2<<20),
			wantMessage: "The image must be 200KB (200000 bytes) or smaller. Saving photos as JPEG or WebP makes them smaller.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := rejection{Field: "image", Message: tt.wantMessage}

			got := decode[rejection](t, upload(pages, bytes.NewReader(tt.content)), http.StatusBadRequest)

			if got != want {
				t.Errorf("POST /api/images = %+v, want %+v", got, want)
			}
			sum := sha256.Sum256(tt.content)
			if _, err := getImage(t.Context(), pool, hex.EncodeToString(sum[:])); !errors.Is(err, errNotFound) {
				t.Errorf("POST /api/images: getting the image: error = %v, want errNotFound", err)
			}
		})
	}
}

func TestPagesStopReadingImagesOverTheLimit(t *testing.T) {
	t.Parallel()
	pages := NewPages(nil, jst)
	counter := &countingReader{r: bytes.NewReader(make([]byte, 8<<20))}
	const wantMaxRead = 2 << 20

	upload(pages, counter)

	if counter.n > wantMaxRead {
		t.Errorf("POST /api/images with 8MiB: read %d bytes, want at most %d", counter.n, wantMaxRead)
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestPagesChangeTheImage(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	hash := storeImage(t, pool, encode(t, "png", 960, 540))
	const url = "https://cdn.example.com/sale.png"
	type image struct{ hash, url string }
	tests := []struct {
		name         string
		before, want image
	}{
		{name: "remove_the_uploaded_image", before: image{hash: hash}},
		{name: "replace_the_uploaded_image_with_a_url", before: image{hash: hash}, want: image{url: url}},
		{name: "clear_the_url", before: image{url: url}},
		{name: "replace_the_url_with_an_uploaded_image", before: image{url: url}, want: image{hash: hash}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			popup := validPopup()
			popup.ImageHash, popup.ImageURL = tt.before.hash, tt.before.url
			id := registerPopup(t, pool, mustParse(t, popup))
			popup.ImageHash, popup.ImageURL = tt.want.hash, tt.want.url

			mustSend(t, pages.Update, id, popup)

			if diff := cmp.Diff(popup, formOf(t, pages, id).Popup); diff != "" {
				t.Errorf("GET /api/popups/{id} after changing the image mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPagesRejectAnImageFileWithAURL(t *testing.T) {
	t.Parallel()
	pages := NewPages(nil, jst)
	popup := validPopup()
	popup.ImageHash = strings.Repeat("0a", 32)
	popup.ImageURL = "https://cdn.example.com/sale.png"
	want := rejection{Field: "image", Message: "Specify the image with either a file or a URL, not both."}

	got := decode[rejection](t, send(t, pages.Create, "", popup), http.StatusBadRequest)

	if got != want {
		t.Errorf("POST /api/popups with an image hash and URL = %+v, want %+v", got, want)
	}
}

// storePopup stores a popup with the same values as validPopup, with image or imageURL as its image if given, and returns its ID.
func storePopup(t *testing.T, pool *pgxpool.Pool, image []byte, imageURL string) string {
	t.Helper()
	p := Popup{
		Headline:    "Year-end sale now on",
		Body:        "10% off everything. Until December 31.",
		ImageURL:    imageURL,
		ButtonLabel: "Shop the sale",
		ButtonURL:   "/sale",
		ButtonColor: "#1f3a93",
		Path:        "/items/",
		PathMatch:   "prefix",
		StartsAt:    time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:      time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		Priority:    2,
	}
	if image != nil {
		p.ImageHash = storeImage(t, pool, image)
	}
	id, err := insertPopup(t.Context(), pool, p)
	if err != nil {
		t.Fatalf("storing a popup: %v", err)
	}
	return id
}
