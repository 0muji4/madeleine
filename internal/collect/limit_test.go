package collect

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestLimitConcurrency(t *testing.T) {
	entered := make(chan struct{}, 3)
	release := make(chan struct{})
	handler := LimitConcurrency(2, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil))
		})
		<-entered
	}

	rejected := make(chan *httptest.ResponseRecorder)
	go func() {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil))
		rejected <- rec
	}()
	select {
	case <-entered:
		close(release)
		t.Fatal("the third request was processed while two requests were being processed")
	case rec := <-rejected:
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
		if got := rec.Header().Get("Retry-After"); got != "1" {
			t.Errorf("Retry-After = %q, want %q", got, "1")
		}
	}

	close(release)
	wg.Wait()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("status after the requests finished = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestLimitPerVisitorRejectsRequestsOver300PerMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter := LimitPerVisitor(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil)
		req.AddCookie(&http.Cookie{Name: visitorCookie, Value: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"})
		// The clock in synctest.Test starts at 00:00:00 and advances with time.Sleep.
		time.Sleep(30 * time.Second)
		for i := range 300 {
			rec := httptest.NewRecorder()
			limiter.ServeHTTP(rec, req)
			if rec.Code != http.StatusNoContent {
				t.Fatalf("request %d: status = %d, want %d", i+1, rec.Code, http.StatusNoContent)
			}
		}

		rec := httptest.NewRecorder()
		limiter.ServeHTTP(rec, req)
		if rec.Code != http.StatusTooManyRequests {
			t.Errorf("request 301: status = %d, want %d", rec.Code, http.StatusTooManyRequests)
		}
		if got := rec.Header().Get("Retry-After"); got != "30" {
			t.Errorf("request 301: Retry-After = %q, want %q", got, "30")
		}

		time.Sleep(30 * time.Second)
		rec = httptest.NewRecorder()
		limiter.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Errorf("request in the next minute: status = %d, want %d", rec.Code, http.StatusNoContent)
		}
	})
}

func TestLimitPerVisitorRejectsNewVisitorsAfter100000(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter := LimitPerVisitor(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		serve := func(visitorID string) int {
			req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil)
			req.AddCookie(&http.Cookie{Name: visitorCookie, Value: visitorID})
			rec := httptest.NewRecorder()
			limiter.ServeHTTP(rec, req)
			return rec.Code
		}
		first := rand.Text()
		if code := serve(first); code != http.StatusNoContent {
			t.Fatalf("the first visitor: status = %d, want %d", code, http.StatusNoContent)
		}
		for range 99_999 {
			if code := serve(rand.Text()); code != http.StatusNoContent {
				t.Fatalf("status = %d, want %d", code, http.StatusNoContent)
			}
		}

		if code := serve(rand.Text()); code != http.StatusTooManyRequests {
			t.Errorf("a new visitor after 100000 visitors: status = %d, want %d", code, http.StatusTooManyRequests)
		}
		if code := serve(first); code != http.StatusNoContent {
			t.Errorf("a counted visitor after 100000 visitors: status = %d, want %d", code, http.StatusNoContent)
		}
		time.Sleep(time.Minute)
		if code := serve(rand.Text()); code != http.StatusNoContent {
			t.Errorf("a new visitor in the next minute: status = %d, want %d", code, http.StatusNoContent)
		}
	})
}

func TestLimitPerVisitorPassesRequestsWithoutVisitorID(t *testing.T) {
	tests := []struct {
		name   string
		cookie []string
	}{
		{name: "no cookie"},
		{name: "malformed visitor ID", cookie: []string{visitorCookie + "=<script>"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limiter := LimitPerVisitor(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil)
			req.Header["Cookie"] = tt.cookie
			for i := range 301 {
				rec := httptest.NewRecorder()
				limiter.ServeHTTP(rec, req)
				if rec.Code != http.StatusNoContent {
					t.Fatalf("request %d: status = %d, want %d", i+1, rec.Code, http.StatusNoContent)
				}
			}
		})
	}
}
