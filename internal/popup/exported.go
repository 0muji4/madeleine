package popup

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/0muji4/madeleine/internal/export"
)

// querier is a *pgxpool.Pool or a pgx.Tx.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// deliveryEnd returns the time just after the delivery period of p, which lasts until the end of the minute of p.EndsAt.
func (p Popup) deliveryEnd() time.Time {
	return p.EndsAt.Add(time.Minute)
}

// conversionWindow returns the time after matching the delivery conditions in which a conversion of p counts.
func (p Popup) conversionWindow() time.Duration {
	return time.Duration(p.ConversionWindowDays) * 24 * time.Hour
}

// listDroppedDays returns, in chronological order, the days on which events that the results of p use can have occurred
// and whose events are only in the exported files, because the exporter dropped their month or is dropping it.
func listDroppedDays(ctx context.Context, db querier, p Popup) ([]time.Time, error) {
	rows, err := db.Query(ctx, `
		SELECT day
		FROM exported_event_days
		WHERE day >= $1 AND day <= $2 AND NOT EXISTS (
			SELECT
			FROM pg_inherits JOIN pg_class ON pg_class.oid = inhrelid
			WHERE inhparent = 'events'::regclass AND NOT inhdetachpending AND relname = to_char(day, '"events_"YYYY_MM')
		)
		ORDER BY day`, p.StartsAt.UTC(), p.deliveryEnd().Add(p.conversionWindow()).UTC())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[time.Time])
}

// loadExportedEvents creates the temporary table exported_events of tx, and copies into it the events of days in storage that the results of p use.
func loadExportedEvents(ctx context.Context, tx pgx.Tx, storage export.Storage, p Popup, days []time.Time) error {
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
		if day.Before(p.deliveryEnd()) {
			deliveryDays = append(deliveryDays, day)
		}
	}
	// The query of the results compares the popup ID itself. This only leaves out most events of other popups.
	mentionsPopup := func(ev export.Event) bool { return strings.Contains(ev.Params, p.ID) }
	if err := copyExportedEvents(ctx, tx, storage, deliveryDays, []string{"popup_impression", "popup_holdout"}, mentionsPopup); err != nil {
		return err
	}
	if p.ConversionEventName != "" {
		windows, err := listConversionWindows(ctx, tx, p, days[len(days)-1].AddDate(0, 0, 1))
		if err != nil {
			return err
		}
		if err := copyExportedEvents(ctx, tx, storage, days, []string{p.ConversionEventName}, windows.takeFirst); err != nil {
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

// listConversionWindows returns the conversion windows of the users who matched the delivery conditions of p before before.
func listConversionWindows(ctx context.Context, tx pgx.Tx, p Popup, before time.Time) (conversionWindows, error) {
	rows, err := tx.Query(ctx, exposedUsersSQL+`
		SELECT windows.visitor_id, windows.starts_at, windows.ends_at
		FROM users, LATERAL (`+conversionWindowsSQL+`) AS windows
		WHERE users.occurred_at < $5`, p.ID, p.StartsAt, p.deliveryEnd(), p.ConversionWindowDays, before)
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

// listExposedUsers returns the users who matched the delivery conditions of p in its delivery period, in the order in which they matched them,
// with whether each caused p's conversion event within p.ConversionWindowDays after.
// A user is a user ID, or a visitor ID's period without a login, and counts from the user's earliest popup_impression or popup_holdout.
// It reads the events of dropped months from the exported files. If it cannot, it returns an *export.UnreadableError.
func (p *Pages) listExposedUsers(ctx context.Context, popup Popup) ([]exposedUser, error) {
	days, err := listDroppedDays(ctx, p.pool, popup)
	if err != nil {
		return nil, err
	}
	if len(days) > 0 {
		// Wait before taking a connection, so that waiting pages do not leave the recording of events without connections.
		select {
		case p.readingFiles <- struct{}{}:
			defer func() { <-p.readingFiles }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var users []exposedUser
	err = pgx.BeginTxFunc(ctx, p.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		// With this lock and one snapshot, each month stays either in events or in the exported files while the exporter drops months.
		if _, err := tx.Exec(ctx, `LOCK TABLE ONLY events IN ACCESS SHARE MODE`); err != nil {
			return err
		}
		days, err := listDroppedDays(ctx, tx, popup)
		if err != nil {
			return err
		}
		if err := loadExportedEvents(ctx, tx, p.Storage, popup, days); err != nil {
			return err
		}
		users, err = queryExposedUsers(ctx, tx, popup)
		return err
	})
	return users, err
}
