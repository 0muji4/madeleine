package popup

import (
	_ "embed"
	"io"
	"net/http"
	"strings"
)

// popupCSS is the CSS with which the web SDK shows popups.
//
//go:embed popup.css
var popupCSS string

// previewCSS adds to popupCSS the widths of a popup on a computer and on a smartphone, and the color of a white page behind a popup.
// The width of a popup is the smaller of 480 pixels and 90% of the screen, and 351 pixels is 90% of 390 pixels.
var previewCSS = popupCSS + `.preview {
  display: inline-block;
  margin: 0 16px 16px 0;
  vertical-align: top;
}
.backdrop {
  padding: 24px;
  background: rgb(0 0 0 / 0.5);
}
.computer {
  width: 480px;
}
.smartphone {
  width: 351px;
}
`

// previewTemplate defines the template "preview", which shows a previewData.
// The elements in a popup are the ones that the web SDK creates. The shadow root keeps their CSS from changing the rest of the page.
const previewTemplate = `{{define "popup"}}<div class="popup">
<h2>{{.Headline}}</h2>
{{with .Body}}<p>{{.}}</p>
{{end}}{{with .ImageURL}}<img src="{{.}}" alt="">
{{end}}<a{{with .ButtonURL}} href="{{.}}" target="_blank" rel="noreferrer"{{end}}>{{.ButtonLabel}}</a>
<button type="button" aria-label="Close">×</button>
</div>{{end}}{{define "preview"}}<div><template shadowrootmode="open">
<link rel="stylesheet" href="/popups/preview.css">
<div class="preview">Computer<div class="backdrop computer">{{template "popup" .}}</div></div>
<div class="preview">Smartphone<div class="backdrop smartphone">{{template "popup" .}}</div></div>
</template></div>
{{end}}`

// previewData is the values of a popup that the preview shows.
type previewData struct {
	Headline string
	Body     string
	// ImageURL is empty if the popup has no image or its URL cannot be registered.
	ImageURL    string
	ButtonLabel string
	// ButtonURL is the URL that the button opens from the operator pages. It is empty if the entered URL cannot be registered.
	ButtonURL string
}

// Preview returns the preview of the entered popup. It returns nil if no value of the preview is entered.
func (d formData) Preview() *previewData {
	preview := previewData{
		Headline:    strings.TrimSpace(d.Popup.Headline),
		Body:        strings.TrimSpace(d.Popup.Body),
		ButtonLabel: strings.TrimSpace(d.Popup.ButtonLabel),
	}
	if imageURL := strings.TrimSpace(d.Popup.ImageURL); isHTTPSURL(imageURL) {
		preview.ImageURL = imageURL
	} else if d.Popup.ImageHash != "" {
		preview.ImageURL = "/madeleine/images/" + d.Popup.ImageHash
	}
	switch buttonURL := strings.TrimSpace(d.Popup.ButtonURL); {
	case isPath(buttonURL):
		preview.ButtonURL = d.WebsiteOrigin + buttonURL
	case isHTTPSURL(buttonURL):
		preview.ButtonURL = buttonURL
	}
	if preview == (previewData{}) {
		return nil
	}
	return &preview
}

// ServePreviewCSS serves the stylesheet of the preview.
func ServePreviewCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	// Writing fails only when the browser closed the connection.
	_, _ = io.WriteString(w, previewCSS)
}
