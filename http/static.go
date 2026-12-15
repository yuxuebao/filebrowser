package fbhttp

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage"
	"github.com/filebrowser/filebrowser/v2/version"
)

var (
	scriptTagPattern = regexp.MustCompile(`(?i)<script(\s[^>]*)?>`)
	styleTagPattern  = regexp.MustCompile(`(?i)<style(\s[^>]*)?>`)
)

// newCSRPNonce returns a base64-encoded 128-bit nonce for per-request CSP.
// A fresh nonce on every index render means injected script/style cannot be
// replayed from a cached page.
func newCSRPNonce() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// injectCSRPNonce adds the nonce to every inline <script> and <style> tag.
// Vite emits extra inline module scripts at build time (modern-browser
// detection plus the legacy loader). If CSP blocks those because they lack a
// nonce, the browser never sets window.__vite_is_modern_browser and the main
// bundle silently fails to evaluate, leaving a blank page. External tags are
// left alone: they are already covered by script-src 'self'. Tags that already
// carry a nonce are skipped so the function stays idempotent.
func injectCSRPNonce(html, nonce string) string {
	nonceAttr := ` nonce="` + nonce + `"`
	html = scriptTagPattern.ReplaceAllStringFunc(html, func(tag string) string {
		return inlineTagWithNonce(tag, "<script", nonceAttr)
	})
	html = styleTagPattern.ReplaceAllStringFunc(html, func(tag string) string {
		return inlineTagWithNonce(tag, "<style", nonceAttr)
	})
	return html
}

// inlineTagWithNonce inserts the nonce into a tag unless it already has one.
// Every script tag gets it, including external ones: under a nonce-based
// script-src some engines refuse to evaluate a crossorigin module script that
// carries no nonce, which silently breaks the bundle.
func inlineTagWithNonce(tag, name, nonceAttr string) string {
	if strings.Contains(strings.ToLower(tag), " nonce=") {
		return tag
	}
	return name + nonceAttr + tag[len(name):]
}

func handleWithStaticData(w http.ResponseWriter, _ *http.Request, d *data, fSys fs.FS, file, contentType string) (int, error) {
	w.Header().Set("Content-Type", contentType)

	nonce, err := newCSRPNonce()
	if err != nil {
		return http.StatusInternalServerError, err
	}
	// Override the router-wide baseline CSP with a nonce-based policy so every
	// inline bootstrap/detection script is allowed without the blanket
	// 'unsafe-inline' scope. Styles deliberately keep 'unsafe-inline' and no
	// nonce: a nonce in style-src makes browsers ignore 'unsafe-inline', which
	// blocks the inline styles Vue/ace/video.js set at runtime. img/font/manifest
	// sources cover blob previews, data: fonts and the generated web manifest.
	w.Header().Set("Content-Security-Policy", fmt.Sprintf(
		"default-src 'self'; script-src 'self' 'nonce-%s'; style-src 'self' 'unsafe-inline'; "+
			"img-src 'self' data: blob:; font-src 'self' data:; manifest-src 'self' blob:; "+
			"object-src 'none'; base-uri 'self'; frame-ancestors 'self'",
		nonce,
	))

	auther, err := d.store.Auth.Get(d.settings.AuthMethod)
	if err != nil {
		return http.StatusInternalServerError, err
	}

	data := map[string]interface{}{
		"Name":                  d.settings.Branding.Name,
		"DisableExternal":       d.settings.Branding.DisableExternal,
		"DisableUsedPercentage": d.settings.Branding.DisableUsedPercentage,
		"Color":                 d.settings.Branding.Color,
		"BaseURL":               d.server.BaseURL,
		"Version":               version.Version,
		"StaticURL":             path.Join(d.server.BaseURL, "/static"),
		"Signup":                d.settings.Signup,
		"NoAuth":                d.settings.AuthMethod == auth.MethodNoAuth,
		"AuthMethod":            d.settings.AuthMethod,
		"LogoutPage":            d.settings.LogoutPage,
		"LoginPage":             auther.LoginPage(),
		"CSS":                   false,
		"ReCaptcha":             false,
		"Theme":                 d.settings.Branding.Theme,
		"EnableThumbs":          d.server.EnableThumbnails,
		"ResizePreview":         d.server.ResizePreview,
		"EnableExec":            d.server.EnableExec,
		"TusSettings":           d.settings.Tus,
		"HideLoginButton":       d.settings.HideLoginButton,
	}

	if d.settings.Branding.Files != "" {
		fPath := filepath.Join(d.settings.Branding.Files, "custom.css")
		_, err := os.Stat(fPath)

		if err != nil && !os.IsNotExist(err) {
			log.Printf("couldn't load custom styles: %v", err)
		}

		if err == nil {
			data["CSS"] = true
		}
	}

	if d.settings.AuthMethod == auth.MethodJSONAuth {
		raw, err := d.store.Auth.Get(d.settings.AuthMethod)
		if err != nil {
			return http.StatusInternalServerError, err
		}

		auther := raw.(*auth.JSONAuth)

		if auther.ReCaptcha != nil {
			data["ReCaptcha"] = auther.ReCaptcha.Key != "" && auther.ReCaptcha.Secret != ""
			data["ReCaptchaHost"] = auther.ReCaptcha.Host
			data["ReCaptchaKey"] = auther.ReCaptcha.Key
		}
	}

	b, err := json.Marshal(data)
	if err != nil {
		return http.StatusInternalServerError, err
	}

	data["Json"] = template.JS(strings.ReplaceAll(string(b), `'`, `\'`))

	fileContents, err := fs.ReadFile(fSys, file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return http.StatusNotFound, err
		}
		return http.StatusInternalServerError, err
	}
	index := template.Must(template.New("index").Delims("[{[", "]}]").Parse(string(fileContents)))
	var rendered bytes.Buffer
	if err := index.Execute(&rendered, data); err != nil {
		return http.StatusInternalServerError, err
	}

	// Vite strips unknown attributes from inline tags during build, so add the
	// nonce to the inline bootstrap <script> and loading <style> after template
	// rendering. Only bare <script>/<style> tags (the inlined ones) get it;
	// external <script src=...> tags stay covered by script-src 'self'.
	html := injectCSRPNonce(rendered.String(), nonce)

	if _, err := io.WriteString(w, html); err != nil {
		return http.StatusInternalServerError, err
	}

	return 0, nil
}

func getStaticHandlers(store *storage.Storage, server *settings.Server, assetsFs fs.FS) (index, static http.Handler) {
	index = handle(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		if r.Method != http.MethodGet {
			return http.StatusNotFound, nil
		}

		w.Header().Set("x-xss-protection", "1; mode=block")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		return handleWithStaticData(w, r, d, assetsFs, "public/index.html", "text/html; charset=utf-8")
	}, "", store, server)

	static = handle(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		if r.Method != http.MethodGet {
			return http.StatusNotFound, nil
		}

		if strings.HasSuffix(r.URL.Path, "/") {
			return http.StatusNotFound, nil
		}

		const maxAge = 86400 // 1 day
		w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%v", maxAge))
		w.Header().Set("X-Content-Type-Options", "nosniff")

		if d.settings.Branding.Files != "" {
			if strings.HasPrefix(r.URL.Path, "img/") {
				fPath := filepath.Join(d.settings.Branding.Files, r.URL.Path)
				_, err := os.Stat(fPath)
				if err != nil && !os.IsNotExist(err) {
					log.Printf("could not load branding file override: %v", err)
				} else if err == nil {
					http.ServeFile(w, r, fPath)
					return 0, nil
				}
			} else if r.URL.Path == "custom.css" && d.settings.Branding.Files != "" {
				http.ServeFile(w, r, filepath.Join(d.settings.Branding.Files, "custom.css"))
				return 0, nil
			}
		}

		// Pre-compressed sidecars exist for scripts and stylesheets (see the
		// compression() plugin in vite.config.ts). http.FileServer never picks a
		// .gz up on its own, so anything else is served as it is.
		ext := path.Ext(r.URL.Path)
		if ext != ".js" && ext != ".css" {
			http.FileServer(http.FS(assetsFs)).ServeHTTP(w, r)
			return 0, nil
		}

		contentType := "application/javascript; charset=utf-8"
		if ext == ".css" {
			contentType = "text/css; charset=utf-8"
		}

		f, err := assetsFs.Open(r.URL.Path + ".gz")
		if err != nil {
			// Not every bundle gets a gzip sidecar: the build skips files below
			// its compression threshold. Serving the plain file keeps such
			// chunks reachable instead of turning them into a 404 at runtime.
			http.FileServer(http.FS(assetsFs)).ServeHTTP(w, r)
			return 0, nil
		}
		defer f.Close()

		// The response depends on Accept-Encoding even when the client gets the
		// identity encoding, so caches must key on it.
		w.Header().Set("Vary", "Accept-Encoding")

		acceptEncoding := r.Header.Get("Accept-Encoding")
		if strings.Contains(acceptEncoding, "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Type", contentType)

			if _, err := io.Copy(w, f); err != nil {
				return http.StatusInternalServerError, err
			}
		} else {
			gzReader, err := gzip.NewReader(f)
			if err != nil {
				return http.StatusInternalServerError, err
			}
			defer gzReader.Close()

			w.Header().Set("Content-Type", contentType)

			if _, err := io.Copy(w, gzReader); err != nil {
				return http.StatusInternalServerError, err
			}
		}

		return 0, nil
	}, "/static/", store, server)

	return index, static
}
