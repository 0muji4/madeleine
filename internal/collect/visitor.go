package collect

import (
	"crypto/rand"
	"net/http"
	"time"
)

// visitorCookie は、ビジター ID を保持する Cookie の名前である。
const visitorCookie = "madeleine_vid"

// visitorCookieMaxAge は、ビジター ID の Cookie の有効期限である。
// Chrome は、Cookie の有効期限を 400 日までに制限する。
const visitorCookieMaxAge = 400 * 24 * time.Hour

// visitorID は、Cookie のビジター ID を返す。Cookie にビジター ID がなければ、新しく発行する。
// どちらの場合も、レスポンスの Set-Cookie でビジター ID を設定し直す。Safari は、ページと IP アドレスが
// 一致しないレスポンスで設定した Cookie の有効期限を 7 日に制限するが、IP アドレスが一致するレスポンスで
// 設定し直すと、有効期限は元の長さに戻る。
func visitorID(w http.ResponseWriter, r *http.Request) string {
	var id string
	if c, err := r.Cookie(visitorCookie); err == nil {
		id = c.Value
	}
	if id == "" {
		// 128 ビット以上の乱数なので、発行済みのビジター ID と照らし合わせなくても重複しない。
		id = rand.Text()
	}
	http.SetCookie(w, &http.Cookie{
		Name:  visitorCookie,
		Value: id,
		// Web サイトの他のパスへのリクエストには、この Cookie を送らせない。
		Path:     "/madeleine/",
		MaxAge:   int(visitorCookieMaxAge.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	return id
}
