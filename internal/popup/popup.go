// Package popup registers popups, serves their images, and decides which popups to show for each page view.
package popup

import (
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// priority is a level that the marketer chooses for a popup.
// Among the candidates, the delivery server chooses the popup with the highest Value.
type priority struct {
	Value int
	Name  string
}

// priorities lists the levels of priority from the highest.
var priorities = []priority{{Value: 3, Name: "High"}, {Value: 2, Name: "Medium"}, {Value: 1, Name: "Low"}}

// defaultPriority is the Value of the priority that a popup has unless the marketer chooses another.
const defaultPriority = 2

// Popup is a popup that a marketer registered.
type Popup struct {
	ID       string `db:"popup_id"`
	Headline string `db:"headline"`
	Body     string `db:"body"`
	// ImageHash is the hexadecimal SHA-256 of the uploaded image. It is empty if there is no image.
	ImageHash string `db:"image_hash"`
	// ImageURL is the https URL of an image on the media host. A popup does not have both ImageURL and ImageHash.
	ImageURL    string `db:"image_url"`
	ButtonLabel string `db:"button_label"`
	ButtonURL   string `db:"button_url"`
	// Path is the URL path of the page on which the popup is shown on the website. It is empty if the popup is not shown on the website.
	Path string `db:"path"`
	// PathMatch is how to match Path: "exact" or "prefix".
	PathMatch string `db:"path_match"`
	// IOSScreen and AndroidScreen are the screen names on which the popup is shown in each app. They are empty if it is not shown in the app.
	IOSScreen     string    `db:"ios_screen"`
	AndroidScreen string    `db:"android_screen"`
	StartsAt      time.Time `db:"starts_at"`
	EndsAt        time.Time `db:"ends_at"`
	RegisteredAt  time.Time `db:"registered_at"`
	// BehaviorMatch is the combination of the behavior conditions: "all" (match all) or "any" (match any).
	BehaviorMatch      string              `db:"behavior_match"`
	BehaviorConditions []BehaviorCondition `db:"behavior_conditions"`
	// HoldoutPercent is the percentage, from 0 to 50, of the users who match the delivery conditions that are assigned to the control group.
	HoldoutPercent int `db:"holdout_percent"`
	// ConversionEventName is the event that the popup encourages. It is empty if the popup has no conversion event.
	ConversionEventName string `db:"conversion_event_name"`
	// ConversionWindowDays is the number of days after matching the delivery conditions in which a conversion counts.
	ConversionWindowDays int `db:"conversion_window_days"`
	// RedisplayDays is the number of days after the last display until the popup can be shown again to the same user.
	// 0 means that the popup is shown to the same user only once.
	RedisplayDays int `db:"redisplay_days"`
	// Priority is the Value of one of priorities.
	Priority int `db:"priority"`
	// FirstUsedFrom and FirstUsedBefore are the range of the first-use times of the users to whom the popup is shown. nil means no limit.
	FirstUsedFrom   *time.Time `db:"first_used_from"`
	FirstUsedBefore *time.Time `db:"first_used_before"`
	// Languages are the lowercase language tags of the users to whom the popup is shown. nil means every language.
	Languages []string `db:"languages"`
	// AppVersionFrom and AppVersionBefore are the range of the app versions in which the popup is shown. nil means no limit.
	AppVersionFrom   *Version `db:"app_version_from"`
	AppVersionBefore *Version `db:"app_version_before"`
	// Countries are the uppercase country codes of the users to whom the popup is shown. nil means every country.
	Countries []string `db:"countries"`
	// UserPropertyConditions are the conditions on user properties, all of which a user must meet.
	UserPropertyConditions []UserPropertyCondition `db:"user_property_conditions"`
}

// UserPropertyCondition is a condition on the value of a user property.
type UserPropertyCondition struct {
	Name string `json:"name"`
	// Comparison is "in", which matches a string value equal to one of StringValues,
	// or "at_least", "at_most", "greater_than" or "less_than", which compare a number value with Number.
	Comparison   string   `json:"comparison"`
	StringValues []string `json:"string_values"`
	Number       float64  `json:"number"`
}

// BehaviorCondition is a condition on the number of events.
// A page view condition has Path and PathMatch instead of EventName.
type BehaviorCondition struct {
	EventName string `json:"event_name"`
	Path      string `json:"path"`
	PathMatch string `json:"path_match"`
	Times     int    `json:"times"`
	// Comparison is how to compare with the count: "at_least" or "less_than".
	Comparison string `json:"comparison"`
	// Days is the number of days over which events are counted. 0 means "this session".
	Days int `json:"days"`
	// ParameterConditions are the conditions on the event parameters, all of which an event must meet to be counted.
	// A page view condition has none.
	ParameterConditions []ParameterCondition `json:"parameter_conditions"`
}

// ParameterCondition is a condition on the value of an event parameter.
type ParameterCondition struct {
	Name string `json:"name"`
	// Comparison is "in", which matches a string value equal to one of StringValues, "is", which matches a boolean value equal to Bool,
	// or "at_least", "at_most", "greater_than" or "less_than", which compare a number value with Number.
	Comparison   string   `json:"comparison"`
	StringValues []string `json:"string_values"`
	Number       float64  `json:"number"`
	// Bool is nil unless Comparison is "is". It is also nil when the entered value is neither true nor false.
	Bool *bool `json:"bool"`
}

// formError is the reason why a value that a marketer entered is rejected.
type formError struct {
	// field is the field of the rejected value.
	field string
	// message is the message shown to the marketer.
	message string
}

func (e *formError) Error() string {
	return "invalid " + e.field
}

// datetimeLayout is the format of the times that an input element with type="datetime-local" sends.
const datetimeLayout = "2006-01-02T15:04"

// parseForm converts the form values that a marketer entered into a popup, interpreting times in location.
// If a value is invalid, it returns a formError.
func parseForm(form url.Values, location *time.Location) (Popup, error) {
	p := Popup{
		Headline:    strings.TrimSpace(form.Get("headline")),
		Body:        strings.TrimSpace(form.Get("body")),
		ImageURL:    strings.TrimSpace(form.Get("image_url")),
		ButtonLabel: strings.TrimSpace(form.Get("button_label")),
		ButtonURL:   strings.TrimSpace(form.Get("button_url")),
	}
	if p.Headline == "" {
		return Popup{}, &formError{field: "headline", message: "Enter a headline."}
	}
	// Browsers treat an HTTP image loaded by an HTTPS page as mixed content.
	if p.ImageURL != "" && !isHTTPSURL(p.ImageURL) {
		return Popup{}, &formError{field: "image_url", message: "Enter an image URL that starts with https."}
	}
	if p.ButtonLabel == "" {
		return Popup{}, &formError{field: "button_label", message: "Enter a button label."}
	}
	// A URL such as javascript: runs a script in the browser of the user who clicks the button.
	if !isPath(p.ButtonURL) && !isHTTPSURL(p.ButtonURL) {
		return Popup{}, &formError{field: "button_url", message: "Enter a button URL: a path that starts with / or a URL that starts with https."}
	}
	platforms := form["platform"]
	if slices.Contains(platforms, "web") {
		p.Path, p.PathMatch = strings.TrimSpace(form.Get("path")), form.Get("path_match")
		if !isPath(p.Path) {
			return Popup{}, &formError{field: "path", message: "Enter a target page path that starts with /."}
		}
		if p.PathMatch != "exact" && p.PathMatch != "prefix" {
			return Popup{}, &formError{field: "path_match", message: "Choose how to match the path."}
		}
	}
	if slices.Contains(platforms, "ios") {
		p.IOSScreen = strings.TrimSpace(form.Get("ios_screen"))
		if p.IOSScreen == "" {
			return Popup{}, &formError{field: "ios_screen", message: "Enter the screen name in the iOS app."}
		}
	}
	if slices.Contains(platforms, "android") {
		p.AndroidScreen = strings.TrimSpace(form.Get("android_screen"))
		if p.AndroidScreen == "" {
			return Popup{}, &formError{field: "android_screen", message: "Enter the screen name in the Android app."}
		}
	}
	if p.Path == "" && p.IOSScreen == "" && p.AndroidScreen == "" {
		return Popup{}, &formError{field: "platform", message: "Choose one or more platforms to show the popup on."}
	}
	startsAt, err := time.ParseInLocation(datetimeLayout, form.Get("starts_at"), location)
	if err != nil {
		return Popup{}, &formError{field: "starts_at", message: "Enter the start of the delivery period."}
	}
	endsAt, err := time.ParseInLocation(datetimeLayout, form.Get("ends_at"), location)
	if err != nil {
		return Popup{}, &formError{field: "ends_at", message: "Enter the end of the delivery period."}
	}
	if !endsAt.After(startsAt) {
		return Popup{}, &formError{field: "ends_at", message: "The end of the delivery period must be after its start."}
	}
	p.StartsAt, p.EndsAt = startsAt, endsAt
	p.Priority, err = strconv.Atoi(form.Get("priority"))
	if err != nil || !slices.ContainsFunc(priorities, func(l priority) bool { return l.Value == p.Priority }) {
		return Popup{}, &formError{field: "priority", message: "Choose high, medium or low as the priority."}
	}
	switch form.Get("redisplay") {
	case "once":
	case "again":
		p.RedisplayDays, err = strconv.Atoi(strings.TrimSpace(form.Get("redisplay_days")))
		if err != nil || p.RedisplayDays < 1 || p.RedisplayDays > 365 {
			return Popup{}, &formError{field: "redisplay_days", message: "Enter an integer from 1 to 365 as the days before showing the popup again."}
		}
	default:
		return Popup{}, &formError{field: "redisplay", message: "Choose whether to show the popup again to the same user."}
	}
	if p.FirstUsedFrom, err = parseOptionalTime(form.Get("first_used_from"), location); err != nil {
		return Popup{}, &formError{field: "first_used_from", message: "Enter the start of the first-use range as a date and time, or leave it empty."}
	}
	if p.FirstUsedBefore, err = parseOptionalTime(form.Get("first_used_before"), location); err != nil {
		return Popup{}, &formError{field: "first_used_before", message: "Enter the end of the first-use range as a date and time, or leave it empty."}
	}
	if p.FirstUsedFrom != nil && p.FirstUsedBefore != nil && !p.FirstUsedBefore.After(*p.FirstUsedFrom) {
		return Popup{}, &formError{field: "first_used_before", message: "The end of the first-use range must be after its start."}
	}
	for tag := range strings.SplitSeq(form.Get("languages"), ",") {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if !languageTagPattern.MatchString(tag) {
			return Popup{}, &formError{field: "languages", message: "Enter language tags such as ja or en-US, separated by commas."}
		}
		p.Languages = append(p.Languages, tag)
	}
	for code := range strings.SplitSeq(form.Get("countries"), ",") {
		code = strings.ToUpper(strings.TrimSpace(code))
		if code == "" {
			continue
		}
		if !countryCodePattern.MatchString(code) {
			return Popup{}, &formError{field: "countries", message: "Enter two-letter country codes such as JP, separated by commas."}
		}
		p.Countries = append(p.Countries, code)
	}
	if p.AppVersionFrom, err = parseOptionalVersion(form.Get("app_version_from")); err != nil {
		return Popup{}, err
	}
	if p.AppVersionBefore, err = parseOptionalVersion(form.Get("app_version_before")); err != nil {
		return Popup{}, err
	}
	if p.AppVersionFrom != nil && p.AppVersionBefore != nil && p.AppVersionBefore.Compare(*p.AppVersionFrom) <= 0 {
		return Popup{}, &formError{field: "app_version_before", message: "The upper app version must be greater than the lower one."}
	}
	p.UserPropertyConditions = userPropertyConditionsInForm(form)
	for _, c := range p.UserPropertyConditions {
		if err := checkUserPropertyCondition(c); err != nil {
			return Popup{}, err
		}
	}
	p.BehaviorMatch = form.Get("behavior_match")
	if p.BehaviorMatch != "all" && p.BehaviorMatch != "any" {
		return Popup{}, &formError{field: "behavior_match", message: "Choose how to combine the behavior conditions."}
	}
	p.BehaviorConditions = behaviorConditionsInForm(form)
	for _, c := range p.BehaviorConditions {
		if err := checkBehaviorCondition(c); err != nil {
			return Popup{}, err
		}
	}
	p.HoldoutPercent, err = strconv.Atoi(form.Get("holdout_percent"))
	if err != nil || p.HoldoutPercent < 0 || p.HoldoutPercent > 50 {
		return Popup{}, &formError{field: "holdout_percent", message: "Enter an integer from 0 to 50 as the control group percentage."}
	}
	// A shorter period can judge the popup by the users of some days of the week only.
	if p.HoldoutPercent > 0 && p.EndsAt.Sub(p.StartsAt) < 7*24*time.Hour {
		return Popup{}, &formError{field: "ends_at", message: "A popup with a control group needs a delivery period of 7 days or longer, so that it covers every day of the week."}
	}
	p.ConversionEventName = strings.TrimSpace(form.Get("conversion_event_name"))
	windowDays := strings.TrimSpace(form.Get("conversion_window_days"))
	if p.ConversionEventName == "" {
		if windowDays != "" {
			return Popup{}, &formError{field: "conversion_event_name", message: "Enter the conversion event, or leave the conversion window empty."}
		}
		return p, nil
	}
	p.ConversionWindowDays, err = strconv.Atoi(windowDays)
	if err != nil || p.ConversionWindowDays < 1 || p.ConversionWindowDays > 30 {
		return Popup{}, &formError{field: "conversion_window_days", message: "Enter an integer from 1 to 30 as the days of the conversion window."}
	}
	return p, nil
}

// parseOptionalTime returns the time of value, a value of an input element with type="datetime-local", in location, or nil if value is empty.
func parseOptionalTime(value string, location *time.Location) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation(datetimeLayout, value, location)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// countryCodePattern matches an uppercase two-letter country code of ISO 3166-1.
var countryCodePattern = regexp.MustCompile(`^[A-Z]{2}$`)

// languageTagPattern matches a language tag in which letters and digits are joined by hyphens.
var languageTagPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// parseOptionalVersion returns the version value that a marketer entered, or nil if value is empty.
func parseOptionalVersion(value string) (*Version, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	version, ok := ParseVersion(value)
	if !ok {
		return nil, &formError{field: "app_version", message: "Enter app versions as numbers separated by dots, such as 3.2.0."}
	}
	return &version, nil
}

// userPropertyConditionsInForm returns the non-empty user property condition rows of the form. It does not validate the values.
// Browsers send each field of the user property conditions once per row, in row order.
// A number that cannot be parsed becomes NaN, which checkUserPropertyCondition rejects.
func userPropertyConditionsInForm(form url.Values) []UserPropertyCondition {
	var conditions []UserPropertyCondition
	for i, name := range form["property_name"] {
		value := strings.TrimSpace(form["property_value"][i])
		if name == "" && value == "" {
			continue
		}
		c := UserPropertyCondition{Name: name, Comparison: form["property_comparison"][i]}
		if c.Comparison == "in" {
			for v := range strings.SplitSeq(value, ",") {
				if v = strings.TrimSpace(v); v != "" {
					c.StringValues = append(c.StringValues, v)
				}
			}
		} else if n, err := strconv.ParseFloat(value, 64); err == nil {
			c.Number = n
		} else {
			c.Number = math.NaN()
		}
		conditions = append(conditions, c)
	}
	return conditions
}

// checkUserPropertyCondition returns a formError if c cannot be registered.
func checkUserPropertyCondition(c UserPropertyCondition) error {
	if c.Name == "" {
		return &formError{field: "property_name", message: "Choose the user property of each user property condition."}
	}
	switch c.Comparison {
	case "in":
		if c.StringValues == nil {
			return &formError{field: "property_value", message: "Enter the values of each user property condition, separated by commas."}
		}
	case "at_least", "at_most", "greater_than", "less_than":
		if math.IsNaN(c.Number) || math.IsInf(c.Number, 0) {
			return &formError{field: "property_value", message: "Enter a number in each user property condition that compares numbers."}
		}
	default:
		return &formError{field: "property_comparison", message: "Choose how to compare in each user property condition."}
	}
	return nil
}

// behaviorConditionsInForm returns the non-empty behavior condition rows of the form, with their parameter conditions. It does not validate the values.
// Browsers send each field of the behavior conditions once per row, in row order.
// A row that has parameter conditions is not empty, so that checkBehaviorCondition rejects parameter conditions on an empty row.
func behaviorConditionsInForm(form url.Values) []BehaviorCondition {
	parameters := parameterConditionsInForm(form)
	var conditions []BehaviorCondition
	for i, eventName := range form["condition_event_name"] {
		c := BehaviorCondition{
			EventName:           strings.TrimSpace(eventName),
			Path:                strings.TrimSpace(form["condition_path"][i]),
			Comparison:          form["condition_comparison"][i],
			ParameterConditions: parameters[i+1],
		}
		times := strings.TrimSpace(form["condition_times"][i])
		days := strings.TrimSpace(form["condition_days"][i])
		if c.EventName == "" && c.Path == "" && times == "" && days == "" && c.ParameterConditions == nil {
			continue
		}
		// Browsers send the value of the match select also for an event name row, so read it only for a row with a path.
		if c.Path != "" {
			c.PathMatch = form["condition_path_match"][i]
		}
		// The count column is an integer, so a count that does not fit in 32 bits becomes 0, as an unparsable count does.
		if n, err := strconv.ParseInt(times, 10, 32); err == nil {
			c.Times = int(n)
		}
		// 0 means "this session", so a 0 or an unparsable number of days in a row with days becomes -1, which is out of range, and is rejected.
		if days != "" {
			c.Days = -1
			if n, err := strconv.Atoi(days); err == nil && n != 0 {
				c.Days = n
			}
		}
		conditions = append(conditions, c)
	}
	return conditions
}

// checkBehaviorCondition returns a formError if c is not a behavior condition that can be registered.
func checkBehaviorCondition(c BehaviorCondition) error {
	if (c.EventName == "") == (c.Path == "") {
		return &formError{field: "behavior_conditions", message: "In each behavior condition, enter either an event name or a page view path, not both."}
	}
	if c.Path != "" && !isPath(c.Path) {
		return &formError{field: "behavior_conditions", message: "Enter a page view path that starts with / in the behavior condition."}
	}
	if c.Path != "" && c.PathMatch != "exact" && c.PathMatch != "prefix" {
		return &formError{field: "behavior_conditions", message: "Choose how to match the path in the behavior condition."}
	}
	if c.Times < 1 {
		return &formError{field: "behavior_conditions", message: "Enter an integer of 1 or more as the count of the behavior condition."}
	}
	if c.Comparison != "at_least" && c.Comparison != "less_than" {
		return &formError{field: "behavior_conditions", message: "Choose whether the count of the behavior condition is \"At least\" or \"Fewer than\"."}
	}
	if c.Days < 0 || c.Days > 30 {
		return &formError{field: "behavior_conditions", message: "Enter an integer from 1 to 30 as the days of the behavior condition, or leave it empty."}
	}
	if c.Path != "" && c.ParameterConditions != nil {
		return &formError{field: "parameter_conditions", message: "Event parameter conditions apply only to behavior conditions with an event name."}
	}
	for _, pc := range c.ParameterConditions {
		if err := checkParameterCondition(pc); err != nil {
			return err
		}
	}
	return nil
}

// parameterConditionsInForm returns the non-empty event parameter condition rows of the form, by the number of the behavior condition row they belong to.
// It does not validate the values. Browsers send each field of the parameter conditions once per row, in row order.
// A number that cannot be parsed becomes NaN, and a boolean other than true or false becomes nil, which checkParameterCondition rejects.
func parameterConditionsInForm(form url.Values) map[int][]ParameterCondition {
	conditions := map[int][]ParameterCondition{}
	for i, name := range form["parameter_name"] {
		name = strings.TrimSpace(name)
		value := strings.TrimSpace(form["parameter_value"][i])
		if name == "" && value == "" {
			continue
		}
		c := ParameterCondition{Name: name, Comparison: form["parameter_comparison"][i]}
		switch c.Comparison {
		case "in":
			for v := range strings.SplitSeq(value, ",") {
				if v = strings.TrimSpace(v); v != "" {
					c.StringValues = append(c.StringValues, v)
				}
			}
		case "is":
			if value == "true" || value == "false" {
				b := value == "true"
				c.Bool = &b
			}
		default:
			c.Number = math.NaN()
			if n, err := strconv.ParseFloat(value, 64); err == nil {
				c.Number = n
			}
		}
		// The select offers the numbers of the behavior condition rows, so an unparsable number attaches the condition to no row.
		row, _ := strconv.Atoi(form["parameter_condition"][i])
		conditions[row] = append(conditions[row], c)
	}
	return conditions
}

// checkParameterCondition returns a formError if c cannot be registered.
func checkParameterCondition(c ParameterCondition) error {
	if c.Name == "" {
		return &formError{field: "parameter_name", message: "Enter the parameter name of each event parameter condition."}
	}
	switch c.Comparison {
	case "in":
		if c.StringValues == nil {
			return &formError{field: "parameter_value", message: "Enter the values of each event parameter condition, separated by commas."}
		}
	case "is":
		if c.Bool == nil {
			return &formError{field: "parameter_value", message: "Enter true or false in each event parameter condition that compares booleans."}
		}
	case "at_least", "at_most", "greater_than", "less_than":
		if math.IsNaN(c.Number) || math.IsInf(c.Number, 0) {
			return &formError{field: "parameter_value", message: "Enter a number in each event parameter condition that compares numbers."}
		}
	default:
		return &formError{field: "parameter_comparison", message: "Choose how to compare in each event parameter condition."}
	}
	return nil
}

// isHTTPSURL reports whether s is an https URL with a host.
func isHTTPSURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

// isPath reports whether s is a path on the same origin that starts with /.
func isPath(s string) bool {
	// Browsers treat \ as /, so a path starting with /\ also points to another host.
	if !strings.HasPrefix(s, "/") || strings.Contains(s, `\`) {
		return false
	}
	// url.Parse puts the host of a path starting with // into Host, and rejects control characters such as tabs and newlines that browsers strip.
	u, err := url.Parse(s)
	return err == nil && u.Host == ""
}
