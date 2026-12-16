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

// shownPage は、担当者がライブビューのページで読む内容である。
type shownPage struct {
	Refresh       string
	ActiveUsers   string
	Bars          []shownBar
	Pages, Events [][]string
}

// shownBar は、1 分ごとの棒のラベルと高さ（ピクセル）である。
type shownBar struct {
	Label, Height string
}

func TestWritePageShowsTheSnapshot(t *testing.T) {
	tests := []struct {
		name     string
		snapshot Snapshot
		want     shownPage
	}{
		{
			name:     "four visitors",
			snapshot: exampleSnapshot,
			want: shownPage{
				Refresh:     "5",
				ActiveUsers: "過去 30 分間に 3 人",
				Bars: []shownBar{
					{"10:02 1 人", "100"}, {"10:03 1 人", "100"}, {"10:05 1 人", "100"}, {"10:20 1 人", "100"},
					{"10:21 1 人", "100"}, {"10:28 1 人", "100"}, {"10:29 1 人", "100"},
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
				ActiveUsers: "過去 30 分間に 5 人",
				Bars:        []shownBar{{"10:01 4 人", "100"}, {"10:30 1 人", "25"}},
				Pages:       [][]string{{"/", "3"}, {"/cart", "1"}, {"/items/123", "1"}},
				Events:      [][]string{{"page_view", "6"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body bytes.Buffer

			if err := writePage(&body, tt.snapshot, exampleNow); err != nil {
				t.Fatal(err)
			}

			if diff := cmp.Diff(tt.want, shown(t, &body)); diff != "" {
				t.Errorf("the page mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// shown は、body のページから、担当者が読む内容を取り出す。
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
		}
	}
	return page
}

// rows は、表 n の見出しを除く行のセルの文字列を返す。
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

// text は、n の中の文字列をつなげて返す。
func text(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return b.String()
}

// attribute は、要素 n の属性 key の値を返す。属性がなければ空の文字列を返す。
func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
