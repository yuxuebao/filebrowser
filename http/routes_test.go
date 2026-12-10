package fbhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	fbAuth "github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
)

// newRouteTestHandler builds a real handler with minimal dependencies so the
// ServeMux route table is exercised end to end after the gorilla/mux migration.
func newRouteTestHandler(t *testing.T) http.Handler {
	t.Helper()
	st := epochTestStorage(t)
	// The index handler asks the store for the configured auther to decide
	// whether to expose login-page flags; supply a minimal one.
	if err := st.Auth.Save(&fbAuth.ProxyAuth{Header: "X-Remote-User"}); err != nil {
		t.Fatalf("save auth: %v", err)
	}
	if err := st.Settings.Save(&settings.Settings{Key: epochTestKey, AuthMethod: fbAuth.MethodProxyAuth}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	srv := &settings.Server{Root: t.TempDir(), BaseURL: ""}
	// Minimal in-memory asset FS with the index template expected by
	// handleWithStaticData; the real dist/ assets are not needed for routing.
	assets := fstest.MapFS{
		"public/index.html": &fstest.MapFile{Data: []byte(`<html><script>window.FileBrowser = {[{[ .Json ]}]};</script></html>`)},
	}
	h, err := NewHandler(nil, nil, nil, st, srv, assets)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return h
}

func TestRoutesHealthAndSPAFallback(t *testing.T) {
	h := newRouteTestHandler(t)

	// Exact health route.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200", rec.Code)
	}

	// Unmatched path falls back to the SPA index (old NotFoundHandler behavior).
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/some/client/route", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("SPA fallback = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "window.FileBrowser") {
		t.Fatalf("SPA fallback did not serve index.html: %s", rec.Body.String()[:200])
	}
}

func TestRoutesPreviewPathValue(t *testing.T) {
	h := newRouteTestHandler(t)

	// The {path...} wildcard must capture slashes. Reaching previewHandler
	// requires auth, so an unauthenticated request is accepted-with-no-content
	// (202) rather than the SPA index (200 with HTML).
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/preview/thumb/dir/nested/file.png", nil)
	h.ServeHTTP(rec, req)

	if strings.Contains(rec.Body.String(), "window.FileBrowser") {
		t.Fatal("preview path fell through to SPA index; path wildcard did not match")
	}
	if rec.Code == http.StatusNotFound {
		t.Fatal("preview route returned 404")
	}
}

func TestRoutesUserIDPattern(t *testing.T) {
	h := newRouteTestHandler(t)

	// Non-numeric ids no longer match a regex route; getUserID parses the
	// path value and rejects them with a 4xx instead of reaching the SPA.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/users/not-a-number", nil))
	if strings.Contains(rec.Body.String(), "window.FileBrowser") {
		t.Fatal("user id route fell through to SPA index")
	}
}
