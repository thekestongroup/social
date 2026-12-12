package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lockingRecorder simulates net/http's real ResponseWriter: header changes
// after WriteHeader (or Write) are ignored.
type lockingRecorder struct {
	*httptest.ResponseRecorder
	locked bool
	snap   http.Header
}

func newLockingRecorder() *lockingRecorder {
	return &lockingRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (l *lockingRecorder) WriteHeader(code int) {
	if !l.locked {
		l.snap = l.ResponseRecorder.Header().Clone()
		l.locked = true
	}
	l.ResponseRecorder.WriteHeader(code)
}

func (l *lockingRecorder) Write(b []byte) (int, error) {
	if !l.locked {
		l.WriteHeader(http.StatusOK)
	}
	return l.ResponseRecorder.Write(b)
}

func TestAssetsImmutableBeforeWriteHeader(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>app</html>"), 0o644)
	os.WriteFile(filepath.Join(dir, "assets", "app-abc.js"), []byte("console.log(1)"), 0o644)

	h := Handler(dir, "https://id.example.com")
	req := httptest.NewRequest("GET", "/assets/app-abc.js", nil)
	rec := newLockingRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.snap.Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("Cache-Control at WriteHeader = %q, want immutable", got)
	}
}

func TestGzipSkips304NotModified(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>app</html>"), 0o644)
	os.WriteFile(filepath.Join(dir, "assets", "app-abc.js"), []byte("console.log(1)"), 0o644)

	h := Handler(dir, "https://id.example.com")
	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest("GET", "/assets/app-abc.js", nil))
	lm := first.Header().Get("Last-Modified")

	req := httptest.NewRequest("GET", "/assets/app-abc.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("If-Modified-Since", lm)
	rec := newLockingRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("304 body len = %d, want 0", rec.Body.Len())
	}
	if got := rec.snap.Get("Content-Encoding"); got != "" {
		t.Fatalf("304 Content-Encoding = %q, want empty", got)
	}

	req2 := httptest.NewRequest("GET", "/assets/app-abc.js", nil)
	req2.Header.Set("Accept-Encoding", "gzip")
	rec2 := newLockingRecorder()
	h.ServeHTTP(rec2, req2)
	zr, err := gzip.NewReader(rec2.Body)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(zr)
	if string(b) != "console.log(1)" {
		t.Fatalf("body = %q", b)
	}
}
