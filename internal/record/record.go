// Package record records in PostgreSQL the events that the delivery server received and the users who caused them, and reads what it recorded.
// The other packages call it instead of reading and writing its tables.
package record

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/userproperty"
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

// setUserPropertiesSQL stores the values of the user key of the latest period of visitor $1, except values set before the stored ones.
// It accepts new names while fewer than 25 names are accepted, in order of name, and ignores the values of the other new names.
// When one request sets a name twice, it stores the value set last.
const setUserPropertiesSQL = `
WITH input AS (
	SELECT DISTINCT ON (name) *
	FROM unnest($2::text[], $3::text[], $4::float8[], $5::timestamptz[], $6::timestamptz[]) AS input (name, string_value, number_value, time_value, set_at)
	ORDER BY name, set_at DESC
), new_names AS (
	INSERT INTO user_property_names (name)
	SELECT name FROM input
	WHERE name NOT IN (SELECT name FROM user_property_names)
	ORDER BY name
	LIMIT greatest(0, $7 - (SELECT count(*) FROM user_property_names))
	RETURNING name
)
INSERT INTO user_properties (user_key, name, string_value, number_value, time_value, set_at)
SELECT
	-- The same key as the user key of control groups.
	coalesce((SELECT 'u:' || user_id FROM user_periods WHERE visitor_id = $1 ORDER BY started_at DESC LIMIT 1), 'v:' || $1),
	name, string_value, number_value, time_value, set_at
FROM input
WHERE name IN (SELECT name FROM user_property_names UNION ALL SELECT name FROM new_names)
ON CONFLICT (user_key, name) DO UPDATE
SET string_value = excluded.string_value, number_value = excluded.number_value, time_value = excluded.time_value, set_at = excluded.set_at
WHERE user_properties.set_at < excluded.set_at`

// SetUserProperties stores properties as the values of the user of the latest period of the visitor visitorID, in one SQL statement.
func (r *Recorder) SetUserProperties(ctx context.Context, visitorID string, properties []collect.UserProperty) error {
	if len(properties) == 0 {
		return nil
	}
	n := len(properties)
	names, setAts := make([]string, n), make([]time.Time, n)
	stringValues, numberValues, timeValues := make([]*string, n), make([]*float64, n), make([]*time.Time, n)
	for i, p := range properties {
		names[i], setAts[i] = p.Name, p.SetAt
		stringValues[i], numberValues[i], timeValues[i] = userPropertyColumns(p.Value)
	}
	_, err := r.Pool.Exec(ctx, setUserPropertiesSQL, visitorID, names, stringValues, numberValues, timeValues, setAts, userproperty.MaxNames)
	return err
}

// acceptUserPropertyNamesSQL accepts the names $1, in order of name, while fewer than $2 names are accepted.
const acceptUserPropertyNamesSQL = `
INSERT INTO user_property_names (name)
SELECT name FROM unnest($1::text[]) AS input (name)
WHERE name NOT IN (SELECT name FROM user_property_names)
ORDER BY name
LIMIT greatest(0, $2 - (SELECT count(*) FROM user_property_names))
ON CONFLICT DO NOTHING`

// setUserPropertiesByUserIDSQL stores the values of the users with the user IDs $1 as set at $6, except those of which a value set later is stored.
// When the input has two values of the same name for the same user, it stores the last one.
// A value set at the same time as the stored one replaces it, so that the last row for a user in a CSV file also wins when the rows are in different transactions.
// It writes in order of user ID and name, so that two transactions that write the same rows do not wait for each other.
const setUserPropertiesByUserIDSQL = `
INSERT INTO user_properties (user_key, name, string_value, number_value, time_value, set_at)
SELECT 'u:' || user_id, name, string_value, number_value, time_value, $6
FROM (
	SELECT DISTINCT ON (user_id, name) *
	FROM unnest($1::text[], $2::text[], $3::text[], $4::float8[], $5::timestamptz[])
		WITH ORDINALITY AS input (user_id, name, string_value, number_value, time_value, position)
	ORDER BY user_id, name, position DESC
) AS last_values
ORDER BY user_id, name
ON CONFLICT (user_key, name) DO UPDATE
SET string_value = excluded.string_value, number_value = excluded.number_value, time_value = excluded.time_value, set_at = excluded.set_at
WHERE user_properties.set_at <= excluded.set_at`

// AcceptUserPropertyNames accepts names in one transaction. It implements userproperty.Store.
// It is separate from storing the values, because an SDK request that sets the same new name waits until this transaction ends.
func (r *Recorder) AcceptUserPropertyNames(ctx context.Context, names []string) error {
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, acceptUserPropertyNamesSQL, names, userproperty.MaxNames); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT name FROM unnest($1::text[]) AS input (name)
			WHERE name NOT IN (SELECT name FROM user_property_names)
			ORDER BY name`, names)
		if err != nil {
			return err
		}
		rejected, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(rejected) > 0 {
			return &userproperty.NamesError{Names: rejected}
		}
		return nil
	})
}

// SetUserPropertiesByUserID stores values as set at setAt in one SQL statement. It implements userproperty.Store.
func (r *Recorder) SetUserPropertiesByUserID(ctx context.Context, values []userproperty.Value, setAt time.Time) error {
	n := len(values)
	userIDs, names := make([]string, n), make([]string, n)
	stringValues, numberValues, timeValues := make([]*string, n), make([]*float64, n), make([]*time.Time, n)
	for i, v := range values {
		userIDs[i], names[i] = v.UserID, v.Name
		stringValues[i], numberValues[i], timeValues[i] = userPropertyColumns(v.Value)
	}
	_, err := r.Pool.Exec(ctx, setUserPropertiesByUserIDSQL, userIDs, names, stringValues, numberValues, timeValues, setAt)
	return err
}

// userPropertyColumns returns the values of the columns string_value, number_value and time_value for value. All are nil for a cleared value.
func userPropertyColumns(value any) (*string, *float64, *time.Time) {
	switch v := value.(type) {
	case string:
		return &v, nil, nil
	case float64:
		return nil, &v, nil
	case time.Time:
		return nil, nil, &v
	}
	return nil, nil, nil
}

// DeleteExpiredEventIDs deletes from recent_event_ids the event IDs that arrived more than 15 minutes before now.
func (r *Recorder) DeleteExpiredEventIDs(ctx context.Context, now time.Time) error {
	_, err := r.Pool.Exec(ctx, "DELETE FROM recent_event_ids WHERE received_at < $1", now.Add(-eventIDRetention))
	return err
}

// monthTableLayout is the time layout of the names of the monthly tables, which are the partitions of events.
const monthTableLayout = "events_2006_01"

// partitionStorageParameters makes autovacuum run on a partition of events after every million inserted rows,
// about 17 minutes of recording at 1,000 events per second.
// Vacuum marks pages visible to all, so that searches that read only an index skip the table for all but the latest rows.
const partitionStorageParameters = "autovacuum_vacuum_insert_scale_factor = 0, autovacuum_vacuum_insert_threshold = 1000000"

// CreateEventPartitions creates the partitions of events for the month of now and the next month if they do not exist.
func (r *Recorder) CreateEventPartitions(ctx context.Context, now time.Time) error {
	// Split at the start of UTC months, so that changing the time zone setting does not move the boundaries.
	now = now.UTC()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, from := range []time.Time{month, month.AddDate(0, 1, 0)} {
		sql := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s PARTITION OF events FOR VALUES FROM ('%s') TO ('%s') WITH (%s)",
			pgx.Identifier{from.Format(monthTableLayout)}.Sanitize(), from.Format(time.RFC3339), from.AddDate(0, 1, 0).Format(time.RFC3339),
			partitionStorageParameters)
		if _, err := r.Pool.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}
