package version

import "testing"

func TestDefaults(t *testing.T) {
	t.Parallel()

	// Default values are baked in at build time via ldflags (see Taskfile).
	// When running `go test` directly they must be the documented fallbacks.
	if Version == "" {
		t.Error("Version must not be empty")
	}
	if CommitSHA == "" {
		t.Error("CommitSHA must not be empty")
	}
}

func TestVersionIsSettable(t *testing.T) {
	// Variables are intentionally mutable so the build can inject values:
	//   -ldflags "-X github.com/filebrowser/filebrowser/v2/version.Version=..."
	original := Version
	t.Cleanup(func() { Version = original })

	Version = "2.63.99-test"
	if Version != "2.63.99-test" {
		t.Errorf("Version = %q; want injected value", Version)
	}
}
