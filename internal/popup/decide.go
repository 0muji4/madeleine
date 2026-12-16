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
// ビジターの最新の期間のユーザーに表示するポップアップと、そのユーザーにまだ表示していないポップアップの条件のイベント名を返す。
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
	var candidates []Popup
	for _, p := range popups {
		if pathMatches(u.Path, p.Path, p.PathMatch) {
			candidates = append(candidates, p)
		}
	}
	k := &counter{pool: d.pool, visitorID: visitorID, candidates: candidates, end: trigger.OccurredAt}
	for _, p := range candidates {
		// decide は、行動の条件を持たないポップアップを、そのページのページビューだけで判定する。
		if len(p.BehaviorConditions) == 0 {
			if trigger.Name == pageView {
				return popupDecision(trigger, p, displayDelay), nil
			}
			continue
		}
		ok, err := k.satisfies(ctx, p)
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

// counter は、契機となったイベントまでに起きたイベントの回数を、行動の条件ごとの範囲で数える。
type counter struct {
	pool      *pgxpool.Pool
	visitorID string
	// candidates は、判定の候補のポップアップである。counter は、候補のページビューの条件の範囲をまとめて、ページビューを 1 回だけ読み出す。
	candidates []Popup
	// end は、契機となったイベントの発生日時である。
	end time.Time
	// sessionStart は、求めるまでゼロ値である。counter は、「このセッション」の条件を数えるときだけ求める。
	sessionStart  time.Time
	pageViews     []pageViewAt
	pageViewsRead bool
}

// satisfies は、k が数えたイベントの回数が、p の行動の条件を p の組み合わせ方で満たすときに true を返す。
func (k *counter) satisfies(ctx context.Context, p Popup) (bool, error) {
	for _, c := range p.BehaviorConditions {
		count, err := k.count(ctx, c)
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

// count は、c の範囲で c に当てはまるイベントの回数を返す。
// イベント名の条件では、判定に要るのが c の回数に達したかどうかだけなので、count は c の回数まで数える。
func (k *counter) count(ctx context.Context, c BehaviorCondition) (int, error) {
	from, err := k.from(ctx, c)
	if err != nil {
		return 0, err
	}
	if c.Path == "" {
		return countEvents(ctx, k.pool, k.visitorID, c.EventName, from, k.end, c.Times)
	}
	if !k.pageViewsRead {
		if err := k.readPageViews(ctx); err != nil {
			return 0, err
		}
	}
	count := 0
	for _, v := range k.pageViews {
		if !v.occurredAt.Before(from) && pathMatches(v.path, c.Path, c.PathMatch) {
			count++
		}
	}
	return count, nil
}

// from は、c の回数を数える範囲の始まりを返す。
// counter は、「過去N日間」の条件を契機の N×24 時間前から、「このセッション」の条件をセッションの始まりから数える。
func (k *counter) from(ctx context.Context, c BehaviorCondition) (time.Time, error) {
	if c.Days > 0 {
		return k.end.Add(-time.Duration(c.Days) * 24 * time.Hour), nil
	}
	if k.sessionStart.IsZero() {
		start, err := sessionStart(ctx, k.pool, k.visitorID, k.end)
		if err != nil {
			return time.Time{}, err
		}
		k.sessionStart = start
	}
	return k.sessionStart, nil
}

// readPageViews は、候補のページビューの条件の範囲で最も早い始まりから、ページビューを読み出す。
func (k *counter) readPageViews(ctx context.Context) error {
	earliest := k.end
	for _, p := range k.candidates {
		for _, c := range p.BehaviorConditions {
			if c.Path == "" {
				continue
			}
			from, err := k.from(ctx, c)
			if err != nil {
				return err
			}
			if from.Before(earliest) {
				earliest = from
			}
		}
	}
	views, err := pageViewsBetween(ctx, k.pool, k.visitorID, earliest, k.end, pageViewReadLimit)
	if err != nil {
		return err
	}
	k.pageViews, k.pageViewsRead = views, true
	return nil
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
