package popup

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

// pageView は、SDK がページビューに付けるイベント名である。
const pageView = "page_view"

// displayDelay は、行動の条件を持たないポップアップの、ページビューの発生から表示までの待ち時間である。
// 開いた直後のページをポップアップが覆うと、ユーザーは見ようとした内容をすぐに見られない。
const displayDelay = 5 * time.Second

// pageViewReadLimit は、ページビューの条件の判定で 1 回に読み出すページビューの上限である。
// リロードを続けるページがあっても、判定の時間が一定以下に収まる。
const pageViewReadLimit = 10000

// Decider は、イベントを契機に、ビジターに表示するポップアップを決める。
type Decider struct {
	pool *pgxpool.Pool
}

// NewDecider は、pool のデータベースを使う Decider を返す。
func NewDecider(pool *pgxpool.Pool) *Decider {
	return &Decider{pool: pool}
}

// Decide は、visitorID のビジターの events のうち、ページビューと、行動の条件に使われているイベント名のイベントのそれぞれを契機に、
// 表示するポップアップを決める。また、ビジターにまだ表示していないポップアップの行動の条件に使われているイベント名を返す。
func (d *Decider) Decide(ctx context.Context, visitorID string, events []collect.Event, at time.Time) ([]*madeleinev1.PopupDecision, []string, error) {
	// 担当者の登録や変更を次のリクエストから反映するために、毎回 PostgreSQL から取得する。
	popups, err := popupsNotShown(ctx, d.pool, visitorID, at)
	if err != nil {
		return nil, nil, err
	}
	names := conditionEventNames(popups)
	var decisions []*madeleinev1.PopupDecision
	for _, e := range events {
		if e.Name != pageView && !slices.Contains(names, e.Name) {
			continue
		}
		decision, err := d.decide(ctx, visitorID, popups, e)
		if err != nil {
			return nil, nil, err
		}
		if decision != nil {
			decisions = append(decisions, decision)
		}
	}
	return decisions, names, nil
}

// decide は、popups のうち、trigger のページに表示し、trigger の時点で配信条件を満たす最初のポップアップを返す。
// なければ nil を返す。
func (d *Decider) decide(ctx context.Context, visitorID string, popups []Popup, trigger collect.Event) (*madeleinev1.PopupDecision, error) {
	u, err := url.Parse(trigger.URL)
	if err != nil {
		return nil, nil
	}
	// decide は、行動の条件を持つポップアップが候補に入ったときに、セッションの始まりを 1 回だけ求める。
	var s *session
	for _, p := range popups {
		if !pathMatches(u.Path, p.Path, p.PathMatch) {
			continue
		}
		// decide は、行動の条件を持たないポップアップを、そのページのページビューだけで判定する。
		if len(p.BehaviorConditions) == 0 {
			if trigger.Name == pageView {
				return popupDecision(trigger, p, displayDelay), nil
			}
			continue
		}
		if s == nil {
			start, err := sessionStart(ctx, d.pool, visitorID, trigger.OccurredAt)
			if err != nil {
				return nil, err
			}
			s = &session{pool: d.pool, visitorID: visitorID, start: start, end: trigger.OccurredAt}
		}
		ok, err := s.satisfies(ctx, p)
		if err != nil {
			return nil, err
		}
		if ok {
			return popupDecision(trigger, p, 0), nil
		}
	}
	return nil, nil
}

// conditionEventNames は、popups の行動の条件に使われているイベント名を、重複なく名前の順に返す。
func conditionEventNames(popups []Popup) []string {
	var names []string
	for _, p := range popups {
		for _, c := range p.BehaviorConditions {
			if c.EventName != "" {
				names = append(names, c.EventName)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// pathMatches は、path が pattern に、match の仕方（"exact" か "prefix"）で一致するときに true を返す。
func pathMatches(path, pattern, match string) bool {
	if match == "exact" {
		return path == pattern
	}
	return strings.HasPrefix(path, pattern)
}

// session は、契機となったイベントを含むセッションのうち、契機までのイベントの回数を数える。
type session struct {
	pool          *pgxpool.Pool
	visitorID     string
	start, end    time.Time
	pageViewPaths []string
	// pageViewsRead は、ページビューを読み出したかどうかである。session は、ページビューの条件が複数あっても、ページビューを 1 回だけ読み出す。
	pageViewsRead bool
}

// satisfies は、s のイベントの回数が、p の行動の条件を p の組み合わせ方で満たすときに true を返す。
func (s *session) satisfies(ctx context.Context, p Popup) (bool, error) {
	for _, c := range p.BehaviorConditions {
		count, err := s.count(ctx, c)
		if err != nil {
			return false, err
		}
		met := count < c.Times
		if c.Comparison == "at_least" {
			met = count >= c.Times
		}
		if met && p.BehaviorMatch == "any" {
			return true, nil
		}
		if !met && p.BehaviorMatch == "all" {
			return false, nil
		}
	}
	return p.BehaviorMatch == "all", nil
}

// count は、s のうち c に当てはまるイベントの回数を返す。
// イベント名の条件では、判定に要るのが c の回数に達したかどうかだけなので、count は c の回数まで数える。
func (s *session) count(ctx context.Context, c BehaviorCondition) (int, error) {
	if c.Path == "" {
		return countEvents(ctx, s.pool, s.visitorID, c.EventName, s.start, s.end, c.Times)
	}
	if !s.pageViewsRead {
		paths, err := pageViewPaths(ctx, s.pool, s.visitorID, s.start, s.end, pageViewReadLimit)
		if err != nil {
			return 0, err
		}
		s.pageViewPaths, s.pageViewsRead = paths, true
	}
	count := 0
	for _, path := range s.pageViewPaths {
		if pathMatches(path, c.Path, c.PathMatch) {
			count++
		}
	}
	return count, nil
}

// popupDecision は、trigger を契機に p を表示する決定を、delay の待ち時間とともに返す。
func popupDecision(trigger collect.Event, p Popup, delay time.Duration) *madeleinev1.PopupDecision {
	imageURL := p.ImageURL
	if p.ImageHash != "" {
		imageURL = "/madeleine/images/" + p.ImageHash
	}
	return &madeleinev1.PopupDecision{
		EventId: trigger.ID,
		Popup: &madeleinev1.Popup{
			PopupId:     p.ID,
			Headline:    p.Headline,
			Body:        p.Body,
			ImageUrl:    imageURL,
			ButtonLabel: p.ButtonLabel,
			ButtonUrl:   p.ButtonURL,
		},
		DelayMs: uint32(delay.Milliseconds()),
	}
}
