package popup

import (
	_ "embed"
	"html/template"
	"io"
	"net/http"
)

// formScript sends the entered values to the previews in the form.
//
//go:embed form.js
var formScript string

// previewScript draws a popup in a preview with the code of the web SDK.
//
//go:embed preview.js
var previewScript string

var previewTemplate = template.Must(template.New("preview").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Preview</title>
<body data-website-origin="{{.}}">
<script src="/popups/preview.js"></script>
`))

// Preview shows the page in a preview, which draws the popup with the values that the form sends to it.
func (p *Pages) Preview(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, previewTemplate, p.WebsiteOrigin)
}

// ServeFormScript serves the script of the form.
func ServeFormScript(w http.ResponseWriter, r *http.Request) {
	serveScript(w, formScript)
}

// ServePreviewScript serves the script of the page in a preview.
func ServePreviewScript(w http.ResponseWriter, r *http.Request) {
	serveScript(w, previewScript)
}

func serveScript(w http.ResponseWriter, script string) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	// Writing fails only when the browser closed the connection.
	_, _ = io.WriteString(w, script)
}
