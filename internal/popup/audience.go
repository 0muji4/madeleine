package popup

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Audience is the conditions on the users to whom a popup is shown.
// A user matches it when the user meets all of Shared and all the conditions of at least one of Groups. Without Groups, Shared alone decides.
type Audience struct {
	Shared []Condition
	Groups [][]Condition
}

// displayLayout is the format of the times that marketers read.
const displayLayout = "2006-01-02 15:04"

// Condition is one condition of an audience. Item and Comparison decide which of the other fields it uses.
type Condition struct {
	// Item is the value of one of items.
	Item string `json:"item"`
	// Comparison is the value of one of the comparisons of Item.
	Comparison string `json:"comparison"`

	// A condition on behavior counts the events with the name EventName, or the page views of Path, and compares the count with Times.
	EventName string `json:"event_name"`
	Path      string `json:"path"`
	// PathMatch is how to match Path: "exact" or "prefix".
	PathMatch string `json:"path_match"`
	Times     int    `json:"times"`
	// PastDays is the number of days over which events are counted. 0 means "this session".
	PastDays int `json:"past_days"`
	// ParameterConditions are the conditions on the event parameters, all of which an event must meet to be counted.
	// A condition on page views has none.
	ParameterConditions []ParameterCondition `json:"parameter_conditions"`

	// PropertyName is the name of the user property of a condition on one.
	PropertyName string `json:"property_name"`

	// StringValues and IncludesNoValue are the list of "in" and "not_in".
	StringValues []string `json:"string_values"`
	// IncludesNoValue is whether "no value" is in the list.
	IncludesNoValue bool `json:"includes_no_value"`
	// Number is NaN when the entered value is not a number.
	Number *float64 `json:"number"`
	// Time is the zero time when the entered value is not a time.
	Time *time.Time `json:"time"`
	// Days is the number of days of "days_at_least" and "days_less_than".
	Days    int    `json:"days"`
	Version string `json:"version"`
}

// ParameterCondition is a condition on the value of an event parameter.
type ParameterCondition struct {
	Name string `json:"name"`
	// Comparison is the value of one of parameterComparisons.
	Comparison string `json:"comparison"`
	// StringValues and IncludesNoValue are the list of "in" and "not_in".
	StringValues    []string `json:"string_values"`
	IncludesNoValue bool     `json:"includes_no_value"`
	// Number is NaN when the entered value is not a number.
	Number *float64 `json:"number"`
	// Bool is nil when the entered value is neither true nor false.
	Bool *bool `json:"bool"`
}

// UnmarshalJSON reads a from an array of the rows of popup_conditions, in order of group and row.
func (a *Audience) UnmarshalJSON(data []byte) error {
	var rows []struct {
		GroupNumber int `json:"group_number"`
		Condition
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return err
	}
	*a = Audience{}
	lastNumber := 0
	for _, row := range rows {
		if row.GroupNumber == 0 {
			a.Shared = append(a.Shared, row.Condition)
			continue
		}
		// A group without conditions would match every user, so a missing number must not become an empty group.
		if row.GroupNumber != lastNumber {
			a.Groups = append(a.Groups, nil)
			lastNumber = row.GroupNumber
		}
		group := &a.Groups[len(a.Groups)-1]
		*group = append(*group, row.Condition)
	}
	return nil
}

// user has the attributes of a user that conditions compare.
type user struct {
	// firstUsedAt is nil when the first-use time is not known.
	firstUsedAt *time.Time
	// language is a lowercase language tag. language and country are empty when they are not known.
	language, country string
	// onWebsite is whether the user is on the website, which has no app version.
	onWebsite bool
	// appVersion is nil on the website, and in an app whose version is not numbers separated by dots.
	appVersion version
	// properties are the values of the user properties by name: a string, a float64 or a time.Time.
	properties map[string]any
}

// possible is the behavior conditions that remain after comparing an audience with the attributes of a user.
// The user matches the audience when the user meets all of shared and all the conditions of at least one of groups.
type possible struct {
	shared []Condition
	groups [][]Condition
}

// withAttributes returns the behavior conditions of a that remain for u at the time at, up to which the days since a time are counted. It returns false if the attributes of u already rule out a.
func (a Audience) withAttributes(u user, at time.Time) (possible, bool) {
	shared, ok := behaviorConditions(a.Shared, u, at)
	if !ok {
		return possible{}, false
	}
	if len(a.Groups) == 0 {
		return possible{shared: shared, groups: [][]Condition{nil}}, true
	}
	var groups [][]Condition
	for _, group := range a.Groups {
		if behaviors, ok := behaviorConditions(group, u, at); ok {
			groups = append(groups, behaviors)
		}
	}
	return possible{shared: shared, groups: groups}, len(groups) > 0
}

// behaviorConditions returns the behavior conditions in conditions. It returns false if u does not meet one of the others at the time at.
func behaviorConditions(conditions []Condition, u user, at time.Time) ([]Condition, bool) {
	var behaviors []Condition
	for _, c := range conditions {
		if c.Item == "behavior" {
			behaviors = append(behaviors, c)
		} else if !c.metBy(u, at) {
			return nil, false
		}
	}
	return behaviors, true
}

// all returns the behavior conditions of p, both shared and in groups.
func (p possible) all() []Condition {
	return slices.Concat(append([][]Condition{p.shared}, p.groups...)...)
}

// metBy reports whether u meets c at the time at. c is not a condition on behavior.
func (c Condition) metBy(u user, at time.Time) bool {
	switch c.Item {
	case "first_use":
		if u.firstUsedAt == nil {
			return false
		}
		switch c.Comparison {
		case "from":
			return !u.firstUsedAt.Before(*c.Time)
		case "before":
			return u.firstUsedAt.Before(*c.Time)
		}
		return c.daysMet(at.Sub(*u.firstUsedAt))
	case "language":
		// A registered language matches the same language and the language with any region or other subtag, such as ja and ja-JP.
		return c.listMet(u.language == "", func(registered string) bool {
			return u.language == registered || strings.HasPrefix(u.language, registered+"-")
		})
	case "country":
		return c.listMet(u.country == "", func(registered string) bool { return u.country == registered })
	case "app_version":
		if c.Comparison == "no_value" {
			return u.onWebsite
		}
		registered, _ := parseVersion(c.Version)
		if u.appVersion == nil {
			return false
		}
		if c.Comparison == "from" {
			return u.appVersion.compare(registered) >= 0
		}
		return u.appVersion.compare(registered) < 0
	case "user_property":
		return c.propertyMet(u.properties[c.PropertyName], at)
	}
	return false
}

// propertyMet reports whether value, the value of the user property of c or nil, meets c at the time at.
func (c Condition) propertyMet(value any, at time.Time) bool {
	switch c.Comparison {
	case "in", "not_in":
		return c.listMet(value == nil, func(registered string) bool { return value == registered })
	case "no_value":
		return value == nil
	case "days_at_least", "days_less_than":
		t, ok := value.(time.Time)
		// The days since a time that has not come yet cannot be counted.
		return ok && !t.After(at) && c.daysMet(at.Sub(t))
	}
	n, ok := value.(float64)
	if !ok {
		return false
	}
	switch c.Comparison {
	case "at_least":
		return n >= *c.Number
	case "at_most":
		return n <= *c.Number
	case "greater_than":
		return n > *c.Number
	default:
		return n < *c.Number
	}
}

// listMet reports whether a value meets the list of c. noValue is whether there is no value, and matches reports whether the value matches a string.
func (c Condition) listMet(noValue bool, matches func(string) bool) bool {
	in := noValue && c.IncludesNoValue || !noValue && slices.ContainsFunc(c.StringValues, matches)
	return in == (c.Comparison == "in")
}

// daysMet reports whether elapsed meets the days of c.
func (c Condition) daysMet(elapsed time.Duration) bool {
	// Comparing whole days instead of durations avoids the overflow of a time.Duration above about 100,000 days.
	reached := int(elapsed/(24*time.Hour)) >= c.Days
	return reached == (c.Comparison == "days_at_least")
}

// everyUser is the sentence of an audience without conditions.
const everyUser = "Every user"

// Sentence describes a for marketers, with times in location, such as
// "Users whose language is ja, and either who had search at least 2 times in this session, or whose plan is premium".
func (a Audience) Sentence(location *time.Location) string {
	groups := make([]string, len(a.Groups))
	for i, group := range a.Groups {
		groups[i] = clauses(group, location)
	}
	shared := clauses(a.Shared, location)
	switch {
	case len(groups) == 0 && shared == "":
		return everyUser
	case len(groups) == 0:
		return "Users " + shared
	case len(groups) == 1 && shared == "":
		return "Users " + groups[0]
	case len(groups) == 1:
		return "Users " + shared + " and " + groups[0]
	case shared == "":
		return "Users either " + strings.Join(groups, ", or ")
	default:
		return "Users " + shared + ", and either " + strings.Join(groups, ", or ")
	}
}

// clauses describes conditions, all of which must be met.
func clauses(conditions []Condition, location *time.Location) string {
	texts := make([]string, len(conditions))
	for i, c := range conditions {
		texts[i] = c.clause(location)
	}
	return strings.Join(texts, " and ")
}

// clause describes c as a clause about users, such as "whose language is ja".
func (c Condition) clause(location *time.Location) string {
	switch c.Item {
	case "behavior":
		return c.behaviorClause()
	case "first_use":
		switch c.Comparison {
		case "from":
			return "who first used the website or the app at or after " + c.Time.In(location).Format(displayLayout)
		case "before":
			return "who first used the website or the app before " + c.Time.In(location).Format(displayLayout)
		}
		return "whose first use was " + c.daysText()
	case "language", "country":
		return "whose " + c.Item + " " + listText(c.Comparison, c.StringValues, c.IncludesNoValue)
	case "app_version":
		switch c.Comparison {
		case "from":
			return "whose app version is " + c.Version + " or above"
		case "before":
			return "whose app version is below " + c.Version
		}
		return "whose app version has no value"
	}
	switch c.Comparison {
	case "in", "not_in":
		return "whose " + c.PropertyName + " " + listText(c.Comparison, c.StringValues, c.IncludesNoValue)
	case "days_at_least", "days_less_than":
		return "whose " + c.PropertyName + " was " + c.daysText()
	case "no_value":
		return "whose " + c.PropertyName + " has no value"
	}
	return "whose " + c.PropertyName + " " + numberText(c.Comparison, *c.Number)
}

// behaviorClause describes c, a condition on behavior.
func (c Condition) behaviorClause() string {
	times := "fewer than"
	if c.Comparison == "at_least" {
		times = "at least"
	}
	period := "in this session"
	if c.PastDays > 0 {
		period = "in the past " + quantity(c.PastDays, "day")
	}
	if c.Path != "" {
		pages := c.Path
		if c.PathMatch == "prefix" {
			pages = "paths starting with " + c.Path
		}
		return fmt.Sprintf("who had %s %s of %s %s", times, quantity(c.Times, "page view"), pages, period)
	}
	event := c.EventName
	if len(c.ParameterConditions) > 0 {
		texts := make([]string, len(c.ParameterConditions))
		for i, pc := range c.ParameterConditions {
			texts[i] = pc.text()
		}
		event += " (" + strings.Join(texts, ", ") + ")"
	}
	return fmt.Sprintf("who had %s %s %s %s", event, times, quantity(c.Times, "time"), period)
}

// text describes c, such as "price is at least 10000".
func (c ParameterCondition) text() string {
	switch c.Comparison {
	case "in", "not_in":
		return c.Name + " " + listText(c.Comparison, c.StringValues, c.IncludesNoValue)
	case "is":
		return c.Name + " is " + strconv.FormatBool(*c.Bool)
	case "no_value":
		return c.Name + " has no value"
	}
	return c.Name + " " + numberText(c.Comparison, *c.Number)
}

// daysText describes the days of c, such as "less than 14 days ago".
func (c Condition) daysText() string {
	if c.Comparison == "days_at_least" {
		return quantity(c.Days, "day") + " ago or more"
	}
	return "less than " + quantity(c.Days, "day") + " ago"
}

// listText describes the comparison with a list, such as "is ja or en" and "is not premium and has a value".
func listText(comparison string, values []string, includesNoValue bool) string {
	in := comparison == "in"
	if len(values) == 0 && in {
		return "has no value"
	}
	if len(values) == 0 {
		return "has a value"
	}
	if in {
		text := "is " + strings.Join(values, " or ")
		if includesNoValue {
			text += " or has no value"
		}
		return text
	}
	text := "is not " + values[0]
	if len(values) > 1 {
		text = "is none of " + strings.Join(values, ", ")
	}
	if includesNoValue {
		text += " and has a value"
	}
	return text
}

// numberText describes the comparison with number, such as "is at least 100".
func numberText(comparison string, number float64) string {
	return "is " + strings.ReplaceAll(comparison, "_", " ") + " " + formatNumber(&number)
}

// formatNumber formats number as marketers enter it. nil and NaN are empty.
func formatNumber(number *float64) string {
	if number == nil || math.IsNaN(*number) {
		return ""
	}
	return strconv.FormatFloat(*number, 'g', -1, 64)
}

// quantity returns n with unit in the singular or the plural, such as "1 day" and "2 days".
func quantity(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
