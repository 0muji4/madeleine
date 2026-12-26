package export

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestS3PutsAnObjectToAnS3CompatibleEndpoint(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("AWS_CONFIG_FILE", missing)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", missing)
	t.Setenv("AWS_REGION", "ap-northeast-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIAIOSFODNN7EXAMPLE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY")
	type request struct {
		method, path, body string
		checksum           bool
	}
	var got []request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		checksum := false
		for name := range r.Header {
			checksum = checksum || strings.HasPrefix(strings.ToLower(name), "x-amz-checksum-")
		}
		got = append(got, request{method: r.Method, path: r.URL.Path, body: string(body), checksum: checksum})
		w.Header().Set("ETag", `"0"`)
	}))
	defer server.Close()
	want := []request{{method: http.MethodPut, path: "/madeleine-events/events/year=2027/month=01/day=05.parquet", body: "PAR1"}}
	storage, err := NewS3(t.Context(), "madeleine-events", server.URL)
	if err != nil {
		t.Fatal(err)
	}

	err = storage.Put(t.Context(), "events/year=2027/month=01/day=05.parquet", strings.NewReader("PAR1"))

	if err != nil {
		t.Fatalf("Put() failed: %v", err)
	}
	if len(got) != 1 || got[0] != want[0] {
		t.Errorf("Put() sent %+v, want %+v without checksums", got, want)
	}
}

func TestS3ReadsRangesOfAnObject(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("AWS_CONFIG_FILE", missing)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", missing)
	t.Setenv("AWS_REGION", "ap-northeast-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIAIOSFODNN7EXAMPLE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/madeleine-events/events/year=2027/month=01/day=05.parquet" {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader("PAR1 events PAR1"))
	}))
	defer server.Close()
	storage, err := NewS3(t.Context(), "madeleine-events", server.URL)
	if err != nil {
		t.Fatal(err)
	}

	object, size, err := storage.Open(t.Context(), "events/year=2027/month=01/day=05.parquet")

	if err != nil {
		t.Fatalf("Open() failed: %v", err)
	}
	if size != 16 {
		t.Errorf("Open() size = %d, want 16", size)
	}
	// iotest.TestReader checks reads at every offset, including reads past the end.
	if err := iotest.TestReader(io.NewSectionReader(object, 0, size), []byte("PAR1 events PAR1")); err != nil {
		t.Error(err)
	}
	if _, _, err := storage.Open(t.Context(), "events/year=2027/month=01/day=06.parquet"); err == nil {
		t.Error("Open() of a missing object succeeded, want an error")
	}
}
