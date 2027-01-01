package record

import (
	"context"
	"fmt"
	"iter"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/export"
	"github.com/0muji4/madeleine/internal/retention"
)

// Exporter exports the events of each finished month to Storage, one file per day,
// and drops the monthly tables that it exported and that are older than the months of retention.
type Exporter struct {
	Pool    *pgxpool.Pool
	Storage export.Storage
}

// exportDelayDays is the 3 days of collect.MaxAge, plus 1 day for writes that commit late.
const exportDelayDays = 4

// Run exports the days not yet exported of the months that ended at least exportDelayDays days before now,
// and drops the tables of the months that ended at least the months of retention before now.
func (e *Exporter) Run(ctx context.Context, now time.Time) error {
	months, err := e.months(ctx)
	if err != nil {
		return err
	}
	for _, month := range months {
		end := month.AddDate(0, 1, 0)
		if now.Before(end.AddDate(0, 0, exportDelayDays)) {
			continue
		}
		if err := e.exportMonth(ctx, month); err != nil {
			return fmt.Errorf("exporting %s: %w", month.Format("2006-01"), err)
		}
		if !now.Before(end.AddDate(0, retention.Months, 0)) {
			if err := e.drop(ctx, month); err != nil {
				return fmt.Errorf("dropping %s: %w", month.Format("2006-01"), err)
			}
		}
	}
	return nil
}

// monthTablePattern matches the names in monthTableLayout.
var monthTablePattern = regexp.MustCompile(`^events_\d{4}_\d{2}$`)

// months returns the first instants of the months whose tables exist, including a table detached but not yet dropped.
func (e *Exporter) months(ctx context.Context) ([]time.Time, error) {
	rows, err := e.Pool.Query(ctx, `SELECT relname FROM pg_class WHERE relkind = 'r' AND relname ~ $1 ORDER BY relname`, monthTablePattern.String())
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	months := make([]time.Time, len(names))
	for i, name := range names {
		if months[i], err = time.Parse(monthTableLayout, name); err != nil {
			return nil, err
		}
	}
	return months, nil
}

// exportMonth exports the days of month that are not yet exported, in order.
func (e *Exporter) exportMonth(ctx context.Context, month time.Time) error {
	end := month.AddDate(0, 1, 0)
	rows, err := e.Pool.Query(ctx, `SELECT day FROM exported_event_days WHERE day >= $1 AND day < $2`, month, end)
	if err != nil {
		return err
	}
	days, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return err
	}
	exported := make(map[string]bool, len(days))
	for _, day := range days {
		exported[day.Format(time.DateOnly)] = true
	}
	for day := month; day.Before(end); day = day.AddDate(0, 0, 1) {
		if exported[day.Format(time.DateOnly)] {
			continue
		}
		if err := e.exportDay(ctx, day); err != nil {
			return err
		}
	}
	return nil
}

// exportDay writes the events that occurred on day to Storage, and records that the day is exported.
func (e *Exporter) exportDay(ctx context.Context, day time.Time) error {
	if err := export.WriteDay(ctx, e.Storage, day, e.eventsOn(ctx, day)); err != nil {
		return err
	}
	_, err := e.Pool.Exec(ctx, `INSERT INTO exported_event_days (day, exported_at) VALUES ($1, now())`, day)
	return err
}

// eventsOn returns the events that occurred on day, in the order of their names.
func (e *Exporter) eventsOn(ctx context.Context, day time.Time) iter.Seq2[export.Row, error] {
	return func(yield func(export.Row, error) bool) {
		// The BRIN index on the occurrence time narrows down the pages to read to those of the day.
		rows, err := e.Pool.Query(ctx, `
			SELECT event_id, visitor_id, name, params::text, url, screen_name, occurred_at, received_at
			FROM events WHERE occurred_at >= $1 AND occurred_at < $2
			ORDER BY name COLLATE "C"`, day, day.AddDate(0, 0, 1))
		if err != nil {
			yield(export.Row{}, err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var row export.Row
			err := rows.Scan(&row.EventID, &row.VisitorID, &row.Name, &row.Params, &row.URL, &row.ScreenName, &row.OccurredAt, &row.ReceivedAt)
			if !yield(row, err) || err != nil {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(export.Row{}, err)
		}
	}
}

// drop drops the table of month if all its days are exported.
// It detaches the table concurrently, so that recording events into the other months does not wait for the drop.
func (e *Exporter) drop(ctx context.Context, month time.Time) error {
	end := month.AddDate(0, 1, 0)
	var exported int
	if err := e.Pool.QueryRow(ctx, `SELECT count(*) FROM exported_event_days WHERE day >= $1 AND day < $2`, month, end).Scan(&exported); err != nil {
		return err
	}
	if exported != int(end.Sub(month).Hours()/24) {
		return fmt.Errorf("%d days of the month are exported", exported)
	}
	table := pgx.Identifier{month.Format(monthTableLayout)}.Sanitize()
	// A detach that stopped halfway leaves the table pending, and a detach that completed leaves no row.
	var pending bool
	err := e.Pool.QueryRow(ctx, `SELECT inhdetachpending FROM pg_inherits WHERE inhrelid = $1::regclass`, table).Scan(&pending)
	switch {
	case err == pgx.ErrNoRows:
	case err != nil:
		return err
	case pending:
		if _, err := e.Pool.Exec(ctx, "ALTER TABLE events DETACH PARTITION "+table+" FINALIZE"); err != nil {
			return err
		}
	default:
		if _, err := e.Pool.Exec(ctx, "ALTER TABLE events DETACH PARTITION "+table+" CONCURRENTLY"); err != nil {
			return err
		}
	}
	_, err = e.Pool.Exec(ctx, "DROP TABLE "+table)
	return err
}
