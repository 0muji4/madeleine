//go:build integration

package popup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/net/html"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

func TestPagesRegisterAPopupAndListIt(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	form := validForm()
	wantStartsAt := time.Date(2026, 12, 20, 0, 0, 0, 0, jst)
	wantEndsAt := time.Date(2026, 12, 31, 23, 59, 0, 0, jst)
	wantListed := []string{"Year-end sale now on", "/items/ (prefix match)", "2026-12-20 00:00 – 2026-12-31 23:59"}
	rec := httptest.NewRecorder()

	pages.Create(rec, formRequest("/popups", form))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /popups: status = %d, want %d\n%s", rec.Code, http.StatusSeeOther, rec.Body)
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 1 {
		t.Fatalf("POST /popups: registered %d popups, want 1", len(popups))
	}
	if got := popups[0]; !got.StartsAt.Equal(wantStartsAt) || !got.EndsAt.Equal(wantEndsAt) {
		t.Errorf("POST /popups: stored period = %v to %v, want %v to %v", got.StartsAt, got.EndsAt, wantStartsAt, wantEndsAt)
	}
	rec = httptest.NewRecorder()
	pages.List(rec, httptest.NewRequest(http.MethodGet, "/popups", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /popups: status = %d, want %d", rec.Code, http.StatusOK)
	}
	for _, want := range wantListed {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET /popups: body does not contain %q:\n%s", want, rec.Body)
		}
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

// emptyParameterRows enters in form the event parameter condition rows from to 5, which are empty and belong to the audience row condition.
func emptyParameterRows(form url.Values, from int, condition string) {
	for row := from; row <= 5; row++ {
		enterParameter(form, row, map[string]string{"condition": condition, "name": "", "comparison": "in", "value": ""})
	}
}

func TestPagesShowTheRegisteredAudience(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	setUserProperties(t, pool, "plan", "points", "registered_at")
	want := validForm()
	want["group"] = []string{"1", "2"}
	want.Set("new_item.1", "behavior")
	want.Set("new_item.2", "behavior")
	enterCondition(want, 1, map[string]string{"item": "language", "place": "0", "comparison": "not_in", "value": "ja, en-us", "no_value": "1"})
	enterCondition(want, 2, map[string]string{"item": "first_use", "place": "0", "comparison": "from", "time": "2026-01-01T00:00", "value": ""})
	enterCondition(want, 3, map[string]string{"item": "behavior", "place": "1", "comparison": "at_least", "times": "3", "event_name": "", "path": "/items/", "path_match": "prefix", "past_days": ""})
	enterCondition(want, 4, map[string]string{"item": "behavior", "place": "1", "comparison": "less_than", "times": "1", "event_name": "add_to_cart", "path": "", "path_match": "exact", "past_days": "7"})
	enterCondition(want, 5, map[string]string{"item": "app_version", "place": "1", "comparison": "before", "value": "3.10.0"})
	enterCondition(want, 6, map[string]string{"item": "first_use", "place": "2", "comparison": "days_less_than", "time": "", "value": "14"})
	enterCondition(want, 7, map[string]string{"item": "country", "place": "2", "comparison": "in", "value": "", "no_value": "1"})
	enterCondition(want, 8, map[string]string{"item": "user_property", "place": "2", "comparison": "at_most", "property_name": "points", "value": "99.5"})
	enterCondition(want, 9, map[string]string{"item": "user_property", "place": "2", "comparison": "days_at_least", "property_name": "registered_at", "value": "30"})
	enterCondition(want, 10, map[string]string{"item": "user_property", "place": "2", "comparison": "no_value", "property_name": "plan", "value": ""})
	enterParameter(want, 1, map[string]string{"condition": "4", "name": "category", "comparison": "in", "value": "sneakers, sandals", "no_value": "1"})
	enterParameter(want, 2, map[string]string{"condition": "4", "name": "price", "comparison": "at_least", "value": "10000"})
	enterParameter(want, 3, map[string]string{"condition": "4", "name": "gift", "comparison": "is", "value": "false"})
	enterParameter(want, 4, map[string]string{"condition": "4", "name": "coupon", "comparison": "no_value", "value": ""})
	// An empty row belongs to the first audience row with a condition on behavior.
	emptyParameterRows(want, 5, "3")
	rec := httptest.NewRecorder()
	pages.Create(rec, formRequest("/popups", want))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /popups: status = %d, want %d\n%s", rec.Code, http.StatusSeeOther, rec.Body)
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	id := popups[0].ID
	req := httptest.NewRequest(http.MethodGet, "/popups/"+id, nil)
	req.SetPathValue("id", id)
	rec = httptest.NewRecorder()

	pages.Edit(rec, req)

	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("GET /popups/%s: submitted form mismatch (-want +got):\n%s", id, diff)
	}
}

func TestPagesChangeTheAudienceWithButtons(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	country := map[string]string{"item": "country", "comparison": "in", "value": "JP"}
	language := map[string]string{"item": "language", "comparison": "not_in", "value": "ja"}
	tests := []struct {
		name string
		// button and value are the name and the value of the pressed button.
		button, value string
		enter         func(form url.Values)
		want          func(form url.Values)
		wantText      string
	}{
		{
			name:   "add_a_condition_to_a_group",
			button: "add_condition", value: "1",
			enter: func(form url.Values) {
				form["group"] = []string{"1"}
				form.Set("new_item.1", "language")
				enterCondition(form, 1, country)
				form.Set(conditionField(1, "place"), "0")
			},
			want: func(form url.Values) {
				form["group"] = []string{"1"}
				form.Set("new_item.1", "behavior")
				enterCondition(form, 1, country)
				form.Set(conditionField(1, "place"), "0")
				enterCondition(form, 2, map[string]string{"item": "language", "place": "1", "comparison": "in", "value": ""})
			},
			wantText: "Users whose country is JP",
		},
		{
			name:   "add_a_group",
			button: "add_group", value: "1",
			enter:    func(form url.Values) {},
			want:     func(form url.Values) { form["group"] = []string{"1"}; form.Set("new_item.1", "behavior") },
			wantText: "Every user",
		},
		{
			name:   "remove_a_condition",
			button: "remove_condition", value: "1",
			enter: func(form url.Values) {
				form["group"] = []string{"1"}
				form.Set("new_item.1", "behavior")
				enterCondition(form, 1, country)
				form.Set(conditionField(1, "place"), "0")
				enterCondition(form, 2, language)
				form.Set(conditionField(2, "place"), "1")
			},
			want: func(form url.Values) {
				form["group"] = []string{"1"}
				form.Set("new_item.1", "behavior")
				enterCondition(form, 1, language)
				form.Set(conditionField(1, "place"), "1")
			},
			wantText: "Users whose language is not ja",
		},
		{
			name:   "update_the_description_of_a_rejected_condition",
			button: "update_description", value: "1",
			enter: func(form url.Values) {
				enterCondition(form, 1, map[string]string{"item": "country", "place": "0", "comparison": "in", "value": "JPN"})
			},
			want: func(form url.Values) {
				enterCondition(form, 1, map[string]string{"item": "country", "place": "0", "comparison": "in", "value": "JPN"})
			},
			wantText: "Condition 1: enter two-letter country codes such as JP, separated by commas.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form, want := validForm(), validForm()
			// The buttons work before the marketer enters the required fields.
			form.Set("headline", "")
			want.Set("headline", "")
			tt.enter(form)
			tt.want(want)
			form.Set(tt.button, tt.value)
			rec := httptest.NewRecorder()

			pages.Create(rec, formRequest("/popups", form))

			if rec.Code != http.StatusOK {
				t.Errorf("POST /popups with %s=%s: status = %d, want %d", tt.button, tt.value, rec.Code, http.StatusOK)
			}
			if !strings.Contains(rec.Body.String(), "<strong>"+tt.wantText+"</strong>") {
				t.Errorf("POST /popups with %s=%s: body does not contain %q:\n%s", tt.button, tt.value, tt.wantText, rec.Body)
			}
			if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
				t.Errorf("POST /popups with %s=%s: submitted form mismatch (-want +got):\n%s", tt.button, tt.value, diff)
			}
		})
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 0 {
		t.Errorf("POST /popups with the buttons of the audience registered %d popups, want 0", len(popups))
	}
}

func TestPagesKeepTheUploadedImageWhenChangingTheAudience(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	image := encode(t, "png", 960, 540)
	form := validForm()
	form.Set("add_group", "1")
	withGroup := httptest.NewRecorder()
	registered := httptest.NewRecorder()

	pages.Create(withGroup, multipartRequest(t, "/popups", form, image))
	pages.Create(registered, multipartRequest(t, "/popups", submittedValues(t, withGroup.Body), nil))

	if registered.Code != http.StatusSeeOther {
		t.Fatalf("POST /popups with the form after adding a group: status = %d, want %d\n%s", registered.Code, http.StatusSeeOther, registered.Body)
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	sum := sha256.Sum256(image)
	if want := hex.EncodeToString(sum[:]); len(popups) != 1 || popups[0].ImageHash != want {
		t.Errorf("POST /popups with the form after adding a group: popups = %+v, want 1 popup with image hash %s", popups, want)
	}
}

func TestPagesPreviewTheEnteredPopupWithoutRegisteringIt(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	pages.WebsiteOrigin = "https://www.example.com"
	image := encode(t, "png", 960, 540)
	sum := sha256.Sum256(image)
	hash := hex.EncodeToString(sum[:])
	form, want := validForm(), validForm()
	// The button works before the marketer enters the required fields that the preview does not show.
	form.Set("path", "")
	want.Set("path", "")
	want.Set("image_hash", hash)
	form.Set("update_preview", "1")
	rec := httptest.NewRecorder()

	pages.Create(rec, multipartRequest(t, "/popups", form, image))

	if rec.Code != http.StatusOK {
		t.Errorf("POST /popups with update_preview: status = %d, want %d", rec.Code, http.StatusOK)
	}
	for _, text := range []string{
		"<h2>Year-end sale now on</h2>",
		"<p>10% off everything. Until December 31.</p>",
		`<img src="/madeleine/images/` + hash + `" alt="">`,
		`<a href="https://www.example.com/sale" target="_blank" rel="noreferrer">Shop the sale</a>`,
	} {
		if got := strings.Count(rec.Body.String(), text); got != 2 {
			t.Errorf("POST /popups with update_preview: body contains %q %d times, want 2, for a computer and a smartphone:\n%s", text, got, rec.Body)
		}
	}
	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("POST /popups with update_preview: submitted form mismatch (-want +got):\n%s", diff)
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 0 {
		t.Errorf("POST /popups with update_preview registered %d popups, want 0", len(popups))
	}
}

func TestPagesPreviewARegisteredPopupWithoutChangingIt(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	id := storePopup(t, pool, nil, "")
	target := "/popups/" + id
	form := validForm()
	form.Set("headline", "Sale ends today")
	form.Set("update_preview", "1")
	open := httptest.NewRequest(http.MethodGet, target, nil)
	open.SetPathValue("id", id)
	update := formRequest(target, form)
	update.SetPathValue("id", id)
	opened, updated := httptest.NewRecorder(), httptest.NewRecorder()

	pages.Edit(opened, open)
	pages.Update(updated, update)

	if want := "<h2>Year-end sale now on</h2>"; !strings.Contains(opened.Body.String(), want) {
		t.Errorf("GET %s: body does not contain %q:\n%s", target, want, opened.Body)
	}
	if want := "<h2>Sale ends today</h2>"; !strings.Contains(updated.Body.String(), want) {
		t.Errorf("POST %s with update_preview: body does not contain %q:\n%s", target, want, updated.Body)
	}
	popup, err := getPopup(t.Context(), pool, id)
	if err != nil {
		t.Fatalf("getting the popup: %v", err)
	}
	if want := "Year-end sale now on"; popup.Headline != want {
		t.Errorf("POST %s with update_preview: registered headline = %q, want %q", target, popup.Headline, want)
	}
}

func TestPagesShowWhyThePreviewRejectsAnImage(t *testing.T) {
	t.Parallel()
	pages := NewPages(pgtest.NewPool(t), jst)
	form := validForm()
	form.Set("update_preview", "1")
	want := "The image must be 960 pixels wide or less. This image is 961 pixels wide."
	rec := httptest.NewRecorder()

	pages.Create(rec, multipartRequest(t, "/popups", form, encode(t, "png", 961, 540)))

	if !strings.Contains(rec.Body.String(), want) {
		t.Errorf("POST /popups with update_preview: body does not contain %q:\n%s", want, rec.Body)
	}
}

func TestPagesShowNoPreviewBeforeAValueIsEntered(t *testing.T) {
	t.Parallel()
	pages := NewPages(pgtest.NewPool(t), jst)
	rec := httptest.NewRecorder()

	pages.NewForm(rec, httptest.NewRequest(http.MethodGet, "/popups/new", nil))

	if strings.Contains(rec.Body.String(), "shadowrootmode") {
		t.Errorf("GET /popups/new: body has a preview:\n%s", rec.Body)
	}
}

// loadedDatabase is a database of countries with a loaded file.
type loadedDatabase struct{}

func (loadedDatabase) Loaded() bool { return true }

func TestPagesWarnWithoutADatabaseOfCountries(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	const warning = "the country of every user has no value"
	tests := []struct {
		name     string
		database interface{ Loaded() bool }
		want     bool
	}{
		{name: "no_database", database: nil, want: true},
		{name: "loaded_database", database: loadedDatabase{}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages := NewPages(pool, jst)
			pages.CountryDatabase = tt.database
			rec := httptest.NewRecorder()

			pages.NewForm(rec, httptest.NewRequest(http.MethodGet, "/popups/new", nil))

			if got := strings.Contains(rec.Body.String(), warning); got != tt.want {
				t.Errorf("GET /popups/new: body contains %q = %t, want %t", warning, got, tt.want)
			}
		})
	}
}

func TestPagesReplaceTheAudience(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	popup, err := parseForm(validForm(), jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	popup.Audience = Audience{
		Shared: []Condition{{Item: "behavior", EventName: "add_to_cart", Times: 1, Comparison: "at_least", ParameterConditions: []ParameterCondition{{Name: "gift", Comparison: "no_value"}}}},
		Groups: [][]Condition{{{Item: "app_version", Comparison: "no_value"}}},
	}
	id := registerPopup(t, pool, popup)
	target := "/popups/" + id
	want := validForm()
	enterCondition(want, 1, map[string]string{"item": "country", "place": "0", "comparison": "in", "value": "JP"})
	update := formRequest(target, want)
	update.SetPathValue("id", id)
	edit := httptest.NewRequest(http.MethodGet, target, nil)
	edit.SetPathValue("id", id)
	rec := httptest.NewRecorder()

	pages.Update(httptest.NewRecorder(), update)
	pages.Edit(rec, edit)

	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("GET %s after changing: submitted form mismatch (-want +got):\n%s", target, diff)
	}
}

func TestPagesChangeTheDaysBeforeShowingAgain(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	registered := validForm()
	registered.Set("redisplay", "again")
	registered.Set("redisplay_days", "1")
	want := validForm()
	want.Set("redisplay", "again")
	want.Set("redisplay_days", "7")
	// The end of the cell follows the text, so that "1 days" does not count as "1 day".
	const wantRegisteredListed, wantListed = "Shown again every 1 day</td>", "Shown again every 7 days</td>"
	pages.Create(httptest.NewRecorder(), formRequest("/popups", registered))
	registeredList := httptest.NewRecorder()
	pages.List(registeredList, httptest.NewRequest(http.MethodGet, "/popups", nil))
	popups, err := listPopups(t.Context(), pool)
	if err != nil || len(popups) != 1 {
		t.Fatalf("listing popups after POST /popups: %v, %d popups", err, len(popups))
	}
	target := "/popups/" + popups[0].ID
	update := formRequest(target, want)
	update.SetPathValue("id", popups[0].ID)
	edit := httptest.NewRequest(http.MethodGet, target, nil)
	edit.SetPathValue("id", popups[0].ID)
	rec := httptest.NewRecorder()
	list := httptest.NewRecorder()

	pages.Update(httptest.NewRecorder(), update)
	pages.Edit(rec, edit)
	pages.List(list, httptest.NewRequest(http.MethodGet, "/popups", nil))

	if !strings.Contains(registeredList.Body.String(), wantRegisteredListed) {
		t.Errorf("GET /popups after registering: body does not contain %q:\n%s", wantRegisteredListed, registeredList.Body)
	}
	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("GET %s after changing: submitted form mismatch (-want +got):\n%s", target, diff)
	}
	if !strings.Contains(list.Body.String(), wantListed) {
		t.Errorf("GET /popups after changing: body does not contain %q:\n%s", wantListed, list.Body)
	}
}

func TestPagesOfferTheMediumPriorityForANewPopup(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	const want = "2"
	rec := httptest.NewRecorder()

	pages.NewForm(rec, httptest.NewRequest(http.MethodGet, "/popups/new", nil))

	if got := submittedValues(t, rec.Body).Get("priority"); got != want {
		t.Errorf("GET /popups/new: submitted priority = %q, want %q", got, want)
	}
}

func TestPagesChangeThePriority(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	registered := validForm()
	registered.Set("priority", "3")
	want := validForm()
	want.Set("priority", "1")
	const wantRegisteredListed, wantListed = "<td>High</td>", "<td>Low</td>"
	pages.Create(httptest.NewRecorder(), formRequest("/popups", registered))
	registeredList := httptest.NewRecorder()
	pages.List(registeredList, httptest.NewRequest(http.MethodGet, "/popups", nil))
	popups, err := listPopups(t.Context(), pool)
	if err != nil || len(popups) != 1 {
		t.Fatalf("listing popups after POST /popups: %v, %d popups", err, len(popups))
	}
	target := "/popups/" + popups[0].ID
	update := formRequest(target, want)
	update.SetPathValue("id", popups[0].ID)
	edit := httptest.NewRequest(http.MethodGet, target, nil)
	edit.SetPathValue("id", popups[0].ID)
	rec := httptest.NewRecorder()
	list := httptest.NewRecorder()

	pages.Update(httptest.NewRecorder(), update)
	pages.Edit(rec, edit)
	pages.List(list, httptest.NewRequest(http.MethodGet, "/popups", nil))

	if !strings.Contains(registeredList.Body.String(), wantRegisteredListed) {
		t.Errorf("GET /popups after registering: body does not contain %q:\n%s", wantRegisteredListed, registeredList.Body)
	}
	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("GET %s after changing: submitted form mismatch (-want +got):\n%s", target, diff)
	}
	if !strings.Contains(list.Body.String(), wantListed) {
		t.Errorf("GET /popups after changing: body does not contain %q:\n%s", wantListed, list.Body)
	}
}

func TestPagesRejectInvalidDaysBeforeShowingAgain(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	const wantMessage = "Enter an integer from 1 to 365 as the days before showing the popup again."
	tests := []struct {
		name string
		days string
	}{
		{name: "no_days", days: ""},
		{name: "366_days", days: "366"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form.Set("redisplay", "again")
			form.Set("redisplay_days", tt.days)
			rec := httptest.NewRecorder()

			pages.Create(rec, formRequest("/popups", form))

			if rec.Code != http.StatusBadRequest {
				t.Errorf("POST /popups with %s: status = %d, want %d", tt.name, rec.Code, http.StatusBadRequest)
			}
			if !strings.Contains(rec.Body.String(), wantMessage) {
				t.Errorf("POST /popups with %s: body does not contain %q:\n%s", tt.name, wantMessage, rec.Body)
			}
			// The form keeps the choice of showing the popup again and the days entered, so that the marketer only needs to correct the days.
			if diff := cmp.Diff(form, submittedValues(t, rec.Body)); diff != "" {
				t.Errorf("POST /popups with %s: submitted form mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestPagesListAudiences(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	popup, err := parseForm(validForm(), jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	registerPopup(t, pool, popup)
	popup.Audience = Audience{Shared: []Condition{{Item: "behavior", EventName: "add_to_cart", Times: 1, Comparison: "less_than"}}}
	registerPopup(t, pool, popup)
	want := []string{
		"<td>Every user</td>",
		"<td>Users who had add_to_cart fewer than 1 time in this session</td>",
	}
	rec := httptest.NewRecorder()

	pages.List(rec, httptest.NewRequest(http.MethodGet, "/popups", nil))

	for _, w := range want {
		if !strings.Contains(rec.Body.String(), w) {
			t.Errorf("GET /popups: body does not contain %q:\n%s", w, rec.Body)
		}
	}
}

func TestPagesShowRejectedConditionsAsEntered(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	form := validForm()
	enterCondition(form, 1, map[string]string{"item": "behavior", "place": "0", "comparison": "at_least", "times": "1", "event_name": "add_to_cart", "path": "", "path_match": "exact", "past_days": "31"})
	enterParameter(form, 1, map[string]string{"condition": "1", "name": "price", "comparison": "at_least", "value": "10000 yen"})
	emptyParameterRows(form, 2, "1")
	// A number that could not be parsed is shown as an empty input.
	want := maps.Clone(form)
	want.Set(parameterField(1, "value"), "")
	const wantMessage = `<p role="alert">Condition 1: enter an integer from 1 to 30 as the past days, or leave it empty.</p>`
	rec := httptest.NewRecorder()

	pages.Create(rec, formRequest("/popups", form))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /popups with an invalid condition: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), wantMessage) {
		t.Errorf("POST /popups with an invalid condition: body does not contain %q:\n%s", wantMessage, rec.Body)
	}
	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("POST /popups with an invalid condition: submitted form mismatch (-want +got):\n%s", diff)
	}
}

func TestPagesChangeTheControlGroupAndTheConversionEvent(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	// The delivery period starts at 2026-12-20 00:00.
	pages.now = func() time.Time { return time.Date(2026, 12, 19, 10, 0, 0, 0, jst) }
	popup, err := parseForm(validForm(), jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	id := registerPopup(t, pool, popup)
	target := "/popups/" + id
	want := validForm()
	want.Set("holdout_percent", "20")
	want.Set("conversion_event_name", "purchase")
	want.Set("conversion_window_days", "1")
	wantListed := []string{"<td>20%</td>", `<a href="/popups/` + id + `/results">Results</a>`}
	update := formRequest(target, want)
	update.SetPathValue("id", id)
	edit := httptest.NewRequest(http.MethodGet, target, nil)
	edit.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	list := httptest.NewRecorder()

	pages.Update(httptest.NewRecorder(), update)
	pages.Edit(rec, edit)
	pages.List(list, httptest.NewRequest(http.MethodGet, "/popups", nil))

	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("GET %s after changing: submitted form mismatch (-want +got):\n%s", target, diff)
	}
	for _, w := range wantListed {
		if !strings.Contains(list.Body.String(), w) {
			t.Errorf("GET /popups: body does not contain %q:\n%s", w, list.Body)
		}
	}
}

func TestPagesLockTheConversionEventAfterADeliveryWithAControlGroupStarts(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	registered := validForm()
	registered.Set("holdout_percent", "20")
	registered.Set("conversion_event_name", "purchase")
	registered.Set("conversion_window_days", "7")
	popup, err := parseForm(registered, jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	registered.Set("holdout_percent", "0")
	withoutControlGroup, err := parseForm(registered, jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	changed := validForm()
	changed.Set("holdout_percent", "20")
	changed.Set("conversion_event_name", "add_to_cart")
	changed.Set("conversion_window_days", "7")
	changedWithoutControlGroup := validForm()
	changedWithoutControlGroup.Set("conversion_event_name", "add_to_cart")
	changedWithoutControlGroup.Set("conversion_window_days", "7")
	const wantMessage = "The conversion event and the conversion window cannot change after the delivery of a popup with a control group starts."
	// The delivery period starts at 2026-12-20 00:00.
	tests := []struct {
		name       string
		id         string
		form       url.Values
		now        time.Time
		wantStatus int
		wantEvent  string
	}{
		{name: "a_minute_before_the_start", id: registerPopup(t, pool, popup), form: changed, now: time.Date(2026, 12, 19, 23, 59, 0, 0, jst), wantStatus: http.StatusSeeOther, wantEvent: "add_to_cart"},
		{name: "at_the_start", id: registerPopup(t, pool, popup), form: changed, now: time.Date(2026, 12, 20, 0, 0, 0, 0, jst), wantStatus: http.StatusBadRequest, wantEvent: "purchase"},
		{name: "without_a_control_group_at_the_start", id: registerPopup(t, pool, withoutControlGroup), form: changedWithoutControlGroup, now: time.Date(2026, 12, 20, 0, 0, 0, 0, jst), wantStatus: http.StatusSeeOther, wantEvent: "add_to_cart"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages.now = func() time.Time { return tt.now }
			update := formRequest("/popups/"+tt.id, tt.form)
			update.SetPathValue("id", tt.id)
			rec := httptest.NewRecorder()

			pages.Update(rec, update)
			stored, err := getPopup(t.Context(), pool, tt.id)

			if rec.Code != tt.wantStatus {
				t.Errorf("POST /popups/%s at %v: status = %d, want %d", tt.id, tt.now, rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusBadRequest {
				body := rec.Body.String()
				if !strings.Contains(body, wantMessage) {
					t.Errorf("POST /popups/%s at %v: body does not contain %q:\n%s", tt.id, tt.now, wantMessage, body)
				}
				if got := submittedValues(t, strings.NewReader(body)).Get("conversion_event_name"); got != "purchase" {
					t.Errorf("POST /popups/%s at %v: the form shows the conversion event %q, want the registered %q", tt.id, tt.now, got, "purchase")
				}
			}
			if err != nil {
				t.Fatalf("getting the popup: %v", err)
			}
			if stored.ConversionEventName != tt.wantEvent {
				t.Errorf("POST /popups/%s at %v: conversion event = %q, want %q", tt.id, tt.now, stored.ConversionEventName, tt.wantEvent)
			}
		})
	}
}

func TestPagesLockTheControlGroupPercentageAfterTheDeliveryStarts(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	registered := validForm()
	registered.Set("holdout_percent", "20")
	popup, err := parseForm(registered, jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	changed := validForm()
	const wantMessage = "The control group percentage cannot change after the delivery starts."
	// The delivery period starts at 2026-12-20 00:00.
	tests := []struct {
		name        string
		id          string
		now         time.Time
		wantStatus  int
		wantPercent int
	}{
		{name: "a_minute_before_the_start", id: registerPopup(t, pool, popup), now: time.Date(2026, 12, 19, 23, 59, 0, 0, jst), wantStatus: http.StatusSeeOther, wantPercent: 0},
		{name: "at_the_start", id: registerPopup(t, pool, popup), now: time.Date(2026, 12, 20, 0, 0, 0, 0, jst), wantStatus: http.StatusBadRequest, wantPercent: 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages.now = func() time.Time { return tt.now }
			update := formRequest("/popups/"+tt.id, changed)
			update.SetPathValue("id", tt.id)
			rec := httptest.NewRecorder()

			pages.Update(rec, update)
			stored, err := getPopup(t.Context(), pool, tt.id)

			if rec.Code != tt.wantStatus {
				t.Errorf("POST /popups/%s at %v: status = %d, want %d", tt.id, tt.now, rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusBadRequest {
				body := rec.Body.String()
				if !strings.Contains(body, wantMessage) {
					t.Errorf("POST /popups/%s at %v: body does not contain %q:\n%s", tt.id, tt.now, wantMessage, body)
				}
				if got := submittedValues(t, strings.NewReader(body)).Get("holdout_percent"); got != "20" {
					t.Errorf("POST /popups/%s at %v: the form shows the percentage %q, want the registered %q", tt.id, tt.now, got, "20")
				}
			}
			if err != nil {
				t.Fatalf("getting the popup: %v", err)
			}
			if stored.HoldoutPercent != tt.wantPercent {
				t.Errorf("POST /popups/%s at %v: percentage = %d, want %d", tt.id, tt.now, stored.HoldoutPercent, tt.wantPercent)
			}
		})
	}
}

func TestPagesRejectAControlGroupPercentageOver50(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	form := validForm()
	form.Set("holdout_percent", "51")
	const wantMessage = "Enter an integer from 0 to 50 as the control group percentage."
	rec := httptest.NewRecorder()

	pages.Create(rec, formRequest("/popups", form))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /popups with 51%%: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), wantMessage) {
		t.Errorf("POST /popups with 51%%: body does not contain %q:\n%s", wantMessage, rec.Body)
	}
	if diff := cmp.Diff(form, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("POST /popups with 51%%: submitted form mismatch (-want +got):\n%s", diff)
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 0 {
		t.Errorf("POST /popups with 51%% registered %d popups, want 0", len(popups))
	}
}

func TestPagesRegisterAnAppPopupAndShowIt(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	want := validForm()
	want["platform"] = []string{"ios", "android"}
	want.Set("path", "")
	want.Set("path_match", "exact")
	want.Set("ios_screen", "HomeViewController")
	want.Set("android_screen", "HomeActivity")
	wantListed := "iOS app: HomeViewController<br>Android app: HomeActivity"
	rec := httptest.NewRecorder()

	pages.Create(rec, formRequest("/popups", want))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /popups: status = %d, want %d\n%s", rec.Code, http.StatusSeeOther, rec.Body)
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 1 {
		t.Fatalf("POST /popups: registered %d popups, want 1", len(popups))
	}
	id := popups[0].ID
	edit := httptest.NewRequest(http.MethodGet, "/popups/"+id, nil)
	edit.SetPathValue("id", id)
	rec = httptest.NewRecorder()
	pages.Edit(rec, edit)
	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("GET /popups/%s: submitted form mismatch (-want +got):\n%s", id, diff)
	}
	rec = httptest.NewRecorder()
	pages.List(rec, httptest.NewRequest(http.MethodGet, "/popups", nil))
	if !strings.Contains(rec.Body.String(), wantListed) {
		t.Errorf("GET /popups: body does not contain %q:\n%s", wantListed, rec.Body)
	}
}

func TestPagesChangeWhereToShow(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	registered, err := parseForm(validForm(), jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	id := registerPopup(t, pool, registered)
	target := "/popups/" + id
	want := validForm()
	want["platform"] = []string{"ios"}
	want.Set("path", "")
	want.Set("path_match", "exact")
	want.Set("ios_screen", "HomeViewController")
	update := formRequest(target, want)
	update.SetPathValue("id", id)
	edit := httptest.NewRequest(http.MethodGet, target, nil)
	edit.SetPathValue("id", id)
	rec := httptest.NewRecorder()

	pages.Update(httptest.NewRecorder(), update)
	pages.Edit(rec, edit)

	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("GET %s after changing: submitted form mismatch (-want +got):\n%s", target, diff)
	}
}

func TestPagesRejectAnEmptyScreenName(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	form := validForm()
	form["platform"] = []string{"web", "ios"}
	const wantMessage = "Enter the screen name in the iOS app."
	rec := httptest.NewRecorder()

	pages.Create(rec, formRequest("/popups", form))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /popups without the iOS screen name: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), wantMessage) {
		t.Errorf("POST /popups without the iOS screen name: body does not contain %q:\n%s", wantMessage, rec.Body)
	}
	if diff := cmp.Diff(form, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("POST /popups without the iOS screen name: submitted form mismatch (-want +got):\n%s", diff)
	}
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

func TestPagesRejectUnsafeButtonURLs(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	tests := []struct {
		name      string
		buttonURL string
	}{
		{name: "javascript", buttonURL: "javascript:alert(1)"},
		{name: "protocol_relative", buttonURL: "//evil.example/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form.Set("button_url", tt.buttonURL)
			rec := httptest.NewRecorder()

			pages.Create(rec, formRequest("/popups", form))

			if rec.Code != http.StatusBadRequest {
				t.Errorf("POST /popups with button_url=%q: status = %d, want %d", tt.buttonURL, rec.Code, http.StatusBadRequest)
			}
		})
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 0 {
		t.Errorf("POST /popups with unsafe button URLs registered %d popups, want 0", len(popups))
	}
}

func TestPagesKeepRegisteredAtWhenChangingAPopup(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	id := storePopup(t, pool, nil, "")
	before, err := getPopup(t.Context(), pool, id)
	if err != nil {
		t.Fatalf("reading the stored popup: %v", err)
	}
	target := "/popups/" + id
	form := validForm()
	form.Set("ends_at", "2026-12-25T23:59")
	wantEndsAt := time.Date(2026, 12, 25, 23, 59, 0, 0, jst)
	wantRegisteredAt := before.RegisteredAt
	req := formRequest(target, form)
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()

	pages.Update(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST %s: status = %d, want %d\n%s", target, rec.Code, http.StatusSeeOther, rec.Body)
	}
	after, err := getPopup(t.Context(), pool, id)
	if err != nil {
		t.Fatalf("reading the changed popup: %v", err)
	}
	if !after.EndsAt.Equal(wantEndsAt) {
		t.Errorf("POST %s: ends_at = %v, want %v", target, after.EndsAt, wantEndsAt)
	}
	if !after.RegisteredAt.Equal(wantRegisteredAt) {
		t.Errorf("POST %s: registered_at = %v, want %v", target, after.RegisteredAt, wantRegisteredAt)
	}
}

func TestPagesShowTheFormOfAPopup(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	id := storePopup(t, pool, nil, "")
	target := "/popups/" + id
	wantBody := `name="starts_at" value="2026-12-20T00:00"`
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()

	pages.Edit(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d", target, rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), wantBody) {
		t.Errorf("GET %s: body does not contain %q:\n%s", target, wantBody, rec.Body)
	}
}

func TestPagesShowTheImageURLOfAPopup(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	id := storePopup(t, pool, nil, "https://cdn.example.com/sale.png")
	target := "/popups/" + id
	wantBody := `name="image_url" value="https://cdn.example.com/sale.png"`
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()

	pages.Edit(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d", target, rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), wantBody) {
		t.Errorf("GET %s: body does not contain %q:\n%s", target, wantBody, rec.Body)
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
		{name: "edit_unknown_id", handle: pages.Edit, id: "00000000-0000-4000-8000-000000000000"},
		{name: "edit_invalid_id", handle: pages.Edit, id: "not-a-uuid"},
		{name: "update_unknown_id", handle: pages.Update, id: "00000000-0000-4000-8000-000000000000"},
		{name: "update_invalid_id", handle: pages.Update, id: "not-a-uuid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := formRequest("/popups/"+tt.id, validForm())
			req.SetPathValue("id", tt.id)
			rec := httptest.NewRecorder()

			tt.handle(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Errorf("%s with id %q: status = %d, want %d", tt.name, tt.id, rec.Code, http.StatusNotFound)
			}
		})
	}
}

func TestPagesRegisterPopupsWithTheSameImage(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	img := encode(t, "png", 960, 540)
	sum := sha256.Sum256(img)
	wantHash := hex.EncodeToString(sum[:])

	for range 2 {
		rec := httptest.NewRecorder()
		pages.Create(rec, multipartRequest(t, "/popups", validForm(), img))
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("POST /popups with an image: status = %d, want %d\n%s", rec.Code, http.StatusSeeOther, rec.Body)
		}
	}

	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 2 || popups[0].ImageHash != wantHash || popups[1].ImageHash != wantHash {
		t.Errorf("POST /popups twice with the same image: popups = %+v, want 2 popups with image hash %s", popups, wantHash)
	}
	if _, err := getImage(t.Context(), pool, wantHash); err != nil {
		t.Errorf("POST /popups twice with the same image: getting the image: %v", err)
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
			name:        "over_form_limit",
			content:     pad(encode(t, "png", 10, 10), 2<<20),
			wantMessage: "The image must be 200KB (200000 bytes) or smaller. Saving photos as JPEG or WebP makes them smaller.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			pages.Create(rec, multipartRequest(t, "/popups", validForm(), tt.content))

			if rec.Code != http.StatusBadRequest {
				t.Errorf("POST /popups with a %s image: status = %d, want %d", tt.name, rec.Code, http.StatusBadRequest)
			}
			if !strings.Contains(rec.Body.String(), tt.wantMessage) {
				t.Errorf("POST /popups with a %s image: body does not contain %q:\n%s", tt.name, tt.wantMessage, rec.Body)
			}
			sum := sha256.Sum256(tt.content)
			if _, err := getImage(t.Context(), pool, hex.EncodeToString(sum[:])); !errors.Is(err, errNotFound) {
				t.Errorf("POST /popups with a %s image: getting the image: error = %v, want errNotFound", tt.name, err)
			}
		})
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 0 {
		t.Errorf("POST /popups with images over the limits registered %d popups, want 0", len(popups))
	}
}

func TestPagesStopReadingFormsOverTheLimit(t *testing.T) {
	t.Parallel()
	pages := NewPages(pgtest.NewPool(t), jst)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	file, err := w.CreateFormFile("image", "large.png")
	if err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	if _, err := file.Write(make([]byte, 8<<20)); err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	counter := &countingReader{r: &body}
	req := httptest.NewRequest(http.MethodPost, "/popups", counter)
	req.Header.Set("Content-Type", w.FormDataContentType())
	const wantMaxRead = 2 << 20

	pages.Create(httptest.NewRecorder(), req)

	if counter.n > wantMaxRead {
		t.Errorf("POST /popups with an 8MiB form: read %d bytes, want at most %d", counter.n, wantMaxRead)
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
	oldImage, newImage := encode(t, "png", 960, 540), encode(t, "gif", 960, 540)
	oldSum, newSum := sha256.Sum256(oldImage), sha256.Sum256(newImage)
	oldHash, newHash := hex.EncodeToString(oldSum[:]), hex.EncodeToString(newSum[:])
	const oldURL, newURL = "https://cdn.example.com/old.png", "https://cdn.example.com/new.png"
	tests := []struct {
		name     string
		oldImage []byte
		oldURL   string
		image    []byte
		imageURL string
		remove   bool
		wantHash string
		wantURL  string
	}{
		{name: "keep_uploaded_image", oldImage: oldImage, wantHash: oldHash},
		{name: "upload_new_image", oldImage: oldImage, image: newImage, wantHash: newHash},
		{name: "remove_uploaded_image", oldImage: oldImage, remove: true},
		{name: "replace_uploaded_image_with_url", oldImage: oldImage, imageURL: newURL, wantURL: newURL},
		{name: "keep_url", oldURL: oldURL, imageURL: oldURL, wantURL: oldURL},
		{name: "change_url", oldURL: oldURL, imageURL: newURL, wantURL: newURL},
		{name: "clear_url", oldURL: oldURL},
		{name: "replace_url_with_uploaded_image", oldURL: oldURL, image: newImage, wantHash: newHash},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := storePopup(t, pool, tt.oldImage, tt.oldURL)
			target := "/popups/" + id
			form := validForm()
			form.Set("image_url", tt.imageURL)
			if tt.oldImage != nil {
				form.Set("image_hash", oldHash)
			}
			if tt.remove {
				form.Set("remove_image", "on")
			}
			req := multipartRequest(t, target, form, tt.image)
			req.SetPathValue("id", id)
			rec := httptest.NewRecorder()

			pages.Update(rec, req)

			if rec.Code != http.StatusSeeOther {
				t.Fatalf("POST %s (%s): status = %d, want %d\n%s", target, tt.name, rec.Code, http.StatusSeeOther, rec.Body)
			}
			got, err := getPopup(t.Context(), pool, id)
			if err != nil {
				t.Fatalf("reading the changed popup: %v", err)
			}
			if got.ImageHash != tt.wantHash || got.ImageURL != tt.wantURL {
				t.Errorf("POST %s (%s): image hash and URL = %q, %q, want %q, %q", target, tt.name, got.ImageHash, got.ImageURL, tt.wantHash, tt.wantURL)
			}
		})
	}
}

func TestPagesRejectAnImageFileWithAURL(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	form := validForm()
	form.Set("image_url", "https://cdn.example.com/sale.png")
	image := encode(t, "png", 960, 540)
	wantBody := []string{
		"Specify the image with either a file or a URL, not both.",
		`name="image_url" value="https://cdn.example.com/sale.png"`,
	}
	rec := httptest.NewRecorder()

	pages.Create(rec, multipartRequest(t, "/popups", form, image))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /popups with an image file and URL: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	for _, want := range wantBody {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("POST /popups with an image file and URL: body does not contain %q:\n%s", want, rec.Body)
		}
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 0 {
		t.Errorf("POST /popups with an image file and URL registered %d popups, want 0", len(popups))
	}
	sum := sha256.Sum256(image)
	if _, err := getImage(t.Context(), pool, hex.EncodeToString(sum[:])); !errors.Is(err, errNotFound) {
		t.Errorf("POST /popups with an image file and URL: getting the image: error = %v, want errNotFound", err)
	}
}

// storePopup stores a popup with the same values as validForm, with image or imageURL as its image if given, and returns its ID.
func storePopup(t *testing.T, pool *pgxpool.Pool, image []byte, imageURL string) string {
	t.Helper()
	p := Popup{
		Headline:    "Year-end sale now on",
		Body:        "10% off everything. Until December 31.",
		ImageURL:    imageURL,
		ButtonLabel: "Shop the sale",
		ButtonURL:   "/sale",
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

// submittedValues returns the values that a browser sends when it submits the form in body without changes.
// It does not include the value of the file input, or the values of unchecked checkboxes.
func submittedValues(t *testing.T, body io.Reader) url.Values {
	t.Helper()
	doc, err := html.Parse(body)
	if err != nil {
		t.Fatalf("parsing the page: %v", err)
	}
	values := url.Values{}
	for n := range doc.Descendants() {
		name, ok := attribute(n, "name")
		if !ok {
			continue
		}
		switch n.Data {
		case "input":
			kind, _ := attribute(n, "type")
			if kind == "file" {
				continue
			}
			if _, checked := attribute(n, "checked"); (kind == "checkbox" || kind == "radio") && !checked {
				continue
			}
			value, _ := attribute(n, "value")
			values.Add(name, value)
		case "textarea":
			var text string
			if n.FirstChild != nil {
				text = n.FirstChild.Data
			}
			values.Add(name, text)
		case "select":
			values.Add(name, selectedOption(n))
		}
	}
	return values
}

// selectedOption returns the value that the select element n sends. If no option is selected, browsers send the value of the first option.
func selectedOption(n *html.Node) string {
	var values []string
	for option := range n.ChildNodes() {
		value, ok := attribute(option, "value")
		if !ok {
			continue
		}
		if _, selected := attribute(option, "selected"); selected {
			return value
		}
		values = append(values, value)
	}
	return values[0]
}

// attribute returns the value of the attribute key of element n, and whether n has that attribute.
func attribute(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

// formRequest returns a request that sends form to target as application/x-www-form-urlencoded, as browsers do.
func formRequest(target string, form url.Values) *http.Request {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

// multipartRequest returns a request that sends form, and the image file if image is given, to target as multipart/form-data, as browsers do.
func multipartRequest(t *testing.T, target string, form url.Values, image []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for name, values := range form {
		for _, v := range values {
			if err := w.WriteField(name, v); err != nil {
				t.Fatalf("creating a form: %v", err)
			}
		}
	}
	var file io.Writer
	var err error
	if image != nil {
		file, err = w.CreateFormFile("image", "sale.png")
	} else {
		// Browsers send a file input with no file chosen as a part with an empty file name.
		file, err = w.CreateFormFile("image", "")
	}
	if err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	if _, err := file.Write(image); err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, target, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}
