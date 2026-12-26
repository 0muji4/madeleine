package export

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/parquet-go/parquet-go"
)

const (
	// maxOpenFiles is the number of files that ReadEvents reads at the same time, mostly waiting for object storage.
	maxOpenFiles = 8
	// maxDecoders is the number of files that ReadEvents decodes at the same time, so that it leaves CPU for recording events.
	maxDecoders = 2
)

// UnreadableError reports the exported days whose files could not be read.
type UnreadableError struct {
	// Days are in chronological order.
	Days []time.Time
	// Err is the cause for one of Days.
	Err error
}

// Error implements error.
func (e *UnreadableError) Error() string {
	return fmt.Sprintf("reading the exported events of %s: %v", e.DayList(), e.Err)
}

// DayList returns Days as text, such as "2027-01-05, 2027-01-06".
func (e *UnreadableError) DayList() string {
	days := make([]string, len(e.Days))
	for i, day := range e.Days {
		days[i] = day.Format(time.DateOnly)
	}
	return strings.Join(days, ", ")
}

// Unwrap returns the cause.
func (e *UnreadableError) Unwrap() error { return e.Err }

// ReadEvents sends to events, in no particular order, the exported events that occurred on days, have one of names and for which keep returns true.
// It calls keep from several goroutines at the same time. If it cannot read some of days, it reads the others and returns an *UnreadableError.
func ReadEvents(ctx context.Context, storage Storage, days []time.Time, names []string, keep func(Event) bool, events chan<- Event) error {
	queue := make(chan time.Time)
	decoders := make(chan struct{}, maxDecoders)
	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		unreadable UnreadableError
	)
	for range min(maxOpenFiles, len(days)) {
		wg.Go(func() {
			for day := range queue {
				if err := readDay(ctx, storage, day, names, keep, events, decoders); err != nil {
					mu.Lock()
					unreadable.Days = append(unreadable.Days, day)
					unreadable.Err = err
					mu.Unlock()
				}
			}
		})
	}
	for _, day := range days {
		queue <- day
	}
	close(queue)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(unreadable.Days) > 0 {
		slices.SortFunc(unreadable.Days, time.Time.Compare)
		return &unreadable
	}
	return nil
}

// readDay sends to events the events of ReadEvents that occurred on day. It decodes them while it holds a place in decoders.
func readDay(ctx context.Context, storage Storage, day time.Time, names []string, keep func(Event) bool, events chan<- Event, decoders chan struct{}) error {
	object, size, err := storage.Open(ctx, fileKey(day))
	if err != nil {
		return err
	}
	reader := &spanReader{object: object}
	// The footer of a day with 30 million events is a few hundred kilobytes, so OptimisticRead reads it with one request.
	file, err := parquet.OpenFile(reader, size, parquet.SkipMagicBytes(true), parquet.SkipPageIndex(true), parquet.SkipBloomFilters(true),
		parquet.OptimisticRead(true), parquet.ReadBufferSize(1<<20))
	if err != nil {
		return err
	}
	for i, group := range file.RowGroups() {
		start, end, ok := neededSpan(file, i, names)
		if !ok {
			continue
		}
		if err := reader.load(start, end); err != nil {
			return err
		}
		select {
		case decoders <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		kept, err := decode(group, names, keep)
		<-decoders
		if err != nil {
			return err
		}
		for _, ev := range kept {
			select {
			case events <- ev:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return nil
}

// eventSchema has the columns that ReadEvents reads.
var eventSchema = parquet.SchemaOf(Event{})

// neededSpan returns the range of bytes in file that contains the columns of eventSchema in the row group at index i.
// ok is false if the row group has no event with one of names.
func neededSpan(file *parquet.File, i int, names []string) (start, end int64, ok bool) {
	start = file.Size()
	for _, column := range file.Metadata().RowGroups[i].Columns {
		meta := &column.MetaData
		if _, needed := eventSchema.Lookup(meta.PathInSchema...); !needed {
			continue
		}
		if meta.PathInSchema[0] == "name" {
			lowest, highest := string(meta.Statistics.MinValue), string(meta.Statistics.MaxValue)
			ok = slices.ContainsFunc(names, func(name string) bool { return lowest <= name && name <= highest })
		}
		first := meta.DataPageOffset
		if meta.DictionaryPageOffset > 0 {
			first = min(first, meta.DictionaryPageOffset)
		}
		start, end = min(start, first), max(end, first+meta.TotalCompressedSize)
	}
	return start, end, ok
}

// decode returns the events in group that have one of names and for which keep returns true.
func decode(group parquet.RowGroup, names []string, keep func(Event) bool) ([]Event, error) {
	reader := parquet.NewGenericRowGroupReader[Event](group)
	defer reader.Close()
	var kept []Event
	batch := make([]Event, 1000)
	for {
		n, err := reader.Read(batch)
		for _, ev := range batch[:n] {
			if slices.Contains(names, ev.Name) && keep(ev) {
				kept = append(kept, ev)
			}
		}
		if errors.Is(err, io.EOF) {
			return kept, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// spanReader reads object, and keeps the range of bytes that was loaded last in memory.
type spanReader struct {
	object io.ReaderAt
	span   []byte
	start  int64
}

// load reads the bytes of the object from start up to just before end into memory.
func (r *spanReader) load(start, end int64) error {
	span := make([]byte, end-start)
	if n, err := r.object.ReadAt(span, start); n < len(span) {
		return err
	}
	r.span, r.start = span, start
	return nil
}

// ReadAt implements io.ReaderAt.
func (r *spanReader) ReadAt(p []byte, off int64) (int, error) {
	if off >= r.start && off+int64(len(p)) <= r.start+int64(len(r.span)) {
		return copy(p, r.span[off-r.start:]), nil
	}
	return r.object.ReadAt(p, off)
}
