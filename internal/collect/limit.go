package collect

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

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

const (
	// SDK は最大 1 秒の間のイベントをまとめて送るので、1 つのタブが送るのは多くても 1 分間に 60 件である。
	// 120 件は、同じブラウザで 2 つのタブを開く場合を見込んだ値である。
	requestsPerVisitorPerMinute = 120
	// 1 分間に数えるビジター ID の上限で、ビジター ID ごとの数を保つメモリを一定の量に収める。
	maxCountedVisitors = 100_000
)

// LimitPerVisitor は、Cookie にビジター ID があるリクエストを、1 つのビジター ID あたり 1 分間に 120 件まで next に渡し、超えたリクエストには 429 を返す。
// 1 分間に 10 万個のビジター ID を数えた後は、まだ数えていないビジター ID のリクエストにも 429 を返す。
func LimitPerVisitor(next http.Handler) http.Handler {
	return newVisitorLimiter(next, time.Now)
}

type visitorLimiter struct {
	next http.Handler
	now  func() time.Time

	mu     sync.Mutex
	minute time.Time
	counts map[string]int
}

func newVisitorLimiter(next http.Handler, now func() time.Time) *visitorLimiter {
	return &visitorLimiter{next: next, now: now, counts: map[string]int{}}
}

func (l *visitorLimiter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(visitorCookie)
	if err != nil || !validVisitorID(c.Value) {
		l.next.ServeHTTP(w, r)
		return
	}
	if wait, ok := l.count(c.Value); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		http.Error(w, "too many requests for the visitor ID", http.StatusTooManyRequests)
		return
	}
	l.next.ServeHTTP(w, r)
}

// count は、visitorID のリクエストを今の 1 分間に数える。数えられないときは、次の 1 分間までの時間と false を返す。
func (l *visitorLimiter) count(visitorID string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if minute := now.Truncate(time.Minute); !minute.Equal(l.minute) {
		l.minute = minute
		clear(l.counts)
	}
	n, counted := l.counts[visitorID]
	if n >= requestsPerVisitorPerMinute || (!counted && len(l.counts) >= maxCountedVisitors) {
		return l.minute.Add(time.Minute).Sub(now), false
	}
	l.counts[visitorID] = n + 1
	return 0, true
}
