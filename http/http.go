package fbhttp

import (
	"io/fs"
	"net/http"

	"github.com/spf13/afero"

	"github.com/filebrowser/filebrowser/v2/files"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage"
)

type modifyRequest struct {
	What            string   `json:"what"`             // Answer to: what data type?
	Which           []string `json:"which"`            // Answer to: which fields?
	CurrentPassword string   `json:"current_password"` // Answer to: user logged password
}

func NewHandler(
	imgSvc ImgService,
	fileCache FileCache,
	uploadCache UploadCache,
	store *storage.Storage,
	server *settings.Server,
	assetsFs fs.FS,
) (http.Handler, error) {
	server.Clean()
	server.CaseInsensitiveFs = files.CaseInsensitive(afero.NewOsFs(), server.Root)

	r := http.NewServeMux()
	index, static := getStaticHandlers(store, server, assetsFs)

	monkey := func(fn handleFunc, prefix string) http.Handler {
		return handle(fn, prefix, store, server)
	}

	// Health, static assets, and SPA fallback. Registering "/" as the index
	// handler mirrors the old NotFoundHandler while ServeMux still gives the
	// more specific API patterns priority.
	r.HandleFunc("GET /health", healthHandler)
	r.HandleFunc("GET /ready", readyHandler(server.RoleFile))
	r.Handle("GET /static/", static)
	r.Handle("/", index)

	tokenExpirationTime := server.GetTokenExpirationTime(DefaultTokenExpirationTime)
	r.Handle("POST /api/login", monkey(loginHandler(tokenExpirationTime), ""))
	r.Handle("POST /api/signup", monkey(signupHandler, ""))
	r.Handle("POST /api/renew", monkey(renewHandler(tokenExpirationTime), ""))

	// User CRUD. The id pattern no longer carries a regex; getUserID parses
	// it as uint and rejects non-numeric values, preserving the old behavior.
	r.Handle("GET /api/users", monkey(usersGetHandler, ""))
	r.Handle("POST /api/users", monkey(userPostHandler, ""))
	r.Handle("PUT /api/users/{id}", monkey(userPutHandler, ""))
	r.Handle("GET /api/users/{id}", monkey(userGetHandler, ""))
	r.Handle("DELETE /api/users/{id}", monkey(userDeleteHandler, ""))
	r.Handle("POST /api/users/{id}/revoke", monkey(userRevokeHandler, ""))

	// Recursive listing must be registered before the generic resource tree
	// so the more specific pattern wins regardless of registration order.
	r.Handle("GET /api/resources/recursive/", monkey(resourceGetRecursiveHandler, "/api/resources/recursive"))
	// Also register bare prefixes: a request for the root ("/api/resources")
	// has no trailing slash and must not fall through to the SPA index.
	// The trailing-slash form is what the SPA actually sends for the root
	// listing, so GET must be registered for the subtree as well - otherwise
	// "/api/resources/" falls through to "/" and returns index.html, which the
	// frontend fails to parse (the "Something really went wrong" banner).
	//
	// The bare root route must not use stripPrefix's trailing-slash redirect,
	// because that redirect drops server.BaseURL. Rewrite the path to "/" and
	// invoke the handler directly instead.
	resourceRoot := monkey(resourceGetHandler, "")
	r.Handle("GET /api/resources", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		r2.URL.RawPath = ""
		resourceRoot.ServeHTTP(w, r2)
	}))
	r.Handle("GET /api/resources/", monkey(resourceGetHandler, "/api/resources"))
	r.Handle("DELETE /api/resources/", monkey(resourceDeleteHandler(fileCache), "/api/resources"))
	r.Handle("POST /api/resources/", monkey(resourcePostHandler(fileCache), "/api/resources"))
	r.Handle("PUT /api/resources/", monkey(resourcePutHandler, "/api/resources"))
	r.Handle("PATCH /api/resources/", monkey(resourcePatchHandler(fileCache), "/api/resources"))

	r.Handle("POST /api/tus/", monkey(tusPostHandler(uploadCache), "/api/tus"))
	r.Handle("HEAD /api/tus/", monkey(tusHeadHandler(uploadCache), "/api/tus"))
	r.Handle("GET /api/tus/", monkey(tusHeadHandler(uploadCache), "/api/tus"))
	r.Handle("PATCH /api/tus/", monkey(tusPatchHandler(uploadCache), "/api/tus"))
	r.Handle("DELETE /api/tus/", monkey(tusDeleteHandler(uploadCache), "/api/tus"))

	r.Handle("GET /api/usage/", monkey(diskUsage, "/api/usage"))

	r.Handle("GET /api/shares", monkey(shareListHandler, ""))
	r.Handle("GET /api/share/", monkey(shareGetsHandler, "/api/share"))
	r.Handle("POST /api/share/", monkey(sharePostHandler, "/api/share"))
	r.Handle("DELETE /api/share/", monkey(shareDeleteHandler, "/api/share"))

	r.Handle("GET /api/settings", monkey(settingsGetHandler, ""))
	r.Handle("PUT /api/settings", monkey(settingsPutHandler, ""))

	r.Handle("GET /api/raw/", monkey(rawHandler, "/api/raw"))
	r.Handle("GET /api/preview/{size}/{path...}", monkey(previewHandler(imgSvc, fileCache, server.EnableThumbnails, server.ResizePreview), "/api/preview"))
	r.Handle("GET /api/command/", monkey(commandsHandler, "/api/command"))
	r.Handle("GET /api/search/", monkey(searchHandler, "/api/search"))
	r.Handle("GET /api/subtitle/", monkey(subtitleHandler, "/api/subtitle"))

	r.Handle("GET /api/public/dl/", monkey(publicDlHandler, "/api/public/dl/"))
	r.Handle("GET /api/public/share/", monkey(publicShareHandler, "/api/public/share/"))

	// CSP middleware wraps the whole mux; index overrides it with a nonce policy.
	return stripPrefix(server.BaseURL, withCSP(r)), nil
}

// NewHealthHandler returns a minimal plain-HTTP handler exposing only /health
// and /ready. It is intended for a separate internal listener used by load
// balancer health checks when the main listener terminates TLS.
func NewHealthHandler(roleFile string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /ready", readyHandler(roleFile))
	return mux
}

// withCSP sets the baseline Content-Security-Policy for API and asset responses.
// The index handler replaces it with a per-request nonce-based policy.
func withCSP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", `default-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'`)
		next.ServeHTTP(w, r)
	})
}
