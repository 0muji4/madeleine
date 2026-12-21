// Package record records in PostgreSQL the events that the delivery server received.
package record

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// lateAfter is the 10 minutes after which the website's SDK stops retrying, plus 1 minute for the clock correction.
// The first copy of an event that arrives within lateAfter arrived within lateAfter too, so recent_event_ids detects it.
const lateAfter = 11 * time.Minute

// eventIDRetention is lateAfter plus a margin.
const eventIDRetention = 15 * time.Minute

// A later event searches for its first copy among its visitor's events in the range that collect accepts,
// plus 1 minute for the difference between the clock corrections of the two copies.
const (
	firstCopyBefore = collect.MaxAge + time.Minute
	firstCopyAfter  = collect.MaxAhead + time.Minute
)

// recordSQL records the events whose IDs it could add to recent_event_ids and, if they arrived later than lateAfter, that their visitor has not recorded.
// For each recorded popup_impression and popup_holdout, it also adds a row to shown_popups in the same statement,
// and it stores the earliest occurrence time of each visitor in visitor_first_uses unless an earlier one is stored.
// It returns the input positions of the recorded events.
// When one request has two events with the same event ID, it records the first one, as it does when they arrive in separate requests.
const recordSQL = `
WITH input AS (
	SELECT *
	FROM unnest($1::uuid[], $2::text[], $3::text[], $4::jsonb[], $5::text[], $6::text[], $7::timestamptz[], $8::timestamptz[])
		WITH ORDINALITY AS input (event_id, visitor_id, name, params, url, screen_name, occurred_at, received_at, position)
), added AS (
	INSERT INTO recent_event_ids (event_id, received_at)
	SELECT event_id, received_at FROM input
	ON CONFLICT DO NOTHING
	RETURNING event_id
), recorded AS (
	INSERT INTO events (event_id, visitor_id, name, params, url, screen_name, occurred_at, received_at)
	SELECT DISTINCT ON (event_id) event_id, visitor_id, name, params, url, screen_name, occurred_at, received_at
	FROM input JOIN added USING (event_id)
	WHERE input.occurred_at >= input.received_at - $9::interval OR NOT EXISTS (
		SELECT FROM events
		WHERE events.visitor_id = input.visitor_id AND events.event_id = input.event_id
			AND events.occurred_at BETWEEN input.received_at - $10::interval AND input.received_at + $11::interval
	)
	ORDER BY event_id, position
	RETURNING event_id, visitor_id, name, params, occurred_at
), shown AS (
	INSERT INTO shown_popups (visitor_id, popup_id, shown_at)
	SELECT visitor_id, params ->> 'popup_id', occurred_at FROM recorded
	WHERE name IN ('popup_impression', 'popup_holdout') AND params ->> 'popup_id' IS NOT NULL
), earliest AS (
	SELECT visitor_id, min(occurred_at) AS occurred_at FROM recorded GROUP BY visitor_id
), first_inserted AS (
	-- Most requests come from visitors who already have a row, and this INSERT writes nothing for them.
	INSERT INTO visitor_first_uses (visitor_id, first_used_at)
	SELECT visitor_id, occurred_at FROM earliest
	ON CONFLICT (visitor_id) DO NOTHING
), first_updated AS (
	UPDATE visitor_first_uses SET first_used_at = earliest.occurred_at
	FROM earliest
	WHERE visitor_first_uses.visitor_id = earliest.visitor_id AND visitor_first_uses.first_used_at > earliest.occurred_at
)
SELECT min(position) FROM input JOIN recorded USING (event_id) GROUP BY event_id ORDER BY 1`

// Recorder records events in PostgreSQL.
type Recorder struct {
	Pool *pgxpool.Pool
	// Recorded receives the events that Record newly recorded, after the recording is committed.
	Recorded func(events []collect.Event)
}

// Record records only the events in events that arrived for the first time, in one SQL statement, and splits the periods of each visitor again by events.
// If it cannot split them, it splits them by the events that the SDK sends again.
func (r *Recorder) Record(ctx context.Context, events []collect.Event) error {
	n := len(events)
	ids, visitorIDs, names, urls, screenNames := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	params := make([]map[string]any, n)
	occurredAts, receivedAts := make([]time.Time, n), make([]time.Time, n)
	for i, e := range events {
		ids[i], visitorIDs[i], names[i], urls[i], screenNames[i] = e.ID, e.VisitorID, e.Name, e.URL, e.ScreenName
		params[i] = e.Params
		occurredAts[i], receivedAts[i] = e.OccurredAt, e.ReceivedAt
	}
	rows, err := r.Pool.Query(ctx, recordSQL, ids, visitorIDs, names, params, urls, screenNames, occurredAts, receivedAts, lateAfter, firstCopyBefore, firstCopyAfter)
	if err != nil {
		return err
	}
	positions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if r.Recorded != nil {
		recorded := make([]collect.Event, len(positions))
		for i, p := range positions {
			// WITH ORDINALITY positions start at 1.
			recorded[i] = events[p-1]
		}
		r.Recorded(recorded)
	}
	byVisitor := make(map[string][]collect.Event)
	for _, e := range events {
		byVisitor[e.VisitorID] = append(byVisitor[e.VisitorID], e)
	}
	for visitorID, visitorEvents := range byVisitor {
		if err := updatePeriods(ctx, r.Pool, visitorID, visitorEvents); err != nil {
			return err
		}
	}
	return nil
}

// DeleteExpiredEventIDs deletes from recent_event_ids the event IDs that arrived more than 15 minutes before now.
func (r *Recorder) DeleteExpiredEventIDs(ctx context.Context, now time.Time) error {
	_, err := r.Pool.Exec(ctx, "DELETE FROM recent_event_ids WHERE received_at < $1", now.Add(-eventIDRetention))
	return err
}

// CreateEventPartitions creates the partitions of events for the month of now and the next month if they do not exist.
func (r *Recorder) CreateEventPartitions(ctx context.Context, now time.Time) error {
	// Split at the start of UTC months, so that changing the time zone setting does not move the boundaries.
	now = now.UTC()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, from := range []time.Time{month, month.AddDate(0, 1, 0)} {
		sql := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s PARTITION OF events FOR VALUES FROM ('%s') TO ('%s')",
			pgx.Identifier{from.Format("events_2006_01")}.Sanitize(), from.Format(time.RFC3339), from.AddDate(0, 1, 0).Format(time.RFC3339))
		if _, err := r.Pool.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}
