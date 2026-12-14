// Package operator は、運用者向けのページを提供するサーバーを守るハンドラーを作る。
// 運用者向けのページには認証がないので、配信サーバーはループバックアドレスでだけ提供する。
package operator

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// DefaultAddr は、運用者向けのページを提供するアドレスの既定値である。
const DefaultAddr = "127.0.0.1:8081"

// Protect は、Host ヘッダーのホスト名がループバックアドレスか localhost で、別のオリジンから送られていないリクエストだけを next に渡す。
func Protect(next http.Handler) http.Handler {
	// 運用者が開いた別の Web サイトが、運用者向けのページにフォームを送ってポップアップを書き換えることを防ぐ。
	return requireLoopbackHost(http.NewCrossOriginProtection().Handler(next))
}

// requireLoopbackHost は、Host ヘッダーのホスト名がループバックアドレスか localhost のリクエストだけを next に渡す。
// DNS リバインディングで、運用者が開いた別の Web サイトがページを読むことを防ぐ。
func requireLoopbackHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		addr, err := netip.ParseAddr(host)
		if !strings.EqualFold(host, "localhost") && (err != nil || !addr.IsLoopback()) {
			http.Error(w, "the host is not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
