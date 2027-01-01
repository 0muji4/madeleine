package operator

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/0muji4/madeleine/internal/api"
)

// staticFiles has the script that draws the operator pages, the licenses of the packages in the script, and the icon.
//
//go:embed static
var staticFiles embed.FS

// pageTemplate is the same for every page. The script draws the page of the URL, and adds the nonce to its style elements.
var pageTemplate = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<meta name="color-scheme" content="light dark">
<title>Madeleine</title>
<link rel="icon" type="image/svg+xml" href="/static/operator/icon.svg">
<div id="root"></div>
<script src="/static/operator/operator.js" nonce="{{.}}"></script>
`))

// showPage returns the page of the URL. It has no data of users or popups, so it needs no login.
func showPage(w http.ResponseWriter, r *http.Request) {
	nonce := rand.Text()
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy+"; style-src 'nonce-"+nonce+"'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pageTemplate.Execute(w, nonce); err != nil {
		log.Printf("operator: rendering a page: %v", err)
	}
}

// serveStatic serves a file in staticFiles. Browsers keep the file, and ask at every use whether it changed.
func serveStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	content, err := staticFiles.ReadFile(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(content)))
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(content))
}

func showOperator(w http.ResponseWriter, r *http.Request, o operator) {
	api.WriteJSON(w, http.StatusOK, struct {
		Name string `json:"name"`
	}{o.Name})
}
