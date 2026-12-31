package popup

import (
	"encoding/hex"
	"errors"
	"html/template"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/export"
)

// Pages serves the pages on which marketers register popups.
type Pages struct {
	// CountryDatabase finds the countries of users. When it is nil or has no loaded file, the form warns that the country of every user has no value.
	CountryDatabase interface{ Loaded() bool }
	// Storage has the exported events. The results need it after the exporter drops months of events.
	Storage export.Storage
	// WebsiteOrigin is the origin of the website. The preview opens a button URL that is a path on it.
	WebsiteOrigin string

	pool     *pgxpool.Pool
	location *time.Location
	now      func() time.Time
	// readingFiles has room for the one request at a time that computes results from the exported files.
	readingFiles chan struct{}
}

// NewPages returns the pages that register popups in the database of pool.
// The times of delivery periods are treated as times in location.
func NewPages(pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{pool: pool, location: location, now: time.Now, readingFiles: make(chan struct{}, 1)}
}

var templateFuncs = template.FuncMap{
	// inputDatetime formats t as the value of an input element with type="datetime-local".
	"inputDatetime": func(t time.Time, location *time.Location) string {
		if t.IsZero() {
			return ""
		}
		return t.In(location).Format(datetimeLayout)
	},
	"priorities": func() []priority { return priorities },
	// priorityName returns the Name of the priority whose Value is value.
	"priorityName": func(value int) string {
		i := slices.IndexFunc(priorities, func(l priority) bool { return l.Value == value })
		return priorities[i].Name
	},
	"items":                func() []item { return items },
	"parameterComparisons": func() []choice { return parameterComparisons },
	// comparisons returns the comparisons to choose from for the item whose Value is value.
	"comparisons": func(value string) []choice {
		it, _ := findItem(value)
		return it.Comparisons
	},
	// itemName returns the Name of the item whose Value is value.
	"itemName": func(value string) string {
		it, _ := findItem(value)
		return it.Name
	},
	"positive":       positive,
	"conditionField": conditionField,
	"parameterField": parameterField,
	"datetime": func(t time.Time, location *time.Location) string {
		return t.In(location).Format(displayLayout)
	},
}

var listTemplate = template.Must(template.New("list").Funcs(templateFuncs).Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Popups</title>
<h1>Popups</h1>
<p><a href="/popups/new">Register a popup</a></p>
<table>
<tr><th>Headline</th><th>Where to show</th><th>Delivery period</th><th>Priority</th><th>Audience</th><th>Control group</th><th>Registered at</th><th>Results</th></tr>
{{range .Popups}}<tr>
<td><a href="/popups/{{.ID}}">{{.Headline}}</a></td>
<td>{{if .Path}}Website: {{.Path}} ({{if eq .PathMatch "exact"}}exact match{{else}}prefix match{{end}})<br>{{end}}{{with .IOSScreen}}iOS app: {{.}}<br>{{end}}{{with .AndroidScreen}}Android app: {{.}}{{end}}</td>
<td>{{datetime .StartsAt $.Location}} – {{datetime .EndsAt $.Location}}{{with .RedisplayDays}}<br>Shown again every {{.}} {{if eq . 1}}day{{else}}days{{end}}{{end}}</td>
<td>{{priorityName .Priority}}</td>
<td>{{.Audience.Sentence $.Location}}</td>
<td>{{if .HoldoutPercent}}{{.HoldoutPercent}}%{{else}}None{{end}}</td>
<td>{{datetime .RegisteredAt $.Location}}</td>
<td><a href="/popups/{{.ID}}/results">Results</a></td>
</tr>
{{else}}<tr><td colspan="8">No popups are registered.</td></tr>
{{end}}</table>
`))

var formTemplate = template.Must(template.New("form").Funcs(templateFuncs).Parse(previewTemplate + `<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
{{if .Popup.ID}}<title>Edit popup</title>
<h1>Edit popup</h1>
{{else}}<title>Register a popup</title>
<h1>Register a popup</h1>
{{end}}{{with .Message}}<p role="alert">{{.}}</p>
{{end}}<form method="post" action="{{.Action}}" enctype="multipart/form-data">
{{/* Enter in an input presses the first button of the form. */}}<p><button>{{if .Popup.ID}}Save{{else}}Register{{end}}</button>
<p><label>Headline <input name="headline" value="{{.Popup.Headline}}" required></label>
<p><label>Body <textarea name="body">{{.Popup.Body}}</textarea></label>
<p><label>Image <input type="file" name="image" accept="image/jpeg,image/png,image/webp,image/gif"></label>
JPEG, PNG, WebP or GIF, up to 960 pixels wide and 200KB
<p><label>Or image URL <input type="url" name="image_url" value="{{.Popup.ImageURL}}" placeholder="https://"></label>
{{with .Popup.ImageHash}}<input type="hidden" name="image_hash" value="{{.}}"><p><img src="/madeleine/images/{{.}}" alt="Current image" width="240"><br>
Choosing a new image replaces it. <label><input type="checkbox" name="remove_image"> Remove the image</label>
{{end}}<p><label>Button label <input name="button_label" value="{{.Popup.ButtonLabel}}" required></label>
<p><label>Button URL <input name="button_url" value="{{.Popup.ButtonURL}}" placeholder="/sale" required></label>
<fieldset>
<legend>Preview</legend>
<p>The popup with the entered values, on a computer and on a smartphone with a screen 390 pixels wide. The button in the preview opens the button URL in a new tab.
{{/* No fragment, so that the browser shows the reason for rejecting an image at the top. */}}<p><button name="update_preview" value="1" formnovalidate>Update the preview</button>
{{with .Preview}}{{template "preview" .}}{{end}}</fieldset>
<fieldset>
<legend>Where to show</legend>
<p><label><input type="checkbox" name="platform" value="web"{{if .Checked "web"}} checked{{end}}> Website</label>
<label>Target page path <input name="path" value="{{.Popup.Path}}" placeholder="/items/"></label>
<label>Match <select name="path_match">
<option value="exact"{{if eq .Popup.PathMatch "exact"}} selected{{end}}>Exact match</option>
<option value="prefix"{{if eq .Popup.PathMatch "prefix"}} selected{{end}}>Prefix match</option>
</select></label>
<p><label><input type="checkbox" name="platform" value="ios"{{if .Checked "ios"}} checked{{end}}> iOS app</label>
<label>iOS screen name <input name="ios_screen" value="{{.Popup.IOSScreen}}" placeholder="HomeViewController"></label>
<p><label><input type="checkbox" name="platform" value="android"{{if .Checked "android"}} checked{{end}}> Android app</label>
<label>Android screen name <input name="android_screen" value="{{.Popup.AndroidScreen}}" placeholder="HomeActivity"></label>
</fieldset>
<p><label>Delivery period start <input type="datetime-local" name="starts_at" value="{{inputDatetime .Popup.StartsAt .Location}}" required{{if .PeriodLocked}} readonly{{end}}></label>
<p><label>Delivery period end <input type="datetime-local" name="ends_at" value="{{inputDatetime .Popup.EndsAt .Location}}" required{{if .PeriodLocked}} readonly{{end}}></label>
{{if .PeriodLocked}}<p>The delivery period cannot change after the verdict appears, because extending it after seeing the verdict makes the verdict wrong more often.
{{end}}<fieldset>
<legend>Showing again</legend>
<p><label><input type="radio" name="redisplay" value="once"{{if not .ShowsAgain}} checked{{end}}> Show to the same user only once</label>
<p><label><input type="radio" name="redisplay" value="again"{{if .ShowsAgain}} checked{{end}}> Show again</label>
<label><input type="number" name="redisplay_days" value="{{with .Popup.RedisplayDays}}{{.}}{{end}}" min="1" max="365"> days after the last display</label>
</fieldset>
<p><label>Priority <select name="priority">
{{range priorities}}<option value="{{.Value}}"{{if eq .Value $.Popup.Priority}} selected{{end}}>{{.Name}}</option>
{{end}}</select></label>
<fieldset id="audience">
<legend>Audience</legend>
<p>The users to whom the popup is shown. A user must meet all the shared conditions and, if there are "or" groups, all the conditions of at least one group. Without conditions, the popup is shown to every user. Empty rows and empty groups are not registered.
<p><strong>{{.Description}}</strong>
<p><button name="update_description" value="1" formaction="{{.Action}}#audience" formnovalidate>Update the description</button>
{{if .CountriesUnavailable}}<p><strong>The delivery server has no database of countries, so the country of every user has no value.</strong>
{{end}}{{range $place := .Places}}<fieldset>
<legend>{{if .Number}}"Or" group {{.Number}}{{else}}Shared conditions{{end}}</legend>
{{if .Number}}<input type="hidden" name="group" value="{{.Number}}">
{{end}}{{if .Rows}}<table>
<tr><th>Row</th><th>Item</th><th>Comparison</th><th>Value</th><th></th></tr>
{{range $row := .Rows}}<tr>
<td>{{.Number}}</td>
<td><input type="hidden" name="{{conditionField .Number "item"}}" value="{{.Item}}"><input type="hidden" name="{{conditionField .Number "place"}}" value="{{$place.Number}}">{{itemName .Item}}{{if eq .Item "user_property"}} <select name="{{conditionField .Number "property_name"}}"><option value="">Choose</option>{{range $.PropertyNames}}<option value="{{.}}"{{if eq . $row.PropertyName}} selected{{end}}>{{.}}</option>{{end}}</select>{{end}}</td>
{{if eq .Item "behavior"}}<td><select name="{{conditionField .Number "comparison"}}">{{range comparisons .Item}}<option value="{{.Value}}"{{if eq .Value $row.Comparison}} selected{{end}}>{{.Name}}</option>{{end}}</select>
<label><input type="number" name="{{conditionField .Number "times"}}" value="{{positive .Times}}" min="1"> times</label></td>
<td><label>Event name <input name="{{conditionField .Number "event_name"}}" value="{{.EventName}}" placeholder="add_to_cart"></label>
<label>or page view path <input name="{{conditionField .Number "path"}}" value="{{.Path}}" placeholder="/items/"></label>
<select name="{{conditionField .Number "path_match"}}" aria-label="Path match"><option value="exact">Exact match</option><option value="prefix"{{if eq .PathMatch "prefix"}} selected{{end}}>Prefix match</option></select><br>
<label>In the past <input type="number" name="{{conditionField .Number "past_days"}}" value="{{positive .PastDays}}" min="1" max="30"> days (empty for this session)</label></td>
{{else}}<td><select name="{{conditionField .Number "comparison"}}">{{range comparisons .Item}}<option value="{{.Value}}"{{if eq .Value $row.Comparison}} selected{{end}}>{{.Name}}</option>{{end}}</select></td>
<td>{{if eq .Item "first_use"}}<label>Time <input type="datetime-local" name="{{conditionField .Number "time"}}" value="{{with .Time}}{{inputDatetime . $.Location}}{{end}}"></label>
<label>or N days <input type="number" name="{{conditionField .Number "value"}}" value="{{.Value}}" min="1"></label>{{else}}<input name="{{conditionField .Number "value"}}" value="{{.Value}}" placeholder="{{.Placeholder}}">{{end}}
{{if .HasList}}<label><input type="checkbox" name="{{conditionField .Number "no_value"}}" value="1"{{if .IncludesNoValue}} checked{{end}}> No value</label>{{end}}</td>
{{end}}<td><button name="remove_condition" value="{{.Number}}" formaction="{{$.Action}}#audience" formnovalidate>Remove</button></td>
</tr>
{{end}}</table>
{{end}}<p><select name="new_item.{{.Number}}" aria-label="Item">{{range items}}<option value="{{.Value}}">{{.Name}}</option>{{end}}</select>
<button name="add_condition" value="{{.Number}}" formaction="{{$.Action}}#audience" formnovalidate>Add a condition</button>
</fieldset>
{{end}}<p><button name="add_group" value="1" formaction="{{.Action}}#audience" formnovalidate>Add a group</button>
<p>For "Is one of" and "Is none of", enter the values separated by commas, such as ja, en-US for languages and JP, US for countries. Check "No value" to include the users who have no value in the list. A language without a region, such as en, matches every region of that language. An app version is numbers separated by dots, such as 3.2.0, and has no value on the website. For the days, enter N.
</fieldset>
{{with .BehaviorRowNumbers}}<fieldset>
<legend>Event parameter conditions</legend>
<p>Conditions on the event parameters of the audience rows with an event name. Such a row counts only the events that meet all of its parameter conditions. Empty rows are not registered.
<table>
<tr><th>Audience row</th><th>Parameter</th><th>Comparison</th><th>Value</th></tr>
{{$numbers := .}}{{range $row := $.ParameterRows}}<tr>
<td><select name="{{parameterField .Number "condition"}}" aria-label="Audience row">{{range $numbers}}<option value="{{.}}"{{if eq . $row.Condition}} selected{{end}}>Row {{.}}</option>{{end}}</select></td>
<td><input name="{{parameterField .Number "name"}}" value="{{.Name}}" placeholder="category" aria-label="Parameter"></td>
<td><select name="{{parameterField .Number "comparison"}}" aria-label="Comparison">{{range parameterComparisons}}<option value="{{.Value}}"{{if eq .Value $row.Comparison}} selected{{end}}>{{.Name}}</option>{{end}}</select></td>
<td><input name="{{parameterField .Number "value"}}" value="{{.Value}}" placeholder="sneakers, sandals" aria-label="Value">
<label><input type="checkbox" name="{{parameterField .Number "no_value"}}" value="1"{{if .IncludesNoValue}} checked{{end}}> No value</label></td>
</tr>
{{end}}</table>
<p>For "Is one of" and "Is none of", enter the strings separated by commas, and check "No value" to include the events without the parameter in the list. For "Is true or false", enter true or false. "Has no value" needs no value. The other comparisons compare numbers.
</fieldset>
{{end}}<p><label>Control group <input type="number" name="holdout_percent" value="{{.Popup.HoldoutPercent}}" min="0" max="50" required{{if .HoldoutLocked}} readonly{{end}}> %</label>
The percentage of the users who match the delivery conditions that are not shown the popup, to compare their behavior with the users who see it. 0 shows the popup to every user.
{{if .HoldoutLocked}}It cannot change after the delivery starts, because the two groups would then contain users from different periods. To show the popup to every user, register a new popup without a control group.{{end}}
<p><label>Conversion event <input name="conversion_event_name" value="{{.Popup.ConversionEventName}}" placeholder="purchase"{{if .ConversionLocked}} readonly{{end}}></label>
<label>within <input type="number" name="conversion_window_days" value="{{with .Popup.ConversionWindowDays}}{{.}}{{end}}" min="1" max="30"{{if .ConversionLocked}} readonly{{end}}> days</label>
The event that the popup encourages, and the conversion window. The results page shows the ratio of users who cause the event within the days after they match the delivery conditions.
{{if .ConversionLocked}}They cannot change after the delivery of a popup with a control group starts, because choosing them after seeing the results makes the verdict wrong more often.{{end}}
<p><button>{{if .Popup.ID}}Save{{else}}Register{{end}}</button>
</form>
<p><a href="/popups">Back to the list</a></p>
`))

type listData struct {
	Popups   []Popup
	Location *time.Location
}

type formData struct {
	Popup Popup
	// Platforms are the checked platforms: "web", "ios" and "android".
	Platforms []string
	// ShowsAgain is whether the marketer chose to show the popup again to the same user.
	ShowsAgain bool
	// Message is the reason why the values that the marketer entered were rejected.
	Message string
	// HoldoutLocked is whether the control group percentage can no longer change.
	HoldoutLocked bool
	// ConversionLocked is whether the conversion event and the conversion window can no longer change.
	ConversionLocked bool
	// PeriodLocked is whether the delivery period can no longer change.
	PeriodLocked bool
	Location     *time.Location
	// PropertyNames are the names of the user properties that the delivery server accepted.
	PropertyNames []string
	// CountriesUnavailable is whether the delivery server cannot find the countries of users.
	CountriesUnavailable bool
	// WebsiteOrigin is the origin of the website.
	WebsiteOrigin string
}

// Checked reports whether the checkbox of platform is checked.
func (d formData) Checked(platform string) bool {
	return slices.Contains(d.Platforms, platform)
}

// Action returns the path to which the form is sent.
func (d formData) Action() string {
	if d.Popup.ID == "" {
		return "/popups"
	}
	return "/popups/" + d.Popup.ID
}

// Description returns the sentence of the entered audience, or why the audience cannot be registered.
func (d formData) Description() string {
	audience, err := d.Popup.Audience.entered()
	if invalid, ok := errors.AsType[*formError](err); ok {
		return invalid.message
	}
	return audience.Sentence(d.Location)
}

// audiencePlace is the shared conditions, whose Number is 0, or an "or" group.
type audiencePlace struct {
	Number int
	Rows   []conditionRow
}

// conditionRow is a condition with its row number, counted from 1 over all places.
type conditionRow struct {
	Number int
	Condition
}

// Places returns the shared conditions and the groups of the audience.
func (d formData) Places() []audiencePlace {
	places := make([]audiencePlace, len(d.Popup.Audience.Groups)+1)
	row := 0
	for number := range places {
		places[number].Number = number
		for _, c := range *d.Popup.Audience.place(number) {
			row++
			places[number].Rows = append(places[number].Rows, conditionRow{Number: row, Condition: c})
		}
	}
	return places
}

// BehaviorRowNumbers returns the numbers of the rows with a condition on behavior.
func (d formData) BehaviorRowNumbers() []int {
	var numbers []int
	for _, place := range d.Places() {
		for _, row := range place.Rows {
			if row.Item == "behavior" {
				numbers = append(numbers, row.Number)
			}
		}
	}
	return numbers
}

// Value returns the value of c as the marketer enters it, except a time. A value that could not be parsed is empty.
func (c Condition) Value() string {
	switch c.Comparison {
	case "in", "not_in":
		return strings.Join(c.StringValues, ", ")
	case "days_at_least", "days_less_than":
		return positive(c.Days)
	case "from", "before":
		return c.Version
	}
	return formatNumber(c.Number)
}

// Placeholder returns an example of the value of c.
func (c Condition) Placeholder() string {
	return map[string]string{"language": "ja, en-US", "country": "JP, US", "app_version": "3.2.0", "user_property": "free, trial"}[c.Item]
}

// HasList reports whether c can compare with a list of values.
func (c Condition) HasList() bool {
	it, _ := findItem(c.Item)
	return offers(it.Comparisons, "in")
}

// positive formats n, a number in the form. It returns an empty string if n is not entered or could not be parsed.
func positive(n int) string {
	if n < 1 {
		return ""
	}
	return strconv.Itoa(n)
}

// minParameterRows is the minimum number of event parameter condition rows in the form.
const minParameterRows = 5

// parameterRow is an event parameter condition row of the form, with the number of the audience row it belongs to.
type parameterRow struct {
	Number    int
	Condition int
	ParameterCondition
}

// Value returns the value of c as the marketer enters it. A value that could not be parsed is empty.
func (c ParameterCondition) Value() string {
	switch {
	case c.Comparison == "in" || c.Comparison == "not_in":
		return strings.Join(c.StringValues, ", ")
	case c.Bool != nil:
		return strconv.FormatBool(*c.Bool)
	}
	return formatNumber(c.Number)
}

// ParameterRows returns the event parameter condition rows of the form: the conditions of the audience followed by one or more empty rows.
func (d formData) ParameterRows() []parameterRow {
	var rows []parameterRow
	for _, place := range d.Places() {
		for _, row := range place.Rows {
			for _, pc := range row.ParameterConditions {
				rows = append(rows, parameterRow{Number: len(rows) + 1, Condition: row.Number, ParameterCondition: pc})
			}
		}
	}
	for empty := max(1, minParameterRows-len(rows)); empty > 0; empty-- {
		rows = append(rows, parameterRow{Number: len(rows) + 1, ParameterCondition: ParameterCondition{Comparison: "in"}})
	}
	return rows
}

// renderForm shows the form of data with status, together with the names of the user properties to choose from.
func (p *Pages) renderForm(w http.ResponseWriter, r *http.Request, status int, data formData) {
	names, err := listUserPropertyNames(r.Context(), p.pool)
	if err != nil {
		log.Printf("popup: listing user property names: %v", err)
		http.Error(w, "listing the user property names failed", http.StatusInternalServerError)
		return
	}
	data.PropertyNames = names
	data.WebsiteOrigin = p.WebsiteOrigin
	data.CountriesUnavailable = p.CountryDatabase == nil || !p.CountryDatabase.Loaded()
	render(w, status, formTemplate, data)
}

// List shows the registered popups, newest first.
func (p *Pages) List(w http.ResponseWriter, r *http.Request) {
	popups, err := listPopups(r.Context(), p.pool)
	if err != nil {
		log.Printf("popup: listing popups: %v", err)
		http.Error(w, "listing popups failed", http.StatusInternalServerError)
		return
	}
	render(w, http.StatusOK, listTemplate, listData{Popups: popups, Location: p.location})
}

// NewForm shows the form for registering a popup.
func (p *Pages) NewForm(w http.ResponseWriter, r *http.Request) {
	p.renderForm(w, r, http.StatusOK, formData{Popup: Popup{PathMatch: "exact", Priority: defaultPriority}, Platforms: []string{"web"}, Location: p.location})
}

// Create registers the popup in the form and moves to the list.
func (p *Pages) Create(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInForm(w, r, Popup{})
	if !ok {
		return
	}
	if _, err := insertPopup(r.Context(), p.pool, popup); err != nil {
		log.Printf("popup: registering a popup: %v", err)
		http.Error(w, "registering the popup failed", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/popups", http.StatusSeeOther)
}

// Edit shows the form for changing the popup whose ID is id in the path.
func (p *Pages) Edit(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	var platforms []string
	if popup.Path != "" {
		platforms = append(platforms, "web")
	}
	if popup.IOSScreen != "" {
		platforms = append(platforms, "ios")
	}
	if popup.AndroidScreen != "" {
		platforms = append(platforms, "android")
	}
	p.renderForm(w, r, http.StatusOK, formData{
		Popup: popup, Platforms: platforms, ShowsAgain: popup.RedisplayDays > 0,
		HoldoutLocked: p.started(popup), ConversionLocked: p.conversionLocked(popup), PeriodLocked: p.judged(popup), Location: p.location,
	})
}

// Update changes the popup whose ID is id in the path to the values in the form and moves to the list.
func (p *Pages) Update(w http.ResponseWriter, r *http.Request) {
	current, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	popup, ok := p.popupInForm(w, r, current)
	if !ok {
		return
	}
	if p.started(current) && popup.HoldoutPercent != current.HoldoutPercent {
		p.renderInvalid(w, r, current, popup.ImageHash, &formError{
			field:   "holdout_percent",
			message: "The control group percentage cannot change after the delivery starts.",
		})
		return
	}
	if p.conversionLocked(current) &&
		(popup.ConversionEventName != current.ConversionEventName || popup.ConversionWindowDays != current.ConversionWindowDays) {
		p.renderInvalid(w, r, current, popup.ImageHash, &formError{
			field:   "conversion_event_name",
			message: "The conversion event and the conversion window cannot change after the delivery of a popup with a control group starts.",
		})
		return
	}
	if p.judged(current) && (!popup.StartsAt.Equal(current.StartsAt) || !popup.EndsAt.Equal(current.EndsAt)) {
		p.renderInvalid(w, r, current, popup.ImageHash, &formError{
			field:   "ends_at",
			message: "The delivery period cannot change after the verdict appears.",
		})
		return
	}
	popup.ID = current.ID
	err := updatePopup(r.Context(), p.pool, popup)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("popup: changing a popup: %v", err)
		http.Error(w, "changing the popup failed", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/popups", http.StatusSeeOther)
}

// started reports whether the delivery of the registered popup current has started.
// From then on, the users of its groups are being compared, so its control group percentage can no longer change.
func (p *Pages) started(current Popup) bool {
	return current.ID != "" && !p.now().Before(current.StartsAt)
}

// conversionLocked reports whether the conversion event and the conversion window of current can no longer change.
// After the delivery of a popup with a control group starts, a marketer who sees the results could choose them to find a difference.
func (p *Pages) conversionLocked(current Popup) bool {
	return p.started(current) && current.HoldoutPercent > 0
}

// judged reports whether the results page of current shows a verdict.
func (p *Pages) judged(current Popup) bool {
	return current.HoldoutPercent > 0 && current.ConversionEventName != "" && !p.now().Before(judgedAt(current))
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// popupInPath returns the popup whose ID is in the path.
// If there is no such popup it writes 404 to the response, if it cannot read it it writes 500, and it returns false.
func (p *Pages) popupInPath(w http.ResponseWriter, r *http.Request) (Popup, bool) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		http.NotFound(w, r)
		return Popup{}, false
	}
	popup, err := getPopup(r.Context(), p.pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return Popup{}, false
	}
	if err != nil {
		log.Printf("popup: getting a popup: %v", err)
		http.Error(w, "getting the popup failed", http.StatusInternalServerError)
		return Popup{}, false
	}
	return popup, true
}

// maxFormBytes is the maximum size of a form that holds a 200KB image and the text fields.
const maxFormBytes = 1 << 20

// popupInForm returns the popup in the form that the marketer sent. It returns false after writing the response
// if the form cannot be registered, or if the marketer pressed a button for the audience or the preview instead of registering. current is the popup that the form changes.
func (p *Pages) popupInForm(w http.ResponseWriter, r *http.Request, current Popup) (Popup, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseMultipartForm(maxFormBytes); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		invalid := &formError{field: "form", message: "The form could not be read. Submit it again."}
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			invalid = &formError{field: "image", message: imageTooLargeMessage}
		}
		p.renderInvalid(w, r, current, current.ImageHash, invalid)
		return Popup{}, false
	}
	imageHash, err := p.receiveImage(r)
	if _, ok := errors.AsType[*formError](err); err != nil && !ok {
		log.Printf("popup: storing an image: %v", err)
		http.Error(w, "storing the image failed", http.StatusInternalServerError)
		return Popup{}, false
	}
	audience := audienceInForm(r.PostForm, p.location)
	if pressAudienceButton(r.PostForm, &audience) || r.PostForm.Has("update_preview") {
		p.renderEntered(w, r, http.StatusOK, current, imageHash, audience, err)
		return Popup{}, false
	}
	if err != nil {
		p.renderInvalid(w, r, current, imageHash, err)
		return Popup{}, false
	}
	popup, err := parseForm(r.PostForm, p.location)
	if err != nil {
		p.renderInvalid(w, r, current, imageHash, err)
		return Popup{}, false
	}
	popup.ID, popup.ImageHash = current.ID, imageHash
	return popup, true
}

// imageHashPattern matches a hexadecimal SHA-256.
var imageHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// receiveImage stores the image that the marketer uploaded, and returns the hash of the image of the popup, which is empty if there is none.
// Browsers do not send the file again with the next form, so the form holds the hash. If the image is rejected, it returns the hash that the form holds and a formError.
func (p *Pages) receiveImage(r *http.Request) (string, error) {
	hash := r.PostForm.Get("image_hash")
	byURL := strings.TrimSpace(r.PostForm.Get("image_url")) != ""
	if byURL || r.PostForm.Has("remove_image") || !imageHashPattern.MatchString(hash) {
		hash = ""
	}
	if r.MultipartForm == nil || len(r.MultipartForm.File["image"]) == 0 {
		return hash, nil
	}
	if byURL {
		return hash, &formError{field: "image", message: "Specify the image with either a file or a URL, not both."}
	}
	content, err := readFile(r.MultipartForm.File["image"][0])
	if err != nil {
		return hash, &formError{field: "image", message: "The image could not be read. Choose it again."}
	}
	img, err := checkImage(content)
	if err != nil {
		return hash, err
	}
	return hex.EncodeToString(img.hash[:]), insertImage(r.Context(), p.pool, img)
}

func readFile(header *multipart.FileHeader) ([]byte, error) {
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

// renderInvalid shows with status 400 the form with the values the marketer entered, together with the reason for rejecting them.
func (p *Pages) renderInvalid(w http.ResponseWriter, r *http.Request, current Popup, imageHash string, reason error) {
	p.renderEntered(w, r, http.StatusBadRequest, current, imageHash, audienceInForm(r.PostForm, p.location), reason)
}

// renderEntered shows with status the form with the values the marketer entered, except that its image is the one of imageHash and its audience is audience.
// If reason is not nil, it also shows the reason for rejecting a value. current is the popup that the form changes.
func (p *Pages) renderEntered(w http.ResponseWriter, r *http.Request, status int, current Popup, imageHash string, audience Audience, reason error) {
	var message string
	if invalid, ok := errors.AsType[*formError](reason); ok {
		message = invalid.message
	}
	form := r.PostForm
	popup := Popup{
		ID:                  current.ID,
		Headline:            form.Get("headline"),
		Body:                form.Get("body"),
		ImageHash:           imageHash,
		ImageURL:            form.Get("image_url"),
		ButtonLabel:         form.Get("button_label"),
		ButtonURL:           form.Get("button_url"),
		Path:                form.Get("path"),
		PathMatch:           form.Get("path_match"),
		IOSScreen:           form.Get("ios_screen"),
		AndroidScreen:       form.Get("android_screen"),
		Audience:            audience,
		ConversionEventName: form.Get("conversion_event_name"),
	}
	// Show a number or a time that cannot be parsed as an empty input.
	popup.HoldoutPercent, _ = strconv.Atoi(form.Get("holdout_percent"))
	popup.ConversionWindowDays, _ = strconv.Atoi(form.Get("conversion_window_days"))
	popup.RedisplayDays, _ = strconv.Atoi(form.Get("redisplay_days"))
	popup.Priority, _ = strconv.Atoi(form.Get("priority"))
	popup.StartsAt, _ = time.ParseInLocation(datetimeLayout, form.Get("starts_at"), p.location)
	popup.EndsAt, _ = time.ParseInLocation(datetimeLayout, form.Get("ends_at"), p.location)
	// The read-only fields show the registered values, which the marketer cannot edit back.
	holdoutLocked, conversionLocked, periodLocked := p.started(current), p.conversionLocked(current), p.judged(current)
	if holdoutLocked {
		popup.HoldoutPercent = current.HoldoutPercent
	}
	if conversionLocked {
		popup.ConversionEventName, popup.ConversionWindowDays = current.ConversionEventName, current.ConversionWindowDays
	}
	if periodLocked {
		popup.StartsAt, popup.EndsAt = current.StartsAt, current.EndsAt
	}
	p.renderForm(w, r, status, formData{
		Popup: popup, Platforms: form["platform"], ShowsAgain: form.Get("redisplay") == "again", Message: message,
		HoldoutLocked: holdoutLocked, ConversionLocked: conversionLocked, PeriodLocked: periodLocked, Location: p.location,
	})
}

func render(w http.ResponseWriter, status int, t *template.Template, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := t.Execute(w, data); err != nil {
		log.Printf("popup: rendering %s: %v", t.Name(), err)
	}
}
