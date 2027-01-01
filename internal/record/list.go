package record

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// Visitor is a visitor with events in a period.
type Visitor struct {
	ID string
	// Events is the number of events in the period.
	Events int
	// LastOccurredAt is the time of the last event in the period.
	LastOccurredAt time.Time
}

// ListVisitors returns, in order of their IDs, up to limit visitors whose IDs come after after and who have events at or after start and before end.
func ListVisitors(ctx context.Context, pool *pgxpool.Pool, start, end time.Time, after string, limit int) ([]Visitor, error) {
	rows, err := pool.Query(ctx, `
		SELECT visitor_id, count(*), max(occurred_at) FROM events
		WHERE occurred_at >= $1 AND occurred_at < $2 AND visitor_id > $3
		GROUP BY visitor_id
		ORDER BY visitor_id
		LIMIT $4`, start, end, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Visitor])
}

// VisitorEvent is a recorded event of a visitor.
type VisitorEvent struct {
	// Params is a JSON object.
	ID, Name, URL, Params  string
	OccurredAt, ReceivedAt time.Time
}

// ListVisitorEvents returns, in order of occurrence, up to limit events of the visitor visitorID that occurred at or after oldest and that come after after.
func ListVisitorEvents(ctx context.Context, pool *pgxpool.Pool, visitorID string, oldest time.Time, after VisitorEvent, limit int) ([]VisitorEvent, error) {
	// Order events with the same occurrence and reception times by event ID too, so that no event is repeated or missing between pages.
	rows, err := pool.Query(ctx, `
		SELECT event_id::text AS id, name, url, params::text, occurred_at, received_at FROM events
		WHERE visitor_id = $1 AND (occurred_at, received_at, event_id) > ($2, $3, $4::uuid) AND occurred_at >= $5
		ORDER BY occurred_at, received_at, event_id
		LIMIT $6`, visitorID, after.OccurredAt, after.ReceivedAt, after.ID, oldest, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[VisitorEvent])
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
