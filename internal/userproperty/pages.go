package userproperty

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/0muji4/madeleine/internal/api"
)

// maxFileMB is the maximum size of a CSV file in megabytes.
const maxFileMB = 100

const maxFileBytes = maxFileMB << 20

// importResponse is the result of an import that the page shows.
type importResponse struct {
	// Message is the reason why the file, or the rest of it, was not imported. It is empty if the import read the whole file.
	Message string `json:"message"`
	importResult
}

// Pages imports the user properties in the CSV files that marketers upload on the operator pages.
type Pages struct {
	store Store
	now   func() time.Time
}

// NewPages returns the Pages that imports user properties into store.
func NewPages(store Store) *Pages {
	return &Pages{store: store, now: time.Now}
}

// Import imports the CSV file that is the body of the request, and returns the result.
// It reads the file as it arrives, so that it needs neither memory nor a temporary file for the whole file.
func (p *Pages) Import(w http.ResponseWriter, r *http.Request) {
	receivedAt := p.now()
	status, res := p.importFile(w, r, receivedAt)
	// If the server responds and closes the connection while the browser is still sending the file, the script gets an error instead of the response.
	// When reading the rest fails, the browser has already closed the connection and does not read the response.
	_, _ = io.Copy(io.Discard, r.Body)
	if res.Rows == nil {
		res.Rows = []rejectedRow{}
	}
	api.WriteJSON(w, status, res)
}

func (p *Pages) importFile(w http.ResponseWriter, r *http.Request, receivedAt time.Time) (int, importResponse) {
	tooLarge := fmt.Sprintf("The file is larger than %d MB. Split it into smaller files.", maxFileMB)
	// Reject the file before importing any row when the request says that it is too large.
	if r.ContentLength > maxFileBytes {
		return http.StatusRequestEntityTooLarge, importResponse{Message: tooLarge}
	}
	result, err := importCSV(r.Context(), p.store, http.MaxBytesReader(w, r.Body, maxFileBytes), receivedAt)
	res := importResponse{importResult: result}
	if err == nil {
		return http.StatusOK, res
	}
	if invalid, ok := errors.AsType[*fileError](err); ok {
		res.Message = invalid.message
		return http.StatusBadRequest, res
	}
	if rejected, ok := errors.AsType[*NamesError](err); ok {
		res.Message = fmt.Sprintf("The import stopped because %v.", rejected)
		return http.StatusBadRequest, res
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		res.Message = tooLarge
		return http.StatusRequestEntityTooLarge, res
	}
	log.Printf("userproperty: importing a CSV file after %d rows: %v", result.Imported, err)
	res.Message = "The import stopped because of an error. Upload the file again."
	return http.StatusInternalServerError, res
}
