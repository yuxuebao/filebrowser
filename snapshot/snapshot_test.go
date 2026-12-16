package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	data []byte
	err  error
}

func (f fakeStore) WriteSnapshot(w io.Writer) error {
	if f.err != nil {
		return f.err
	}
	_, err := w.Write(f.data)
	return err
}

func TestTakeWritesSnapshotAndChecksum(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 16, 5, 0, 0, 123456789, time.UTC)
	m := New(fakeStore{data: []byte("database-bytes")}, dir, time.Minute, 5)
	m.Now = func() time.Time { return now }

	path, err := m.Take()
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	wantName := "filebrowser-20261216T050000.123456789Z.db"
	if filepath.Base(path) != wantName {
		t.Fatalf("snapshot name = %q, want %q", filepath.Base(path), wantName)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if !bytes.Equal(got, []byte("database-bytes")) {
		t.Fatalf("snapshot content = %q", got)
	}

	sum, err := os.ReadFile(path + ".sha256")
	if err != nil {
		t.Fatalf("read checksum: %v", err)
	}
	h := sha256.Sum256([]byte("database-bytes"))
	wantSum := hex.EncodeToString(h[:]) + "  " + wantName + "\n"
	if string(sum) != wantSum {
		t.Fatalf("checksum = %q, want %q", sum, wantSum)
	}
}

func TestTakeCleansUpOnWriteError(t *testing.T) {
	dir := t.TempDir()
	m := New(fakeStore{err: errors.New("boom")}, dir, time.Minute, 5)

	if _, err := m.Take(); err == nil {
		t.Fatal("Take succeeded, want error")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("leftover files after failed snapshot: %v", entries)
	}
}

func TestTakePrunesOldSnapshots(t *testing.T) {
	dir := t.TempDir()
	times := []time.Time{
		time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 16, 5, 1, 0, 0, time.UTC),
		time.Date(2026, 12, 16, 5, 2, 0, 0, time.UTC),
	}
	m := New(fakeStore{data: []byte("db")}, dir, time.Minute, 2)
	for _, ts := range times {
		ts := ts
		m.Now = func() time.Time { return ts }
		if _, err := m.Take(); err != nil {
			t.Fatalf("Take(%v): %v", ts, err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if len(names) != 4 {
		t.Fatalf("expected 2 db + 2 sha256 files, got %v", names)
	}
	for _, name := range names {
		if strings.Contains(name, "050000") {
			t.Fatalf("old snapshot was not pruned: %v", names)
		}
	}
}
