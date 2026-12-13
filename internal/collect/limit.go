package collect

import "net/http"

// LimitConcurrency は、同時に処理するリクエストを n 件までにし、超えたリクエストには待たせずに 503 を返す。
func LimitConcurrency(n int, next http.Handler) http.Handler {
	slots := make(chan struct{}, n)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			next.ServeHTTP(w, r)
		default:
			w.Header().Set("Retry-After", "1")
			http.Error(w, "too many requests are being processed", http.StatusServiceUnavailable)
		}
	})
}
