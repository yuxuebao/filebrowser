package fbhttp

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestInjectCSRPNonce(t *testing.T) {
	// Mirrors the real rendered page: a bootstrap inline script, a loading
	// style, external bundles, and the extra inline module scripts Vite emits
	// for modern-browser detection and the legacy loader.
	input := `<html><head>` +
		`<script src="https://recaptcha/api.js"></script>` +
		`<script>window.FileBrowser = {};</script>` +
		`<style>#loading { display: block; }</style>` +
		`<script type="module" crossorigin src="/static/assets/index.js"></script>` +
		`<script type="module">window.__vite_is_modern_browser=true</script>` +
		`<script nomodule>legacy()</script>` +
		`</head></html>`
	out := injectCSRPNonce(input, "abc123")

	// Every script/style tag gets the nonce, including external module scripts:
	// under a nonce-based script-src a crossorigin module script without a nonce
	// is not evaluated, which silently leaves the SPA unmounted.
	for _, want := range []string{
		`<script nonce="abc123" src="https://recaptcha/api.js">`,
		`<script nonce="abc123">window.FileBrowser`,
		`<style nonce="abc123">#loading`,
		`<script nonce="abc123" type="module" crossorigin src="/static/assets/index.js">`,
		`<script nonce="abc123" type="module">window.__vite_is_modern_browser`,
		`<script nonce="abc123" nomodule>legacy()`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}

	if got := strings.Count(out, `nonce="abc123"`); got != 6 {
		t.Fatalf("expected 6 nonce attributes, got %d: %s", got, out)
	}

	// Idempotent: re-running must not duplicate nonces.
	if again := injectCSRPNonce(out, "abc123"); again != out {
		t.Fatalf("nonce injection is not idempotent: %s", again)
	}
}

func TestNewCSRPNonce(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 32; i++ {
		n, err := newCSRPNonce()
		if err != nil {
			t.Fatalf("newCSRPNonce: %v", err)
		}
		if n == "" {
			t.Fatal("empty nonce")
		}
		if strings.ContainsAny(n, "+/=") {
			t.Fatalf("nonce must be URL/base64url-safe, got %q", n)
		}
		raw, err := base64.RawURLEncoding.DecodeString(n)
		if err != nil {
			t.Fatalf("nonce is not raw base64: %v", err)
		}
		if len(raw) != 16 {
			t.Fatalf("nonce entropy = %d bytes, want 16", len(raw))
		}
		if seen[n] {
			t.Fatalf("duplicate nonce after %d draws: %q", i, n)
		}
		seen[n] = true
	}
}
