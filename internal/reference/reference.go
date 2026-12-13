// Package reference は、記録したイベントをエンジニアが参照するページを提供する。
package reference

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// DefaultAddr は、参照のページを提供するアドレスの既定値である。
const DefaultAddr = "127.0.0.1:8081"

// NewHandler は、参照のページを提供するハンドラーを返す。
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	return requireLoopbackHost(mux)
}

// requireLoopbackHost は、Host ヘッダーのホスト名がループバックアドレスか localhost のリクエストだけを next に渡す。
// DNS リバインディングで、エンジニアが開いた別の Web サイトがページを読むことを防ぐ。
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
