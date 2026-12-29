package userproperty

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"time"
)

// maxFileMB is the maximum size of a CSV file in megabytes.
const maxFileMB = 100

const maxFileBytes = maxFileMB << 20

var importTemplate = template.Must(template.New("import").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Import user properties</title>
<h1>Import user properties</h1>
{{with .Message}}<p role="alert">{{.}}</p>
{{end}}{{with .Result}}<h2>Result</h2>
<p id="imported">{{.Imported}} {{if eq .Imported 1}}row was{{else}}rows were{{end}} imported.</p>
{{if .Rejected}}<p id="rejected">{{.Rejected}} {{if eq .Rejected 1}}row was{{else}}rows were{{end}} not imported. Correct them and upload the file again.{{if gt .Rejected (len .Rows)}} The table shows the first {{len .Rows}}.{{end}}</p>
<table>
<tr><th>Line</th><th>Reason</th></tr>
{{range .Rows}}<tr><td>{{.Line}}</td><td>{{.Reason}}</td></tr>
{{end}}</table>
{{end}}<h2>Upload a file</h2>
{{end}}<form method="post" action="/user-properties" enctype="multipart/form-data">
<p><label>CSV file <input type="file" name="file" accept=".csv,text/csv" required></label>
UTF-8, up to {{.MaxFileMB}} MB
<p><button>Import</button>
</form>
<p>The first row has the names of the columns. The first column has the user IDs, and the other columns have the values of the user properties with those names. For example:
<pre>user_id,rank,points
u-1001,gold,1200
u-2002,silver,300
</pre>
<p>A cell with only an integer or a decimal, such as 1200 or 12.5, is a number. A time with a UTC offset, such as 2026-12-01T09:00:00+09:00, is a time. Any other cell is a string. An empty cell does not change the value.
`))

type importData struct {
	// Message is the reason why the file, or the rest of it, was not imported.
	Message string
	// Result is nil before a file is uploaded.
	Result    *importResult
	MaxFileMB int
}

// Pages serves the page on which marketers import user properties from CSV files.
type Pages struct {
	store Store
	now   func() time.Time
}

// NewPages returns the page that imports user properties into store.
func NewPages(store Store) *Pages {
	return &Pages{store: store, now: time.Now}
}

// Form shows the form for uploading a CSV file.
func (p *Pages) Form(w http.ResponseWriter, r *http.Request) {
	renderImport(w, http.StatusOK, importData{})
}

// Import imports the uploaded CSV file and shows the result.
// It reads the file as it arrives, so that it needs neither memory nor a temporary file for the whole file.
func (p *Pages) Import(w http.ResponseWriter, r *http.Request) {
	receivedAt := p.now()
	status, data := p.importFile(w, r, receivedAt)
	// If the server responds and closes the connection while the browser is still sending the file, the browser shows an error instead of the response.
	// When reading the rest fails, the browser has already closed the connection and does not read the response.
	_, _ = io.Copy(io.Discard, r.Body)
	renderImport(w, status, data)
}

func (p *Pages) importFile(w http.ResponseWriter, r *http.Request, receivedAt time.Time) (int, importData) {
	tooLarge := fmt.Sprintf("The file is larger than %d MB. Split it into smaller files.", maxFileMB)
	// Reject the file before importing any row when the request says that it is too large. The rest of the form takes less than 4KiB.
	if r.ContentLength > maxFileBytes+4<<10 {
		return http.StatusRequestEntityTooLarge, importData{Message: tooLarge}
	}
	file, err := filePart(r)
	if err != nil {
		return http.StatusBadRequest, importData{Message: "Choose a CSV file."}
	}
	result, err := importCSV(r.Context(), p.store, http.MaxBytesReader(w, file, maxFileBytes), receivedAt)
	data := importData{Result: &result}
	if err == nil {
		return http.StatusOK, data
	}
	if invalid, ok := errors.AsType[*fileError](err); ok {
		data.Message = invalid.message
		return http.StatusBadRequest, data
	}
	if rejected, ok := errors.AsType[*NamesError](err); ok {
		data.Message = fmt.Sprintf("The import stopped because %v.", rejected)
		return http.StatusBadRequest, data
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		data.Message = tooLarge
		return http.StatusRequestEntityTooLarge, data
	}
	log.Printf("userproperty: importing a CSV file after %d rows: %v", result.Imported, err)
	data.Message = "The import stopped because of an error. Upload the file again."
	return http.StatusInternalServerError, data
}

// filePart returns the file in the form that r sends.
func filePart(r *http.Request) (*multipart.Part, error) {
	parts, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		part, err := parts.NextPart()
		if err != nil {
			return nil, err
		}
		// Browsers send a file input with no file chosen as a part with an empty file name.
		if part.FormName() == "file" && part.FileName() != "" {
			return part, nil
		}
	}
}

func renderImport(w http.ResponseWriter, status int, data importData) {
	data.MaxFileMB = maxFileMB
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := importTemplate.Execute(w, data); err != nil {
		log.Printf("userproperty: rendering the import page: %v", err)
	}
}
