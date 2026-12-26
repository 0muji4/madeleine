package popup

import (
	"encoding/hex"
	"errors"
	"html/template"
	"io"
	"log"
	"math"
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
	// CountryDatabase finds the countries of users. When it is nil or has no loaded file, the form warns that popups with countries are shown to no user.
	CountryDatabase interface{ Loaded() bool }
	// Storage has the exported events. The results need it after the exporter drops months of events.
	Storage export.Storage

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
	"join":       strings.Join,
	"priorities": func() []priority { return priorities },
	// priorityName returns the Name of the priority whose Value is value.
	"priorityName": func(value int) string {
		i := slices.IndexFunc(priorities, func(l priority) bool { return l.Value == value })
		return priorities[i].Name
	},
	// propertyValue formats the value of a user property condition as the marketer enters it. A number that could not be parsed is empty.
	"propertyValue": func(c UserPropertyCondition) string {
		switch {
		case c.Comparison == "in":
			return strings.Join(c.StringValues, ", ")
		case math.IsNaN(c.Number):
			return ""
		default:
			return strconv.FormatFloat(c.Number, 'g', -1, 64)
		}
	},
	// parameterValue formats the value of an event parameter condition as the marketer enters it. A number that could not be parsed is empty.
	"parameterValue": func(c ParameterCondition) string {
		switch {
		case c.Comparison == "in":
			return strings.Join(c.StringValues, ", ")
		case c.Comparison == "is":
			if c.Bool == nil {
				return ""
			}
			return strconv.FormatBool(*c.Bool)
		case math.IsNaN(c.Number):
			return ""
		default:
			return strconv.FormatFloat(c.Number, 'g', -1, 64)
		}
	},
	// parameterText describes an event parameter condition in the list of popups, such as "price is at least 10000".
	"parameterText": func(c ParameterCondition) string {
		switch c.Comparison {
		case "in":
			return c.Name + " is " + strings.Join(c.StringValues, " or ")
		case "is":
			return c.Name + " is " + strconv.FormatBool(*c.Bool)
		default:
			return c.Name + " is " + strings.ReplaceAll(c.Comparison, "_", " ") + " " + strconv.FormatFloat(c.Number, 'g', -1, 64)
		}
	},
	// rowNumber is the number of the row at index i, as the form shows it.
	"rowNumber": func(i int) int { return i + 1 },
	"datetime": func(t time.Time, location *time.Location) string {
		return t.In(location).Format("2006-01-02 15:04")
	},
}

var listTemplate = template.Must(template.New("list").Funcs(templateFuncs).Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Popups</title>
<h1>Popups</h1>
<p><a href="/popups/new">Register a popup</a></p>
<table>
<tr><th>Headline</th><th>Where to show</th><th>Delivery period</th><th>Priority</th><th>Behavior conditions</th><th>Control group</th><th>Registered at</th><th>Results</th></tr>
{{range .Popups}}<tr>
<td><a href="/popups/{{.ID}}">{{.Headline}}</a></td>
<td>{{if .Path}}Website: {{.Path}} ({{if eq .PathMatch "exact"}}exact match{{else}}prefix match{{end}})<br>{{end}}{{with .IOSScreen}}iOS app: {{.}}<br>{{end}}{{with .AndroidScreen}}Android app: {{.}}{{end}}</td>
<td>{{datetime .StartsAt $.Location}} – {{datetime .EndsAt $.Location}}{{with .RedisplayDays}}<br>Shown again every {{.}} {{if eq . 1}}day{{else}}days{{end}}{{end}}</td>
<td>{{priorityName .Priority}}</td>
<td>{{if .BehaviorConditions}}{{if eq .BehaviorMatch "all"}}Match all{{else}}Match any{{end}}
<ul>
{{range .BehaviorConditions}}<li>{{with .Days}}In the past {{.}} {{if eq . 1}}day{{else}}days{{end}}, {{end}}{{if .EventName}}{{.EventName}}{{with .ParameterConditions}} ({{range $i, $c := .}}{{if $i}}, {{end}}{{parameterText $c}}{{end}}){{end}}{{else}}page views of {{if eq .PathMatch "exact"}}{{.Path}}{{else}}paths starting with {{.Path}}{{end}}{{end}} {{if eq .Comparison "at_least"}}at least{{else}}fewer than{{end}} {{.Times}} {{if eq .Times 1}}time{{else}}times{{end}}
{{end}}</ul>{{else}}None{{end}}</td>
<td>{{if .HoldoutPercent}}{{.HoldoutPercent}}%{{else}}None{{end}}</td>
<td>{{datetime .RegisteredAt $.Location}}</td>
<td><a href="/popups/{{.ID}}/results">Results</a></td>
</tr>
{{else}}<tr><td colspan="8">No popups are registered.</td></tr>
{{end}}</table>
`))

var formTemplate = template.Must(template.New("form").Funcs(templateFuncs).Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
{{if .Popup.ID}}<title>Edit popup</title>
<h1>Edit popup</h1>
{{else}}<title>Register a popup</title>
<h1>Register a popup</h1>
{{end}}{{with .Message}}<p role="alert">{{.}}</p>
{{end}}<form method="post" action="{{if .Popup.ID}}/popups/{{.Popup.ID}}{{else}}/popups{{end}}" enctype="multipart/form-data">
<p><label>Headline <input name="headline" value="{{.Popup.Headline}}" required></label>
<p><label>Body <textarea name="body">{{.Popup.Body}}</textarea></label>
<p><label>Image <input type="file" name="image" accept="image/jpeg,image/png,image/webp,image/gif"></label>
JPEG, PNG, WebP or GIF, up to 960 pixels wide and 200KB
<p><label>Or image URL <input type="url" name="image_url" value="{{.Popup.ImageURL}}" placeholder="https://"></label>
{{with .Popup.ImageHash}}<p><img src="/madeleine/images/{{.}}" alt="Registered image" width="240"><br>
Choosing a new image replaces it. <label><input type="checkbox" name="remove_image"> Remove the image</label>
{{end}}<p><label>Button label <input name="button_label" value="{{.Popup.ButtonLabel}}" required></label>
<p><label>Button URL <input name="button_url" value="{{.Popup.ButtonURL}}" placeholder="/sale" required></label>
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
<fieldset>
<legend>First-use time</legend>
<p>The popup is shown only to users who started using the website or the app in this range. The first-use time is the time of the user's earliest event that the delivery server recorded. Leave an end empty for no limit on that side.
<p><label>At or after <input type="datetime-local" name="first_used_from" value="{{with .Popup.FirstUsedFrom}}{{inputDatetime . $.Location}}{{end}}"></label>
<label>Before <input type="datetime-local" name="first_used_before" value="{{with .Popup.FirstUsedBefore}}{{inputDatetime . $.Location}}{{end}}"></label>
</fieldset>
<fieldset>
<legend>Language, country and app version</legend>
<p><label>Languages <input name="languages" value="{{join .Popup.Languages ", "}}" placeholder="ja, en-US"></label>
The popup is shown only to users whose most preferred language matches one of these language tags. A tag without a region, such as en, matches every region of that language. Leave it empty for every language.
<p><label>Countries <input name="countries" value="{{join .Popup.Countries ", "}}" placeholder="JP, US"></label>
The popup is shown only to users whose IP address is in one of these countries, as two-letter country codes. Leave it empty for every country.
{{if .CountriesUnavailable}}<strong>The delivery server has no database of countries, so a popup with countries is shown to no user.</strong>{{end}}
<p><label>App version from <input name="app_version_from" value="{{with .Popup.AppVersionFrom}}{{.}}{{end}}" placeholder="3.2.0"></label>
<label>before <input name="app_version_before" value="{{with .Popup.AppVersionBefore}}{{.}}{{end}}" placeholder="4.0.0"></label>
In the app, the popup is shown only in versions at or above the first and below the second. Leave either empty for no limit on that side. The website has no app version, so these do not apply to it.
</fieldset>
<fieldset>
<legend>User property conditions</legend>
<p>Conditions on the values that the website and the app set as user properties. The popup is shown only to users who meet all of them. A user without a value of the property does not meet its condition. Empty rows are not registered.
<table>
<tr><th>User property</th><th>Comparison</th><th>Value</th></tr>
{{range .PropertyRows}}<tr>
<td><select name="property_name"><option value="">None</option>{{$name := .Name}}{{range $.PropertyNames}}<option value="{{.}}"{{if eq . $name}} selected{{end}}>{{.}}</option>{{end}}</select></td>
<td><select name="property_comparison">
<option value="in"{{if eq .Comparison "in"}} selected{{end}}>Is one of</option>
<option value="at_least"{{if eq .Comparison "at_least"}} selected{{end}}>At least</option>
<option value="at_most"{{if eq .Comparison "at_most"}} selected{{end}}>At most</option>
<option value="greater_than"{{if eq .Comparison "greater_than"}} selected{{end}}>Greater than</option>
<option value="less_than"{{if eq .Comparison "less_than"}} selected{{end}}>Less than</option>
</select></td>
<td><input name="property_value" value="{{propertyValue .}}" placeholder="free, trial"></td>
</tr>
{{end}}</table>
<p>For "Is one of", enter the strings separated by commas. The other comparisons compare numbers.
</fieldset>
<fieldset>
<legend>Behavior conditions</legend>
<p>Conditions on the number of events. In each row, enter either an event name or a page view path. A row without days counts the events in this session, and a row with days counts the events in that many past days. Empty rows are not registered.
<p><label>Combination <select name="behavior_match">
<option value="all"{{if eq .Popup.BehaviorMatch "all"}} selected{{end}}>Match all</option>
<option value="any"{{if eq .Popup.BehaviorMatch "any"}} selected{{end}}>Match any</option>
</select></label>
<table>
<tr><th>Row</th><th>Period</th><th>Event name</th><th>Page view path</th><th>Path match</th><th>Count</th><th>Comparison</th></tr>
{{range $i, $c := .ConditionRows}}<tr>
<td>{{rowNumber $i}}</td>
<td>Past <input type="number" name="condition_days" value="{{if gt .Days 0}}{{.Days}}{{end}}" min="1" max="30"> days</td>
<td><input name="condition_event_name" value="{{.EventName}}" placeholder="add_to_cart"></td>
<td><input name="condition_path" value="{{.Path}}" placeholder="/items/"></td>
<td><select name="condition_path_match"><option value="exact"{{if eq .PathMatch "exact"}} selected{{end}}>Exact match</option><option value="prefix"{{if eq .PathMatch "prefix"}} selected{{end}}>Prefix match</option></select></td>
<td><input type="number" name="condition_times" value="{{with .Times}}{{.}}{{end}}" min="1"> times</td>
<td><select name="condition_comparison"><option value="at_least"{{if eq .Comparison "at_least"}} selected{{end}}>At least</option><option value="less_than"{{if eq .Comparison "less_than"}} selected{{end}}>Fewer than</option></select></td>
</tr>
{{end}}</table>
</fieldset>
<fieldset>
<legend>Event parameter conditions</legend>
<p>Conditions on the event parameters of the behavior conditions with an event name. A behavior condition counts only the events that meet all of its parameter conditions. An event without the parameter, or with a value of another type, does not meet the condition. Empty rows are not registered.
<table>
<tr><th>Behavior condition</th><th>Parameter</th><th>Comparison</th><th>Value</th></tr>
{{range .ParameterRows}}<tr>
<td><select name="parameter_condition">{{$row := .Condition}}{{range $i, $c := $.ConditionRows}}<option value="{{rowNumber $i}}"{{if eq (rowNumber $i) $row}} selected{{end}}>Row {{rowNumber $i}}</option>{{end}}</select></td>
<td><input name="parameter_name" value="{{.Name}}" placeholder="category"></td>
<td><select name="parameter_comparison">
<option value="in"{{if eq .Comparison "in"}} selected{{end}}>Is one of</option>
<option value="at_least"{{if eq .Comparison "at_least"}} selected{{end}}>At least</option>
<option value="at_most"{{if eq .Comparison "at_most"}} selected{{end}}>At most</option>
<option value="greater_than"{{if eq .Comparison "greater_than"}} selected{{end}}>Greater than</option>
<option value="less_than"{{if eq .Comparison "less_than"}} selected{{end}}>Less than</option>
<option value="is"{{if eq .Comparison "is"}} selected{{end}}>Is true or false</option>
</select></td>
<td><input name="parameter_value" value="{{parameterValue .ParameterCondition}}" placeholder="sneakers, sandals"></td>
</tr>
{{end}}</table>
<p>For "Is one of", enter the strings separated by commas. For "Is true or false", enter true or false. The other comparisons compare numbers.
</fieldset>
<p><label>Control group <input type="number" name="holdout_percent" value="{{.Popup.HoldoutPercent}}" min="0" max="50" required{{if .HoldoutLocked}} readonly{{end}}> %</label>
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
}

// Checked reports whether the checkbox of platform is checked.
func (d formData) Checked(platform string) bool {
	return slices.Contains(d.Platforms, platform)
}

// conditionRowCount is the number of behavior condition rows in the form.
const conditionRowCount = 5

// ConditionRows returns the behavior condition rows of the form: the popup's conditions followed by empty rows.
func (d formData) ConditionRows() []BehaviorCondition {
	rows := make([]BehaviorCondition, conditionRowCount)
	copy(rows, d.Popup.BehaviorConditions)
	return rows
}

// parameterRowCount is the number of event parameter condition rows in the form when the popup has fewer conditions.
const parameterRowCount = 5

// parameterRow is an event parameter condition row of the form, with the number of the behavior condition row it belongs to.
type parameterRow struct {
	Condition int
	ParameterCondition
}

// ParameterRows returns the event parameter condition rows of the form: the popup's conditions followed by empty rows.
// An empty row belongs to the first behavior condition row, compares with "in" and shows an empty value.
func (d formData) ParameterRows() []parameterRow {
	var rows []parameterRow
	for i, c := range d.Popup.BehaviorConditions {
		for _, pc := range c.ParameterConditions {
			rows = append(rows, parameterRow{Condition: i + 1, ParameterCondition: pc})
		}
	}
	for len(rows) < parameterRowCount {
		rows = append(rows, parameterRow{Condition: 1, ParameterCondition: ParameterCondition{Comparison: "in"}})
	}
	return rows
}

// propertyRowCount is the number of user property condition rows in the form.
const propertyRowCount = 3

// PropertyRows returns the user property condition rows of the form: the popup's conditions followed by empty rows.
// An empty row compares with "in" and shows an empty value.
func (d formData) PropertyRows() []UserPropertyCondition {
	rows := make([]UserPropertyCondition, propertyRowCount)
	for i := range rows {
		rows[i].Comparison = "in"
	}
	copy(rows, d.Popup.UserPropertyConditions)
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
	p.renderForm(w, r, http.StatusOK, formData{Popup: Popup{PathMatch: "exact", BehaviorMatch: "all", Priority: defaultPriority}, Platforms: []string{"web"}, Location: p.location})
}

// Create registers the popup in the form and moves to the list.
func (p *Pages) Create(w http.ResponseWriter, r *http.Request) {
	popup, img, err := p.readForm(w, r)
	if err != nil {
		p.renderInvalid(w, r, Popup{}, err)
		return
	}
	if _, err := insertPopup(r.Context(), p.pool, popup, img); err != nil {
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
	popup, img, err := p.readForm(w, r)
	if err != nil {
		p.renderInvalid(w, r, current, err)
		return
	}
	if p.started(current) && popup.HoldoutPercent != current.HoldoutPercent {
		p.renderInvalid(w, r, current, &formError{
			field:   "holdout_percent",
			message: "The control group percentage cannot change after the delivery starts.",
		})
		return
	}
	if p.conversionLocked(current) &&
		(popup.ConversionEventName != current.ConversionEventName || popup.ConversionWindowDays != current.ConversionWindowDays) {
		p.renderInvalid(w, r, current, &formError{
			field:   "conversion_event_name",
			message: "The conversion event and the conversion window cannot change after the delivery of a popup with a control group starts.",
		})
		return
	}
	if p.judged(current) && (!popup.StartsAt.Equal(current.StartsAt) || !popup.EndsAt.Equal(current.EndsAt)) {
		p.renderInvalid(w, r, current, &formError{
			field:   "ends_at",
			message: "The delivery period cannot change after the verdict appears.",
		})
		return
	}
	popup.ID = current.ID
	// Browsers cannot put the registered image in a file input, so keep the registered image unless the marketer specifies an image again.
	if img == nil && popup.ImageURL == "" && r.PostFormValue("remove_image") == "" {
		popup.ImageHash = current.ImageHash
	}
	err = updatePopup(r.Context(), p.pool, popup, img)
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

// readForm reads the form that the marketer sent and returns the popup and the uploaded image.
// The image is nil if none was uploaded. If a value is rejected, it returns a formError.
func (p *Pages) readForm(w http.ResponseWriter, r *http.Request) (Popup, *uploadedImage, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseMultipartForm(maxFormBytes); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return Popup{}, nil, &formError{field: "image", message: imageTooLargeMessage}
		}
		return Popup{}, nil, &formError{field: "form", message: "The form could not be read. Submit it again."}
	}
	popup, err := parseForm(r.PostForm, p.location)
	if err != nil {
		return Popup{}, nil, err
	}
	if r.MultipartForm == nil || len(r.MultipartForm.File["image"]) == 0 {
		return popup, nil, nil
	}
	if popup.ImageURL != "" {
		return Popup{}, nil, &formError{field: "image", message: "Specify the image with either a file or a URL, not both."}
	}
	content, err := readFile(r.MultipartForm.File["image"][0])
	if err != nil {
		return Popup{}, nil, &formError{field: "image", message: "The image could not be read. Choose it again."}
	}
	img, err := checkImage(content)
	if err != nil {
		return Popup{}, nil, err
	}
	popup.ImageHash = hex.EncodeToString(img.hash[:])
	return popup, &img, nil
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
// Browsers cannot put a value in a file input, so the form shows the image of current.
func (p *Pages) renderInvalid(w http.ResponseWriter, r *http.Request, current Popup, reason error) {
	message := "The entered values could not be accepted."
	if invalid, ok := errors.AsType[*formError](reason); ok {
		message = invalid.message
	}
	form := r.PostForm
	popup := Popup{
		ID:                 current.ID,
		Headline:           form.Get("headline"),
		Body:               form.Get("body"),
		ImageHash:          current.ImageHash,
		ImageURL:           form.Get("image_url"),
		ButtonLabel:        form.Get("button_label"),
		ButtonURL:          form.Get("button_url"),
		Path:               form.Get("path"),
		PathMatch:          form.Get("path_match"),
		IOSScreen:          form.Get("ios_screen"),
		AndroidScreen:      form.Get("android_screen"),
		BehaviorMatch:      form.Get("behavior_match"),
		BehaviorConditions: behaviorConditionsInForm(form),
		// Show the user property conditions as the marketer entered them, except a number that could not be parsed.
		UserPropertyConditions: userPropertyConditionsInForm(form),
	}
	popup.HoldoutPercent, _ = strconv.Atoi(form.Get("holdout_percent"))
	popup.ConversionEventName = form.Get("conversion_event_name")
	popup.ConversionWindowDays, _ = strconv.Atoi(form.Get("conversion_window_days"))
	popup.RedisplayDays, _ = strconv.Atoi(form.Get("redisplay_days"))
	popup.Priority, _ = strconv.Atoi(form.Get("priority"))
	// The read-only fields show the registered values, which the marketer cannot edit back.
	holdoutLocked, conversionLocked := p.started(current), p.conversionLocked(current)
	if holdoutLocked {
		popup.HoldoutPercent = current.HoldoutPercent
	}
	if conversionLocked {
		popup.ConversionEventName, popup.ConversionWindowDays = current.ConversionEventName, current.ConversionWindowDays
	}
	// Show a time that cannot be parsed as an empty input.
	popup.StartsAt, _ = time.ParseInLocation(datetimeLayout, form.Get("starts_at"), p.location)
	popup.EndsAt, _ = time.ParseInLocation(datetimeLayout, form.Get("ends_at"), p.location)
	if p.judged(current) {
		popup.StartsAt, popup.EndsAt = current.StartsAt, current.EndsAt
	}
	popup.FirstUsedFrom, _ = parseOptionalTime(form.Get("first_used_from"), p.location)
	popup.FirstUsedBefore, _ = parseOptionalTime(form.Get("first_used_before"), p.location)
	// Show the languages and the countries as the marketer entered them.
	popup.Languages = []string{form.Get("languages")}
	popup.Countries = []string{form.Get("countries")}
	popup.AppVersionFrom, _ = parseOptionalVersion(form.Get("app_version_from"))
	popup.AppVersionBefore, _ = parseOptionalVersion(form.Get("app_version_before"))
	p.renderForm(w, r, http.StatusBadRequest, formData{
		Popup: popup, Platforms: form["platform"], ShowsAgain: form.Get("redisplay") == "again", Message: message,
		HoldoutLocked: holdoutLocked, ConversionLocked: conversionLocked, PeriodLocked: p.judged(current), Location: p.location,
	})
}

func render(w http.ResponseWriter, status int, t *template.Template, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := t.Execute(w, data); err != nil {
		log.Printf("popup: rendering %s: %v", t.Name(), err)
	}
}
