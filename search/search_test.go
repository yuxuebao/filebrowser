package search

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/spf13/afero"
)

// allowAll implements rules.Checker for tests.
type allowAll struct{}

func (allowAll) Check(string) bool { return true }

// denyChecker rejects paths containing a forbidden segment.
type denyChecker string

func (d denyChecker) Check(p string) bool {
	for _, part := range splitPath(p) {
		if part == string(d) {
			return false
		}
	}
	return true
}

func splitPath(p string) []string {
	var out []string
	cur := ""
	for _, c := range p {
		if c == '/' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
		} else {
			cur += string(c)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func newTestFS(t *testing.T, files []string) afero.Fs {
	t.Helper()
	fs := afero.NewMemMapFs()
	for _, f := range files {
		if err := fs.MkdirAll(filepath.Dir(f), 0755); err != nil {
			t.Fatalf("MkdirAll for %s: %v", f, err)
		}
		if err := afero.WriteFile(fs, f, []byte("x"), 0644); err != nil {
			t.Fatalf("WriteFile %s: %v", f, err)
		}
	}
	return fs
}

func collect(t *testing.T, fs afero.Fs, scope, query string, checker rulesChecker) []string {
	t.Helper()
	var got []string
	err := Search(context.Background(), fs, scope, query, checker, func(p string, _ os.FileInfo) error {
		got = append(got, p)
		return nil
	})
	if err != nil {
		t.Fatalf("Search(%q, %q) error: %v", scope, query, err)
	}
	sort.Strings(got)
	return got
}

// rulesChecker is an alias to keep the helper signature readable.
type rulesChecker interface{ Check(string) bool }

func TestSearchTerms(t *testing.T) {
	t.Parallel()
	fs := newTestFS(t, []string{
		"/data/Annual Report.pdf",
		"/data/annual-notes.txt",
		"/data/other.md",
		"/data/sub/annual-summary.pdf",
	})

	cases := []struct {
		name  string
		query string
		want  []string
	}{
		{"case insensitive", "annual", []string{"Annual Report.pdf", "annual-notes.txt", "sub/annual-summary.pdf"}},
		{"case sensitive no match", "case:sensitive ANNUAL", nil},
		{"case sensitive exact", "case:sensitive Annual", []string{"Annual Report.pdf"}},
		{"quoted phrase", `"Annual Report"`, []string{"Annual Report.pdf"}},
		{"extension filter", "type:pdf", []string{"Annual Report.pdf", "sub/annual-summary.pdf"}},
		{"extension + term", "type:pdf annual", []string{"Annual Report.pdf", "sub/annual-summary.pdf"}},
		{"no match", "missing", nil},
		// With no terms/conditions, Search reports every walked entry including
		// directories themselves (afero.Walk visits dirs as well as files).
		{"empty query lists all", "", []string{"Annual Report.pdf", "annual-notes.txt", "other.md", "sub", "sub/annual-summary.pdf"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := collect(t, fs, "/data", tc.query, allowAll{})
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Search query %q = %v; want %v", tc.query, got, tc.want)
			}
		})
	}
}

func TestSearchRespectsChecker(t *testing.T) {
	t.Parallel()
	fs := newTestFS(t, []string{
		"/data/visible.txt",
		"/data/secret/hidden.txt",
		"/data/.hidden.txt",
	})

	got := collect(t, fs, "/data", "txt", denyChecker("secret"))
	want := []string{".hidden.txt", "visible.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Search with checker = %v; want %v", got, want)
	}
}

func TestSearchScopeAndRelativePaths(t *testing.T) {
	t.Parallel()
	fs := newTestFS(t, []string{
		"/data/a.txt",
		"/data/sub/b.txt",
		"/elsewhere/c.txt",
	})

	got := collect(t, fs, "/data", "txt", allowAll{})
	want := []string{"a.txt", "sub/b.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Search in /data = %v; want %v", got, want)
	}
}

func TestSearchContextCancellation(t *testing.T) {
	t.Parallel()
	fs := newTestFS(t, []string{"/data/a.txt", "/data/b.txt"})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Search(ctx, fs, "/data", "txt", allowAll{}, func(string, os.FileInfo) error { return nil })
	if err == nil {
		t.Error("Search with cancelled context should return an error")
	}
}
