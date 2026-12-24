package userproperty

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"time"
)

// batchRows is the number of rows that one transaction writes, so that an import does not hold a connection to PostgreSQL for long.
const batchRows = 10_000

// maxListedRows is the maximum number of rejected rows that an import lists. It counts the rows beyond it.
const maxListedRows = 1000

// rejectedRow is a row of a CSV file that was not imported.
type rejectedRow struct {
	// Line is the number of the line at which the row starts. The first line of the file is 1.
	Line   int
	Reason string
}

// importResult is the result of importing a CSV file.
type importResult struct {
	Imported int
	// Rejected is the number of rows that were not imported, and Rows are the first maxListedRows of them.
	Rejected int
	Rows     []rejectedRow
}

func (r *importResult) reject(line int, reason string) {
	r.Rejected++
	if len(r.Rows) < maxListedRows {
		r.Rows = append(r.Rows, rejectedRow{Line: line, Reason: reason})
	}
}

// headerError is the error for a file that cannot be imported because of its first row.
type headerError string

func (e headerError) Error() string { return string(e) }

// importCSV stores the values in the CSV file file as set at setAt.
// The first row of the file has the names of the columns, and the first column has the user IDs.
// If it returns an error, the rows counted in the result are already stored.
func importCSV(ctx context.Context, store Store, file io.Reader, setAt time.Time) (importResult, error) {
	var result importResult
	buffered := bufio.NewReader(file)
	// Spreadsheet software can add a byte order mark to UTF-8 files.
	if bom, _ := buffered.Peek(3); bytes.Equal(bom, []byte("\uFEFF")) {
		buffered.Discard(3)
	}
	reader := csv.NewReader(buffered)
	reader.ReuseRecord = true
	header, err := reader.Read()
	if _, ok := errors.AsType[*csv.ParseError](err); ok {
		return result, headerError("The first row of the file is not in the CSV format.")
	}
	if err == io.EOF {
		return result, headerError("The file is empty.")
	}
	if err != nil {
		return result, err
	}
	names, err := propertyNames(header)
	if err != nil {
		return result, err
	}

	var values []Value
	rows := 0
	flush := func() error {
		if rows == 0 {
			return nil
		}
		if err := store.SetUserPropertiesByUserID(ctx, names, values, setAt); err != nil {
			return err
		}
		result.Imported += rows
		values, rows = values[:0], 0
		return nil
	}
	for {
		record, err := reader.Read()
		if err == io.EOF {
			return result, flush()
		}
		if invalid, ok := errors.AsType[*csv.ParseError](err); ok {
			reason := "the row is not in the CSV format"
			if errors.Is(err, csv.ErrFieldCount) {
				reason = fmt.Sprintf("the row has %d columns, but the first row has %d", len(record), len(names)+1)
			}
			result.reject(invalid.StartLine, reason)
			continue
		}
		if err != nil {
			return result, err
		}
		rowValues, err := parseRow(names, record)
		if err != nil {
			line, _ := reader.FieldPos(0)
			result.reject(line, err.Error())
			continue
		}
		values = append(values, rowValues...)
		rows++
		if rows == batchRows {
			if err := flush(); err != nil {
				return result, err
			}
		}
	}
}

// propertyNames returns the names of user properties in the second and later columns of header.
func propertyNames(header []string) ([]string, error) {
	if len(header) < 2 {
		return nil, headerError("The first row of the file needs the names of user properties in the second and later columns, separated by commas.")
	}
	var names []string
	seen := map[string]bool{}
	for i, name := range header[1:] {
		if err := CheckName(name); err != nil {
			return nil, headerError(fmt.Sprintf("Column %d of the first row, %q, cannot be a user property: %v.", i+2, name, err))
		}
		if seen[name] {
			return nil, headerError(fmt.Sprintf("The first row has more than one column named %s.", name))
		}
		seen[name] = true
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

// parseCell returns cell as a float64 if it is a number, and as a string otherwise.
func parseCell(cell string) any {
	if !numberPattern.MatchString(cell) {
		return cell
	}
	// A number beyond the range of float64 becomes an infinity, which CheckValue rejects.
	number, _ := strconv.ParseFloat(cell, 64)
	return number
}
