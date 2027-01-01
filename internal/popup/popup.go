// Package popup registers popups, serves their images, and decides which popups to show for each page view.
package popup

import (
	"cmp"
	"net/url"
	"regexp"
	"slices"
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

// priorityName returns the Name of the priority whose Value is value.
func priorityName(value int) string {
	return priorities[slices.IndexFunc(priorities, func(l priority) bool { return l.Value == value })].Name
}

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
	// ButtonColor is # followed by 6 hexadecimal digits. It is empty if the button has the color of the template.
	ButtonColor string `db:"button_color"`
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
	// TreatmentPercent is the percentage, from 1 to 50, of the users who match the delivery conditions that are assigned to the treatment group.
	// The control group has the same percentage. It is 0 if the popup is delivered to every user, without a comparison.
	TreatmentPercent int `db:"treatment_percent"`
	// ReservedValues are the values of userValue whose users take part in the comparison. insertPopup and updatePopup set them.
	ReservedValues []int16 `db:"reserved_values"`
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

// enteredPopup is a popup as the form holds it, with the inputs for numbers and times as the strings that the marketer entered.
type enteredPopup struct {
	Headline string `json:"headline"`
	Body     string `json:"body"`
	// ImageHash is the hash of an uploaded image. It is empty if there is none.
	ImageHash     string `json:"image_hash"`
	ImageURL      string `json:"image_url"`
	ButtonLabel   string `json:"button_label"`
	ButtonURL     string `json:"button_url"`
	ButtonColor   string `json:"button_color"`
	Path          string `json:"path"`
	PathMatch     string `json:"path_match"`
	IOSScreen     string `json:"ios_screen"`
	AndroidScreen string `json:"android_screen"`
	StartsAt      string `json:"starts_at"`
	EndsAt        string `json:"ends_at"`
	// ShowsAgain is whether to show the popup again to the same user RedisplayDays days after the last display.
	ShowsAgain    bool   `json:"shows_again"`
	RedisplayDays string `json:"redisplay_days"`
	// Priority is the Name of one of priorities.
	Priority string          `json:"priority"`
	Audience enteredAudience `json:"audience"`
	// Compares is whether to compare the effect of the popup, with TreatmentPercent of the users in the treatment group.
	Compares             bool   `json:"compares"`
	TreatmentPercent     string `json:"treatment_percent"`
	ConversionEventName  string `json:"conversion_event_name"`
	ConversionWindowDays string `json:"conversion_window_days"`
}

// newEnteredPopup returns p as the form holds it, with times in location.
func newEnteredPopup(p Popup, location *time.Location) enteredPopup {
	return enteredPopup{
		Headline:             p.Headline,
		Body:                 p.Body,
		ImageHash:            p.ImageHash,
		ImageURL:             p.ImageURL,
		ButtonLabel:          p.ButtonLabel,
		ButtonURL:            p.ButtonURL,
		ButtonColor:          p.ButtonColor,
		Path:                 p.Path,
		PathMatch:            cmp.Or(p.PathMatch, "exact"),
		IOSScreen:            p.IOSScreen,
		AndroidScreen:        p.AndroidScreen,
		StartsAt:             formatTime(p.StartsAt, location),
		EndsAt:               formatTime(p.EndsAt, location),
		ShowsAgain:           p.RedisplayDays > 0,
		RedisplayDays:        formatCount(p.RedisplayDays),
		Priority:             priorityName(p.Priority),
		Audience:             newEnteredAudience(p.Audience, location),
		Compares:             p.TreatmentPercent > 0,
		TreatmentPercent:     formatCount(p.TreatmentPercent),
		ConversionEventName:  p.ConversionEventName,
		ConversionWindowDays: formatCount(p.ConversionWindowDays),
	}
}

// formatTime formats t in location as the form holds it. The times of a popup that is not registered yet are zero, and empty in the form.
func formatTime(t time.Time, location *time.Location) string {
	if t.IsZero() {
		return ""
	}
	return t.In(location).Format(datetimeLayout)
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

// datetimeLayout is the format of the value of an input element with type="datetime-local".
const datetimeLayout = "2006-01-02T15:04"

// imageHashPattern matches a hexadecimal SHA-256.
var imageHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// colorPattern matches the value of an input element with type="color".
var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// parse returns the popup of e, interpreting times in location.
// If a value is invalid, it returns a formError.
func (e enteredPopup) parse(location *time.Location) (Popup, error) {
	p := Popup{
		Headline:      strings.TrimSpace(e.Headline),
		Body:          strings.TrimSpace(e.Body),
		ImageHash:     e.ImageHash,
		ImageURL:      strings.TrimSpace(e.ImageURL),
		ButtonLabel:   strings.TrimSpace(e.ButtonLabel),
		ButtonURL:     strings.TrimSpace(e.ButtonURL),
		ButtonColor:   e.ButtonColor,
		Path:          strings.TrimSpace(e.Path),
		IOSScreen:     strings.TrimSpace(e.IOSScreen),
		AndroidScreen: strings.TrimSpace(e.AndroidScreen),
	}
	if p.Headline == "" {
		return Popup{}, &formError{field: "headline", message: "Enter a headline."}
	}
	if p.ImageHash != "" && !imageHashPattern.MatchString(p.ImageHash) {
		return Popup{}, &formError{field: "image", message: "Choose the image again."}
	}
	if p.ImageHash != "" && p.ImageURL != "" {
		return Popup{}, &formError{field: "image", message: "Specify the image with either a file or a URL, not both."}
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
	if p.ButtonColor != "" && !colorPattern.MatchString(p.ButtonColor) {
		return Popup{}, &formError{field: "button_color", message: "Choose the button color again."}
	}
	if p.Path == "" && p.IOSScreen == "" && p.AndroidScreen == "" {
		return Popup{}, &formError{field: "path", message: "Enter a target page path, or the screen name in an app."}
	}
	if p.Path != "" {
		if !isPath(p.Path) {
			return Popup{}, &formError{field: "path", message: "Enter a target page path that starts with /."}
		}
		if e.PathMatch != "exact" && e.PathMatch != "prefix" {
			return Popup{}, &formError{field: "path_match", message: "Choose how to match the path."}
		}
		p.PathMatch = e.PathMatch
	}
	var err error
	if p.StartsAt, err = time.ParseInLocation(datetimeLayout, e.StartsAt, location); err != nil {
		return Popup{}, &formError{field: "starts_at", message: "Enter the start of the delivery period."}
	}
	if p.EndsAt, err = time.ParseInLocation(datetimeLayout, e.EndsAt, location); err != nil {
		return Popup{}, &formError{field: "ends_at", message: "Enter the end of the delivery period."}
	}
	if !p.EndsAt.After(p.StartsAt) {
		return Popup{}, &formError{field: "ends_at", message: "The end of the delivery period must be after its start."}
	}
	var ok bool
	if e.ShowsAgain {
		if p.RedisplayDays, ok = parseCount(e.RedisplayDays); !ok || p.RedisplayDays > 365 {
			return Popup{}, &formError{field: "redisplay_days", message: "Enter an integer from 1 to 365 as the days before showing the popup again."}
		}
	}
	level := slices.IndexFunc(priorities, func(l priority) bool { return l.Name == e.Priority })
	if level < 0 {
		return Popup{}, &formError{field: "priority", message: "Choose high, medium or low as the priority."}
	}
	p.Priority = priorities[level].Value
	if p.Audience, err = e.Audience.parse(location); err != nil {
		return Popup{}, err
	}
	if e.Compares {
		if p.TreatmentPercent, ok = parseCount(e.TreatmentPercent); !ok || p.TreatmentPercent > 50 {
			return Popup{}, &formError{field: "treatment_percent", message: "Enter an integer from 1 to 50 as the percentage of the treatment group."}
		}
		// A shorter period can judge the popup by the users of some days of the week only.
		if p.EndsAt.Sub(p.StartsAt) < 7*24*time.Hour {
			return Popup{}, &formError{field: "ends_at", message: "Comparing the effect needs a delivery period of 7 days or longer, so that it covers every day of the week."}
		}
	}
	p.ConversionEventName = strings.TrimSpace(e.ConversionEventName)
	if p.ConversionEventName == "" {
		if strings.TrimSpace(e.ConversionWindowDays) != "" {
			return Popup{}, &formError{field: "conversion_event_name", message: "Enter the conversion event, or leave the conversion window empty."}
		}
		return p, nil
	}
	if p.ConversionWindowDays, ok = parseCount(e.ConversionWindowDays); !ok || p.ConversionWindowDays > 30 {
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
