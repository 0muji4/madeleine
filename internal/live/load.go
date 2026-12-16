package live

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// Load は、pool に記録したイベントのうち、now の時点で過去 30 分間に発生したものを集計に加える。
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
