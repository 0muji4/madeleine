package popup

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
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

func init() {
	image.RegisterFormat("webp", "RIFF????WEBPVP8", nil, decodeWebPConfig)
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
	if err != nil {
		return uploadedImage{}, &formError{field: "image", message: "画像は、JPEG、PNG、WebP、GIF のどれかにしてください。"}
	}
	contentType, ok := contentTypes[format]
	if !ok {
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

// decodeWebPConfig は、WebP の画像の幅と高さを、最初のチャンクのヘッダーから読む。
// 標準ライブラリは WebP を読めず、受け付けるかを決めるには幅があれば足りる。
func decodeWebPConfig(r io.Reader) (image.Config, error) {
	var header [30]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return image.Config{}, err
	}
	chunk := header[20:]
	var width, height int
	switch string(header[12:16]) {
	case "VP8 ":
		// 非可逆圧縮のフレームは、3 バイトのフレームタグと開始コードの後に、14 ビットずつ幅と高さを持つ。
		if !bytes.Equal(chunk[3:6], []byte{0x9d, 0x01, 0x2a}) {
			return image.Config{}, errInvalidWebP
		}
		width = int(binary.LittleEndian.Uint16(chunk[6:8]) & 0x3fff)
		height = int(binary.LittleEndian.Uint16(chunk[8:10]) & 0x3fff)
	case "VP8L":
		// 可逆圧縮のフレームは、署名の後に、幅と高さから 1 を引いた値を 14 ビットずつ持つ。
		if chunk[0] != 0x2f {
			return image.Config{}, errInvalidWebP
		}
		bits := binary.LittleEndian.Uint32(chunk[1:5])
		width = int(bits&0x3fff) + 1
		height = int(bits>>14&0x3fff) + 1
	case "VP8X":
		// 拡張形式は、4 バイトのフラグの後に、キャンバスの幅と高さから 1 を引いた値を 24 ビットずつ持つ。
		width = int(uint32(chunk[4])|uint32(chunk[5])<<8|uint32(chunk[6])<<16) + 1
		height = int(uint32(chunk[7])|uint32(chunk[8])<<8|uint32(chunk[9])<<16) + 1
	default:
		return image.Config{}, errInvalidWebP
	}
	return image.Config{Width: width, Height: height}, nil
}

var errInvalidWebP = errors.New("invalid WebP header")
