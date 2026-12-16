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
	// セッションのイベントは、行動の条件を持つポップアップが候補に入ったときに 1 回だけ取得する。
	var session []sessionEvent
	for _, p := range popups {
		if !pathMatches(u.Path, p.Path, p.PathMatch) {
			continue
		}
		// 行動の条件を持たないポップアップは、そのページのページビューで判定する。
		if len(p.BehaviorConditions) == 0 {
			if trigger.Name == pageView {
				return popupDecision(trigger, p, displayDelay), nil
			}
			continue
		}
		if session == nil {
			session, err = sessionEvents(ctx, d.pool, visitorID, trigger.OccurredAt)
			if err != nil {
				return nil, err
			}
		}
		if satisfies(p, session) {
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

// satisfies は、session のイベントの回数が、p の行動の条件を p の組み合わせ方で満たすときに true を返す。
func satisfies(p Popup, session []sessionEvent) bool {
	for _, c := range p.BehaviorConditions {
		met := c.metBy(session)
		if met && p.BehaviorMatch == "any" {
			return true
		}
		if !met && p.BehaviorMatch == "all" {
			return false
		}
	}
	return p.BehaviorMatch == "all"
}

// metBy は、session のうち c に当てはまるイベントの回数が、c の回数と比べ方を満たすときに true を返す。
func (c BehaviorCondition) metBy(session []sessionEvent) bool {
	count := 0
	for _, e := range session {
		matches := e.name == c.EventName
		if c.Path != "" {
			matches = e.name == pageView && pathMatches(e.path, c.Path, c.PathMatch)
		}
		if matches {
			count++
		}
	}
	if c.Comparison == "at_least" {
		return count >= c.Times
	}
	return count < c.Times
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
