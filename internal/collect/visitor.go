package collect

import (
	"crypto/rand"
	"net/http"
	"time"
)

const visitorCookie = "madeleine_vid"

// Chrome は、Cookie の有効期限を 400 日までに制限する。
const visitorCookieMaxAge = 400 * 24 * time.Hour

func setVisitorID(w http.ResponseWriter, r *http.Request) string {
	var id string
	if c, err := r.Cookie(visitorCookie); err == nil {
		id = c.Value
	}
	if id == "" {
		// 128 ビット以上の乱数なので、発行済みのビジター ID と照らし合わせなくても重複しない。
		id = rand.Text()
	}
	// Safari は、ページと IP アドレスが一致しないレスポンスで設定した Cookie の有効期限を 7 日に制限する。
	// Cookie にビジター ID があっても毎回設定し直し、IP アドレスが一致したレスポンスで有効期限を元に戻す。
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
