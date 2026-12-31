package userproperty

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// maxBatchValues is the number of values from which a batch is stored in one transaction.
// Storing 10,000 values takes less than 0.1 seconds, so an import holds the rows and a connection of PostgreSQL only briefly.
const maxBatchValues = 10_000

// maxRowBytes is the maximum size of a row. Without it, a quotation mark that is not closed would load the rest of the file into memory.
const maxRowBytes = 1 << 20

// maxListedRows is the maximum number of rejected rows that an import lists. It counts the rows beyond it.
const maxListedRows = 1000

// rejectedRow is a row of a CSV file that was not imported.
type rejectedRow struct {
	// Line is the number of the line at which the row starts. The first line of the file is 1.
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// importResult is the result of importing a CSV file.
type importResult struct {
	Imported int `json:"imported"`
	// Rejected is the number of rows that were not imported, and Rows are the first maxListedRows of them.
	Rejected int           `json:"rejected"`
	Rows     []rejectedRow `json:"rows"`
}

// fileError is the error for a file that cannot be imported, or not beyond some row.
type fileError struct {
	// message is the message shown to the marketer.
	message string
}

func (e *fileError) Error() string {
	return "invalid CSV file: " + e.message
}

// importer stores the values in a CSV file in batches.
type importer struct {
	store Store
	setAt time.Time
	// names are the names of the user properties in the second and later columns.
	names  []string
	result importResult

	// batch are the values of the last batchRows rows, which are not stored yet.
	batch     []Value
	batchRows int
	// accepted is whether store accepted names.
	accepted bool
}

// importCSV stores the values in the CSV file file as set at setAt.
// The first row of the file has the names of the columns, and the first column has the user IDs.
// If file cannot be imported, the error is a *fileError or a *NamesError.
// The result is valid even with an error, because the rows that it counts as imported are already stored.
func importCSV(ctx context.Context, store Store, file io.Reader, setAt time.Time) (importResult, error) {
	rows, err := newRowReader(file)
	if err != nil {
		return importResult{}, err
	}
	header, err := rows.readHeader()
	if err != nil {
		return importResult{}, err
	}
	names, err := propertyNames(header)
	if err != nil {
		return importResult{}, err
	}
	im := &importer{store: store, setAt: setAt, names: names}
	err = im.importRows(ctx, rows)
	return im.result, err
}

func (im *importer) importRows(ctx context.Context, rows *rowReader) error {
	for {
		record, err := rows.read()
		if errors.Is(err, io.EOF) {
			return im.flush(ctx)
		}
		if parseErr, ok := errors.AsType[*csv.ParseError](err); ok {
			im.rejectUnparsed(parseErr, len(record))
			continue
		}
		if err != nil {
			return err
		}
		values, err := parseRow(im.names, record)
		if err != nil {
			im.reject(rows.line, 1, err.Error())
			continue
		}
		im.batch = append(im.batch, values...)
		im.batchRows++
		if len(im.batch) >= maxBatchValues {
			if err := im.flush(ctx); err != nil {
				return err
			}
		}
	}
}

// flush stores the batch in one transaction and empties it.
func (im *importer) flush(ctx context.Context) error {
	if im.batchRows == 0 {
		return nil
	}
	// Accept the names only when there is a row to store, because an accepted name cannot be removed.
	if !im.accepted {
		if err := im.store.AcceptUserPropertyNames(ctx, im.names); err != nil {
			return err
		}
		im.accepted = true
	}
	if err := im.store.SetUserPropertiesByUserID(ctx, im.batch, im.setAt); err != nil {
		return err
	}
	im.result.Imported += im.batchRows
	im.batch, im.batchRows = im.batch[:0], 0
	return nil
}

// reject counts n rows as not imported because of reason. The first of them starts at line.
func (im *importer) reject(line, n int, reason string) {
	im.result.Rejected += n
	if len(im.result.Rows) < maxListedRows {
		im.result.Rows = append(im.result.Rows, rejectedRow{Line: line, Reason: reason})
	}
}

// rejectUnparsed rejects the row that the CSV reader could not read because of err. columns is the number of columns in it.
func (im *importer) rejectUnparsed(err *csv.ParseError, columns int) {
	switch {
	case errors.Is(err, csv.ErrFieldCount):
		im.reject(err.StartLine, 1, fmt.Sprintf("the row has %d columns, but the first row has %d", columns, len(im.names)+1))
	case err.Line > err.StartLine:
		// A quotation mark that is not closed makes the following lines part of the row, so none of them were imported.
		im.reject(err.StartLine, err.Line-err.StartLine+1, fmt.Sprintf("a quotation mark is not closed, so the lines up to %d were not read", err.Line))
	default:
		im.reject(err.StartLine, 1, "the row has a quotation mark in a wrong position")
	}
}

// rowReader reads the rows of a CSV file.
type rowReader struct {
	limit *rowLimiter
	csv   *csv.Reader
	// line is the number of the line at which the last row without an error starts.
	line int
}

func newRowReader(file io.Reader) (*rowReader, error) {
	limit := &rowLimiter{reader: file, remaining: maxRowBytes}
	buffered := bufio.NewReader(limit)
	// Spreadsheet software can add a byte order mark to UTF-8 files.
	const bom = "\uFEFF"
	start, err := buffered.Peek(len(bom))
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if string(start) == bom {
		if _, err := buffered.Discard(len(bom)); err != nil {
			return nil, err
		}
	}
	reader := csv.NewReader(buffered)
	reader.ReuseRecord = true
	return &rowReader{limit: limit, csv: reader}, nil
}

// read returns the next row. The slice is valid until the next call.
// If the row is not in the CSV format, the error is a *csv.ParseError, and read can be called again for the next row.
func (r *rowReader) read() ([]string, error) {
	r.limit.remaining = maxRowBytes
	record, err := r.csv.Read()
	if errors.Is(err, errRowTooLong) {
		return nil, &fileError{message: fmt.Sprintf("The row after line %d is larger than 1 MB. Check whether a quotation mark in it is not closed.", r.line)}
	}
	if err != nil {
		return record, err
	}
	r.line, _ = r.csv.FieldPos(0)
	return record, nil
}

// readHeader returns the first row.
func (r *rowReader) readHeader() ([]string, error) {
	header, err := r.read()
	if errors.Is(err, io.EOF) {
		return nil, &fileError{message: "The file is empty."}
	}
	if _, ok := errors.AsType[*csv.ParseError](err); ok {
		return nil, &fileError{message: "The first row has a quotation mark in a wrong position."}
	}
	return header, err
}

var errRowTooLong = errors.New("the row is too long")

// rowLimiter returns errRowTooLong after it reads remaining bytes. The caller resets remaining for each row.
type rowLimiter struct {
	reader    io.Reader
	remaining int
}

func (l *rowLimiter) Read(p []byte) (int, error) {
	if l.remaining <= 0 {
		return 0, errRowTooLong
	}
	n, err := l.reader.Read(p)
	l.remaining -= n
	return n, err
}

// propertyNames returns the names of user properties in the second and later columns of header.
func propertyNames(header []string) ([]string, error) {
	if len(header) < 2 {
		return nil, &fileError{message: "The first row needs the names of user properties in the second and later columns, separated by commas."}
	}
	names := make([]string, 0, len(header)-1)
	for i, name := range header[1:] {
		if err := CheckName(name); err != nil {
			return nil, &fileError{message: fmt.Sprintf("Column %d of the first row, %q, cannot be a user property: %v.", i+2, name, err)}
		}
		if slices.Contains(names, name) {
			return nil, &fileError{message: fmt.Sprintf("The first row has more than one column named %q.", name)}
		}
		names = append(names, name)
	}
	return names, nil
}

// parseRow returns the values in record, whose columns are the user ID and the user properties names. An empty cell has no value.
func parseRow(names, record []string) ([]Value, error) {
	userID := record[0]
	if err := checkUserID(userID); err != nil {
		return nil, err
	}
	var values []Value
	for i, cell := range record[1:] {
		if cell == "" {
			continue
		}
		value := parseCell(cell)
		if err := CheckValue(value); err != nil {
			return nil, fmt.Errorf("%s: %w", names[i], err)
		}
		values = append(values, Value{UserID: userID, Name: names[i], Value: value})
	}
	return values, nil
}

// numberPattern matches an integer or a decimal without spaces or commas.
var numberPattern = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// parseCell returns cell as a float64 if it is a number, as a time.Time if it is an RFC 3339 time with a UTC offset, and as a string otherwise.
func parseCell(cell string) any {
	if t, err := time.Parse(time.RFC3339, cell); err == nil {
		return t
	}
	if !numberPattern.MatchString(cell) {
		return cell
	}
	// The only possible error is a number beyond the range of float64. ParseFloat then returns an infinity, which CheckValue rejects.
	number, _ := strconv.ParseFloat(cell, 64)
	return number
}
