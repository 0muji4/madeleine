package popup

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

const (
	// maxImageWidth is enough width to show a 480 CSS pixel wide template on a screen that draws 1 CSS pixel with 2 device pixels.
	maxImageWidth = 960
	// maxImageBytes is 200KB, counting 1KB as 1000 bytes as the macOS Finder does.
	maxImageBytes = 200_000
)

// imageTooLargeMessage is the message shown to a marketer when an image is rejected because it is too large.
var imageTooLargeMessage = fmt.Sprintf("画像のバイト数は %dKB（%d バイト）以下にしてください。写真は JPEG か WebP で保存すると小さくなります。", maxImageBytes/1000, maxImageBytes)

// contentTypes maps the accepted image formats to the Content-Type returned with images of that format.
var contentTypes = map[string]string{
	"jpeg": "image/jpeg",
	"png":  "image/png",
	"gif":  "image/gif",
	"webp": "image/webp",
}

// uploadedImage is an image that a marketer uploaded.
type uploadedImage struct {
	hash          [sha256.Size]byte
	contentType   string
	content       []byte
	width, height int
}

// checkImage returns the image if content is in an accepted format and within the width and size limits.
// Otherwise it returns a formError.
func checkImage(content []byte) (uploadedImage, error) {
	if len(content) > maxImageBytes {
		return uploadedImage{}, &formError{field: "image", message: fmt.Sprintf("%sこの画像は %d バイトです。", imageTooLargeMessage, len(content))}
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	contentType, ok := contentTypes[format]
	if err != nil || !ok {
		return uploadedImage{}, &formError{field: "image", message: "画像は、JPEG、PNG、WebP、GIF のどれかにしてください。"}
	}
	if config.Width > maxImageWidth {
		return uploadedImage{}, &formError{field: "image", message: fmt.Sprintf("画像の幅は %d ピクセル以下にしてください。この画像の幅は %d ピクセルです。", maxImageWidth, config.Width)}
	}
	return uploadedImage{
		hash:        sha256.Sum256(content),
		contentType: contentType,
		content:     content,
		width:       config.Width,
		height:      config.Height,
	}, nil
}
