package fbhttp

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestInjectCSRPNonce(t *testing.T) {
	input := `<html><head>` +
		`<script src="https://recaptcha/api.js"></script>` +
		`<script>window.FileBrowser = {};</script>` +
		`<style>#loading { display: block; }</style>` +
		`</head></html>`
	out := injectCSRPNonce(input, "abc123")

	// Inline tags get the nonce.
	if !strings.Contains(out, `<script nonce="abc123">window.FileBrowser`) {
		t.Fatalf("bootstrap script missing nonce: %s", out)
	}
	if !strings.Contains(out, `<style nonce="abc123">#loading`) {
		t.Fatalf("loading style missing nonce: %s", out)
	}
	// External script stays untouched.
	if !strings.Contains(out, `<script src="https://recaptcha/api.js"></script>`) {
		t.Fatalf("external script was modified: %s", out)
	}
	// Exactly two nonces injected.
	if strings.Count(out, `nonce="abc123"`) != 2 {
		t.Fatalf("expected 2 nonce attributes, got %d", strings.Count(out, `nonce="abc123"`))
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
