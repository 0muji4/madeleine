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

// period is a row of user_periods. The zero value of startedAt represents -infinity, and an empty userID represents NULL.
type period struct {
	startedAt time.Time
	userID    string
}

// split adds events to the latest period and returns the updated latest period and the periods that events started, in order of start.
func split(latest period, events []collect.Event) []period {
	periods := []period{latest}
	for _, e := range slices.SortedStableFunc(slices.Values(events), func(a, b collect.Event) int {
		return a.OccurredAt.Compare(b.OccurredAt)
	}) {
		current := &periods[len(periods)-1]
		// An event of a period that has already ended, which arrived late because of a retry, does not change the periods.
		if e.OccurredAt.Before(current.startedAt) {
			continue
		}
		switch {
		case current.userID == "" && e.UserID != "":
			current.userID = e.UserID
		case current.userID != "" && e.UserID != current.userID && e.OccurredAt.Equal(current.startedAt):
			// Only one period starts at a given time, so use the user ID of the later event at the same time.
			current.userID = e.UserID
		case current.userID != "" && e.UserID != current.userID:
			periods = append(periods, period{startedAt: e.OccurredAt, userID: e.UserID})
		}
	}
	return periods
}

// updatePeriods splits the latest period of the visitor visitorID again by events and saves the result.
// When the split changes, it takes a per-visitor lock and reads again, so that requests from several tabs of the same visitor do not split it at the same time.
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

// querier is a *pgxpool.Pool or a pgx.Tx.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// latestPeriod returns the latest period of the visitor visitorID. If the visitor has no period yet, it returns the zero period.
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
	// A Time of -infinity is the zero value, so the startedAt of the first period is the zero value.
	p.startedAt = startedAt.Time
	return p, nil
}

// savePeriods saves periods of the visitor visitorID. Each period ends at the start of the next one, and the last period has not ended.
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
