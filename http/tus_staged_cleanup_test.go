package fbhttp

import (
	"bytes"
	"os"
	"testing"

	"github.com/spf13/afero"
)

// An abandoned upload is removed, but only through the scoped filesystem the
// caller passes in.
func TestRemoveStagedUploadDeletesPartialFile(t *testing.T) {
	fs := afero.NewMemMapFs()
	path := "/staged/partial.bin"
	if err := afero.WriteFile(fs, path, bytes.Repeat([]byte("x"), 10), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := removeStagedUpload(fs, path, 100); err != nil {
		t.Fatalf("removeStagedUpload: %v", err)
	}

	if _, err := fs.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("partial file was not removed (stat err = %v)", err)
	}
}

// A file that holds every declared byte is finished, not abandoned, even when
// the cache entry is gone because another replica completed the upload.
func TestRemoveStagedUploadKeepsCompleteFile(t *testing.T) {
	fs := afero.NewMemMapFs()
	path := "/staged/complete.bin"
	if err := afero.WriteFile(fs, path, bytes.Repeat([]byte("x"), 100), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := removeStagedUpload(fs, path, 100); err != nil {
		t.Fatalf("removeStagedUpload: %v", err)
	}

	info, err := fs.Stat(path)
	if err != nil {
		t.Fatalf("completed file was removed: %v", err)
	}
	if info.Size() != 100 {
		t.Fatalf("completed file size = %d, want 100", info.Size())
	}
}

// Reclaiming a file that is already gone is not an error worth reporting.
func TestRemoveStagedUploadMissingFile(t *testing.T) {
	fs := afero.NewMemMapFs()

	if err := removeStagedUpload(fs, "/staged/never-existed.bin", 100); err != nil {
		t.Fatalf("removeStagedUpload on a missing file: %v", err)
	}
}
