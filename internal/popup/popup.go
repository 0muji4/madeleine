// Package popup は、担当者がポップアップを登録するページと、ポップアップの画像を返すハンドラーを提供する。
package popup

import (
	"net/url"
	"strings"
	"time"
)

// Popup は、担当者が登録したポップアップである。
type Popup struct {
	ID       string `db:"popup_id"`
	Headline string `db:"headline"`
	Body     string `db:"body"`
	// ImageHash は、アップロードした画像の SHA-256 の 16 進数表記である。画像がなければ空である。
	ImageHash string `db:"image_hash"`
	// ImageURL は、メディアの配信先にある画像の https の URL である。ImageHash と同時には持たない。
	ImageURL    string `db:"image_url"`
	ButtonLabel string `db:"button_label"`
	ButtonURL   string `db:"button_url"`
	// Path は、ポップアップを表示するページの URL のパスである。
	Path string `db:"path"`
	// PathMatch は、Path との一致の仕方で、"exact" か "prefix" である。
	PathMatch    string    `db:"path_match"`
	StartsAt     time.Time `db:"starts_at"`
	EndsAt       time.Time `db:"ends_at"`
	RegisteredAt time.Time `db:"registered_at"`
}

// formError は、担当者が入力した値を受け付けない理由である。
type formError struct {
	// field は、受け付けない値の項目である。
	field string
	// message は、担当者に示す文である。
	message string
}

func (e *formError) Error() string {
	return "invalid " + e.field
}

// datetimeLayout は、input 要素の type="datetime-local" が送る日時の形式である。
const datetimeLayout = "2006-01-02T15:04"

// parseForm は、担当者が入力したフォームの値を、location の日時として解釈したポップアップにする。
// 値が正しくなければ、formError を返す。
func parseForm(form url.Values, location *time.Location) (Popup, error) {
	p := Popup{
		Headline:    strings.TrimSpace(form.Get("headline")),
		Body:        strings.TrimSpace(form.Get("body")),
		ImageURL:    strings.TrimSpace(form.Get("image_url")),
		ButtonLabel: strings.TrimSpace(form.Get("button_label")),
		ButtonURL:   strings.TrimSpace(form.Get("button_url")),
		Path:        strings.TrimSpace(form.Get("path")),
		PathMatch:   form.Get("path_match"),
	}
	if p.Headline == "" {
		return Popup{}, &formError{field: "headline", message: "見出しを入力してください。"}
	}
	// HTTPS のページが HTTP の画像を読み込むと、ブラウザは混在コンテンツとして扱う。
	if p.ImageURL != "" && !isHTTPSURL(p.ImageURL) {
		return Popup{}, &formError{field: "image_url", message: "画像の URL には、https で始まる URL を入力してください。"}
	}
	if p.ButtonLabel == "" {
		return Popup{}, &formError{field: "button_label", message: "ボタンの文言を入力してください。"}
	}
	// javascript: のような URL は、ボタンを押したユーザーのブラウザでスクリプトを動かす。
	if !isPath(p.ButtonURL) && !isHTTPSURL(p.ButtonURL) {
		return Popup{}, &formError{field: "button_url", message: "ボタンのリンク先には、/ で始まるパスか、https で始まる URL を入力してください。"}
	}
	if !isPath(p.Path) {
		return Popup{}, &formError{field: "path", message: "表示するページには、/ で始まるパスを入力してください。"}
	}
	if p.PathMatch != "exact" && p.PathMatch != "prefix" {
		return Popup{}, &formError{field: "path_match", message: "パスの一致の仕方を選んでください。"}
	}
	startsAt, err := time.ParseInLocation(datetimeLayout, form.Get("starts_at"), location)
	if err != nil {
		return Popup{}, &formError{field: "starts_at", message: "配信期間の開始日時を入力してください。"}
	}
	endsAt, err := time.ParseInLocation(datetimeLayout, form.Get("ends_at"), location)
	if err != nil {
		return Popup{}, &formError{field: "ends_at", message: "配信期間の終了日時を入力してください。"}
	}
	if !endsAt.After(startsAt) {
		return Popup{}, &formError{field: "ends_at", message: "配信期間の終了日時は、開始日時より後にしてください。"}
	}
	p.StartsAt, p.EndsAt = startsAt, endsAt
	return p, nil
}

// isHTTPSURL は、s がホストのある https の URL のときに true を返す。
func isHTTPSURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

// isPath は、s が / で始まる、同じオリジンのパスのときに true を返す。
func isPath(s string) bool {
	// ブラウザは \ を / として扱うので、/\ で始まるパスも別のホストを指す。
	if !strings.HasPrefix(s, "/") || strings.Contains(s, `\`) {
		return false
	}
	// url.Parse は、// で始まるパスのホストを Host に入れ、ブラウザが取り除くタブや改行のような制御文字を拒む。
	u, err := url.Parse(s)
	return err == nil && u.Host == ""
}
