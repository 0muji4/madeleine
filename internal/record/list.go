package record

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// VisitorUser is a user who used the browser with a visitor ID in a period.
type VisitorUser struct {
	VisitorID string
	// UserID is empty while no user is logged in.
	UserID string
	// Events is the number of events of the user with VisitorID in the period.
	Events int
	// LastOccurredAt is the time of the last of them.
	LastOccurredAt time.Time
}

// UserFilter selects users by their events and IDs.
type UserFilter struct {
	// Start and End select the users with events at or after Start and before End.
	Start, End time.Time
	// VisitorID and UserID select the users with these IDs. An empty ID selects all users.
	VisitorID, UserID string
}

// ListUsers returns, in order of visitor ID, the users that filter selects, of up to limit visitor IDs that come after after.
func ListUsers(ctx context.Context, pool *pgxpool.Pool, filter UserFilter, after string, limit int) ([]VisitorUser, error) {
	args := []any{filter.Start, filter.End, after, limit}
	// Add only the conditions in use, because PostgreSQL may not use an index for a condition such as "$5 = '' OR visitor_id = $5".
	var join, ofEvents, ofPeriods string
	if filter.VisitorID != "" {
		args = append(args, filter.VisitorID)
		ofEvents += fmt.Sprintf(" AND visitor_id = $%d", len(args))
	}
	if filter.UserID != "" {
		args = append(args, filter.UserID)
		join = "JOIN user_periods AS p USING (visitor_id)"
		ofPeriods = fmt.Sprintf(" AND p.user_id = $%d", len(args))
		ofEvents += ofPeriods + " AND occurred_at >= p.started_at AND (p.ended_at IS NULL OR occurred_at < p.ended_at)"
	}
	rows, err := pool.Query(ctx, `
		SELECT visitors.visitor_id, coalesce(p.user_id, ''), sum(in_period.events)::bigint, max(in_period.last_occurred_at)
		FROM (
			SELECT visitor_id FROM events `+join+`
			WHERE occurred_at >= $1 AND occurred_at < $2 AND visitor_id > $3`+ofEvents+`
			GROUP BY visitor_id
			ORDER BY visitor_id
			LIMIT $4
		) AS visitors
		LEFT JOIN user_periods AS p USING (visitor_id),
		LATERAL (
			SELECT count(*) AS events, max(occurred_at) AS last_occurred_at
			FROM events
			WHERE visitor_id = visitors.visitor_id
				-- greatest and least ignore the NULL of a visitor without periods and of a period that has not ended.
				AND occurred_at >= greatest($1, p.started_at)
				AND occurred_at < least($2, p.ended_at)
		) AS in_period
		WHERE in_period.events > 0`+ofPeriods+`
		GROUP BY visitors.visitor_id, p.user_id
		ORDER BY visitors.visitor_id, p.user_id`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[VisitorUser])
}

// HasVisitor reports whether an event of the visitor visitorID occurred at or after oldest.
func HasVisitor(ctx context.Context, pool *pgxpool.Pool, visitorID string, oldest time.Time) (bool, error) {
	var has bool
	err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT FROM events WHERE visitor_id = $1 AND occurred_at >= $2)", visitorID, oldest).Scan(&has)
	return has, err
}

// HasUser reports whether an event of the user ID userID was recorded.
func HasUser(ctx context.Context, pool *pgxpool.Pool, userID string) (bool, error) {
	var has bool
	err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT FROM user_periods WHERE user_id = $1)", userID).Scan(&has)
	return has, err
}

// Event is a recorded event.
type Event struct {
	ID, VisitorID string
	// UserID is empty while no user was logged in.
	UserID string
	// Params is a JSON object.
	Name, URL, Params      string
	OccurredAt, ReceivedAt time.Time
}

// ListUserEvents returns, from the newest, up to limit events of the user ID userID that occurred at or after oldest and that come before before.
func ListUserEvents(ctx context.Context, pool *pgxpool.Pool, userID string, oldest time.Time, before Event, limit int) ([]Event, error) {
	return listEvents(ctx, pool, "SELECT visitor_id, started_at, ended_at, user_id FROM user_periods WHERE user_id = $1", userID, oldest, before, limit)
}

// ListVisitorEvents returns, from the newest, up to limit events of the visitor visitorID that occurred at or after oldest and that come before before.
func ListVisitorEvents(ctx context.Context, pool *pgxpool.Pool, visitorID string, oldest time.Time, before Event, limit int) ([]Event, error) {
	// A visitor who never logged in has no periods.
	return listEvents(ctx, pool, `
		SELECT id AS visitor_id, started_at, ended_at, user_id
		FROM (VALUES ($1::text)) AS visitor (id) LEFT JOIN user_periods ON visitor_id = id`, visitorID, oldest, before, limit)
}

// listEvents returns the events in the periods that the query periods selects for id, which is its $1.
func listEvents(ctx context.Context, pool *pgxpool.Pool, periods, id string, oldest time.Time, before Event, limit int) ([]Event, error) {
	// Order events with the same occurrence and reception times by event ID too, so that no event is repeated or missing between pages.
	rows, err := pool.Query(ctx, `
		SELECT event_id::text, p.visitor_id, coalesce(p.user_id, ''), name, url, params::text, occurred_at, received_at
		FROM (`+periods+`) AS p, LATERAL (
			SELECT event_id, name, url, params, occurred_at, received_at
			FROM events
			WHERE visitor_id = p.visitor_id
				AND (occurred_at, received_at, event_id) < ($2, $3, $4::uuid)
				AND occurred_at >= greatest($5, p.started_at)
				AND (p.ended_at IS NULL OR occurred_at < p.ended_at)
			ORDER BY occurred_at DESC, received_at DESC, event_id DESC
			LIMIT $6
		) AS newest_in_period
		ORDER BY occurred_at DESC, received_at DESC, newest_in_period.event_id DESC
		LIMIT $6`, id, before.OccurredAt, before.ReceivedAt, before.ID, oldest, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

// EachEventAfter calls f with the visitor ID, name, URL and occurrence time of each event that occurred after after,
// and with the parameters of those named in withParams.
func EachEventAfter(ctx context.Context, pool *pgxpool.Pool, after time.Time, withParams []string, f func(collect.Event)) error {
	// Decoding the parameters of every event would slow down the startup of the delivery server.
	rows, err := pool.Query(ctx, `
		SELECT visitor_id, name, CASE WHEN name = ANY($2) THEN params END, url, occurred_at
		FROM events
		WHERE occurred_at > $1`, after, withParams)
	if err != nil {
		return err
	}
	var e collect.Event
	_, err = pgx.ForEachRow(rows, []any{&e.VisitorID, &e.Name, &e.Params, &e.URL, &e.OccurredAt}, func() error {
		f(e)
		return nil
	})
	return err
}
