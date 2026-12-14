//go:build integration

package popup

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestPagesRegisterAPopupAndListIt(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	mux := newMux(pool)
	form := url.Values{
		"headline":     {"年末セール開催中"},
		"body":         {"全品10%オフ。12月31日まで。"},
		"button_label": {"セール会場へ"},
		"button_url":   {"/sale"},
		"path":         {"/items/"},
		"path_match":   {"prefix"},
		"starts_at":    {"2026-12-20T00:00"},
		"ends_at":      {"2026-12-31T23:59"},
	}
	wantStartsAt := time.Date(2026, 12, 20, 0, 0, 0, 0, jst)
	wantEndsAt := time.Date(2026, 12, 31, 23, 59, 0, 0, jst)
	wantListed := []string{"年末セール開催中", "/items/（前方一致）", "2026-12-20 00:00 〜 2026-12-31 23:59"}

	rec := post(mux, "/popups", form)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /popups: status = %d, want %d\n%s", rec.Code, http.StatusSeeOther, rec.Body)
	}
	var startsAt, endsAt time.Time
	if err := pool.QueryRow(t.Context(), "SELECT starts_at, ends_at FROM popups").Scan(&startsAt, &endsAt); err != nil {
		t.Fatalf("reading the registered popup: %v", err)
	}
	if !startsAt.Equal(wantStartsAt) || !endsAt.Equal(wantEndsAt) {
		t.Errorf("POST /popups: stored period = %v to %v, want %v to %v", startsAt, endsAt, wantStartsAt, wantEndsAt)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/popups", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /popups: status = %d, want %d", rec.Code, http.StatusOK)
	}
	for _, want := range wantListed {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET /popups: body does not contain %q:\n%s", want, rec.Body)
		}
	}
}

func TestPagesRejectUnsafeButtonURLs(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	mux := newMux(pool)
	tests := []struct {
		name      string
		buttonURL string
	}{
		{name: "javascript", buttonURL: "javascript:alert(1)"},
		{name: "protocol_relative", buttonURL: "//evil.example/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := validForm()
			form.Set("button_url", tt.buttonURL)

			rec := post(mux, "/popups", form)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("POST /popups with button_url=%q: status = %d, want %d", tt.buttonURL, rec.Code, http.StatusBadRequest)
			}
		})
	}
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM popups").Scan(&n); err != nil {
		t.Fatalf("counting popups: %v", err)
	}
	if n != 0 {
		t.Errorf("POST /popups with unsafe button URLs registered %d popups, want 0", n)
	}
}

func TestPagesKeepRegisteredAtWhenChangingAPopup(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	mux := newMux(pool)
	id := storePopup(t, pool)
	target := "/popups/" + id
	form := validForm()
	form.Set("ends_at", "2026-12-25T23:59")
	wantEndsAt := time.Date(2026, 12, 25, 23, 59, 0, 0, jst)
	wantRegisteredAt := storedRegisteredAt

	rec := post(mux, target, form)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST %s: status = %d, want %d\n%s", target, rec.Code, http.StatusSeeOther, rec.Body)
	}
	var endsAt, registeredAt time.Time
	if err := pool.QueryRow(t.Context(), "SELECT ends_at, registered_at FROM popups").Scan(&endsAt, &registeredAt); err != nil {
		t.Fatalf("reading the changed popup: %v", err)
	}
	if !endsAt.Equal(wantEndsAt) {
		t.Errorf("POST %s: ends_at = %v, want %v", target, endsAt, wantEndsAt)
	}
	if !registeredAt.Equal(wantRegisteredAt) {
		t.Errorf("POST %s: registered_at = %v, want %v", target, registeredAt, wantRegisteredAt)
	}
}

func TestPagesShowTheFormOfAPopup(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	mux := newMux(pool)
	target := "/popups/" + storePopup(t, pool)
	wantBody := `name="starts_at" value="2026-12-20T00:00"`
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d", target, rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), wantBody) {
		t.Errorf("GET %s: body does not contain %q:\n%s", target, wantBody, rec.Body)
	}
}

func TestPagesReturnNotFoundForUnknownPopups(t *testing.T) {
	t.Parallel()
	mux := newMux(pgtest.NewPool(t))
	tests := []struct {
		name   string
		method string
		target string
	}{
		{name: "get_unknown_id", method: http.MethodGet, target: "/popups/00000000-0000-4000-8000-000000000000"},
		{name: "get_invalid_id", method: http.MethodGet, target: "/popups/not-a-uuid"},
		{name: "post_unknown_id", method: http.MethodPost, target: "/popups/00000000-0000-4000-8000-000000000000"},
		{name: "post_invalid_id", method: http.MethodPost, target: "/popups/not-a-uuid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.target, strings.NewReader(validForm().Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: status = %d, want %d", tt.method, tt.target, rec.Code, http.StatusNotFound)
			}
		})
	}
}

func newMux(pool *pgxpool.Pool) *http.ServeMux {
	pages := NewPages(pool, jst)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /popups", pages.List)
	mux.HandleFunc("GET /popups/new", pages.NewForm)
	mux.HandleFunc("POST /popups", pages.Create)
	mux.HandleFunc("GET /popups/{id}", pages.Edit)
	mux.HandleFunc("POST /popups/{id}", pages.Update)
	return mux
}

// storedRegisteredAt は、storePopup が保存するポップアップの登録日時である。
var storedRegisteredAt = time.Date(2026, 12, 14, 12, 0, 0, 0, jst)

// storePopup は、validForm と同じ値のポップアップを保存し、ID を返す。
func storePopup(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	err := pool.QueryRow(t.Context(), `
		INSERT INTO popups VALUES (
			gen_random_uuid(), '年末セール開催中', '全品10%オフ。12月31日まで。', NULL, NULL,
			'セール会場へ', '/sale', '/items/', 'prefix', '2026-12-20 00:00+09', '2026-12-31 23:59+09', $1)
		RETURNING popup_id::text`, storedRegisteredAt).Scan(&id)
	if err != nil {
		t.Fatalf("storing a popup: %v", err)
	}
	return id
}

func post(handler http.Handler, target string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
