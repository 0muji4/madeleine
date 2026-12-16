// Package record は、配信サーバーが受け取ったイベントを PostgreSQL に記録する。
package record

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// eventIDRetention は、同じイベントの 2 回目が届くまでの 11 分に余裕を足した値である。
// collect が 11 分より古いイベントを除くので、2 回目は 1 回目から 11 分以内に届く。
const eventIDRetention = 15 * time.Minute

// recordSQL は、recent_event_ids にイベント ID を追加できたイベントだけを events に記録し、記録したイベントの入力での位置を返す。
// 1 つのリクエストに同じイベント ID のイベントが 2 つあるときは、別のリクエストで届いたときと同じく、先のイベントを記録する。
const recordSQL = `
WITH input AS (
	SELECT *
	FROM unnest($1::uuid[], $2::text[], $3::text[], $4::jsonb[], $5::text[], $6::timestamptz[], $7::timestamptz[])
		WITH ORDINALITY AS input (event_id, visitor_id, name, params, url, occurred_at, received_at, position)
), added AS (
	INSERT INTO recent_event_ids (event_id, received_at)
	SELECT event_id, received_at FROM input
	ON CONFLICT DO NOTHING
	RETURNING event_id
), recorded AS (
	INSERT INTO events (event_id, visitor_id, name, params, url, occurred_at, received_at)
	SELECT DISTINCT ON (event_id) event_id, visitor_id, name, params, url, occurred_at, received_at
	FROM input JOIN added USING (event_id)
	ORDER BY event_id, position
	RETURNING event_id
)
SELECT min(position) FROM input JOIN recorded USING (event_id) GROUP BY event_id ORDER BY 1`

// Recorder は、イベントを PostgreSQL に記録する。
type Recorder struct {
	Pool *pgxpool.Pool
	// Recorded は、Record が新しく記録したイベントを、記録が確定した後に受け取る。
	Recorded func(events []collect.Event)
}

// Record は、events のうち初めて届いたイベントだけを 1 つの SQL 文で記録し、各ビジターの期間を events で区切り直す。
// 区切り直せなかったときは、SDK が再送する events で区切り直す。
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
	rows, err := r.Pool.Query(ctx, recordSQL, ids, visitorIDs, names, params, urls, occurredAts, receivedAts)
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
			// WITH ORDINALITY の位置は 1 から始まる。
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

// DeleteExpiredEventIDs は、now の 15 分より前に届いたイベント ID を recent_event_ids から削除する。
func (r *Recorder) DeleteExpiredEventIDs(ctx context.Context, now time.Time) error {
	_, err := r.Pool.Exec(ctx, "DELETE FROM recent_event_ids WHERE received_at < $1", now.Add(-eventIDRetention))
	return err
}

// CreateEventPartitions は、now の月と翌月の events のパーティションがなければ作る。
func (r *Recorder) CreateEventPartitions(ctx context.Context, now time.Time) error {
	// タイムゾーンの設定を変えても境界が変わらないように、UTC の月初で分ける。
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
