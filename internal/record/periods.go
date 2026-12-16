package record

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/collect"
)

// period は、user_periods の 1 行である。startedAt のゼロ値は -infinity を、userID の空文字列は NULL を表す。
type period struct {
	startedAt time.Time
	userID    string
}

// split は、latest の期間に events を加え、更新した latest と、events で新しく始まった期間を、始まりの順に返す。
func split(latest period, events []collect.Event) []period {
	periods := []period{latest}
	for _, e := range slices.SortedStableFunc(slices.Values(events), func(a, b collect.Event) int {
		return a.OccurredAt.Compare(b.OccurredAt)
	}) {
		current := &periods[len(periods)-1]
		// 再送で遅れて届いた、すでに終わった期間のイベントは、期間を変えない。
		if e.OccurredAt.Before(current.startedAt) {
			continue
		}
		switch {
		case current.userID == "" && e.UserID != "":
			current.userID = e.UserID
		case current.userID != "" && e.UserID != current.userID && e.OccurredAt.Equal(current.startedAt):
			// 同じ時刻に始まる期間は 1 つだけなので、同じ時刻の後のイベントのユーザー ID にする。
			current.userID = e.UserID
		case current.userID != "" && e.UserID != current.userID:
			periods = append(periods, period{startedAt: e.OccurredAt, userID: e.UserID})
		}
	}
	return periods
}

// updatePeriods は、visitorID のビジターの最新の期間を events で区切り直して保存する。
// 同じビジターの複数のタブのリクエストが同時に区切り直さないように、区切りが変わるときは、ビジターごとのロックを取ってから読み直す。
func updatePeriods(ctx context.Context, pool *pgxpool.Pool, visitorID string, events []collect.Event) error {
	latest, err := latestPeriod(ctx, pool, visitorID)
	if err != nil {
		return err
	}
	if slices.Equal(split(latest, events), []period{latest}) {
		return nil
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", visitorID); err != nil {
			return err
		}
		latest, err := latestPeriod(ctx, tx, visitorID)
		if err != nil {
			return err
		}
		return savePeriods(ctx, tx, visitorID, split(latest, events))
	})
}

// querier は、latestPeriod をプールからもトランザクションからも呼べるようにする。
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// latestPeriod は、visitorID のビジターの最新の期間を返す。期間がまだなければ、ゼロ値の period を返す。
func latestPeriod(ctx context.Context, q querier, visitorID string) (period, error) {
	var startedAt pgtype.Timestamptz
	var p period
	err := q.QueryRow(ctx, `
		SELECT started_at, coalesce(user_id, '')
		FROM user_periods
		WHERE visitor_id = $1
		ORDER BY started_at DESC
		LIMIT 1`, visitorID).Scan(&startedAt, &p.userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return period{}, nil
	}
	if err != nil {
		return period{}, err
	}
	// -infinity の Time はゼロ値なので、最初の期間の startedAt はゼロ値になる。
	p.startedAt = startedAt.Time
	return p, nil
}

// savePeriods は、visitorID のビジターの periods を保存する。各期間は次の期間の始まりで終わり、最後の期間は終わっていない。
func savePeriods(ctx context.Context, tx pgx.Tx, visitorID string, periods []period) error {
	startedAts := make([]pgtype.Timestamptz, len(periods))
	endedAts := make([]pgtype.Timestamptz, len(periods))
	userIDs := make([]string, len(periods))
	for i, p := range periods {
		startedAts[i] = pgtype.Timestamptz{Time: p.startedAt, Valid: true}
		if p.startedAt.IsZero() {
			startedAts[i].InfinityModifier = pgtype.NegativeInfinity
		}
		if i+1 < len(periods) {
			endedAts[i] = pgtype.Timestamptz{Time: periods[i+1].startedAt, Valid: true}
		}
		userIDs[i] = p.userID
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO user_periods (visitor_id, started_at, ended_at, user_id)
		SELECT $1, started_at, ended_at, nullif(user_id, '')
		FROM unnest($2::timestamptz[], $3::timestamptz[], $4::text[]) AS p (started_at, ended_at, user_id)
		ON CONFLICT (visitor_id, started_at) DO UPDATE SET ended_at = excluded.ended_at, user_id = excluded.user_id`,
		visitorID, startedAts, endedAts, userIDs)
	return err
}
