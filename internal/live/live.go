// Package live aggregates in memory, from the events of the past 30 minutes, the numbers shown in the live view.
package live

import (
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/0muji4/madeleine/internal/collect"
)

// windowMinutes is the number of minutes over which active users and events are counted.
const windowMinutes = 30

const window = windowMinutes * time.Minute

// Aggregation is an aggregation of the events of the past 30 minutes. It is safe for use by multiple goroutines.
type Aggregation struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	events   map[eventKey]*minuteCounts
}

// eventKey identifies the events that are counted together.
type eventKey struct {
	name string
	// popupID is empty unless the event is a display, click or close of a popup.
	popupID string
}

// popupEventNames are the names of the events for displaying, clicking and closing a popup.
var popupEventNames = []string{"popup_impression", "popup_click", "popup_close"}

type visitor struct {
	lastAt  time.Time
	minutes minuteCounts
	page    string
	pageAt  time.Time
}

// minuteCounts holds the number of events in each of the last 30 minutes. A minute is a Unix-time minute, and the count of minute m is at index m % windowMinutes.
type minuteCounts struct {
	minutes [windowMinutes]int64
	counts  [windowMinutes]int
}

// Snapshot holds the numbers of the live view at a point in time.
type Snapshot struct {
	// ActiveUsers is the number of visitors with events in the past 30 minutes.
	ActiveUsers int
	// FirstMinute is the start of the first minute that UsersPerMinute counts.
	FirstMinute time.Time
	// UsersPerMinute[i] is the number of visitors with events in the minute starting i minutes after FirstMinute.
	UsersPerMinute [windowMinutes]int
	// Pages holds, for each page path, the number of visitors whose last page view in the past 30 minutes was on that page.
	Pages map[string]int
	// Events holds, for each event name, the number of events since FirstMinute.
	Events map[string]int
	// Popups holds, for each popup ID, the numbers of events of the popup since FirstMinute.
	Popups map[string]PopupCounts
}

// PopupCounts holds how many times a popup was displayed, clicked and closed.
type PopupCounts struct {
	Displays int `json:"displays"`
	Clicks   int `json:"clicks"`
	Closes   int `json:"closes"`
}

// NewAggregation returns an empty aggregation.
func NewAggregation() *Aggregation {
	return &Aggregation{visitors: map[string]*visitor{}, events: map[eventKey]*minuteCounts{}}
}

// Add adds events to the aggregation.
func (a *Aggregation) Add(events []collect.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, e := range events {
		a.add(e)
	}
}

func (a *Aggregation) add(e collect.Event) {
	v := a.visitors[e.VisitorID]
	if v == nil {
		v = &visitor{}
		a.visitors[e.VisitorID] = v
	}
	v.add(e)
	key := eventKey{name: e.Name, popupID: popupID(e)}
	c := a.events[key]
	if c == nil {
		c = &minuteCounts{}
		a.events[key] = c
	}
	c.add(minuteOf(e.OccurredAt))
}

// popupID returns the ID of the popup that e displayed, clicked or closed, or an empty string for other events.
func popupID(e collect.Event) string {
	if !slices.Contains(popupEventNames, e.Name) {
		return ""
	}
	id, _ := e.Params["popup_id"].(string)
	return id
}

func (v *visitor) add(e collect.Event) {
	if e.OccurredAt.After(v.lastAt) {
		v.lastAt = e.OccurredAt
	}
	v.minutes.add(minuteOf(e.OccurredAt))
	// An old page view that arrived late does not replace the current page.
	if e.Name == "page_view" && e.OccurredAt.After(v.pageAt) {
		if u, err := url.Parse(e.URL); err == nil {
			v.page, v.pageAt = u.Path, e.OccurredAt
		}
	}
}

// add counts one event of minute m. If the count at the index belongs to a minute newer than m, m is more than 30 minutes ago and is not counted.
func (c *minuteCounts) add(m int64) {
	i := m % windowMinutes
	switch {
	case c.minutes[i] < m:
		c.minutes[i], c.counts[i] = m, 1
	case c.minutes[i] == m:
		c.counts[i]++
	}
}

// count returns the number of events in minute m.
func (c *minuteCounts) count(m int64) int {
	if i := m % windowMinutes; c.minutes[i] == m {
		return c.counts[i]
	}
	return 0
}

// Snapshot returns the numbers of the live view at now.
func (a *Aggregation) Snapshot(now time.Time) Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	first := minuteOf(now) - windowMinutes + 1
	s := Snapshot{FirstMinute: time.Unix(first*60, 0).In(now.Location()), Pages: map[string]int{}, Events: map[string]int{}, Popups: map[string]PopupCounts{}}
	from := now.Add(-window)
	for _, v := range a.visitors {
		if !v.lastAt.After(from) {
			continue
		}
		s.ActiveUsers++
		// Count only the page views of the past 30 minutes, so that the numbers match those of the aggregation rebuilt at startup.
		if v.pageAt.After(from) {
			s.Pages[v.page]++
		}
		for i := range s.UsersPerMinute {
			if v.minutes.count(first+int64(i)) > 0 {
				s.UsersPerMinute[i]++
			}
		}
	}
	for key, c := range a.events {
		var n int
		for i := range int64(windowMinutes) {
			n += c.count(first + i)
		}
		if n == 0 {
			continue
		}
		s.Events[key.name] += n
		if key.popupID != "" {
			counts := s.Popups[key.popupID]
			counts.add(key.name, n)
			s.Popups[key.popupID] = counts
		}
	}
	return s
}

// add adds n popup events named name.
func (c *PopupCounts) add(name string, n int) {
	switch name {
	case "popup_impression":
		c.Displays += n
	case "popup_click":
		c.Clicks += n
	case "popup_close":
		c.Closes += n
	}
}

// Expire removes from the aggregation the visitors and event counts with no events in the 30 minutes before now.
func (a *Aggregation) Expire(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	from := now.Add(-window)
	for id, v := range a.visitors {
		if !v.lastAt.After(from) {
			delete(a.visitors, id)
		}
	}
	first := minuteOf(now) - windowMinutes + 1
	for key, c := range a.events {
		if slices.Max(c.minutes[:]) < first {
			delete(a.events, key)
		}
	}
}

func minuteOf(t time.Time) int64 {
	return t.Unix() / 60
}
