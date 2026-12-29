// Package popup registers popups, serves their images, and decides which popups to show for each page view.
package popup

import (
	"net/url"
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
	Audience      Audience  `db:"audience"`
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
	if p.Audience, err = audienceInForm(form, location).entered(); err != nil {
		return Popup{}, err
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
