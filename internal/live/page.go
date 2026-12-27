package live

import (
	"cmp"
	"fmt"
	"html/template"
	"io"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// chartHeight is the height in pixels of the bar chart of active users per minute.
const chartHeight = 100

// barWidth is the width in pixels of one minute in the bar chart.
const barWidth = 20

// minuteLayout is the format of the minutes shown on the page.
const minuteLayout = "15:04"

var pageTemplate = template.Must(template.New("live").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<meta http-equiv="refresh" content="5">
<title>Live view</title>
<h1>Live view</h1>
<p>As of {{.At}}. Updates every 5 seconds.</p>
<h2>Active users</h2>
<p id="active-users">{{.ActiveUsers}} {{if eq .ActiveUsers 1}}user{{else}}users{{end}} in the past 30 minutes</p>
<svg width="{{.ChartWidth}}" height="{{.ChartHeight}}" role="img" aria-label="Active users per minute">
{{range .Bars}}<rect x="{{.X}}" y="{{.Y}}" width="{{.Width}}" height="{{.Height}}" fill="#2a73d4"><title>{{.Label}}</title></rect>
{{end}}</svg>
<p>Per minute from {{.FirstMinute}} to {{.LastMinute}}</p>
<h2>Active users by current page</h2>
<table id="pages">
<tr><th>Path</th><th>Users</th></tr>
{{range .Pages}}<tr><td>{{.Name}}</td><td>{{.Count}}</td></tr>
{{end}}</table>
<h2>Events by name (past 30 minutes)</h2>
<table id="events">
<tr><th>Event name</th><th>Events</th></tr>
{{range .Events}}<tr><td>{{.Name}}</td><td>{{.Count}}</td></tr>
{{end}}</table>
<h2>Popups (past 30 minutes)</h2>
<table id="popups">
<tr><th>Headline</th><th>Displays</th><th>Clicks</th><th>Closes</th></tr>
{{range .Popups}}<tr><td><a href="/popups/{{.ID}}">{{.Headline}}</a></td><td>{{.Displays}}</td><td>{{.Clicks}}</td><td>{{.Closes}}</td></tr>
{{end}}</table>
`))

type pageData struct {
	At                      string
	ActiveUsers             int
	ChartWidth, ChartHeight int
	Bars                    []bar
	FirstMinute, LastMinute string
	Pages, Events           []count
	Popups                  []popupRow
}

type bar struct {
	X, Y, Width, Height int
	Label               string
}

type count struct {
	Name  string
	Count int
}

type popupRow struct {
	ID, Headline string
	PopupCounts
}

// Pages serves the page that shows the numbers of active users and events in the past 30 minutes.
type Pages struct {
	aggregation *Aggregation
	pool        *pgxpool.Pool
	location    *time.Location
}

// NewPages returns the page that shows the numbers of aggregation. It reads the headlines of popups from pool, and shows times in location.
func NewPages(aggregation *Aggregation, pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{aggregation: aggregation, pool: pool, location: location}
}

// Show returns the live view page.
func (p *Pages) Show(w http.ResponseWriter, r *http.Request) {
	now := time.Now().In(p.location)
	s := p.aggregation.Snapshot(now)
	headlines, err := listHeadlines(r.Context(), p.pool, slices.Collect(maps.Keys(s.Popups)))
	if err != nil {
		log.Printf("live: listing the headlines of popups: %v", err)
		http.Error(w, "reading the popups failed", http.StatusInternalServerError)
		return
	}
	if err := writePage(w, s, headlines, now); err != nil {
		log.Printf("live: rendering the live view: %v", err)
	}
}

// writePage writes to w the page that shows the numbers s at now. headlines holds the headline of each popup ID.
func writePage(w io.Writer, s Snapshot, headlines map[string]string, now time.Time) error {
	data := pageData{
		At:          now.Format(time.TimeOnly),
		ActiveUsers: s.ActiveUsers,
		ChartWidth:  windowMinutes * barWidth,
		ChartHeight: chartHeight,
		FirstMinute: s.FirstMinute.Format(minuteLayout),
		LastMinute:  s.FirstMinute.Add((windowMinutes - 1) * time.Minute).Format(minuteLayout),
		Pages:       sortedCounts(s.Pages),
		Events:      sortedCounts(s.Events),
		Popups:      popupRows(s.Popups, headlines),
	}
	highest := max(slices.Max(s.UsersPerMinute[:]), 1)
	for i, users := range s.UsersPerMinute {
		if users == 0 {
			continue
		}
		minute := s.FirstMinute.Add(time.Duration(i) * time.Minute)
		height := users * chartHeight / highest
		unit := "users"
		if users == 1 {
			unit = "user"
		}
		data.Bars = append(data.Bars, bar{
			X:      i * barWidth,
			Y:      chartHeight - height,
			Width:  barWidth - 2,
			Height: height,
			Label:  fmt.Sprintf("%s: %d %s", minute.Format(minuteLayout), users, unit),
		})
	}
	return pageTemplate.Execute(w, data)
}

// sortedCounts sorts counts in descending order of count, and by name for equal counts.
func sortedCounts(counts map[string]int) []count {
	var sorted []count
	for name, n := range counts {
		sorted = append(sorted, count{Name: name, Count: n})
	}
	slices.SortFunc(sorted, func(a, b count) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Name, b.Name))
	})
	return sorted
}

// popupRows returns the rows of the popups in headlines, in descending order of displays, and by headline and ID for equal displays.
func popupRows(popups map[string]PopupCounts, headlines map[string]string) []popupRow {
	var rows []popupRow
	for id, headline := range headlines {
		rows = append(rows, popupRow{ID: id, Headline: headline, PopupCounts: popups[id]})
	}
	slices.SortFunc(rows, func(a, b popupRow) int {
		return cmp.Or(cmp.Compare(b.Displays, a.Displays), strings.Compare(a.Headline, b.Headline), strings.Compare(a.ID, b.ID))
	})
	return rows
}
