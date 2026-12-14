//go:build integration

package popup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"mime/multipart"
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
	id := storePopup(t, pool, nil)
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
	target := "/popups/" + storePopup(t, pool, nil)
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

func TestPagesStoreAnUploadedImageOnce(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	mux := newMux(pool)
	img := encode(t, "png", 960, 540)
	sum := sha256.Sum256(img)
	wantImages, wantPopups := 1, 2

	for range 2 {
		if rec := postMultipart(t, mux, "/popups", validForm(), img); rec.Code != http.StatusSeeOther {
			t.Fatalf("POST /popups with an image: status = %d, want %d\n%s", rec.Code, http.StatusSeeOther, rec.Body)
		}
	}

	var images, popups int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM images").Scan(&images); err != nil {
		t.Fatalf("counting images: %v", err)
	}
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM popups WHERE image_hash = $1", sum[:]).Scan(&popups); err != nil {
		t.Fatalf("counting popups: %v", err)
	}
	if images != wantImages || popups != wantPopups {
		t.Errorf("POST /popups twice with the same image: stored %d images and %d popups with it, want %d and %d", images, popups, wantImages, wantPopups)
	}
}

func TestPagesRejectImagesOverTheLimits(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	mux := newMux(pool)
	tests := []struct {
		name        string
		content     []byte
		wantMessage string
	}{
		{
			name:        "961_wide",
			content:     encode(t, "png", 961, 540),
			wantMessage: "画像の幅は 960 ピクセル以下にしてください。この画像の幅は 961 ピクセルです。",
		},
		{
			name:        "200001_bytes",
			content:     pad(encode(t, "png", 10, 10), 200_001),
			wantMessage: "画像のバイト数は 200KB（200000 バイト）以下にしてください。写真は JPEG か WebP で保存すると小さくなります。この画像は 200001 バイトです。",
		},
		{
			name:        "over_form_limit",
			content:     pad(encode(t, "png", 10, 10), 2<<20),
			wantMessage: "画像のバイト数は 200KB（200000 バイト）以下にしてください。写真は JPEG か WebP で保存すると小さくなります。",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postMultipart(t, mux, "/popups", validForm(), tt.content)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("POST /popups with a %s image: status = %d, want %d", tt.name, rec.Code, http.StatusBadRequest)
			}
			if !strings.Contains(rec.Body.String(), tt.wantMessage) {
				t.Errorf("POST /popups with a %s image: body does not contain %q:\n%s", tt.name, tt.wantMessage, rec.Body)
			}
		})
	}
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM popups) + (SELECT count(*) FROM images)").Scan(&n); err != nil {
		t.Fatalf("counting popups and images: %v", err)
	}
	if n != 0 {
		t.Errorf("POST /popups with images over the limits stored %d popups and images, want 0", n)
	}
}

func TestPagesStopReadingFormsOverTheLimit(t *testing.T) {
	t.Parallel()
	mux := newMux(pgtest.NewPool(t))
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	file, err := w.CreateFormFile("image", "large.png")
	if err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	if _, err := file.Write(make([]byte, 8<<20)); err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	counter := &countingReader{r: &body}
	req := httptest.NewRequest(http.MethodPost, "/popups", counter)
	req.Header.Set("Content-Type", w.FormDataContentType())
	const wantMaxRead = 2 << 20

	mux.ServeHTTP(httptest.NewRecorder(), req)

	if counter.n > wantMaxRead {
		t.Errorf("POST /popups with an 8MiB form: read %d bytes, want at most %d", counter.n, wantMaxRead)
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestPagesChangeTheImage(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	mux := newMux(pool)
	oldImage, newImage := encode(t, "png", 960, 540), encode(t, "gif", 960, 540)
	oldSum, newSum := sha256.Sum256(oldImage), sha256.Sum256(newImage)
	oldHash, newHash := hex.EncodeToString(oldSum[:]), hex.EncodeToString(newSum[:])
	tests := []struct {
		name     string
		image    []byte
		remove   bool
		wantHash string
	}{
		{name: "keep_uploaded_image", wantHash: oldHash},
		{name: "upload_new_image", image: newImage, wantHash: newHash},
		{name: "remove_uploaded_image", remove: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := storePopup(t, pool, oldImage)
			target := "/popups/" + id
			form := validForm()
			if tt.remove {
				form.Set("remove_image", "on")
			}

			rec := postMultipart(t, mux, target, form, tt.image)

			if rec.Code != http.StatusSeeOther {
				t.Fatalf("POST %s (%s): status = %d, want %d\n%s", target, tt.name, rec.Code, http.StatusSeeOther, rec.Body)
			}
			var hash string
			if err := pool.QueryRow(t.Context(), "SELECT coalesce(encode(image_hash, 'hex'), '') FROM popups WHERE popup_id = $1", id).Scan(&hash); err != nil {
				t.Fatalf("reading the changed popup: %v", err)
			}
			if hash != tt.wantHash {
				t.Errorf("POST %s (%s): image hash = %q, want %q", target, tt.name, hash, tt.wantHash)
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

// storePopup は、validForm と同じ値のポップアップを、image があればその画像とともに保存し、ID を返す。
func storePopup(t *testing.T, pool *pgxpool.Pool, image []byte) string {
	t.Helper()
	var hash []byte
	if image != nil {
		sum := sha256.Sum256(image)
		hash = sum[:]
		if _, err := pool.Exec(t.Context(), `INSERT INTO images VALUES ($1, 'image/png', $2, 960, 540) ON CONFLICT DO NOTHING`, hash, image); err != nil {
			t.Fatalf("storing an image: %v", err)
		}
	}
	var id string
	err := pool.QueryRow(t.Context(), `
		INSERT INTO popups VALUES (
			gen_random_uuid(), '年末セール開催中', '全品10%オフ。12月31日まで。', $1, NULL,
			'セール会場へ', '/sale', '/items/', 'prefix', '2026-12-20 00:00+09', '2026-12-31 23:59+09', $2)
		RETURNING popup_id::text`, hash, storedRegisteredAt).Scan(&id)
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

// postMultipart は、form と、image があれば画像のファイルを、ブラウザと同じく multipart/form-data で送る。
func postMultipart(t *testing.T, handler http.Handler, target string, form url.Values, image []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for name, values := range form {
		for _, v := range values {
			if err := w.WriteField(name, v); err != nil {
				t.Fatalf("creating a form: %v", err)
			}
		}
	}
	var file io.Writer
	var err error
	if image != nil {
		file, err = w.CreateFormFile("image", "sale.png")
	} else {
		// ファイルを選ばなかった入力欄も、ブラウザはファイル名が空のパートとして送る。
		file, err = w.CreateFormFile("image", "")
	}
	if err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	if _, err := file.Write(image); err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("creating a form: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, target, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
