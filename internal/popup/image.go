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
	// maxImageWidth は、幅 480 CSS ピクセルのテンプレートを、1 CSS ピクセルを 2 画素で描く画面で表示するのに足りる幅である。
	maxImageWidth = 960
	// maxImageBytes は、macOS の Finder と同じく 1KB を 1000 バイトとして数えた 200KB である。
	maxImageBytes = 200_000
)

// imageTooLargeMessage は、バイト数が上限を超える画像を受け付けないときに、担当者に示す文である。
var imageTooLargeMessage = fmt.Sprintf("画像のバイト数は %dKB（%d バイト）以下にしてください。写真は JPEG か WebP で保存すると小さくなります。", maxImageBytes/1000, maxImageBytes)

// contentTypes は、受け付ける画像の形式と、その画像を返すときの Content-Type である。
var contentTypes = map[string]string{
	"jpeg": "image/jpeg",
	"png":  "image/png",
	"gif":  "image/gif",
	"webp": "image/webp",
}

// uploadedImage は、担当者がアップロードした画像である。
type uploadedImage struct {
	hash          [sha256.Size]byte
	contentType   string
	content       []byte
	width, height int
}

// checkImage は、content が受け付ける形式で、幅とバイト数が上限以下の画像なら、その画像を返す。
// 受け付けなければ、formError を返す。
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
