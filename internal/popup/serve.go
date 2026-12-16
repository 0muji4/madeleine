package popup

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ImageHandler serves the image whose hash is hash in the path.
type ImageHandler struct {
	pool *pgxpool.Pool
	mu   sync.RWMutex
	// cache holds the images once read from PostgreSQL. The content of an image with the same hash never changes, so they are kept without eviction.
	cache map[string]storedImage
}

type storedImage struct {
	contentType string
	content     []byte
}

// NewImageHandler returns a handler that serves the images stored in the database of pool.
func NewImageHandler(pool *pgxpool.Pool) *ImageHandler {
	return &ImageHandler{pool: pool, cache: map[string]storedImage{}}
}

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (h *ImageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if !hashPattern.MatchString(hash) {
		http.NotFound(w, r)
		return
	}
	img, err := h.get(r.Context(), hash)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("popup: getting an image: %v", err)
		http.Error(w, "getting the image failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", img.contentType)
	// The same hash in the URL means the same content, so browsers do not need to load an image with the same URL again.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+hash+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(img.content))
}

func (h *ImageHandler) get(ctx context.Context, hash string) (storedImage, error) {
	h.mu.RLock()
	img, ok := h.cache[hash]
	h.mu.RUnlock()
	if ok {
		return img, nil
	}
	img, err := getImage(ctx, h.pool, hash)
	if err != nil {
		return storedImage{}, err
	}
	h.mu.Lock()
	h.cache[hash] = img
	h.mu.Unlock()
	return img, nil
}
