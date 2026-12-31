package popup

import (
	"embed"
	"html/template"
	"net/http"
)

// StaticFiles has the scripts of the form and of the page in a preview, in the directory static.
//
//go:embed static
var StaticFiles embed.FS

var previewTemplate = template.Must(template.New("preview").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Preview</title>
<body data-website-origin="{{.}}">
<script src="/static/preview.js"></script>
`))

// Preview shows the page in a preview, which draws the popup with the values that the form sends to it.
func (p *Pages) Preview(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, previewTemplate, p.WebsiteOrigin)
}
