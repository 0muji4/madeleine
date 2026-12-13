// Package record は、配信サーバーが受け取ったイベントを PostgreSQL に記録する。
package record

import (
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

//go:embed schema.sql
var schema string

// CreateSchema は、イベントを記録するテーブルがなければ作る。
func CreateSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schema)
	return err
}

// Recorder は、イベントを PostgreSQL に記録する。
type Recorder struct {
	Pool *pgxpool.Pool
}

// Record は、events を 1 つのトランザクションで記録する。
// events はすべて記録されるか、1 件も記録されないかのどちらかになる。
func (r *Recorder) Record(ctx context.Context, events []collect.Event) error {
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		_, err := tx.CopyFrom(ctx,
			pgx.Identifier{"events"},
			[]string{"event_id", "visitor_id", "name", "params", "url", "occurred_at", "received_at"},
			pgx.CopyFromSlice(len(events), func(i int) ([]any, error) {
				e := events[i]
				return []any{e.ID, e.VisitorID, e.Name, e.Params, e.URL, e.OccurredAt, e.ReceivedAt}, nil
			}),
		)
		return err
	})
}
