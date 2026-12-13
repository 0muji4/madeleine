// Package record は、配信サーバーが受け取ったイベントを PostgreSQL に記録する。
package record

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// eventIDRetention は、重複を判定するためにイベント ID を保つ時間である。
// collect は受信日時の 11 分より前に発生したイベントを除くので、同じイベントの 2 回目は 1 回目から 11 分以内に届く。
// 15 分は、この 11 分に余裕を足した値である。
const eventIDRetention = 15 * time.Minute

// recordSQL は、recent_event_ids にイベント ID を追加できたイベントだけを events に記録する。
// 1 つのリクエストに同じイベント ID のイベントが 2 つあっても 1 件だけを記録するために、DISTINCT ON を使う。
const recordSQL = `
WITH input AS (
	SELECT *
	FROM unnest($1::uuid[], $2::text[], $3::text[], $4::jsonb[], $5::text[], $6::timestamptz[], $7::timestamptz[])
		AS input (event_id, visitor_id, name, params, url, occurred_at, received_at)
), added AS (
	INSERT INTO recent_event_ids (event_id, received_at)
	SELECT event_id, received_at FROM input
	ON CONFLICT DO NOTHING
	RETURNING event_id
)
INSERT INTO events (event_id, visitor_id, name, params, url, occurred_at, received_at)
SELECT DISTINCT ON (event_id) event_id, visitor_id, name, params, url, occurred_at, received_at
FROM input JOIN added USING (event_id)`

// Recorder は、イベントを PostgreSQL に記録する。
type Recorder struct {
	Pool *pgxpool.Pool
}

// Record は、events のうち初めて届いたイベントだけを記録する。
// 1 つの SQL 文で記録するので、イベント ID とイベントはすべて記録されるか、1 件も記録されないかのどちらかになる。
func (r *Recorder) Record(ctx context.Context, events []collect.Event) error {
	n := len(events)
	ids, visitorIDs, names, urls := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	params := make([]map[string]any, n)
	occurredAts, receivedAts := make([]time.Time, n), make([]time.Time, n)
	for i, e := range events {
		ids[i], visitorIDs[i], names[i], urls[i] = e.ID, e.VisitorID, e.Name, e.URL
		params[i] = e.Params
		occurredAts[i], receivedAts[i] = e.OccurredAt, e.ReceivedAt
	}
	_, err := r.Pool.Exec(ctx, recordSQL, ids, visitorIDs, names, params, urls, occurredAts, receivedAts)
	return err
}

// DeleteExpiredEventIDs は、now の 15 分より前に届いたイベント ID を recent_event_ids から削除する。
func (r *Recorder) DeleteExpiredEventIDs(ctx context.Context, now time.Time) error {
	_, err := r.Pool.Exec(ctx, "DELETE FROM recent_event_ids WHERE received_at < $1", now.Add(-eventIDRetention))
	return err
}
