// Package live は、ライブビューに示す数値を、過去 30 分間に発生したイベントからメモリ上で集計する。
package live

import (
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/0muji4/madeleine/internal/collect"
)

// windowMinutes は、アクティブユーザーとイベントを数える期間の分の数である。
const windowMinutes = 30

const window = windowMinutes * time.Minute

// Aggregation は、過去 30 分間に発生したイベントの集計である。複数のゴルーチンから使える。
type Aggregation struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	names    map[string]*minuteCounts
}

type visitor struct {
	lastAt  time.Time
	minutes minuteCounts
	page    string
	pageAt  time.Time
}

// minuteCounts は、直近 30 分の 1 分ごとのイベント数である。分は Unix 時間の分で、分 m の数を添字 m % windowMinutes に置く。
type minuteCounts struct {
	minutes [windowMinutes]int64
	counts  [windowMinutes]int
}

// Snapshot は、ある時点のライブビューの数値である。
type Snapshot struct {
	// ActiveUsers は、過去 30 分間にイベントが発生したビジターの数である。
	ActiveUsers int
	// FirstMinute は、UsersPerMinute が数える最初の分の始まりである。
	FirstMinute time.Time
	// UsersPerMinute[i] は、FirstMinute の i 分後からの 1 分間にイベントが発生したビジターの数である。
	UsersPerMinute [windowMinutes]int
	// Pages は、過去 30 分間に最後のページビューが発生したビジターの数を、そのページのパスごとに持つ。
	Pages map[string]int
	// Events は、FirstMinute 以降に発生したイベントの数を、イベント名ごとに持つ。
	Events map[string]int
}

// NewAggregation は、空の集計を返す。
func NewAggregation() *Aggregation {
	return &Aggregation{visitors: map[string]*visitor{}, names: map[string]*minuteCounts{}}
}

// Add は、events を集計に加える。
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
	c := a.names[e.Name]
	if c == nil {
		c = &minuteCounts{}
		a.names[e.Name] = c
	}
	c.add(minuteOf(e.OccurredAt))
}

func (v *visitor) add(e collect.Event) {
	if e.OccurredAt.After(v.lastAt) {
		v.lastAt = e.OccurredAt
	}
	v.minutes.add(minuteOf(e.OccurredAt))
	// 遅れて届いた古いページビューは、今いるページを置き換えない。
	if e.Name == "page_view" && e.OccurredAt.After(v.pageAt) {
		if u, err := url.Parse(e.URL); err == nil {
			v.page, v.pageAt = u.Path, e.OccurredAt
		}
	}
}

// add は、分 m のイベントを 1 件数える。添字にある数が m より新しい分のものなら、m は 30 分より前なので数えない。
func (c *minuteCounts) add(m int64) {
	i := m % windowMinutes
	switch {
	case c.minutes[i] < m:
		c.minutes[i], c.counts[i] = m, 1
	case c.minutes[i] == m:
		c.counts[i]++
	}
}

// count は、分 m のイベント数を返す。
func (c *minuteCounts) count(m int64) int {
	if i := m % windowMinutes; c.minutes[i] == m {
		return c.counts[i]
	}
	return 0
}

// Snapshot は、now の時点のライブビューの数値を返す。
func (a *Aggregation) Snapshot(now time.Time) Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	first := minuteOf(now) - windowMinutes + 1
	s := Snapshot{FirstMinute: time.Unix(first*60, 0).In(now.Location()), Pages: map[string]int{}, Events: map[string]int{}}
	from := now.Add(-window)
	for _, v := range a.visitors {
		if !v.lastAt.After(from) {
			continue
		}
		s.ActiveUsers++
		// 起動時に作り直した集計と同じ数になるように、過去 30 分間のページビューだけを数える。
		if v.pageAt.After(from) {
			s.Pages[v.page]++
		}
		for i := range s.UsersPerMinute {
			if v.minutes.count(first+int64(i)) > 0 {
				s.UsersPerMinute[i]++
			}
		}
	}
	for name, c := range a.names {
		var n int
		for i := range int64(windowMinutes) {
			n += c.count(first + i)
		}
		if n > 0 {
			s.Events[name] = n
		}
	}
	return s
}

// Expire は、now の時点で過去 30 分間にイベントが発生していないビジターとイベント名を、集計から除く。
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
	for name, c := range a.names {
		if slices.Max(c.minutes[:]) < first {
			delete(a.names, name)
		}
	}
}

func minuteOf(t time.Time) int64 {
	return t.Unix() / 60
}
