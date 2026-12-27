package live

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/net/html"
)

// shownPage is what a marketer reads on the live view page.
type shownPage struct {
	Refresh       string
	ActiveUsers   string
	Bars          []shownBar
	Pages, Events [][]string
	Popups        [][]string
}

// shownBar is the label and the height in pixels of the bar for one minute.
type shownBar struct {
	Label, Height string
}

func TestWritePageShowsTheSnapshot(t *testing.T) {
	tests := []struct {
		name      string
		snapshot  Snapshot
		headlines map[string]string
		want      shownPage
	}{
		{
			name:     "four visitors",
			snapshot: exampleSnapshot,
			want: shownPage{
				Refresh:     "5",
				ActiveUsers: "3 users in the past 30 minutes",
				Bars: []shownBar{
					{"10:02: 1 user", "100"}, {"10:03: 1 user", "100"}, {"10:05: 1 user", "100"}, {"10:20: 1 user", "100"},
					{"10:21: 1 user", "100"}, {"10:28: 1 user", "100"}, {"10:29: 1 user", "100"},
				},
				Pages:  [][]string{{"/items/456", "2"}, {"/cart", "1"}},
				Events: [][]string{{"page_view", "5"}, {"add_to_cart", "2"}},
			},
		},
		{
			name: "bars of different heights and pages of the same count",
			snapshot: Snapshot{
				ActiveUsers:    5,
				FirstMinute:    time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				UsersPerMinute: [windowMinutes]int{0: 4, 29: 1},
				Pages:          map[string]int{"/": 3, "/items/123": 1, "/cart": 1},
				Events:         map[string]int{"page_view": 6},
			},
			want: shownPage{
				Refresh:     "5",
				ActiveUsers: "5 users in the past 30 minutes",
				Bars:        []shownBar{{"10:01: 4 users", "100"}, {"10:30: 1 user", "25"}},
				Pages:       [][]string{{"/", "3"}, {"/cart", "1"}, {"/items/123", "1"}},
				Events:      [][]string{{"page_view", "6"}},
			},
		},
		{
			name: "popups with different and equal displays, and an ID that no popup has",
			snapshot: Snapshot{
				ActiveUsers: 5,
				FirstMinute: time.Date(2026, 12, 16, 10, 1, 0, 0, time.UTC),
				Events:      map[string]int{"popup_impression": 6, "popup_click": 2, "popup_close": 3},
				Popups: map[string]PopupCounts{
					saleID:                                 {Displays: 1, Clicks: 1},
					couponID:                               {Displays: 3, Clicks: 1, Closes: 2},
					"c61e8f05-2d9b-4a73-9f40-8b5d1e7a3c26": {Displays: 1, Closes: 1},
					"unknown":                              {Displays: 1},
				},
			},
			headlines: map[string]string{
				saleID:                                 "Year-end sale now on",
				couponID:                               "10% off your cart",
				"c61e8f05-2d9b-4a73-9f40-8b5d1e7a3c26": "Free shipping",
			},
			want: shownPage{
				Refresh:     "5",
				ActiveUsers: "5 users in the past 30 minutes",
				Events:      [][]string{{"popup_impression", "6"}, {"popup_close", "3"}, {"popup_click", "2"}},
				Popups: [][]string{
					{"10% off your cart", "3", "1", "2"},
					{"Free shipping", "1", "0", "1"},
					{"Year-end sale now on", "1", "1", "0"},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body bytes.Buffer

			if err := writePage(&body, tt.snapshot, tt.headlines, exampleNow); err != nil {
				t.Fatal(err)
			}

			if diff := cmp.Diff(tt.want, shown(t, &body)); diff != "" {
				t.Errorf("the page mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// shown extracts from the page in body what a marketer reads.
func shown(t *testing.T, body io.Reader) shownPage {
	t.Helper()
	doc, err := html.Parse(body)
	if err != nil {
		t.Fatalf("parsing the page: %v", err)
	}
	var page shownPage
	for n := range doc.Descendants() {
		switch {
		case n.Data == "meta" && attribute(n, "http-equiv") == "refresh":
			page.Refresh = attribute(n, "content")
		case attribute(n, "id") == "active-users":
			page.ActiveUsers = text(n)
		case n.Data == "rect":
			page.Bars = append(page.Bars, shownBar{Label: text(n), Height: attribute(n, "height")})
		case attribute(n, "id") == "pages":
			page.Pages = rows(n)
		case attribute(n, "id") == "events":
			page.Events = rows(n)
		case attribute(n, "id") == "popups":
			page.Popups = rows(n)
		}
	}
	return page
}

// rows returns the text of the cells of the rows of table n, excluding the header row.
func rows(n *html.Node) [][]string {
	var rows [][]string
	for tr := range n.Descendants() {
		if tr.Data != "tr" {
			continue
		}
		var cells []string
		for td := range tr.ChildNodes() {
			if td.Data == "td" {
				cells = append(cells, text(td))
			}
		}
		if cells != nil {
			rows = append(rows, cells)
		}
	}
	return rows
}

// text returns the concatenated text in n.
func text(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return b.String()
}

// attribute returns the value of the attribute key of element n, or an empty string if n has no such attribute.
func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
