package popup

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	listComparisons   = []string{"in", "not_in"}
	numberComparisons = []string{"at_least", "at_most", "greater_than", "less_than"}
	dayComparisons    = []string{"days_at_least", "days_less_than"}
)

// comparisons has the comparisons of the conditions on each item.
var comparisons = map[string][]string{
	"behavior":      {"at_least", "at_most"},
	"first_use":     slices.Concat([]string{"from", "before"}, dayComparisons),
	"language":      listComparisons,
	"country":       listComparisons,
	"app_version":   {"from", "before", "no_value"},
	"user_property": slices.Concat(listComparisons, numberComparisons, dayComparisons, []string{"no_value"}),
}

// parameterComparisons are the comparisons of event parameter conditions.
var parameterComparisons = slices.Concat(listComparisons, numberComparisons, []string{"is", "no_value"})

// enteredAudience is an audience as the form holds it.
type enteredAudience struct {
	Shared []enteredCondition   `json:"shared"`
	Groups [][]enteredCondition `json:"groups"`
}

// enteredCondition is a condition as the form holds it, with each input as the string that the marketer entered.
type enteredCondition struct {
	Item       string `json:"item"`
	Comparison string `json:"comparison"`

	// These are the inputs of a condition on behavior.
	EventName  string             `json:"event_name"`
	Path       string             `json:"path"`
	PathMatch  string             `json:"path_match"`
	Times      string             `json:"times"`
	PastDays   string             `json:"past_days"`
	Parameters []enteredParameter `json:"parameters"`

	PropertyName string `json:"property_name"`
	// Value is a list separated by commas, a number, a number of days, a time in datetimeLayout or an app version, depending on Item and Comparison.
	Value           string `json:"value"`
	IncludesNoValue bool   `json:"includes_no_value"`
}

// enteredParameter is an event parameter condition as the form holds it.
type enteredParameter struct {
	Name       string `json:"name"`
	Comparison string `json:"comparison"`
	// Value is a list separated by commas, a number, or "true" or "false", depending on Comparison.
	Value           string `json:"value"`
	IncludesNoValue bool   `json:"includes_no_value"`
}

// newEnteredAudience returns a as the form holds it, with times in location.
func newEnteredAudience(a Audience, location *time.Location) enteredAudience {
	// The script repeats over the arrays, and fails on null.
	entered := enteredAudience{Shared: newEnteredConditions(a.Shared, location), Groups: make([][]enteredCondition, len(a.Groups))}
	for i, group := range a.Groups {
		entered.Groups[i] = newEnteredConditions(group, location)
	}
	return entered
}

func newEnteredConditions(conditions []Condition, location *time.Location) []enteredCondition {
	entered := make([]enteredCondition, len(conditions))
	for i, c := range conditions {
		entered[i] = newEnteredCondition(c, location)
	}
	return entered
}

func newEnteredCondition(c Condition, location *time.Location) enteredCondition {
	e := enteredCondition{
		Item:            c.Item,
		Comparison:      c.Comparison,
		EventName:       c.EventName,
		Path:            c.Path,
		PathMatch:       cmp.Or(c.PathMatch, "exact"),
		PastDays:        formatCount(c.PastDays),
		Parameters:      make([]enteredParameter, len(c.ParameterConditions)),
		PropertyName:    c.PropertyName,
		IncludesNoValue: c.IncludesNoValue,
	}
	for i, pc := range c.ParameterConditions {
		e.Parameters[i] = newEnteredParameter(pc)
	}
	if c.Item == "behavior" {
		e.Times = strconv.Itoa(c.Times)
	}
	switch c.Comparison {
	case "in", "not_in":
		e.Value = strings.Join(c.StringValues, ", ")
	case "at_least", "at_most", "greater_than", "less_than":
		// A condition on behavior also has these comparisons, but no Number.
		if c.Number != nil {
			e.Value = formatNumber(*c.Number)
		}
	case "days_at_least", "days_less_than":
		e.Value = formatCount(c.Days)
	case "from", "before":
		e.Value = c.Version
		if c.Time != nil {
			e.Value = c.Time.In(location).Format(datetimeLayout)
		}
	}
	return e
}

func newEnteredParameter(c ParameterCondition) enteredParameter {
	e := enteredParameter{Name: c.Name, Comparison: c.Comparison, IncludesNoValue: c.IncludesNoValue}
	switch c.Comparison {
	case "in", "not_in":
		e.Value = strings.Join(c.StringValues, ", ")
	case "at_least", "at_most", "greater_than", "less_than":
		e.Value = formatNumber(*c.Number)
	case "is":
		e.Value = strconv.FormatBool(*c.Bool)
	}
	return e
}

// formatCount formats n as the form holds it: an empty string if n is 0, which means that there is no value.
func formatCount(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// parse returns the audience of e without the empty conditions and groups, with times interpreted in location.
// If a value is invalid, it returns a formError, whose field is a condition such as "shared.0" or "groups.1.0", or a place such as "groups.1".
func (e enteredAudience) parse(location *time.Location) (Audience, error) {
	var a Audience
	var err error
	if a.Shared, err = parseConditions(e.Shared, "shared", location); err != nil {
		return Audience{}, err
	}
	for i, group := range e.Groups {
		conditions, err := parseConditions(group, fmt.Sprintf("groups.%d", i), location)
		if err != nil {
			return Audience{}, err
		}
		if conditions != nil {
			a.Groups = append(a.Groups, conditions)
		}
	}
	return a, nil
}

// parseConditions returns the conditions of the place whose field is place, without the empty ones.
func parseConditions(entered []enteredCondition, place string, location *time.Location) ([]Condition, error) {
	var conditions []Condition
	for i, e := range entered {
		if e.empty() {
			continue
		}
		c, err := e.parse(location)
		if err != nil {
			return nil, &formError{field: fmt.Sprintf("%s.%d", place, i), message: err.Error()}
		}
		conditions = append(conditions, c)
	}
	if err := checkRanges(conditions); err != nil {
		return nil, &formError{field: place, message: err.Error()}
	}
	return conditions, nil
}

// empty reports whether the marketer entered nothing in e. "Has no value" needs no other input, so a condition with it is never empty.
func (e enteredCondition) empty() bool {
	return e.Comparison != "no_value" && !e.IncludesNoValue && len(e.Parameters) == 0 &&
		strings.TrimSpace(e.EventName+e.Path+e.Times+e.PastDays+e.PropertyName+e.Value) == ""
}

// countryCodePattern matches an uppercase two-letter country code of ISO 3166-1.
var countryCodePattern = regexp.MustCompile(`^[A-Z]{2}$`)

// languageTagPattern matches a language tag in which letters and digits are joined by hyphens.
var languageTagPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var errParametersWithoutEvent = errors.New("Event parameter conditions apply only to a condition with an event name.")

// parse returns the condition of e, or an error, whose text is for marketers, if a value is invalid.
func (e enteredCondition) parse(location *time.Location) (Condition, error) {
	if !slices.Contains(comparisons[e.Item], e.Comparison) {
		return Condition{}, errors.New("Choose how to compare.")
	}
	if e.Item == "behavior" {
		return e.parseBehavior()
	}
	if len(e.Parameters) > 0 {
		return Condition{}, errParametersWithoutEvent
	}
	c := Condition{Item: e.Item, Comparison: e.Comparison}
	if c.Item == "user_property" {
		c.PropertyName = strings.TrimSpace(e.PropertyName)
		if c.PropertyName == "" {
			return Condition{}, errors.New("Choose a user property.")
		}
	}
	var err error
	switch c.Comparison {
	case "in", "not_in":
		c.IncludesNoValue = e.IncludesNoValue
		c.StringValues, err = parseList(c.Item, e.Value)
		if err == nil && len(c.StringValues) == 0 && !c.IncludesNoValue {
			err = errors.New("Enter the values, separated by commas, or check \"No value\".")
		}
	case "at_least", "at_most", "greater_than", "less_than":
		number, ok := parseNumber(e.Value)
		if !ok {
			err = errors.New("Enter a number.")
		}
		c.Number = &number
	case "days_at_least", "days_less_than":
		var ok bool
		if c.Days, ok = parseCount(e.Value); !ok {
			err = errors.New("Enter an integer of 1 or more as the days.")
		}
	case "from", "before":
		if c.Item == "app_version" {
			c.Version = strings.TrimSpace(e.Value)
			if _, ok := parseVersion(c.Version); !ok {
				err = errors.New("Enter an app version as numbers separated by dots, such as 3.2.0.")
			}
			break
		}
		at, parseErr := time.ParseInLocation(datetimeLayout, e.Value, location)
		if parseErr != nil {
			err = errors.New("Enter a date and time.")
		}
		c.Time = &at
	}
	if err != nil {
		return Condition{}, err
	}
	return c, nil
}

// parseBehavior returns the condition of e, a condition on behavior, or an error if a value is invalid.
func (e enteredCondition) parseBehavior() (Condition, error) {
	c := Condition{Item: e.Item, Comparison: e.Comparison, EventName: strings.TrimSpace(e.EventName), Path: strings.TrimSpace(e.Path)}
	if (c.EventName == "") == (c.Path == "") {
		return Condition{}, errors.New("Enter either an event name or a page view path, not both.")
	}
	if c.Path != "" {
		if !isPath(c.Path) {
			return Condition{}, errors.New("Enter a page view path that starts with /.")
		}
		if e.PathMatch != "exact" && e.PathMatch != "prefix" {
			return Condition{}, errors.New("Choose how to match the path.")
		}
		if len(e.Parameters) > 0 {
			return Condition{}, errParametersWithoutEvent
		}
		c.PathMatch = e.PathMatch
	}
	var ok bool
	// Every user meets "at least 0 times".
	leastTimes := 1
	if c.Comparison == "at_most" {
		leastTimes = 0
	}
	if c.Times, ok = parseInteger(e.Times, leastTimes); !ok {
		return Condition{}, fmt.Errorf("Enter an integer of %d or more as the count.", leastTimes)
	}
	if strings.TrimSpace(e.PastDays) != "" {
		if c.PastDays, ok = parseCount(e.PastDays); !ok || c.PastDays > 30 {
			return Condition{}, errors.New("Enter an integer from 1 to 30 as the past days, or leave it empty.")
		}
	}
	for _, p := range e.Parameters {
		pc, err := p.parse()
		if err != nil {
			return Condition{}, err
		}
		c.ParameterConditions = append(c.ParameterConditions, pc)
	}
	return c, nil
}

// parse returns the condition of e, or an error, whose text is for marketers, if a value is invalid.
func (e enteredParameter) parse() (ParameterCondition, error) {
	c := ParameterCondition{Name: strings.TrimSpace(e.Name), Comparison: e.Comparison}
	if c.Name == "" {
		return ParameterCondition{}, errors.New("Enter the name of each event parameter.")
	}
	if !slices.Contains(parameterComparisons, c.Comparison) {
		return ParameterCondition{}, fmt.Errorf("Choose how to compare the event parameter %s.", c.Name)
	}
	switch c.Comparison {
	case "in", "not_in":
		c.StringValues, c.IncludesNoValue = splitList(e.Value), e.IncludesNoValue
		if len(c.StringValues) == 0 && !c.IncludesNoValue {
			return ParameterCondition{}, fmt.Errorf("Enter the values of the event parameter %s, separated by commas, or check \"No value\".", c.Name)
		}
	case "at_least", "at_most", "greater_than", "less_than":
		number, ok := parseNumber(e.Value)
		if !ok {
			return ParameterCondition{}, fmt.Errorf("Enter a number for the event parameter %s.", c.Name)
		}
		c.Number = &number
	case "is":
		if e.Value != "true" && e.Value != "false" {
			return ParameterCondition{}, fmt.Errorf("Choose true or false for the event parameter %s.", c.Name)
		}
		c.Bool = new(e.Value == "true")
	}
	return c, nil
}

// parseList returns the non-empty values in s, which are separated by commas, in the letter case in which the values of item are compared.
func parseList(item, s string) ([]string, error) {
	switch item {
	case "language":
		languages := splitList(strings.ToLower(s))
		if slices.ContainsFunc(languages, func(l string) bool { return !languageTagPattern.MatchString(l) }) {
			return nil, errors.New("Enter language tags such as ja or en-US, separated by commas.")
		}
		return languages, nil
	case "country":
		countries := splitList(strings.ToUpper(s))
		if slices.ContainsFunc(countries, func(c string) bool { return !countryCodePattern.MatchString(c) }) {
			return nil, errors.New("Enter two-letter country codes such as JP, separated by commas.")
		}
		return countries, nil
	}
	return splitList(s), nil
}

// splitList returns the non-empty values in s, which are separated by commas.
func splitList(s string) []string {
	values := []string{}
	for v := range strings.SplitSeq(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			values = append(values, v)
		}
	}
	return values
}

// parseCount returns the integer s. ok is false if s is not an integer of 1 or more that fits in an integer column.
func parseCount(s string) (n int, ok bool) {
	return parseInteger(s, 1)
}

// parseInteger returns the integer s. ok is false if s is not an integer of least or more that fits in an integer column.
func parseInteger(s string, least int) (n int, ok bool) {
	n64, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
	return int(n64), err == nil && int(n64) >= least
}

// parseNumber returns the number s. ok is false if s is not a finite number.
func parseNumber(s string) (n float64, ok bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return n, err == nil && !math.IsInf(n, 0) && !math.IsNaN(n)
}

// checkRanges returns an error, whose text is for marketers, if no first-use time or no app version meets all of conditions.
func checkRanges(conditions []Condition) error {
	for i, c := range conditions {
		for _, d := range conditions[i+1:] {
			if c.Item != d.Item {
				continue
			}
			// The order of the two rows does not matter.
			lower, upper := c, d
			if c.Comparison == "before" || c.Comparison == "days_less_than" {
				lower, upper = d, c
			}
			switch {
			case c.Item == "first_use" && lower.Comparison == "from" && upper.Comparison == "before" && !upper.Time.After(*lower.Time),
				c.Item == "first_use" && lower.Comparison == "days_at_least" && upper.Comparison == "days_less_than" && upper.Days <= lower.Days:
				return errors.New("No first-use time meets all the conditions on it in the same place.")
			case c.Item == "app_version" && lower.Comparison == "from" && upper.Comparison == "before":
				from, _ := parseVersion(lower.Version)
				before, _ := parseVersion(upper.Version)
				if before.compare(from) <= 0 {
					return errors.New("No app version meets all the conditions on it in the same place.")
				}
			}
		}
	}
	return nil
}
