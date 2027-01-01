// Package export writes the events of each day to object storage as a Parquet file, and reads them back.
package export

import (
	"context"
	"io"
	"iter"
	"time"

	"github.com/parquet-go/parquet-go"
)

// Storage stores files in object storage.
type Storage interface {
	// Put stores what body reads as the object key, replacing an object of the same key.
	Put(ctx context.Context, key string, body io.Reader) error
	// Open returns a reader of the object key and the size of the object. The reader uses ctx.
	Open(ctx context.Context, key string) (io.ReaderAt, int64, error)
}

// Event has the columns of an exported event that ReadEvents reads.
type Event struct {
	VisitorID  string    `parquet:"visitor_id"`
	Name       string    `parquet:"name"`
	Params     string    `parquet:"params,json"`
	OccurredAt time.Time `parquet:"occurred_at,timestamp(microsecond)"`
}

// Row is a row of the exported files, with all the columns of an event.
type Row struct {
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

// WriteDay stores in storage the file of the events that occurred on day. rows yields them in the order of their names.
func WriteDay(ctx context.Context, storage Storage, day time.Time, rows iter.Seq2[Row, error]) error {
	reader, writer := io.Pipe()
	written := make(chan struct{})
	go func() {
		writer.CloseWithError(write(writer, rows))
		close(written)
	}()
	err := storage.Put(ctx, fileKey(day), reader)
	// Stop writing if Put stopped reading, and wait until rows releases what it reads from.
	reader.CloseWithError(io.ErrClosedPipe)
	<-written
	return err
}

// rowGroupSize is the number of rows in a row group, the unit in which ReadEvents skips the events with other names.
const rowGroupSize = 100_000

// write writes rows to w in Parquet.
func write(w io.Writer, rows iter.Seq2[Row, error]) error {
	writer := parquet.NewGenericWriter[Row](w, parquet.Compression(&parquet.Zstd), parquet.MaxRowsPerRowGroup(rowGroupSize))
	batch := make([]Row, 0, 1000)
	for row, err := range rows {
		if err != nil {
			return err
		}
		batch = append(batch, row)
		if len(batch) == cap(batch) {
			if _, err := writer.Write(batch); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if _, err := writer.Write(batch); err != nil {
		return err
	}
	return writer.Close()
}
