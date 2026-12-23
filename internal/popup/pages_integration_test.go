//go:build integration

package popup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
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

func TestPagesShowRegisteredBehaviorConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	want := validForm()
	want["condition_path"][0] = "/items/"
	want["condition_path_match"][0] = "prefix"
	want["condition_times"][0] = "3"
	want["condition_event_name"][1] = "add_to_cart"
	want["condition_times"][1] = "1"
	want["condition_comparison"][1] = "less_than"
	want["condition_days"][1] = "1"
	popup, err := parseForm(want, jst)
	if err != nil {
		t.Fatalf("parsing the form of table 1: %v", err)
	}
	id := registerPopup(t, pool, popup)
	req := httptest.NewRequest(http.MethodGet, "/popups/"+id, nil)
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()

	pages.Edit(rec, req)

	if diff := cmp.Diff(want, submittedValues(t, rec.Body)); diff != "" {
		t.Errorf("GET /popups/%s: submitted form mismatch (-want +got):\n%s", id, diff)
	}
}

func TestPagesShowRegisteredParameterConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	want := validForm()
	want["condition_path"][0], want["condition_path_match"][0], want["condition_times"][0] = "/items/", "prefix", "3"
	want["condition_event_name"][1], want["condition_times"][1], want["condition_days"][1] = "add_to_cart", "1", "7"
	want["parameter_condition"] = []string{"2", "2", "2", "1", "1"}
	want["parameter_name"] = []string{"category", "price", "gift", "", ""}
	want["parameter_comparison"] = []string{"in", "at_least", "is", "in", "in"}
	want["parameter_value"] = []string{"sneakers, sandals", "10000", "true", "", ""}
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

func TestPagesShowRegisteredAttributeConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	want := validForm()
	want.Set("first_used_from", "2026-01-01T00:00")
	want.Set("first_used_before", "2026-10-01T00:00")
	want.Set("languages", "ja, en-us")
	want.Set("countries", "JP, US")
	want.Set("app_version_from", "3.2")
	want.Set("app_version_before", "4")
	want["property_name"] = []string{"plan", "points", ""}
	want["property_comparison"] = []string{"in", "at_least", "in"}
	want["property_value"] = []string{"free, trial", "100", ""}
	properties := []collect.UserProperty{{Name: "plan", Value: "free", SetAt: time.Now()}, {Name: "points", Value: 120.0, SetAt: time.Now()}}
	if err := (&record.Recorder{Pool: pool}).SetUserProperties(t.Context(), "v-7f3a", properties); err != nil {
		t.Fatal(err)
	}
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

// loadedDatabase is a database of countries with a loaded file.
type loadedDatabase struct{}

func (loadedDatabase) Loaded() bool { return true }

func TestPagesWarnWithoutADatabaseOfCountries(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	const warning = "a popup with countries is shown to no user"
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

func TestPagesChangeBehaviorConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	registered := validForm()
	registered["condition_event_name"][0] = "add_to_cart"
	registered["condition_times"][0] = "1"
	registered["condition_event_name"][1] = "view_item"
	registered["condition_times"][1] = "3"
	popup, err := parseForm(registered, jst)
	if err != nil {
		t.Fatalf("parsing the registered form: %v", err)
	}
	id := registerPopup(t, pool, popup)
	target := "/popups/" + id
	want := validForm()
	want.Set("behavior_match", "any")
	want["condition_path"][0] = "/cart"
	want["condition_times"][0] = "1"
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

func TestPagesListBehaviorConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	table1, err := parseForm(validForm(), jst)
	if err != nil {
		t.Fatalf("parsing a valid form: %v", err)
	}
	table1.BehaviorConditions = []BehaviorCondition{
		{Path: "/items/", PathMatch: "prefix", Times: 3, Comparison: "at_least"},
		{EventName: "add_to_cart", Times: 1, Comparison: "less_than"},
	}
	cart := table1
	cart.BehaviorMatch = "any"
	cart.BehaviorConditions = []BehaviorCondition{{Path: "/cart", PathMatch: "exact", Times: 1, Comparison: "at_least"}}
	// This is the popup of Table 1 in PRD: Cross-session delivery conditions.
	pastDay := table1
	pastDay.Path = "/"
	pastDay.BehaviorConditions = []BehaviorCondition{
		{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 1},
		{EventName: "purchase", Times: 1, Comparison: "less_than", Days: 1},
	}
	// This is the popup of Table 2 in PRD: Behavior conditions on event parameter values, with a condition on a boolean added.
	gift := true
	sneakers := table1
	sneakers.BehaviorConditions = []BehaviorCondition{
		{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 7, ParameterConditions: []ParameterCondition{
			{Name: "category", Comparison: "in", StringValues: []string{"sneakers", "sandals"}},
			{Name: "price", Comparison: "at_least", Number: 10000},
			{Name: "gift", Comparison: "is", Bool: &gift},
		}},
	}
	registerPopup(t, pool, table1)
	registerPopup(t, pool, cart)
	registerPopup(t, pool, pastDay)
	registerPopup(t, pool, sneakers)
	want := []string{
		"Match all",
		"page views of paths starting with /items/ at least 3 times",
		"add_to_cart fewer than 1 time",
		"Match any",
		"page views of /cart at least 1 time",
		"In the past 1 day, add_to_cart at least 1 time",
		"In the past 1 day, purchase fewer than 1 time",
		"In the past 7 days, add_to_cart (category is sneakers or sandals, price is at least 10000, gift is true) at least 1 time",
	}
	rec := httptest.NewRecorder()

	pages.List(rec, httptest.NewRequest(http.MethodGet, "/popups", nil))

	for _, w := range want {
		if !strings.Contains(rec.Body.String(), w) {
			t.Errorf("GET /popups: body does not contain %q:\n%s", w, rec.Body)
		}
	}
}

func TestPagesRejectInvalidBehaviorConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	pages := NewPages(pool, jst)
	zeroTimes := validForm()
	zeroTimes["condition_event_name"][0] = "add_to_cart"
	zeroTimes["condition_times"][0] = "0"
	zeroDays := validForm()
	zeroDays["condition_event_name"][0] = "add_to_cart"
	zeroDays["condition_times"][0] = "1"
	zeroDays["condition_days"][0] = "0"
	days31 := validForm()
	days31["condition_event_name"][0] = "add_to_cart"
	days31["condition_times"][0] = "1"
	days31["condition_days"][0] = "31"
	// The delivery server shows a rejected form with the values entered. A count or a number of days of 0 is shown as an empty input.
	zeroTimesShown := validForm()
	zeroTimesShown["condition_event_name"][0] = "add_to_cart"
	zeroDaysShown := validForm()
	zeroDaysShown["condition_event_name"][0] = "add_to_cart"
	zeroDaysShown["condition_times"][0] = "1"
	parameterOnPageView := validForm()
	parameterOnPageView["condition_path"][0], parameterOnPageView["condition_path_match"][0], parameterOnPageView["condition_times"][0] = "/items/", "prefix", "3"
	parameterOnPageView["parameter_name"][0], parameterOnPageView["parameter_value"][0] = "category", "sneakers"
	priceInYen := validForm()
	priceInYen["condition_event_name"][0], priceInYen["condition_times"][0] = "add_to_cart", "1"
	priceInYen["parameter_name"][0], priceInYen["parameter_comparison"][0], priceInYen["parameter_value"][0] = "price", "at_least", "10000 yen"
	// A number that could not be parsed is shown as an empty input.
	priceInYenShown := validForm()
	priceInYenShown["condition_event_name"][0], priceInYenShown["condition_times"][0] = "add_to_cart", "1"
	priceInYenShown["parameter_name"][0], priceInYenShown["parameter_comparison"][0] = "price", "at_least"
	tests := []struct {
		name        string
		form        url.Values
		wantMessage string
		wantForm    url.Values
	}{
		{name: "zero_times", form: zeroTimes, wantMessage: "Enter an integer of 1 or more as the count of the behavior condition.", wantForm: zeroTimesShown},
		{name: "zero_days", form: zeroDays, wantMessage: "Enter an integer from 1 to 30 as the days of the behavior condition, or leave it empty.", wantForm: zeroDaysShown},
		{name: "31_days", form: days31, wantMessage: "Enter an integer from 1 to 30 as the days of the behavior condition, or leave it empty.", wantForm: days31},
		{name: "parameter_on_page_view", form: parameterOnPageView, wantMessage: "Event parameter conditions apply only to behavior conditions with an event name.", wantForm: parameterOnPageView},
		{name: "price_in_yen", form: priceInYen, wantMessage: "Enter a number in each event parameter condition that compares numbers.", wantForm: priceInYenShown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			pages.Create(rec, formRequest("/popups", tt.form))

			if rec.Code != http.StatusBadRequest {
				t.Errorf("POST /popups with %s: status = %d, want %d", tt.name, rec.Code, http.StatusBadRequest)
			}
			if !strings.Contains(rec.Body.String(), tt.wantMessage) {
				t.Errorf("POST /popups with %s: body does not contain %q:\n%s", tt.name, tt.wantMessage, rec.Body)
			}
			if diff := cmp.Diff(tt.wantForm, submittedValues(t, rec.Body)); diff != "" {
				t.Errorf("POST /popups with %s: submitted form mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
	popups, err := listPopups(t.Context(), pool)
	if err != nil {
		t.Fatalf("listing popups: %v", err)
	}
	if len(popups) != 0 {
		t.Errorf("POST /popups with invalid behavior conditions registered %d popups, want 0", len(popups))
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
		Headline:      "Year-end sale now on",
		Body:          "10% off everything. Until December 31.",
		ImageURL:      imageURL,
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		Priority:      2,
	}
	var img *uploadedImage
	if image != nil {
		checked, err := checkImage(image)
		if err != nil {
			t.Fatalf("checking an image: %v", err)
		}
		img = &checked
		p.ImageHash = hex.EncodeToString(checked.hash[:])
	}
	id, err := insertPopup(t.Context(), pool, p, img)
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
