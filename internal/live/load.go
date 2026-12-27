package live

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// Load adds to the aggregation the events recorded in pool that occurred in the 30 minutes before now.
func (a *Aggregation) Load(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	// Decoding the parameters of every event would slow down the startup, and only those of popup events are used.
	rows, err := pool.Query(ctx, `
		SELECT visitor_id, name, CASE WHEN name = ANY($2) THEN params END, url, occurred_at
		FROM events
		WHERE occurred_at > $1`, now.Add(-window), popupEventNames)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var e collect.Event
	_, err = pgx.ForEachRow(rows, []any{&e.VisitorID, &e.Name, &e.Params, &e.URL, &e.OccurredAt}, func() error {
		a.add(e)
		return nil
	})
	return err
}

// listHeadlines returns the headlines of the popups with the IDs ids, by popup ID. It leaves out the IDs that no popup has.
func listHeadlines(ctx context.Context, pool *pgxpool.Pool, ids []string) (map[string]string, error) {
	// An event can have any string as the popup ID, so compare as text instead of converting ids to uuid.
	rows, err := pool.Query(ctx, "SELECT popup_id::text, headline FROM popups WHERE popup_id::text = ANY($1)", ids)
	if err != nil {
		return nil, err
	}
	headlines := map[string]string{}
	var id, headline string
	_, err = pgx.ForEachRow(rows, []any{&id, &headline}, func() error {
		headlines[id] = headline
		return nil
	})
	return headlines, err
}
