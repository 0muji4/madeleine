package popup

import (
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// CI runs only the tests of the side that a change modifies, so popup_test.ts also compares the two.
func TestPopupCSSIsTheCSSOfTheSDK(t *testing.T) {
	const path = "../../sdk/web/src/popup.ts"
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(source), "const style = `\n")
	want, _, found := strings.Cut(rest, "`;")
	if !found {
		t.Fatalf("%s does not have the constant style", path)
	}

	if diff := cmp.Diff(want, popupCSS); diff != "" {
		t.Errorf("popup.css differs from the constant style in %s (-want +got):\n%s", path, diff)
	}
}

func TestPreview(t *testing.T) {
	tests := []struct {
		name  string
		popup Popup
		want  *previewData
	}{
		{
			name:  "nothing_entered",
			popup: Popup{Body: " \r\n"},
			want:  nil,
		},
		{
			name: "all_values",
			popup: Popup{
				Headline:    " Year-end sale now on ",
				Body:        "10% off everything.\r\nUntil December 31.",
				ImageHash:   strings.Repeat("0a", 32),
				ButtonLabel: "Shop the sale",
				ButtonURL:   " /sale?from=popup ",
			},
			want: &previewData{
				Headline:    "Year-end sale now on",
				Body:        "10% off everything.\r\nUntil December 31.",
				ImageURL:    "/madeleine/images/" + strings.Repeat("0a", 32),
				ButtonLabel: "Shop the sale",
				ButtonURL:   "https://www.example.com/sale?from=popup",
			},
		},
		{
			name:  "https_urls",
			popup: Popup{Headline: "Sale", ImageURL: "https://cdn.example.com/sale.png", ButtonURL: "https://shop.example.com/"},
			want:  &previewData{Headline: "Sale", ImageURL: "https://cdn.example.com/sale.png", ButtonURL: "https://shop.example.com/"},
		},
		{
			name:  "urls_that_cannot_be_registered",
			popup: Popup{Headline: "Sale", ImageURL: "http://cdn.example.com/sale.png", ButtonURL: "javascript:alert(1)"},
			want:  &previewData{Headline: "Sale"},
		},
		{
			name:  "path_to_another_host",
			popup: Popup{Headline: "Sale", ButtonURL: "//evil.example.com/"},
			want:  &previewData{Headline: "Sale"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formData{Popup: tt.popup, WebsiteOrigin: "https://www.example.com"}.Preview()

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Preview() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
