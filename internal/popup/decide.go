package popup

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

// pageView is the event name that the website's SDK gives to page views.
const pageView = "page_view"

// screenView is the event name that the app's SDK gives to screen views.
const screenView = "screen_view"

// displayDelay is the time from a page or screen view to the display of a popup without behavior conditions.
// If a popup covers a page or screen right after it opens, the user cannot see at once the content they came for.
const displayDelay = 5 * time.Second

// pageViewReadLimit is the maximum number of page views read at a time to evaluate page view conditions.
// It keeps the evaluation time bounded even for a page that is reloaded again and again.
const pageViewReadLimit = 10000

// Decider decides the popups to show a visitor, triggered by events.
type Decider struct {
	pool *pgxpool.Pool
	// bucket returns a number from 0 up to 100 for a popup ID and a user key,
	// which puts the user in the control group of the popup when it is below the popup's percentage.
	bucket func(popupID, userKey string) int
}

// NewDecider returns a Decider that uses the database of pool.
func NewDecider(pool *pgxpool.Pool) *Decider {
	return &Decider{pool: pool, bucket: holdoutBucket}
}

// Decide returns the popups to show in client the user of the visitor visitorID's latest period, each triggered by a page or screen view or by an event whose name is used in a behavior condition among events,
// and the event names of the conditions of the popups not yet shown to that user.
func (d *Decider) Decide(ctx context.Context, visitorID string, client collect.Client, events []collect.Event, at time.Time) ([]*madeleinev1.PopupDecision, []string, error) {
	// Read from PostgreSQL every time, so that a marketer's registration or change takes effect from the next request.
	popups, userID, err := popupsNotShown(ctx, d.pool, visitorID, client, at)
	if err != nil {
		return nil, nil, err
	}
	// The key of a user is the user ID while logged in, and the visitor ID otherwise.
	userKey := "v:" + visitorID
	if userID != "" {
		userKey = "u:" + userID
	}
	names := conditionEventNames(popups)
	var decisions []*madeleinev1.PopupDecision
	for _, e := range events {
		if e.Name != pageView && e.Name != screenView && !slices.Contains(names, e.Name) {
			continue
		}
		decision, err := d.decide(ctx, visitorID, userKey, client.Platform, popups, e)
		if err != nil {
			return nil, nil, err
		}
		if decision != nil {
			decisions = append(decisions, decision)
		}
	}
	return decisions, names, nil
}

// decide returns the first popup in popups that is shown on the page or screen of trigger on platform and meets its delivery conditions at the time of trigger.
// It holds the popup out if the user whose key is userKey is in its control group. It returns nil if there is none.
func (d *Decider) decide(ctx context.Context, visitorID, userKey string, platform madeleinev1.Platform, popups []Popup, trigger collect.Event) (*madeleinev1.PopupDecision, error) {
	u, err := url.Parse(trigger.URL)
	if err != nil {
		return nil, nil
	}
	// view is the event that opens a page on the website, or a screen in an app.
	view := pageView
	if platform != madeleinev1.Platform_PLATFORM_UNSPECIFIED {
		view = screenView
	}
	var candidates []Popup
	for _, p := range popups {
		var shown bool
		switch platform {
		case madeleinev1.Platform_PLATFORM_IOS:
			shown = p.IOSScreen != "" && p.IOSScreen == trigger.ScreenName
		case madeleinev1.Platform_PLATFORM_ANDROID:
			shown = p.AndroidScreen != "" && p.AndroidScreen == trigger.ScreenName
		default:
			shown = p.Path != "" && pathMatches(u.Path, p.Path, p.PathMatch)
		}
		if shown {
			candidates = append(candidates, p)
		}
	}
	k := &counter{pool: d.pool, visitorID: visitorID, candidates: candidates, end: trigger.OccurredAt}
	for _, p := range candidates {
		// decide evaluates a popup without behavior conditions only by a view of its page or screen.
		if len(p.BehaviorConditions) == 0 {
			if trigger.Name == view {
				return d.decision(trigger, p, displayDelay, userKey), nil
			}
			continue
		}
		ok, err := k.satisfies(ctx, p)
		if err != nil {
			return nil, err
		}
		if ok {
			return d.decision(trigger, p, 0, userKey), nil
		}
	}
	return nil, nil
}

// conditionEventNames returns the event names used in the behavior conditions of popups, without duplicates, in order of name.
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

// pathMatches reports whether path matches pattern in the way match specifies ("exact" or "prefix").
func pathMatches(path, pattern, match string) bool {
	if match == "exact" {
		return path == pattern
	}
	return strings.HasPrefix(path, pattern)
}

// counter counts the events up to the triggering event, in the range of each behavior condition.
type counter struct {
	pool      *pgxpool.Pool
	visitorID string
	// candidates are the popups to evaluate. counter combines the ranges of their page view conditions and reads page views only once.
	candidates []Popup
	// end is the occurrence time of the triggering event.
	end time.Time
	// sessionStart is the zero value until it is needed. counter computes it only to count a "this session" condition.
	sessionStart  time.Time
	pageViews     []pageViewAt
	pageViewsRead bool
}

// satisfies reports whether the counts that k counted meet the behavior conditions of p with p's combination.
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

// count returns the number of events that match c in the range of c.
// For an event name condition, the evaluation only needs to know whether the count reaches the count of c, so count counts only up to it.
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

// from returns the start of the range in which the count of c is counted.
// counter counts a "past N days" condition from N×24 hours before the trigger, and a "this session" condition from the session start.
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

// readPageViews reads page views from the earliest start among the ranges of the candidates' page view conditions.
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

// decision returns the decision for p triggered by trigger, with the delay delay.
// If the user whose key is userKey is in the control group of p, the decision holds p out.
func (d *Decider) decision(trigger collect.Event, p Popup, delay time.Duration, userKey string) *madeleinev1.PopupDecision {
	decision := popupDecision(trigger, p, delay)
	if d.bucket(p.ID, userKey) < p.HoldoutPercent {
		// The SDK draws nothing for a held-out popup, so it needs only the ID.
		decision.Popup = &madeleinev1.Popup{PopupId: p.ID}
		decision.Holdout = true
	}
	return decision
}

// holdoutBucket returns a number from 0 up to 100 that the SHA-256 of popupID and userKey determines.
// The percentage of a popup cannot change after its delivery starts, so a user stays in the same group.
func holdoutBucket(popupID, userKey string) int {
	sum := sha256.Sum256([]byte(popupID + userKey))
	return int(binary.BigEndian.Uint64(sum[:8]) % 100)
}

// popupDecision returns the decision to show p triggered by trigger, with the delay delay.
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
