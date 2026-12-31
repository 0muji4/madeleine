package popup

import (
	"embed"
	"html/template"
	"log"
	"net/http"
)

// StaticFiles has the script of the page in the preview, in the directory static.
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

// Preview shows the page in the preview, which draws the popup with the values that the form sends to it.
func (p *Pages) Preview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := previewTemplate.Execute(w, p.WebsiteOrigin); err != nil {
		log.Printf("popup: rendering the page in the preview: %v", err)
	}
}
