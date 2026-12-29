package popup

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// choice is an option of a select element.
type choice struct {
	Value, Name string
}

// item is what a condition is about, with the comparisons to choose from. The first one is chosen in a new row.
type item struct {
	Value, Name string
	Comparisons []choice
}

var (
	listComparisons   = []choice{{"in", "Is one of"}, {"not_in", "Is none of"}}
	numberComparisons = []choice{{"at_least", "At least"}, {"at_most", "At most"}, {"greater_than", "Greater than"}, {"less_than", "Less than"}}
	dayComparisons    = []choice{{"days_at_least", "N days or more since"}, {"days_less_than", "Less than N days since"}}
	noValue           = choice{"no_value", "Has no value"}
)

// items lists the items of conditions in the order of the select element.
var items = []item{
	{Value: "behavior", Name: "Number of events", Comparisons: []choice{{"at_least", "At least"}, {"less_than", "Fewer than"}}},
	{Value: "first_use", Name: "First-use time", Comparisons: slices.Concat([]choice{{"from", "At or after"}, {"before", "Before"}}, dayComparisons)},
	{Value: "language", Name: "Language", Comparisons: listComparisons},
	{Value: "country", Name: "Country", Comparisons: listComparisons},
	{Value: "app_version", Name: "App version", Comparisons: []choice{{"from", "At or above"}, {"before", "Before"}, noValue}},
	{Value: "user_property", Name: "User property", Comparisons: slices.Concat(listComparisons, numberComparisons, dayComparisons, []choice{noValue})},
}

// parameterComparisons are the comparisons of event parameter conditions.
var parameterComparisons = slices.Concat(listComparisons, numberComparisons, []choice{{"is", "Is true or false"}, noValue})

// findItem returns the item whose Value is value. It returns false if there is none.
func findItem(value string) (item, bool) {
	i := slices.IndexFunc(items, func(it item) bool { return it.Value == value })
	if i < 0 {
		return item{}, false
	}
	return items[i], true
}

// offers reports whether value is the Value of one of choices.
func offers(choices []choice, value string) bool {
	return slices.ContainsFunc(choices, func(c choice) bool { return c.Value == value })
}

// place returns the conditions of the place number: 0 for the shared conditions, and 1 or more for a group.
// A number that the form does not have is the shared conditions.
func (a *Audience) place(number int) *[]Condition {
	if number < 1 || number > len(a.Groups) {
		return &a.Shared
	}
	return &a.Groups[number-1]
}

// audienceInForm returns the audience in the form, including its empty rows and empty groups. It does not validate the values.
// The form has one group field per group, and numbers the rows of all places from 1, as in condition.1.item.
func audienceInForm(form url.Values, location *time.Location) Audience {
	parameters := parameterConditionsInForm(form)
	a := Audience{Groups: make([][]Condition, len(form["group"]))}
	for row := 1; form.Has(conditionField(row, "item")); row++ {
		c := conditionInForm(form, row, location)
		c.ParameterConditions = parameters[row]
		number, _ := strconv.Atoi(form.Get(conditionField(row, "place")))
		place := a.place(number)
		*place = append(*place, c)
	}
	return a
}

// conditionField returns the name of the field name in the condition row row.
func conditionField(row int, name string) string {
	return fmt.Sprintf("condition.%d.%s", row, name)
}

// parameterField returns the name of the field name in the event parameter condition row row.
func parameterField(row int, name string) string {
	return fmt.Sprintf("parameter.%d.%s", row, name)
}

// conditionInForm returns the condition in the row row of the form.
// It marks a value that cannot be parsed, and a value in the input that the comparison does not use, so that the row is not empty and Condition.check rejects it.
func conditionInForm(form url.Values, row int, location *time.Location) Condition {
	field := func(name string) string { return strings.TrimSpace(form.Get(conditionField(row, name))) }
	c := Condition{Item: field("item"), Comparison: field("comparison")}
	if c.Item == "behavior" {
		c.EventName, c.Path = field("event_name"), field("path")
		c.Times, c.PastDays = parseCount(field("times")), parseCount(field("past_days"))
		// Browsers send the match also for a row with an event name.
		if c.Path != "" {
			c.PathMatch = field("path_match")
		}
		return c
	}
	c.PropertyName = field("property_name")
	value := field("value")
	switch c.Comparison {
	case "in", "not_in":
		c.StringValues, c.IncludesNoValue = splitList(value), form.Has(conditionField(row, "no_value"))
		for i, v := range c.StringValues {
			switch c.Item {
			case "language":
				c.StringValues[i] = strings.ToLower(v)
			case "country":
				c.StringValues[i] = strings.ToUpper(v)
			}
		}
	case "at_least", "at_most", "greater_than", "less_than":
		c.Number = parseNumber(value)
	case "days_at_least", "days_less_than":
		c.Days = parseCount(value)
		if value == "" && field("time") != "" {
			c.Days = -1
		}
	case "from", "before":
		if c.Item == "app_version" {
			c.Version = value
		} else if at := field("time"); at != "" || value != "" {
			t, _ := time.ParseInLocation(datetimeLayout, at, location)
			c.Time = &t
		}
	}
	return c
}

// parameterConditionsInForm returns the non-empty event parameter condition rows of the form, by the number of the condition row they belong to.
// It marks a value that cannot be parsed, so that ParameterCondition.check rejects it.
func parameterConditionsInForm(form url.Values) map[int][]ParameterCondition {
	conditions := map[int][]ParameterCondition{}
	for row := 1; form.Has(parameterField(row, "name")); row++ {
		field := func(name string) string { return strings.TrimSpace(form.Get(parameterField(row, name))) }
		value := field("value")
		c := ParameterCondition{Name: field("name"), Comparison: field("comparison")}
		if c.Name == "" && value == "" && !form.Has(parameterField(row, "no_value")) {
			continue
		}
		switch c.Comparison {
		case "in", "not_in":
			c.StringValues, c.IncludesNoValue = splitList(value), form.Has(parameterField(row, "no_value"))
		case "at_least", "at_most", "greater_than", "less_than":
			c.Number = parseNumber(value)
		case "is":
			if value == "true" || value == "false" {
				b := value == "true"
				c.Bool = &b
			}
		}
		condition, _ := strconv.Atoi(field("condition"))
		conditions[condition] = append(conditions[condition], c)
	}
	return conditions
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

// parseCount returns the integer s, 0 if s is empty, and -1 if s is not an integer of 1 or more that fits in an integer column.
func parseCount(s string) int {
	if s == "" {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil || n < 1 {
		return -1
	}
	return int(n)
}

// parseNumber returns the number s, nil if s is empty, and NaN if s is not a finite number.
func parseNumber(s string) *float64 {
	if s == "" {
		return nil
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(n, 0) {
		n = math.NaN()
	}
	return &n
}

// pressAudienceButton changes a in the way of the button for the audience that sent the form. It returns false if another button sent the form.
func pressAudienceButton(form url.Values, a *Audience) bool {
	switch {
	case form.Has("add_condition"):
		number := form.Get("add_condition")
		added, ok := findItem(form.Get("new_item." + number))
		if !ok {
			return true
		}
		n, _ := strconv.Atoi(number)
		place := a.place(n)
		*place = append(*place, Condition{Item: added.Value, Comparison: added.Comparisons[0].Value})
	case form.Has("remove_condition"):
		row, _ := strconv.Atoi(form.Get("remove_condition"))
		a.remove(row)
	case form.Has("add_group"):
		a.Groups = append(a.Groups, nil)
	case form.Has("update_description"):
	default:
		return false
	}
	return true
}

// remove removes the row whose number is row, counted from 1 over all places.
func (a *Audience) remove(row int) {
	for number := range len(a.Groups) + 1 {
		place := a.place(number)
		if row >= 1 && row <= len(*place) {
			*place = slices.Delete(*place, row-1, row)
			return
		}
		row -= len(*place)
	}
}

// entered returns a without its empty rows and empty groups, or a formError with the number of the row if a row cannot be registered.
func (a Audience) entered() (Audience, error) {
	var entered Audience
	row := 0
	for number := range len(a.Groups) + 1 {
		var conditions []Condition
		for _, c := range *a.place(number) {
			row++
			if c.empty() {
				continue
			}
			if err := c.check(); err != nil {
				return Audience{}, &formError{field: fmt.Sprintf("condition.%d", row), message: fmt.Sprintf("Condition %d: %v", row, err)}
			}
			conditions = append(conditions, c)
		}
		if err := checkRanges(conditions); err != nil {
			return Audience{}, &formError{field: "audience", message: err.Error()}
		}
		if number == 0 {
			entered.Shared = conditions
		} else if conditions != nil {
			entered.Groups = append(entered.Groups, conditions)
		}
	}
	return entered, nil
}

// empty reports whether the marketer entered nothing in the row of c. "Has no value" needs no other input, so its row is never empty.
func (c Condition) empty() bool {
	return c.Comparison != "no_value" && !c.IncludesNoValue &&
		c.EventName == "" && c.Path == "" && c.Times == 0 && c.PastDays == 0 && c.ParameterConditions == nil &&
		c.PropertyName == "" && len(c.StringValues) == 0 && c.Number == nil && c.Time == nil && c.Days == 0 && c.Version == ""
}

// countryCodePattern matches an uppercase two-letter country code of ISO 3166-1.
var countryCodePattern = regexp.MustCompile(`^[A-Z]{2}$`)

// languageTagPattern matches a language tag in which letters and digits are joined by hyphens.
var languageTagPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var errParametersWithoutEvent = errors.New("event parameter conditions apply only to a condition with an event name.")

// check returns an error, whose text is for marketers, if c cannot be registered.
func (c Condition) check() error {
	it, ok := findItem(c.Item)
	if !ok || !offers(it.Comparisons, c.Comparison) {
		return errors.New("choose how to compare.")
	}
	if c.Item == "behavior" {
		return c.checkBehavior()
	}
	if c.ParameterConditions != nil {
		return errParametersWithoutEvent
	}
	if c.Item == "user_property" && c.PropertyName == "" {
		return errors.New("choose a user property.")
	}
	switch c.Comparison {
	case "in", "not_in":
		if len(c.StringValues) == 0 && !c.IncludesNoValue {
			return errors.New("enter the values, separated by commas, or check \"No value\".")
		}
		if c.Item == "language" && slices.ContainsFunc(c.StringValues, func(v string) bool { return !languageTagPattern.MatchString(v) }) {
			return errors.New("enter language tags such as ja or en-US, separated by commas.")
		}
		if c.Item == "country" && slices.ContainsFunc(c.StringValues, func(v string) bool { return !countryCodePattern.MatchString(v) }) {
			return errors.New("enter two-letter country codes such as JP, separated by commas.")
		}
	case "at_least", "at_most", "greater_than", "less_than":
		return checkNumber(c.Number)
	case "days_at_least", "days_less_than":
		if c.Days < 1 {
			return errors.New("enter an integer of 1 or more as the days.")
		}
	case "from", "before":
		if c.Item == "app_version" {
			if _, ok := parseVersion(c.Version); !ok {
				return errors.New("enter an app version as numbers separated by dots, such as 3.2.0.")
			}
		} else if c.Time == nil || c.Time.IsZero() {
			return errors.New("enter a date and time.")
		}
	}
	return nil
}

// checkBehavior returns an error if c, a condition on behavior, cannot be registered.
func (c Condition) checkBehavior() error {
	if (c.EventName == "") == (c.Path == "") {
		return errors.New("enter either an event name or a page view path, not both.")
	}
	if c.Path != "" && !isPath(c.Path) {
		return errors.New("enter a page view path that starts with /.")
	}
	if c.Path != "" && c.PathMatch != "exact" && c.PathMatch != "prefix" {
		return errors.New("choose how to match the path.")
	}
	if c.Times < 1 {
		return errors.New("enter an integer of 1 or more as the count.")
	}
	if c.PastDays < 0 || c.PastDays > 30 {
		return errors.New("enter an integer from 1 to 30 as the past days, or leave it empty.")
	}
	if c.Path != "" && c.ParameterConditions != nil {
		return errParametersWithoutEvent
	}
	for _, pc := range c.ParameterConditions {
		if err := pc.check(); err != nil {
			return err
		}
	}
	return nil
}

// check returns an error, whose text is for marketers, if c cannot be registered.
func (c ParameterCondition) check() error {
	if c.Name == "" {
		return errors.New("enter the name of each event parameter.")
	}
	if !offers(parameterComparisons, c.Comparison) {
		return fmt.Errorf("choose how to compare the event parameter %s.", c.Name)
	}
	switch c.Comparison {
	case "in", "not_in":
		if len(c.StringValues) == 0 && !c.IncludesNoValue {
			return fmt.Errorf("enter the values of the event parameter %s, separated by commas, or check \"No value\".", c.Name)
		}
	case "at_least", "at_most", "greater_than", "less_than":
		if err := checkNumber(c.Number); err != nil {
			return fmt.Errorf("enter a number for the event parameter %s.", c.Name)
		}
	case "is":
		if c.Bool == nil {
			return fmt.Errorf("enter true or false for the event parameter %s.", c.Name)
		}
	}
	return nil
}

// checkNumber returns an error if number is not entered or is not a number.
func checkNumber(number *float64) error {
	if number == nil || math.IsNaN(*number) {
		return errors.New("enter a number.")
	}
	return nil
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
