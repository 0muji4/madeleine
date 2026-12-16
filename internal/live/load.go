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
	rows, err := pool.Query(ctx, "SELECT visitor_id, name, url, occurred_at FROM events WHERE occurred_at > $1", now.Add(-window))
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var e collect.Event
	_, err = pgx.ForEachRow(rows, []any{&e.VisitorID, &e.Name, &e.URL, &e.OccurredAt}, func() error {
		a.add(e)
		return nil
	})
	return err
}
