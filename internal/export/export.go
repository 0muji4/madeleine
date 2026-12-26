// Package export exports the events of each finished month to object storage as Parquet files, one file per day,
// and drops the monthly tables of events that it exported and that are older than the months of retention.
package export

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/parquet-go/parquet-go"

	"github.com/0muji4/madeleine/internal/retention"
)

// Storage stores files in object storage.
type Storage interface {
	// Put stores what body reads as the object key, replacing an object of the same key.
	Put(ctx context.Context, key string, body io.Reader) error
	// Open returns a reader of the object key and the size of the object. The reader uses ctx.
	Open(ctx context.Context, key string) (io.ReaderAt, int64, error)
}

// Exporter exports the events in Pool to Storage.
type Exporter struct {
	Pool    *pgxpool.Pool
	Storage Storage
}

// Event has the columns of an exported event that ReadEvents reads.
type Event struct {
	VisitorID  string    `parquet:"visitor_id"`
	Name       string    `parquet:"name"`
	Params     string    `parquet:"params,json"`
	OccurredAt time.Time `parquet:"occurred_at,timestamp(microsecond)"`
}

// event is a row of the exported files, with the columns of events.
type event struct {
	// The columns that ReadEvents reads come first, so that it reads them with one request per row group.
	Event
	EventID    [16]byte  `parquet:"event_id,uuid"`
	URL        string    `parquet:"url"`
	ScreenName string    `parquet:"screen_name"`
	ReceivedAt time.Time `parquet:"received_at,timestamp(microsecond)"`
}

// fileKey returns the object key of the file with the events that occurred on day.
func fileKey(day time.Time) string {
	return day.Format("events/year=2006/month=01/day=02.parquet")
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

// monthTablePattern matches the name of a monthly table of events, such as events_2027_01.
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
		if months[i], err = time.Parse("events_2006_01", name); err != nil {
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

// exportDay writes the events that occurred on day to Storage as a Parquet file, and records that the day is exported.
func (e *Exporter) exportDay(ctx context.Context, day time.Time) error {
	reader, writer := io.Pipe()
	written := make(chan struct{})
	go func() {
		writer.CloseWithError(e.writeDay(ctx, day, writer))
		close(written)
	}()
	err := e.Storage.Put(ctx, fileKey(day), reader)
	// Stop writing if Put stopped reading, and wait until the query releases its connection.
	reader.CloseWithError(io.ErrClosedPipe)
	<-written
	if err != nil {
		return err
	}
	_, err = e.Pool.Exec(ctx, `INSERT INTO exported_event_days (day, exported_at) VALUES ($1, now())`, day)
	return err
}

// rowGroupSize is the number of rows in a row group, the unit in which ReadEvents skips the events with other names.
const rowGroupSize = 100_000

// writeDay writes the events that occurred on day to w in Parquet, in the order of their names.
func (e *Exporter) writeDay(ctx context.Context, day time.Time, w io.Writer) error {
	// The BRIN index on the occurrence time narrows down the pages to read to those of the day.
	rows, err := e.Pool.Query(ctx, `
		SELECT event_id, visitor_id, name, params::text, url, screen_name, occurred_at, received_at
		FROM events WHERE occurred_at >= $1 AND occurred_at < $2
		ORDER BY name COLLATE "C"`, day, day.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	defer rows.Close()
	writer := parquet.NewGenericWriter[event](w, parquet.Compression(&parquet.Zstd), parquet.MaxRowsPerRowGroup(rowGroupSize))
	batch := make([]event, 0, 1000)
	for rows.Next() {
		var ev event
		if err := rows.Scan(&ev.EventID, &ev.VisitorID, &ev.Name, &ev.Params, &ev.URL, &ev.ScreenName, &ev.OccurredAt, &ev.ReceivedAt); err != nil {
			return err
		}
		batch = append(batch, ev)
		if len(batch) == cap(batch) {
			if _, err := writer.Write(batch); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if _, err := writer.Write(batch); err != nil {
		return err
	}
	return writer.Close()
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
	table := pgx.Identifier{month.Format("events_2006_01")}.Sanitize()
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
