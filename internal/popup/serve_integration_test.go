//go:build integration

package popup

import (
	"bytes"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/pgtest"
)

func TestImageHandlerReturnsAStoredImage(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	handler := NewImageHandler(pool)
	content := encode(t, "png", 960, 540)
	hash := storeImage(t, pool, content)
	target := "/madeleine/images/" + hash
	wantHeader := map[string]string{
		"Content-Type":           "image/png",
		"ETag":                   `"` + hash + `"`,
		"Cache-Control":          "public, max-age=31536000, immutable",
		"X-Content-Type-Options": "nosniff",
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.SetPathValue("hash", hash)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d", target, rec.Code, http.StatusOK)
	}
	if !bytes.Equal(rec.Body.Bytes(), content) {
		t.Errorf("GET %s: returned %d bytes, want the stored %d bytes", target, rec.Body.Len(), len(content))
	}
	gotHeader := map[string]string{}
	for name := range wantHeader {
		gotHeader[name] = rec.Header().Get(name)
	}
	if diff := cmp.Diff(wantHeader, gotHeader); diff != "" {
		t.Errorf("GET %s: unexpected header (-want +got):\n%s", target, diff)
	}
}

func TestImageHandlerReturnsNotModifiedForTheSameETag(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	handler := NewImageHandler(pool)
	content := encode(t, "png", 960, 540)
	hash := storeImage(t, pool, content)
	target := "/madeleine/images/" + hash
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.SetPathValue("hash", hash)
	req.Header.Set("If-None-Match", `"`+hash+`"`)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotModified {
		t.Errorf("GET %s with If-None-Match: status = %d, want %d", target, rec.Code, http.StatusNotModified)
	}
}

func TestImageHandlerReturnsNotFound(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	handler := NewImageHandler(pool)
	content := encode(t, "png", 960, 540)
	hash := storeImage(t, pool, content)
	tests := []struct {
		name string
		hash string
	}{
		{name: "unknown", hash: strings.Repeat("0", 64)},
		{name: "uppercase", hash: strings.ToUpper(hash)},
		{name: "short", hash: hash[:63]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := "/madeleine/images/" + tt.hash
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.SetPathValue("hash", tt.hash)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Errorf("GET %s: status = %d, want %d", target, rec.Code, http.StatusNotFound)
			}
		})
	}
}

func TestImageHandlerReturnsAnImageAgainWithoutPostgreSQL(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	handler := NewImageHandler(pool)
	content := encode(t, "png", 960, 540)
	hash := storeImage(t, pool, content)
	target := "/madeleine/images/" + hash
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.SetPathValue("hash", hash)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	pool.Close()
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s after closing the connections to PostgreSQL: status = %d, want %d", target, rec.Code, http.StatusOK)
	}
	if !bytes.Equal(rec.Body.Bytes(), content) {
		t.Errorf("GET %s after closing the connections to PostgreSQL: returned %d bytes, want the stored %d bytes", target, rec.Body.Len(), len(content))
	}
}

// storeImage stores content as an image that a marketer uploaded and returns its hash.
func storeImage(t *testing.T, pool *pgxpool.Pool, content []byte) string {
	t.Helper()
	img, err := checkImage(content)
	if err != nil {
		t.Fatalf("checking an image: %v", err)
	}
	if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error { return insertImage(t.Context(), tx, &img) }); err != nil {
		t.Fatalf("storing an image: %v", err)
	}
	return hex.EncodeToString(img.hash[:])
}
