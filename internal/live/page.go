package live

import (
	"cmp"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
)

// chartHeight is the height in pixels of the bar chart of active users per minute.
const chartHeight = 100

// barWidth is the width in pixels of one minute in the bar chart.
const barWidth = 20

// minuteLayout is the format of the minutes shown on the page.
const minuteLayout = "15:04"

var pageTemplate = template.Must(template.New("live").Parse(`<!DOCTYPE html>
<html lang="ja">
<meta charset="utf-8">
<meta http-equiv="refresh" content="5">
<title>ライブビュー</title>
<h1>ライブビュー</h1>
<p>{{.At}} 時点。5 秒ごとに更新する。</p>
<h2>アクティブユーザー数</h2>
<p id="active-users">過去 30 分間に {{.ActiveUsers}} 人</p>
<svg width="{{.ChartWidth}}" height="{{.ChartHeight}}" role="img" aria-label="1 分ごとのアクティブユーザー数">
{{range .Bars}}<rect x="{{.X}}" y="{{.Y}}" width="{{.Width}}" height="{{.Height}}" fill="#2a73d4"><title>{{.Label}}</title></rect>
{{end}}</svg>
<p>{{.FirstMinute}} から {{.LastMinute}} までの 1 分ごと</p>
<h2>今いるページ別のアクティブユーザー数</h2>
<table id="pages">
<tr><th>パス</th><th>人数</th></tr>
{{range .Pages}}<tr><td>{{.Name}}</td><td>{{.Count}}</td></tr>
{{end}}</table>
<h2>イベント名別のイベント数（過去 30 分間）</h2>
<table id="events">
<tr><th>イベント名</th><th>件数</th></tr>
{{range .Events}}<tr><td>{{.Name}}</td><td>{{.Count}}</td></tr>
{{end}}</table>
`))

type pageData struct {
	At                      string
	ActiveUsers             int
	ChartWidth, ChartHeight int
	Bars                    []bar
	FirstMinute, LastMinute string
	Pages, Events           []count
}

type bar struct {
	X, Y, Width, Height int
	Label               string
}

type count struct {
	Name  string
	Count int
}

// Pages serves the page that shows the numbers of active users and events in the past 30 minutes.
type Pages struct {
	aggregation *Aggregation
	location    *time.Location
}

// NewPages returns the page that shows the numbers of aggregation. It shows times in location.
func NewPages(aggregation *Aggregation, location *time.Location) *Pages {
	return &Pages{aggregation: aggregation, location: location}
}

// Show returns the live view page.
func (p *Pages) Show(w http.ResponseWriter, r *http.Request) {
	now := time.Now().In(p.location)
	if err := writePage(w, p.aggregation.Snapshot(now), now); err != nil {
		log.Printf("live: rendering the live view: %v", err)
	}
}

// writePage writes to w the page that shows the numbers s at now.
func writePage(w io.Writer, s Snapshot, now time.Time) error {
	data := pageData{
		At:          now.Format(time.TimeOnly),
		ActiveUsers: s.ActiveUsers,
		ChartWidth:  windowMinutes * barWidth,
		ChartHeight: chartHeight,
		FirstMinute: s.FirstMinute.Format(minuteLayout),
		LastMinute:  s.FirstMinute.Add((windowMinutes - 1) * time.Minute).Format(minuteLayout),
		Pages:       sortedCounts(s.Pages),
		Events:      sortedCounts(s.Events),
	}
	highest := max(slices.Max(s.UsersPerMinute[:]), 1)
	for i, users := range s.UsersPerMinute {
		if users == 0 {
			continue
		}
		minute := s.FirstMinute.Add(time.Duration(i) * time.Minute)
		height := users * chartHeight / highest
		data.Bars = append(data.Bars, bar{
			X:      i * barWidth,
			Y:      chartHeight - height,
			Width:  barWidth - 2,
			Height: height,
			Label:  fmt.Sprintf("%s %d 人", minute.Format(minuteLayout), users),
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
