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
	return newRouteTestHandlerWithBaseURL(t, "")
}

func newRouteTestHandlerWithBaseURL(t *testing.T, baseURL string) http.Handler {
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
	srv := &settings.Server{Root: t.TempDir(), BaseURL: baseURL}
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

// TestRoutesResourcesRootTrailingSlash guards the root listing path. The SPA
// requests "/api/resources/" (trailing slash) for the home directory; when only
// "/api/resources" was registered the request fell through to the SPA index and
// returned HTML, so the frontend could not parse it and showed the generic
// "Something really went wrong" banner.
func TestRoutesResourcesRootTrailingSlash(t *testing.T) {
	h := newRouteTestHandler(t)

	for _, path := range []string{"/api/resources", "/api/resources/"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if strings.Contains(rec.Body.String(), "window.FileBrowser") {
			t.Fatalf("GET %s fell through to SPA index instead of the resources handler", path)
		}
	}
}

// The bare root route used to redirect through stripPrefix, dropping BaseURL
// from the Location header. It must serve the root listing directly.
func TestRoutesResourcesRootPreservesBaseURL(t *testing.T) {
	h := newRouteTestHandlerWithBaseURL(t, "/fb")

	for _, path := range []string{"/fb/api/resources", "/fb/api/resources/"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code == http.StatusMovedPermanently {
			t.Fatalf("GET %s redirected to %q", path, rec.Header().Get("Location"))
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Fatalf("GET %s unexpected Location %q", path, loc)
		}
		if strings.Contains(rec.Body.String(), "window.FileBrowser") {
			t.Fatalf("GET %s fell through to SPA index", path)
		}
	}
}

// TestIndexCSPAllowsRuntimeInlineStyles pins the style-src policy. A nonce in
// style-src makes browsers ignore 'unsafe-inline', which blocks the inline
// styles Vue, ace and video.js set at runtime.
func TestIndexCSPAllowsRuntimeInlineStyles(t *testing.T) {
	h := newRouteTestHandler(t)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("missing Content-Security-Policy header")
	}
	if !strings.Contains(csp, "style-src 'self' 'unsafe-inline'") {
		t.Fatalf("style-src must allow runtime inline styles without a nonce: %s", csp)
	}
	styleSeg := csp
	if i := strings.Index(csp, "style-src"); i >= 0 {
		styleSeg = csp[i:]
		if j := strings.Index(styleSeg, ";"); j >= 0 {
			styleSeg = styleSeg[:j]
		}
	}
	if strings.Contains(styleSeg, "nonce-") {
		t.Fatalf("style-src must not carry a nonce (it disables 'unsafe-inline'): %s", styleSeg)
	}
	if !strings.Contains(csp, "script-src 'self' 'nonce-") {
		t.Fatalf("script-src must keep the per-request nonce: %s", csp)
	}
}
