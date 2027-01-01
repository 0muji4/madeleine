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
	"github.com/0muji4/madeleine/internal/record"
)

// pageView is the event name that the website's SDK gives to page views.
const pageView = "page_view"

// screenView is the event name that the app's SDK gives to screen views.
const screenView = "screen_view"

// displayDelay is the time from a page or screen view to the display of a popup whose matched conditions are not on behavior.
// If a popup covers a page or screen right after it opens, the user cannot see at once the content they came for.
const displayDelay = 5 * time.Second

// eventReadLimit is the maximum number of events read at a time to evaluate a page view condition or a condition with parameter conditions.
// It keeps the evaluation time bounded even for a page that is reloaded again and again.
const eventReadLimit = 10000

// Decider decides the popups to show a visitor, triggered by events.
type Decider struct {
	pool *pgxpool.Pool
	// userValue returns the value of the user whose key is userKey, from 0 up to 100.
	// The user takes part only in the comparison of the popup that reserved the value.
	userValue func(userKey string) int
	// inControlGroup reports whether the user whose key is userKey is in the control group of the popup whose ID is popupID,
	// if the user takes part in its comparison.
	inControlGroup func(popupID, userKey string) bool
}

// NewDecider returns a Decider that uses the database of pool.
func NewDecider(pool *pgxpool.Pool) *Decider {
	return &Decider{pool: pool, userValue: userValue, inControlGroup: inControlGroup}
}

// Decide returns the popups to show in client the user of the visitor visitorID's latest period, each triggered by a page or screen view or by an event whose name is used in a behavior condition among events,
// and the event names of the conditions of the popups not yet shown to that user.
func (d *Decider) Decide(ctx context.Context, visitorID string, client collect.Client, events []collect.Event, at time.Time) ([]*madeleinev1.PopupDecision, []string, error) {
	// Read from PostgreSQL every time, so that a marketer's registration or change takes effect from the next request.
	found, err := record.FindUser(ctx, d.pool, visitorID)
	if err != nil {
		return nil, nil, err
	}
	popups, err := popupsNotShown(ctx, d.pool, found.LastShownAt, at)
	if err != nil {
		return nil, nil, err
	}
	value := d.userValue(found.Key)
	// For a user who does not take part in a comparison, the popup is as if it were not registered.
	popups = slices.DeleteFunc(popups, func(p Popup) bool {
		return p.TreatmentPercent > 0 && !slices.Contains(p.ReservedValues, int16(value))
	})
	u := user{
		firstUsedAt: found.FirstUsedAt,
		language:    strings.ToLower(client.Language),
		country:     client.Country,
		onWebsite:   client.Platform == madeleinev1.Platform_PLATFORM_UNSPECIFIED,
	}
	if version, ok := parseVersion(client.AppVersion); ok {
		u.appVersion = version
	}
	if slices.ContainsFunc(popups, Popup.usesProperties) {
		if u.properties, err = record.UserProperties(ctx, d.pool, found.Key); err != nil {
			return nil, nil, err
		}
	}
	names := conditionEventNames(popups, u, at)
	var decisions []*madeleinev1.PopupDecision
	for _, e := range events {
		if e.Name != pageView && e.Name != screenView && !slices.Contains(names, e.Name) {
			continue
		}
		decision, err := d.decide(ctx, visitorID, found.Key, u, client.Platform, popups, e)
		if err != nil {
			return nil, nil, err
		}
		if decision != nil {
			decisions = append(decisions, decision)
		}
	}
	return decisions, names, nil
}

// userValues is the number of values that userValue divides the users into. One value has about 1% of the users.
const userValues = 100

// candidate is a popup to evaluate at a triggering event, with the behavior conditions of its audience that remain for the user.
type candidate struct {
	popup    Popup
	audience possible
}

// decide returns the first popup in popups that is shown on the page or screen of trigger on platform and whose audience u matches at the time of trigger.
// It holds the popup out if the user whose key is userKey is in its control group. It returns nil if there is none.
func (d *Decider) decide(ctx context.Context, visitorID, userKey string, u user, platform madeleinev1.Platform, popups []Popup, trigger collect.Event) (*madeleinev1.PopupDecision, error) {
	page, err := url.Parse(trigger.URL)
	if err != nil {
		return nil, nil
	}
	// view is the event that opens a page on the website, or a screen in an app.
	view := pageView
	if platform != madeleinev1.Platform_PLATFORM_UNSPECIFIED {
		view = screenView
	}
	var candidates []candidate
	for _, p := range popups {
		var shown bool
		switch platform {
		case madeleinev1.Platform_PLATFORM_IOS:
			shown = p.IOSScreen != "" && p.IOSScreen == trigger.ScreenName
		case madeleinev1.Platform_PLATFORM_ANDROID:
			shown = p.AndroidScreen != "" && p.AndroidScreen == trigger.ScreenName
		default:
			shown = p.Path != "" && pathMatches(page.Path, p.Path, p.PathMatch)
		}
		if !shown {
			continue
		}
		if audience, ok := p.Audience.withAttributes(u, trigger.OccurredAt); ok {
			candidates = append(candidates, candidate{popup: p, audience: audience})
		}
	}
	k := &counter{pool: d.pool, visitorID: visitorID, candidates: candidates, end: trigger.OccurredAt}
	for _, c := range candidates {
		immediate, ok, err := k.matches(ctx, c.audience)
		if err != nil {
			return nil, err
		}
		// A user who matches without behavior conditions would match again at every event, so decide shows the popup to them only at a view of its page or screen.
		if !ok || !immediate && trigger.Name != view {
			continue
		}
		delay := displayDelay
		if immediate {
			delay = 0
		}
		return d.decision(trigger, c.popup, delay, userKey), nil
	}
	return nil, nil
}

// usesProperties reports whether p has a condition on a user property.
func (p Popup) usesProperties() bool {
	onProperty := func(c Condition) bool { return c.Item == "user_property" }
	return slices.ContainsFunc(p.Audience.Shared, onProperty) ||
		slices.ContainsFunc(p.Audience.Groups, func(group []Condition) bool { return slices.ContainsFunc(group, onProperty) })
}

// conditionEventNames returns the event names used in the behavior conditions that remain for u at the time at in popups, without duplicates, in order of name.
func conditionEventNames(popups []Popup, u user, at time.Time) []string {
	var names []string
	for _, p := range popups {
		audience, _ := p.Audience.withAttributes(u, at)
		for _, c := range audience.all() {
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
	candidates []candidate
	// end is the occurrence time of the triggering event.
	end time.Time
	// sessionStart is the zero value until it is needed. counter computes it only to count a "this session" condition.
	sessionStart  time.Time
	pageViews     []record.PageView
	pageViewsRead bool
}

// matches reports whether the counts that k counted meet the behavior conditions of audience,
// and whether the shared conditions or a met group has a behavior condition, which shows the popup immediately.
func (k *counter) matches(ctx context.Context, audience possible) (immediate, ok bool, err error) {
	if met, err := k.meetsAll(ctx, audience.shared); err != nil || !met {
		return false, false, err
	}
	withoutBehavior := slices.ContainsFunc(audience.groups, func(group []Condition) bool { return len(group) == 0 })
	if withoutBehavior && len(audience.shared) > 0 {
		return true, true, nil
	}
	for _, group := range audience.groups {
		if len(group) == 0 {
			continue
		}
		if met, err := k.meetsAll(ctx, group); err != nil || met {
			return met, met, err
		}
	}
	return false, withoutBehavior, nil
}

// meetsAll reports whether the counts that k counted meet all of conditions, which are on behavior.
func (k *counter) meetsAll(ctx context.Context, conditions []Condition) (bool, error) {
	for _, c := range conditions {
		count, err := k.count(ctx, c)
		if err != nil {
			return false, err
		}
		if (count >= c.Times) != (c.Comparison == "at_least") {
			return false, nil
		}
	}
	return true, nil
}

// count returns the number of events that match c in the range of c.
// For an event name condition, the evaluation only needs to know whether the count reaches the count of c, so count counts only up to it.
func (k *counter) count(ctx context.Context, c Condition) (int, error) {
	from, err := k.from(ctx, c)
	if err != nil {
		return 0, err
	}
	if c.Path == "" {
		if c.ParameterConditions == nil {
			return record.CountEvents(ctx, k.pool, k.visitorID, c.EventName, from, k.end, c.Times)
		}
		conditions := make([]record.ParameterCondition, len(c.ParameterConditions))
		for i, pc := range c.ParameterConditions {
			conditions[i] = record.ParameterCondition(pc)
		}
		return record.CountMatchingEvents(ctx, k.pool, k.visitorID, c.EventName, conditions, from, k.end, eventReadLimit, c.Times)
	}
	if !k.pageViewsRead {
		if err := k.readPageViews(ctx); err != nil {
			return 0, err
		}
	}
	count := 0
	for _, v := range k.pageViews {
		if !v.OccurredAt.Before(from) && pathMatches(v.Path, c.Path, c.PathMatch) {
			count++
		}
	}
	return count, nil
}

// from returns the start of the range in which the count of c is counted.
// counter counts a "past N days" condition from N×24 hours before the trigger, and a "this session" condition from the session start.
func (k *counter) from(ctx context.Context, c Condition) (time.Time, error) {
	if c.PastDays > 0 {
		return k.end.Add(-time.Duration(c.PastDays) * 24 * time.Hour), nil
	}
	if k.sessionStart.IsZero() {
		start, err := record.SessionStart(ctx, k.pool, k.visitorID, k.end)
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
	for _, candidate := range k.candidates {
		for _, c := range candidate.audience.all() {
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
	views, err := record.ListPageViews(ctx, k.pool, k.visitorID, earliest, k.end, eventReadLimit)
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
	if p.TreatmentPercent > 0 && d.inControlGroup(p.ID, userKey) {
		// The SDK draws nothing for a held-out popup, so it needs only the ID.
		decision.Popup = &madeleinev1.Popup{PopupId: p.ID}
		decision.Holdout = true
	}
	return decision
}

// userValue returns a number from 0 up to userValues that the SHA-256 of userKey determines.
// It is the same for every popup, so a user takes part in at most one of the comparisons that reserve different values.
func userValue(userKey string) int {
	return int(hash(userKey) % userValues)
}

// inControlGroup reports whether the SHA-256 of popupID and userKey puts the user in the control group rather than the treatment group.
// It depends on popupID, so that the users who saw a popup are spread evenly over the two groups of the next comparison with the same values.
func inControlGroup(popupID, userKey string) bool {
	return hash(popupID+userKey)%2 == 1
}

// hash returns the first 8 bytes of the SHA-256 of s as an integer.
func hash(s string) uint64 {
	sum := sha256.Sum256([]byte(s))
	return binary.BigEndian.Uint64(sum[:8])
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
			ButtonColor: p.ButtonColor,
		},
		DelayMs: uint32(delay.Milliseconds()),
	}
}
