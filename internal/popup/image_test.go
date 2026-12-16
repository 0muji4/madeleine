package popup

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestCheckImageAcceptsImages(t *testing.T) {
	tests := []struct {
		name            string
		content         []byte
		wantContentType string
		wantWidth       int
		wantHeight      int
	}{
		{name: "png_960_wide", content: encode(t, "png", 960, 540), wantContentType: "image/png", wantWidth: 960, wantHeight: 540},
		{name: "jpeg_960_wide", content: encode(t, "jpeg", 960, 540), wantContentType: "image/jpeg", wantWidth: 960, wantHeight: 540},
		{name: "gif_960_wide", content: encode(t, "gif", 960, 540), wantContentType: "image/gif", wantWidth: 960, wantHeight: 540},
		{name: "lossy_webp_960_wide", content: read(t, "testdata/lossy-960x540.webp"), wantContentType: "image/webp", wantWidth: 960, wantHeight: 540},
		{name: "lossy_webp_with_scaling_bits", content: setBits(read(t, "testdata/lossy-960x540.webp"), map[int]byte{27: 0xc0, 29: 0xc0}), wantContentType: "image/webp", wantWidth: 960, wantHeight: 540},
		{name: "lossless_webp_960_wide", content: read(t, "testdata/lossless-960x540.webp"), wantContentType: "image/webp", wantWidth: 960, wantHeight: 540},
		{name: "extended_webp_960_wide", content: read(t, "testdata/alpha-960x2.webp"), wantContentType: "image/webp", wantWidth: 960, wantHeight: 2},
		{name: "200000_bytes", content: pad(encode(t, "png", 10, 10), 200_000), wantContentType: "image/png", wantWidth: 10, wantHeight: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := uploadedImage{
				hash:        sha256.Sum256(tt.content),
				contentType: tt.wantContentType,
				content:     tt.content,
				width:       tt.wantWidth,
				height:      tt.wantHeight,
			}

			got, err := checkImage(tt.content)

			if err != nil {
				t.Fatalf("checkImage(%s) error = %v", tt.name, err)
			}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(uploadedImage{})); diff != "" {
				t.Errorf("checkImage(%s) returned unexpected difference (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestCheckImageRejectsImages(t *testing.T) {
	const tooWide = "The image must be 960 pixels wide or less. This image is 961 pixels wide."
	const unknownFormat = "The image must be JPEG, PNG, WebP or GIF."
	tests := []struct {
		name        string
		content     []byte
		wantMessage string
	}{
		{name: "png_961_wide", content: encode(t, "png", 961, 540), wantMessage: tooWide},
		{name: "jpeg_961_wide", content: encode(t, "jpeg", 961, 540), wantMessage: tooWide},
		{name: "lossless_webp_961_wide", content: read(t, "testdata/lossless-961x540.webp"), wantMessage: tooWide},
		{name: "animated_webp_961_wide", content: read(t, "testdata/animated-961x3.webp"), wantMessage: tooWide},
		{name: "lossy_webp_without_start_code", content: setBits(read(t, "testdata/lossy-960x540.webp"), map[int]byte{23: 0xff}), wantMessage: unknownFormat},
		{name: "lossless_webp_without_signature", content: setBits(read(t, "testdata/lossless-960x540.webp"), map[int]byte{20: 0xff}), wantMessage: unknownFormat},
		{name: "truncated_webp", content: read(t, "testdata/lossy-960x540.webp")[:24], wantMessage: unknownFormat},
		{name: "200001_bytes", content: pad(encode(t, "png", 10, 10), 200_001), wantMessage: "The image must be 200KB (200000 bytes) or smaller. Saving photos as JPEG or WebP makes them smaller. This image is 200001 bytes."},
		{name: "bmp", content: append([]byte("BM"), make([]byte, 60)...), wantMessage: unknownFormat},
		{name: "svg", content: []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><script>alert(1)</script></svg>`), wantMessage: unknownFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := checkImage(tt.content)

			got, ok := errors.AsType[*formError](err)
			if !ok {
				t.Fatalf("checkImage(%s) = %v, want a form error", tt.name, err)
			}
			if got.message != tt.wantMessage {
				t.Errorf("checkImage(%s) message = %q, want %q", tt.name, got.message, tt.wantMessage)
			}
		})
	}
}

// encode writes an image of width × height in format.
func encode(t *testing.T, format string, width, height int) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, width, height))
	var b bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&b, img)
	case "jpeg":
		err = jpeg.Encode(&b, img, nil)
	case "gif":
		err = gif.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatalf("encoding a %s image: %v", format, err)
	}
	return b.Bytes()
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("reading a test image: %v", err)
	}
	return b
}

// setBits returns content with the bits set in the byte at each position.
func setBits(content []byte, bits map[int]byte) []byte {
	b := bytes.Clone(content)
	for i, v := range bits {
		b[i] |= v
	}
	return b
}

// pad appends zeros to the image to make it n bytes. Decoders do not read past the end of an image.
func pad(content []byte, n int) []byte {
	return append(content, make([]byte, n-len(content))...)
}
