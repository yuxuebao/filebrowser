package fbhttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	fbAuth "github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
)

func TestReadyHandlerRoleGating(t *testing.T) {
	dir := t.TempDir()
	roleFile := filepath.Join(dir, "role")

	cases := []struct {
		name       string
		roleFile   string
		content    string
		writeFile  bool
		wantStatus int
		wantBody   string
	}{
		{
			name:       "no role file configured is ready",
			roleFile:   "",
			wantStatus: http.StatusOK,
			wantBody:   `{"status":"ready"}`,
		},
		{
			name:       "active role is ready",
			roleFile:   roleFile,
			writeFile:  true,
			content:    "active\n",
			wantStatus: http.StatusOK,
			wantBody:   `{"status":"ready","role":"active"}`,
		},
		{
			name:       "active role ignores case and whitespace",
			roleFile:   roleFile,
			writeFile:  true,
			content:    "  ACTIVE \n",
			wantStatus: http.StatusOK,
			wantBody:   `{"status":"ready","role":"active"}`,
		},
		{
			name:       "standby role is not ready",
			roleFile:   roleFile,
			writeFile:  true,
			content:    "standby\n",
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"status":"not_ready","role":"standby"}`,
		},
		{
			name:       "missing role file is not ready",
			roleFile:   roleFile,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"status":"not_ready","role":"unknown"}`,
		},
		{
			name:       "empty role file is not ready",
			roleFile:   roleFile,
			writeFile:  true,
			content:    "\n",
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"status":"not_ready","role":"unknown"}`,
		},
		{
			name:       "unknown role value is not ready",
			roleFile:   roleFile,
			writeFile:  true,
			content:    "primary\n",
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"status":"not_ready","role":"unknown"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(roleFile)
			if tc.writeFile {
				if err := os.WriteFile(roleFile, []byte(tc.content), 0600); err != nil {
					t.Fatalf("write role file: %v", err)
				}
			}

			rec := httptest.NewRecorder()
			readyHandler(tc.roleFile).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tc.wantBody {
				t.Fatalf("body = %q, want %q", got, tc.wantBody)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

func TestRoutesReadyUsesRoleFile(t *testing.T) {
	roleFile := filepath.Join(t.TempDir(), "role")
	if err := os.WriteFile(roleFile, []byte("standby\n"), 0600); err != nil {
		t.Fatalf("write role file: %v", err)
	}

	h := newReadyRouteTestHandler(t, roleFile)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /ready with standby = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"role":"standby"`) {
		t.Fatalf("GET /ready body = %q, want standby role", rec.Body.String())
	}

	if err := os.WriteFile(roleFile, []byte("active\n"), 0600); err != nil {
		t.Fatalf("update role file: %v", err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /ready after switching to active = %d, want 200", rec.Code)
	}

	// /health must remain an unconditional liveness check.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200", rec.Code)
	}
}

func TestNewHealthHandlerOnlyExposesHealthEndpoints(t *testing.T) {
	roleFile := filepath.Join(t.TempDir(), "role")
	if err := os.WriteFile(roleFile, []byte("standby\n"), 0600); err != nil {
		t.Fatalf("write role file: %v", err)
	}
	h := NewHealthHandler(roleFile)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /ready = %d, want 503", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/resources/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/resources/ on health handler = %d, want 404", rec.Code)
	}
}

func newReadyRouteTestHandler(t *testing.T, roleFile string) http.Handler {
	t.Helper()
	st := epochTestStorage(t)
	if err := st.Auth.Save(&fbAuth.ProxyAuth{Header: "X-Remote-User"}); err != nil {
		t.Fatalf("save auth: %v", err)
	}
	if err := st.Settings.Save(&settings.Settings{Key: epochTestKey, AuthMethod: fbAuth.MethodProxyAuth}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	srv := &settings.Server{Root: t.TempDir(), RoleFile: roleFile}
	assets := fstest.MapFS{
		"public/index.html": &fstest.MapFile{Data: []byte(`<html><script>window.FileBrowser = {[{[ .Json ]}]};</script></html>`)},
	}
	h, err := NewHandler(nil, nil, nil, st, srv, assets)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return h
}
