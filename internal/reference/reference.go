// Package reference は、記録したイベントをエンジニアが参照するページを提供する。
package reference

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultAddr は、参照のページを提供するアドレスの既定値である。
const DefaultAddr = "127.0.0.1:8081"

// NewHandler は、pool のデータベースに記録したイベントを参照するページを提供するハンドラーを返す。
// ページで指定する日付は、location の日付として扱う。
func NewHandler(pool *pgxpool.Pool, location *time.Location) http.Handler {
	return requireLoopbackHost(newMux(pool, location))
}

func newMux(pool *pgxpool.Pool, location *time.Location) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /visitors", &visitorsHandler{pool: pool, location: location})
	mux.Handle("GET /visitors/{id}", &eventsHandler{pool: pool, location: location})
	return mux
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
