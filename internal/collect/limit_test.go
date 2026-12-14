package collect

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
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
		wg.Go(func() { handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, Path, nil)) })
		<-entered
	}

	rejected := make(chan *httptest.ResponseRecorder)
	go func() {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path, nil))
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
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path, nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("status after the requests finished = %d, want %d", rec.Code, http.StatusNoContent)
	}
}
