package search

import (
	"mime"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSearchTerms(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		query         string
		caseSensitive bool
		terms         []string
	}{
		{"plain", "report", false, []string{"report"}},
		{"multiple", "annual report", false, []string{"annual", "report"}},
		{"case sensitive flag", "case:sensitive Report", true, []string{"Report"}},
		{"case insensitive lowercases", "case:insensitive Report", false, []string{"report"}},
		{"quoted single term", `"annual report"`, false, []string{"annual report"}},
		{"quoted preserves case flag", `case:sensitive "Annual Report"`, true, []string{"Annual Report"}},
		{"empty query", "", false, nil},
		{"only flags", "case:sensitive", true, nil},
		{"extra spaces", "  alpha   beta  ", false, []string{"alpha", "", "", "beta"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opts := parseSearch(tc.query)
			if opts.CaseSensitive != tc.caseSensitive {
				t.Errorf("CaseSensitive = %v; want %v", opts.CaseSensitive, tc.caseSensitive)
			}
			if len(opts.Terms) != len(tc.terms) {
				t.Fatalf("Terms = %v; want %v", opts.Terms, tc.terms)
			}
			for i := range tc.terms {
				if opts.Terms[i] != tc.terms[i] {
					t.Errorf("Terms[%d] = %q; want %q", i, opts.Terms[i], tc.terms[i])
				}
			}
		})
	}
}

func TestParseSearchTypeConditions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		query      string
		conditions int
		path       string
		match      bool
	}{
		{"extension", "type:pdf", 1, "/docs/guide.pdf", true},
		{"extension no match", "type:pdf", 1, "/docs/guide.txt", false},
		{"image", "type:image", 1, "/photos/img.png", true},
		{"audio alias music", "type:music", 1, "/music/song.mp3", true},
		{"video", "type:video", 1, "/videos/clip.mp4", true},
		{"unknown type is literal extension", "type:xyz", 1, "/files/data.xyz", true},
		{"type stripped from terms", "type:pdf report", 1, "/docs/report.pdf", true},
		{"multiple types", "type:pdf type:txt", 2, "/docs/note.txt", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			opts := parseSearch(tc.query)
			if len(opts.Conditions) != tc.conditions {
				t.Fatalf("len(Conditions) = %d; want %d (opts: %+v)",
					len(opts.Conditions), tc.conditions, opts)
			}
			matched := false
			for _, cond := range opts.Conditions {
				if cond(tc.path) {
					matched = true
					break
				}
			}
			if matched != tc.match {
				t.Errorf("condition match for %q = %v; want %v", tc.path, matched, tc.match)
			}
		})
	}
}

func TestTypeConditionStrippedFromTerms(t *testing.T) {
	t.Parallel()

	opts := parseSearch("type:pdf annual")
	if len(opts.Terms) != 1 || opts.Terms[0] != "annual" {
		t.Errorf("Terms = %v; want [annual]", opts.Terms)
	}
}

func TestConditionHelpers(t *testing.T) {
	t.Parallel()

	if !extensionCondition("txt")("/a/b.txt") {
		t.Error("extensionCondition(txt) should match /a/b.txt")
	}
	if extensionCondition("txt")("/a/b.txt.bak") {
		t.Error("extensionCondition(txt) should not match /a/b.txt.bak")
	}

	// mime.TypeByExtension depends on the host mime database, so only assert
	// when the platform actually resolves the extension to the expected type.
	for _, tc := range []struct {
		name string
		fn   condition
		path string
		ext  string
		kind string
	}{
		{"image/png", imageCondition, "/p/a.png", ".png", "image"},
		{"audio/mpeg", audioCondition, "/m/a.mp3", ".mp3", "audio"},
		{"video/mp4", videoCondition, "/v/a.mp4", ".mp4", "video"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := mime.TypeByExtension(tc.ext)
			if !strings.HasPrefix(got, tc.kind) {
				t.Skipf("host mime database does not map %s to %s (got %q)", tc.ext, tc.kind, got)
			}
			if !tc.fn(tc.path) {
				t.Errorf("%s should match %s (mime %q)", tc.name, tc.path, got)
			}
			if tc.fn("/other/a.unknown-mime-extension") {
				t.Errorf("%s should not match an unrelated path", tc.name)
			}
		})
	}
}

func TestParseSearchUsesSlashIndependentExtension(t *testing.T) {
	t.Parallel()

	opts := parseSearch("type:" + filepath.Ext("archive.tar.gz")[1:])
	if len(opts.Conditions) != 1 {
		t.Fatalf("len(Conditions) = %d; want 1", len(opts.Conditions))
	}
	if !opts.Conditions[0]("archive.tar.gz") {
		t.Error("gz extension condition should match archive.tar.gz")
	}
}
