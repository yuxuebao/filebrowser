package fbhttp

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	fbAuth "github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
)

// newStaticTestHandler builds a handler whose asset FS mimics a real Vite
// build: one bundle large enough to get a .gz sidecar and one below the
// compression threshold, which therefore ships without one.
func newStaticTestHandler(t *testing.T) (http.Handler, fstest.MapFS) {
	t.Helper()

	st := epochTestStorage(t)
	if err := st.Auth.Save(&fbAuth.ProxyAuth{Header: "X-Remote-User"}); err != nil {
		t.Fatalf("save auth: %v", err)
	}
	if err := st.Settings.Save(&settings.Settings{Key: epochTestKey, AuthMethod: fbAuth.MethodProxyAuth}); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	bigBody := bytes.Repeat([]byte("console.log('bundle');\n"), 400)
	cssBody := bytes.Repeat([]byte("body{margin:0}\n"), 100)
	var gz, cssGz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(bigBody); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	cw := gzip.NewWriter(&cssGz)
	if _, err := cw.Write(cssBody); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := cw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}

	assets := fstest.MapFS{
		"public/index.html": &fstest.MapFile{Data: []byte(`<html></html>`)},
		"assets/big.js":     &fstest.MapFile{Data: bigBody},
		"assets/big.js.gz":  &fstest.MapFile{Data: gz.Bytes()},
		"assets/app.css":    &fstest.MapFile{Data: cssBody},
		"assets/app.css.gz": &fstest.MapFile{Data: cssGz.Bytes()},
		"assets/plain.css":  &fstest.MapFile{Data: []byte(`a{color:red}`)},
		"assets/logo.svg":   &fstest.MapFile{Data: []byte(`<svg/>`)},
		// No .gz: vite-plugin-compression2 skips files below its threshold.
		"assets/small.js": &fstest.MapFile{Data: []byte(`export const x = 1;`)},
	}

	srv := &settings.Server{Root: t.TempDir()}
	h, err := NewHandler(nil, nil, nil, st, srv, assets)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return h, assets
}

func getStatic(t *testing.T, h http.Handler, path, acceptEncoding string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// A .js chunk without a gzip sidecar used to 404: the handler opened
// "<path>.gz" unconditionally. Since go:embed put such chunks in the binary,
// they were reachable in source builds and broken in released binaries.
func TestStaticServesJSWithoutGzipSidecar(t *testing.T) {
	h, _ := newStaticTestHandler(t)

	rec := getStatic(t, h, "/static/assets/small.js", "gzip")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET small.js = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != `export const x = 1;` {
		t.Fatalf("small.js body = %q", got)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("small.js must not be marked as encoded, got %q", ce)
	}
}

func TestStaticServesGzipSidecar(t *testing.T) {
	h, _ := newStaticTestHandler(t)

	// Client accepts gzip: raw sidecar bytes plus Content-Encoding.
	rec := getStatic(t, h, "/static/assets/big.js", "gzip, deflate")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET big.js (gzip) = %d, want 200", rec.Code)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", ce)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/javascript; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", vary)
	}

	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("response body is not gzip: %v", err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("decompress body: %v", err)
	}
	if !bytes.HasPrefix(plain, []byte("console.log('bundle');")) {
		t.Fatalf("unexpected decompressed body: %.40q", plain)
	}

	// Client does not accept gzip: the sidecar is inflated server-side.
	rec = getStatic(t, h, "/static/assets/big.js", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET big.js (identity) = %d, want 200", rec.Code)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("identity response must not be marked encoded, got %q", ce)
	}
	if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "Accept-Encoding") {
		t.Fatalf("identity Vary = %q, want Accept-Encoding", vary)
	}
	if !bytes.Equal(rec.Body.Bytes(), bytes.Repeat([]byte("console.log('bundle');\n"), 400)) {
		t.Fatalf("identity body does not match the original bundle")
	}
}

// Stylesheets carry a gzip sidecar too, and must be labelled as CSS rather than
// as the .gz they are stored in.
func TestStaticServesCompressedCSS(t *testing.T) {
	h, _ := newStaticTestHandler(t)

	rec := getStatic(t, h, "/static/assets/app.css", "gzip, deflate")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET app.css (gzip) = %d, want 200", rec.Code)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", ce)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/css; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/css", ct)
	}

	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("response body is not gzip: %v", err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("decompress body: %v", err)
	}
	if !bytes.HasPrefix(plain, []byte("body{margin:0}")) {
		t.Fatalf("unexpected decompressed css: %.30q", plain)
	}

	// A stylesheet too small to compress is still served, as plain text.
	rec = getStatic(t, h, "/static/assets/plain.css", "gzip")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET plain.css = %d, want 200", rec.Code)
	}
	if rec.Body.String() != `a{color:red}` {
		t.Fatalf("plain.css body = %q", rec.Body.String())
	}

	// Other asset types keep going through FileServer untouched.
	rec = getStatic(t, h, "/static/assets/logo.svg", "gzip")
	if rec.Code != http.StatusOK || rec.Body.String() != `<svg/>` {
		t.Fatalf("GET logo.svg = %d %q", rec.Code, rec.Body.String())
	}
}

// Missing assets must still 404 rather than fall back to something else.
func TestStaticMissingAssetIs404(t *testing.T) {
	h, _ := newStaticTestHandler(t)

	rec := getStatic(t, h, "/static/assets/nope.js", "gzip")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing asset = %d, want 404", rec.Code)
	}
}

// Directory-style paths are rejected before any file is served.
func TestStaticRejectsTrailingSlash(t *testing.T) {
	h, _ := newStaticTestHandler(t)

	rec := getStatic(t, h, "/static/assets/", "gzip")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /static/assets/ = %d, want 404", rec.Code)
	}
}
