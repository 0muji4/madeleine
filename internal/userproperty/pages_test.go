package userproperty

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestImportCSVReadsCells(t *testing.T) {
	setAt := time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		file string
		want []Value
	}{
		{name: "string_and_number", file: "user_id,rank,points\nu-1001,gold,1200\nu-2002,silver,12.5\n", want: []Value{
			{UserID: "u-1001", Name: "rank", Value: "gold"}, {UserID: "u-1001", Name: "points", Value: 1200.0},
			{UserID: "u-2002", Name: "rank", Value: "silver"}, {UserID: "u-2002", Name: "points", Value: 12.5},
		}},
		{name: "negative_number", file: "user_id,points\nu-1,-3\n", want: []Value{{UserID: "u-1", Name: "points", Value: -3.0}}},
		{name: "comma_in_quotes", file: "user_id,points\nu-1,\"1,200\"\n", want: []Value{{UserID: "u-1", Name: "points", Value: "1,200"}}},
		{name: "space_and_number", file: "user_id,points\nu-1, 1200\n", want: []Value{{UserID: "u-1", Name: "points", Value: " 1200"}}},
		{name: "exponent", file: "user_id,points\nu-1,1e5\n", want: []Value{{UserID: "u-1", Name: "points", Value: "1e5"}}},
		{name: "time", file: "user_id,registered_at\nu-1,2026-12-01T09:00:00+09:00\n", want: []Value{{UserID: "u-1", Name: "registered_at", Value: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}}},
		{name: "time_without_an_offset", file: "user_id,registered_at\nu-1,2026-12-01T09:00:00\n", want: []Value{{UserID: "u-1", Name: "registered_at", Value: "2026-12-01T09:00:00"}}},
		{name: "numeric_user_id", file: "user_id,rank\n0012,gold\n", want: []Value{{UserID: "0012", Name: "rank", Value: "gold"}}},
		{name: "empty_cell", file: "user_id,rank,points\nu-1,,5\n", want: []Value{{UserID: "u-1", Name: "points", Value: 5.0}}},
		{name: "byte_order_mark", file: "\uFEFFuser_id,rank\nu-1,gold\n", want: []Value{{UserID: "u-1", Name: "rank", Value: "gold"}}},
		{name: "byte_order_mark_and_quotes", file: "\uFEFF\"user_id\",\"rank\"\n\"u-1\",\"gold\"\n", want: []Value{{UserID: "u-1", Name: "rank", Value: "gold"}}},
		{name: "crlf_without_last_newline", file: "user_id,rank\r\nu-1,gold", want: []Value{{UserID: "u-1", Name: "rank", Value: "gold"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}

			result, err := importCSV(t.Context(), store, strings.NewReader(tt.file), setAt)

			if err != nil || result.Rejected > 0 {
				t.Fatalf("importCSV() = %+v, %v, want no rejected row", result, err)
			}
			if len(store.batches) != 1 {
				t.Fatalf("stored %d times, want once", len(store.batches))
			}
			if diff := cmp.Diff(tt.want, store.batches[0]); diff != "" {
				t.Errorf("values mismatch (-want +got):\n%s", diff)
			}
			if !store.setAts[0].Equal(setAt) {
				t.Errorf("set at %v, want %v", store.setAts[0], setAt)
			}
		})
	}
}

func TestImportCSVSkipsInvalidRows(t *testing.T) {
	file := strings.Join([]string{
		"user_id,rank,points",
		"u-1,gold,1",
		",gold,2",
		"u-3,gold",
		"u-4," + strings.Repeat("a", 101) + ",4",
		"u-5,\x8b\xe0,5",
		"u-6,go\"ld,6",
		"u-7,gold," + strings.Repeat("9", 400),
		"u-8,silver,8",
	}, "\n")
	store := &fakeStore{}
	want := []Value{
		{UserID: "u-1", Name: "rank", Value: "gold"}, {UserID: "u-1", Name: "points", Value: 1.0},
		{UserID: "u-8", Name: "rank", Value: "silver"}, {UserID: "u-8", Name: "points", Value: 8.0},
	}
	wantResult := importResult{Imported: 2, Rejected: 6, Rows: []rejectedRow{
		{Line: 3, Reason: "the user ID is empty"},
		{Line: 4, Reason: "the row has 2 columns, but the first row has 3"},
		{Line: 5, Reason: "rank: the string is longer than 100 characters"},
		{Line: 6, Reason: "rank: the text is not UTF-8"},
		{Line: 7, Reason: "the row has a quotation mark in a wrong position"},
		{Line: 8, Reason: "points: the number is out of range"},
	}}

	result, err := importCSV(t.Context(), store, strings.NewReader(file), time.Now())

	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(wantResult, result); diff != "" {
		t.Errorf("result mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([][]Value{want}, store.batches); diff != "" {
		t.Errorf("values mismatch (-want +got):\n%s", diff)
	}
}

func TestImportCSVRejectsFilesWithAnInvalidFirstRow(t *testing.T) {
	tests := []struct{ name, file string }{
		{name: "empty", file: ""},
		{name: "one_column", file: "user_id\nu-1\n"},
		{name: "semicolons", file: "user_id;rank\nu-1;gold\n"},
		{name: "invalid_name", file: "user_id,member rank\nu-1,gold\n"},
		{name: "column_without", file: "user_id,rank,\nu-1,gold,\n"},
		{name: "same_name_twice", file: "user_id,rank,rank\nu-1,gold,silver\n"},
		{name: "unterminated_cell", file: "user_id,\"rank\nu-1,gold\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}

			_, err := importCSV(t.Context(), store, strings.NewReader(tt.file), time.Now())

			if _, ok := errors.AsType[*fileError](err); !ok {
				t.Errorf("importCSV() = %v, want a *fileError", err)
			}
			if len(store.batches) > 0 {
				t.Errorf("stored %v, want nothing", store.batches)
			}
		})
	}
}

// csvFile returns a CSV file with n rows after the first row.
func csvFile(n int) string {
	var b strings.Builder
	b.WriteString("user_id,rank\n")
	for i := range n {
		fmt.Fprintf(&b, "u-%d,gold\n", i)
	}
	return b.String()
}

func TestImportCSVStoresRowsInBatchesOf10000Values(t *testing.T) {
	store := &fakeStore{}

	result, err := importCSV(t.Context(), store, strings.NewReader(csvFile(20_001)), time.Now())

	if err != nil || result.Imported != 20_001 {
		t.Fatalf("importCSV() = %+v, %v, want 20001 imported rows", result, err)
	}
	var sizes []int
	for _, batch := range store.batches {
		sizes = append(sizes, len(batch))
	}
	if diff := cmp.Diff([]int{10_000, 10_000, 1}, sizes); diff != "" {
		t.Errorf("values per batch mismatch (-want +got):\n%s", diff)
	}
	if got, want := store.batches[1][0].UserID, "u-10000"; got != want {
		t.Errorf("first user ID of the second batch = %q, want %q", got, want)
	}
}

func TestImportCSVKeepsARowWithSeveralValuesInOneBatch(t *testing.T) {
	const rows = 5001
	file := "user_id,rank,plan\n" + strings.Repeat("u-1,gold,free\n", rows)
	store := &fakeStore{}

	result, err := importCSV(t.Context(), store, strings.NewReader(file), time.Now())

	if err != nil || result.Imported != rows {
		t.Fatalf("importCSV() = %+v, %v, want %d imported rows", result, err, rows)
	}
	if len(store.batches) != 2 || len(store.batches[0]) != 10_000 || len(store.batches[1]) != 2 {
		t.Errorf("importCSV() stored %d batches, want 2 batches of 10000 and 2 values", len(store.batches))
	}
	if diff := cmp.Diff([]string{"rank", "plan"}, store.names); diff != "" {
		t.Errorf("accepted names mismatch (-want +got):\n%s", diff)
	}
}

func TestImportCSVDoesNotAcceptTheNamesOfAFileWithoutAValidRow(t *testing.T) {
	store := &fakeStore{}

	result, err := importCSV(t.Context(), store, strings.NewReader("user_id,rank\n,gold\n"), time.Now())

	if err != nil || result.Rejected != 1 {
		t.Fatalf("importCSV() = %+v, %v, want 1 rejected row", result, err)
	}
	if len(store.names) > 0 {
		t.Errorf("importCSV() accepted the names %v, want none", store.names)
	}
}

func TestImportCSVCountsTheLinesThatAnUnclosedQuotationMarkHides(t *testing.T) {
	tests := []struct {
		name string
		file string
		want importResult
	}{
		{name: "until_the_end", file: "user_id,rank\nu-1,gold\nu-2,\"gold\nu-3,gold\nu-4,gold\n",
			want: importResult{Imported: 1, Rejected: 3, Rows: []rejectedRow{{Line: 3, Reason: "a quotation mark is not closed, so the lines up to 5 were not read"}}}},
		{name: "until_the_next_quotation_mark", file: "user_id,rank\nu-1,\"gold\nu-2,\"gold\"\nu-3,gold\n",
			want: importResult{Imported: 1, Rejected: 2, Rows: []rejectedRow{{Line: 2, Reason: "a quotation mark is not closed, so the lines up to 3 were not read"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := importCSV(t.Context(), &fakeStore{}, strings.NewReader(tt.file), time.Now())

			if err != nil {
				t.Fatalf("importCSV() failed: %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("importCSV() result mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestImportCSVStopsAtARowLargerThan1MB(t *testing.T) {
	file := "user_id,rank\nu-1,gold\nu-2,\"gold\n" + strings.Repeat("u-3,gold\n", 1<<18)

	_, err := importCSV(t.Context(), &fakeStore{}, strings.NewReader(file), time.Now())

	invalid, ok := errors.AsType[*fileError](err)
	if !ok {
		t.Fatalf("importCSV() = %v, want a *fileError", err)
	}
	if !strings.Contains(invalid.message, "after line 2 ") {
		t.Errorf("importCSV() = %q, want the line before the row", invalid.message)
	}
}

func TestImportCSVDoesNotStoreARowCutByAnInterruptedUpload(t *testing.T) {
	store := &fakeStore{}
	interrupted := io.MultiReader(strings.NewReader("user_id,points\nu-1,1200\nu-2,12"), errorReader{io.ErrUnexpectedEOF})

	result, err := importCSV(t.Context(), store, interrupted, time.Now())

	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("importCSV() error = %v, want %v", err, io.ErrUnexpectedEOF)
	}
	if result.Imported != 0 || len(store.batches) > 0 {
		t.Errorf("imported %d rows and stored %v, want nothing", result.Imported, store.batches)
	}
}

// errorReader fails every Read with err.
type errorReader struct{ err error }

func (r errorReader) Read([]byte) (int, error) { return 0, r.err }

// importRequest returns a request that sends file with the name fileName, as browsers do.
func importRequest(t *testing.T, fileName, file string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatalf("creating the form: %v", err)
	}
	if _, err := io.WriteString(part, file); err != nil {
		t.Fatalf("writing the file into the form: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("closing the form: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/user-properties", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	return req
}

func TestPagesShowTheResultOfAnImport(t *testing.T) {
	tests := []struct {
		name       string
		fileName   string
		file       string
		store      *fakeStore
		wantStatus int
		want       []string
	}{
		{name: "imported", fileName: "ranks.csv", file: "user_id,rank\nu-1,gold\n,gold\n", store: &fakeStore{}, wantStatus: http.StatusOK,
			want: []string{"1 row was imported.", "1 row was not imported.", "<td>3</td><td>the user ID is empty</td>"}},
		{name: "many_rejected_rows", fileName: "ranks.csv", file: "user_id,rank\n" + strings.Repeat(",gold\n", 1001), store: &fakeStore{}, wantStatus: http.StatusOK,
			want: []string{"0 rows were imported.", "1001 rows were not imported.", "The table shows the first 1000."}},
		{name: "invalid_first_row", fileName: "ranks.csv", file: "user_id,<b>\nu-1,gold\n", store: &fakeStore{}, wantStatus: http.StatusBadRequest,
			want: []string{"Column 2 of the first row, &#34;&lt;b&gt;&#34;, cannot be a user property"}},
		{name: "no_file", fileName: "", store: &fakeStore{}, wantStatus: http.StatusBadRequest, want: []string{"Choose a CSV file."}},
		{name: "too_many_names", fileName: "ranks.csv", file: "user_id,rank\nu-1,gold\n", store: &fakeStore{acceptErr: &NamesError{Names: []string{"rank"}}}, wantStatus: http.StatusBadRequest,
			want: []string{"has no room for rank.", "0 rows were imported."}},
		{name: "failure_after_the_first_batch", fileName: "ranks.csv", file: csvFile(20_000), store: &fakeStore{setErr: errors.New("connection reset"), setErrAfter: 1}, wantStatus: http.StatusInternalServerError,
			want: []string{"The import stopped because of an error.", "10000 rows were imported."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			NewPages(tt.store).Import(rec, importRequest(t, tt.fileName, tt.file))

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			for _, want := range tt.want {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("the page does not contain %q:\n%.2000s", want, rec.Body)
				}
			}
		})
	}
}

func TestPagesRejectFilesLargerThan100MB(t *testing.T) {
	store := &fakeStore{}
	req := importRequest(t, "ranks.csv", "user_id,rank\nu-1,gold\n")
	req.ContentLength = 101 << 20
	rec := httptest.NewRecorder()

	NewPages(store).Import(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
	if len(store.batches) > 0 {
		t.Errorf("stored %v, want nothing", store.batches)
	}
}
