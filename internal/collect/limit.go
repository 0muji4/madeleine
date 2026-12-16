package collect

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// LimitConcurrency processes up to n requests at a time and returns 503 without waiting to the requests beyond that.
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
	// One tab sends up to 120 requests a minute at intervals of 0.5 seconds, plus one each time it becomes hidden.
	// The limit allows for two tabs in the same browser and for a tab that becomes hidden once a second.
	requestsPerVisitorPerMinute = 300
	// Keep the memory for the per-visitor counts within a fixed amount.
	maxCountedVisitors = 100_000
)

// LimitPerVisitor counts requests per minute for each visitor ID in the cookie and returns 429 to requests over the limit.
func LimitPerVisitor(next http.Handler) http.Handler {
	return &visitorLimiter{next: next, counts: map[string]int{}}
}

type visitorLimiter struct {
	next http.Handler

	mu     sync.Mutex
	minute time.Time
	counts map[string]int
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

// count counts a request of visitorID in the current minute. If it cannot count the request, it returns the time until the next minute and false.
func (l *visitorLimiter) count(visitorID string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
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
