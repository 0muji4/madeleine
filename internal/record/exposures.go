package record

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/export"
)

// Delivery is the delivery of a popup, and the conversion event that it is measured by.
type Delivery struct {
	PopupID string
	// The delivery period is from StartsAt up to just before EndsAt.
	StartsAt, EndsAt time.Time
	// ConversionEventName is empty if the popup has no conversion event.
	ConversionEventName  string
	ConversionWindowDays int
}

// conversionWindow returns the time after matching the delivery conditions in which a conversion event counts.
func (d Delivery) conversionWindow() time.Duration {
	return time.Duration(d.ConversionWindowDays) * 24 * time.Hour
}

// ExposedUser is a user who matched the delivery conditions of a popup.
type ExposedUser struct {
	// Holdout is whether the user is in the control group.
	Holdout bool
	// Converted is whether the user caused the conversion event within the conversion window.
	Converted bool
}

// Exposures finds the users who matched the delivery conditions of popups.
type Exposures struct {
	pool *pgxpool.Pool
	// readingFiles has room for the one call at a time that reads the exported files.
	readingFiles chan struct{}
}

// NewExposures returns the Exposures of the events recorded in the database of pool.
func NewExposures(pool *pgxpool.Pool) *Exposures {
	return &Exposures{pool: pool, readingFiles: make(chan struct{}, 1)}
}

// ListUsers returns the users who matched the delivery conditions of the popup of d in its delivery period, in the order in which they matched them,
// with whether each caused the conversion event within d.ConversionWindowDays after.
// A user is a user ID, or a visitor ID's period without a login, and counts from the user's earliest popup_impression or popup_holdout.
// It reads the events of dropped months from the exported files in storage, which is nil if there are none. If it cannot, it returns an *export.UnreadableError.
func (x *Exposures) ListUsers(ctx context.Context, storage export.Storage, d Delivery) ([]ExposedUser, error) {
	days, err := listDroppedDays(ctx, x.pool, d)
	if err != nil {
		return nil, err
	}
	if len(days) > 0 {
		// Wait before taking a connection, so that waiting pages do not leave the recording of events without connections.
		select {
		case x.readingFiles <- struct{}{}:
			defer func() { <-x.readingFiles }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var users []ExposedUser
	err = pgx.BeginTxFunc(ctx, x.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		// With this lock and one snapshot, each month stays either in events or in the exported files while the exporter drops months.
		if _, err := tx.Exec(ctx, `LOCK TABLE ONLY events IN ACCESS SHARE MODE`); err != nil {
			return err
		}
		days, err := listDroppedDays(ctx, tx, d)
		if err != nil {
			return err
		}
		if err := loadExportedEvents(ctx, tx, storage, d, days); err != nil {
			return err
		}
		users, err = queryExposedUsers(ctx, tx, d)
		return err
	})
	return users, err
}

// listDroppedDays returns, in chronological order, the days on which events that the results of d use can have occurred
// and whose events are only in the exported files, because the exporter dropped their month or is dropping it.
func listDroppedDays(ctx context.Context, db querier, d Delivery) ([]time.Time, error) {
	rows, err := db.Query(ctx, `
		SELECT day
		FROM exported_event_days
		WHERE day >= $1 AND day <= $2 AND NOT EXISTS (
			SELECT
			FROM pg_inherits JOIN pg_class ON pg_class.oid = inhrelid
			WHERE inhparent = 'events'::regclass AND NOT inhdetachpending AND relname = to_char(day, '"events_"YYYY_MM')
		)
		ORDER BY day`, d.StartsAt.UTC(), d.EndsAt.Add(d.conversionWindow()).UTC())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[time.Time])
}

// loadExportedEvents creates the temporary table exported_events of tx, and copies into it the events of days in storage that the results of d use.
func loadExportedEvents(ctx context.Context, tx pgx.Tx, storage export.Storage, d Delivery, days []time.Time) error {
	if _, err := tx.Exec(ctx, `
		CREATE TEMPORARY TABLE exported_events (
			visitor_id text NOT NULL,
			name text NOT NULL,
			params jsonb NOT NULL,
			occurred_at timestamptz NOT NULL
		) ON COMMIT DROP`); err != nil {
		return err
	}
	if len(days) == 0 {
		return nil
	}
	if storage == nil {
		return &export.UnreadableError{Days: days, Err: errors.New("no object storage is configured")}
	}
	var deliveryDays []time.Time
	for _, day := range days {
		if day.Before(d.EndsAt) {
			deliveryDays = append(deliveryDays, day)
		}
	}
	// The query of the results compares the popup ID itself. This only leaves out most events of other popups.
	mentionsPopup := func(ev export.Event) bool { return strings.Contains(ev.Params, d.PopupID) }
	if err := copyExportedEvents(ctx, tx, storage, deliveryDays, []string{"popup_impression", "popup_holdout"}, mentionsPopup); err != nil {
		return err
	}
	if d.ConversionEventName != "" {
		windows, err := listConversionWindows(ctx, tx, d, days[len(days)-1].AddDate(0, 0, 1))
		if err != nil {
			return err
		}
		if err := copyExportedEvents(ctx, tx, storage, days, []string{d.ConversionEventName}, windows.takeFirst); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `
		CREATE INDEX ON exported_events (visitor_id, name, occurred_at);
		ANALYZE exported_events`)
	return err
}

// copyExportedEvents copies the events of export.ReadEvents into exported_events.
func copyExportedEvents(ctx context.Context, tx pgx.Tx, storage export.Storage, days []time.Time, names []string, keep func(export.Event) bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	events := make(chan export.Event, 1000)
	read := make(chan error, 1)
	go func() {
		read <- export.ReadEvents(ctx, storage, days, names, keep, events)
		close(events)
	}()
	_, copyErr := tx.CopyFrom(ctx, pgx.Identifier{"exported_events"}, []string{"visitor_id", "name", "params", "occurred_at"},
		pgx.CopyFromFunc(func() ([]any, error) {
			ev, ok := <-events
			if !ok {
				return nil, nil
			}
			return []any{ev.VisitorID, ev.Name, ev.Params, ev.OccurredAt}, nil
		}))
	// Stop reading if copying failed, and wait until no goroutine uses storage.
	if copyErr != nil {
		cancel()
		<-read
		return copyErr
	}
	return <-read
}

// conversionWindow is the time in which a conversion event of a visitor ID counts, from from up to just before until.
type conversionWindow struct {
	from, until time.Time
	taken       atomic.Bool
}

// conversionWindows are the conversion windows of each visitor ID.
type conversionWindows map[string][]*conversionWindow

// takeFirst reports whether ev is the first event it is called with in a conversion window.
// One event per window tells whether the user converted, however often the users cause the conversion event.
func (w conversionWindows) takeFirst(ev export.Event) bool {
	for _, window := range w[ev.VisitorID] {
		if !ev.OccurredAt.Before(window.from) && ev.OccurredAt.Before(window.until) {
			return window.taken.CompareAndSwap(false, true)
		}
	}
	return false
}

// listConversionWindows returns the conversion windows of the users who matched the delivery conditions of d before before.
func listConversionWindows(ctx context.Context, tx pgx.Tx, d Delivery, before time.Time) (conversionWindows, error) {
	rows, err := tx.Query(ctx, exposedUsersSQL+`
		SELECT windows.visitor_id, windows.starts_at, windows.ends_at
		FROM users, LATERAL (`+conversionWindowsSQL+`) AS windows
		WHERE users.occurred_at < $5`, d.PopupID, d.StartsAt, d.EndsAt, d.ConversionWindowDays, before)
	if err != nil {
		return nil, err
	}
	windows := conversionWindows{}
	var visitorID string
	var from, until time.Time
	_, err = pgx.ForEachRow(rows, []any{&visitorID, &from, &until}, func() error {
		windows[visitorID] = append(windows[visitorID], &conversionWindow{from: from, until: until})
		return nil
	})
	return windows, err
}

// exposedUsersSQL starts a query with the users who matched the delivery conditions of the popup $1 at or after $2 and before $3,
// each from the earliest time they matched them, and with all_events, which has the events of the monthly tables and of the exported files.
const exposedUsersSQL = `
		WITH all_events AS NOT MATERIALIZED (
			SELECT visitor_id, name, params, occurred_at FROM events
			UNION ALL
			SELECT visitor_id, name, params, occurred_at FROM exported_events
		),
		exposures AS (
			SELECT
				e.name = 'popup_holdout' AS holdout, e.occurred_at, e.visitor_id,
				period.user_id, coalesce(period.started_at, '-infinity') AS started_at, period.ended_at
			FROM all_events AS e
			LEFT JOIN LATERAL (
				SELECT user_id, started_at, ended_at
				FROM user_periods
				WHERE visitor_id = e.visitor_id AND started_at <= e.occurred_at
				ORDER BY started_at DESC
				LIMIT 1
			) AS period ON true
			WHERE e.name IN ('popup_impression', 'popup_holdout') AND e.params ->> 'popup_id' = $1
				AND e.occurred_at >= $2 AND e.occurred_at < $3
		),
		users AS (
			SELECT DISTINCT ON (user_id, anonymous_visitor_id, anonymous_started_at) *
			FROM (
				SELECT
					*,
					CASE WHEN user_id IS NULL THEN visitor_id END AS anonymous_visitor_id,
					CASE WHEN user_id IS NULL THEN started_at END AS anonymous_started_at
				FROM exposures
			) AS keyed
			ORDER BY user_id, anonymous_visitor_id, anonymous_started_at, occurred_at
		)`

// conversionWindowsSQL selects, for a row of users in a query with exposedUsersSQL, the visitor IDs of the user
// and the times from starts_at up to just before ends_at in which their conversion events count. $4 is the days of the conversion window.
const conversionWindowsSQL = `
			SELECT
				visitor_id,
				greatest(users.occurred_at, started_at) AS starts_at,
				least(users.occurred_at + $4 * interval '24 hours', ended_at) AS ends_at
			FROM (
				SELECT visitor_id, started_at, ended_at FROM user_periods WHERE user_id = users.user_id
				UNION ALL
				SELECT users.visitor_id, users.started_at, users.ended_at WHERE users.user_id IS NULL
			) AS periods`

// queryExposedUsers returns the users of Exposures.ListUsers from events and exported_events.
func queryExposedUsers(ctx context.Context, tx pgx.Tx, d Delivery) ([]ExposedUser, error) {
	rows, err := tx.Query(ctx, exposedUsersSQL+`
		SELECT holdout, converted
		FROM users, LATERAL (
			SELECT EXISTS (
				SELECT
				FROM (`+conversionWindowsSQL+`) AS windows, LATERAL (
					SELECT
					FROM all_events
					WHERE visitor_id = windows.visitor_id AND name = $5
						AND occurred_at >= windows.starts_at AND occurred_at < windows.ends_at
					LIMIT 1
				) AS conversion
			) AS converted
		) AS result
		ORDER BY users.occurred_at`, d.PopupID, d.StartsAt, d.EndsAt, d.ConversionWindowDays, d.ConversionEventName)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ExposedUser, error) {
		var u ExposedUser
		err := row.Scan(&u.Holdout, &u.Converted)
		return u, err
	})
}
