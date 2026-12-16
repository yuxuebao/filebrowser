// Package snapshot writes consistent online snapshots of the metadata database.
package snapshot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const snapshotPrefix = "filebrowser-"

// Snapshotter writes a consistent copy of the database to w.
type Snapshotter interface {
	WriteSnapshot(w io.Writer) error
}

// Manager creates periodic database snapshots in Dir and prunes old ones.
type Manager struct {
	Store    Snapshotter
	Dir      string
	Interval time.Duration
	Keep     int

	// Now is overridable in tests; nil uses time.Now.
	Now func() time.Time
}

// New creates a snapshot manager.
func New(store Snapshotter, dir string, interval time.Duration, keep int) *Manager {
	return &Manager{
		Store:    store,
		Dir:      dir,
		Interval: interval,
		Keep:     keep,
	}
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

// Take writes one snapshot and its SHA256 checksum atomically, then prunes old
// snapshots. It returns the path of the created snapshot.
func (m *Manager) Take() (string, error) {
	if m.Dir == "" {
		return "", fmt.Errorf("snapshot directory is empty")
	}
	if m.Store == nil {
		return "", fmt.Errorf("snapshot store is nil")
	}
	if err := os.MkdirAll(m.Dir, 0o750); err != nil {
		return "", fmt.Errorf("create snapshot directory: %w", err)
	}

	name := snapshotPrefix + m.now().Format("20060102T150405.000000000Z") + ".db"
	finalPath := filepath.Join(m.Dir, name)

	tmp, err := os.CreateTemp(m.Dir, ".filebrowser-snapshot-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temp snapshot: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	if err := m.Store.WriteSnapshot(io.MultiWriter(tmp, hasher)); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("write snapshot: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("sync snapshot: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close snapshot: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o640); err != nil {
		return "", fmt.Errorf("chmod snapshot: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", fmt.Errorf("rename snapshot: %w", err)
	}
	cleanupTmp = false

	if err := writeChecksum(finalPath, name, hasher.Sum(nil)); err != nil {
		_ = os.Remove(finalPath)
		return "", err
	}

	if m.Keep > 0 {
		if err := m.prune(); err != nil {
			log.Printf("snapshot: prune failed: %v", err)
		}
	}
	return finalPath, nil
}

func writeChecksum(finalPath, name string, sum []byte) error {
	dir := filepath.Dir(finalPath)
	tmp, err := os.CreateTemp(dir, ".filebrowser-sha-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp checksum: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	line := hex.EncodeToString(sum) + "  " + name + "\n"
	if _, err := tmp.WriteString(line); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write checksum: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync checksum: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close checksum: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o640); err != nil {
		return fmt.Errorf("chmod checksum: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath+".sha256"); err != nil {
		return fmt.Errorf("rename checksum: %w", err)
	}
	cleanup = false
	return nil
}

func (m *Manager) prune() error {
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return fmt.Errorf("read snapshot directory: %w", err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, snapshotPrefix) && strings.HasSuffix(name, ".db") {
			names = append(names, name)
		}
	}
	if len(names) <= m.Keep {
		return nil
	}
	sort.Strings(names)
	for _, name := range names[:len(names)-m.Keep] {
		if err := os.Remove(filepath.Join(m.Dir, name)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove old snapshot %s: %w", name, err)
		}
		if err := os.Remove(filepath.Join(m.Dir, name+".sha256")); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove old checksum %s: %w", name, err)
		}
	}
	return nil
}

// Run takes an initial snapshot and then snapshots on every interval until ctx
// is canceled.
func (m *Manager) Run(ctx context.Context) {
	if _, err := m.Take(); err != nil {
		log.Printf("snapshot: initial snapshot failed: %v", err)
	}
	if m.Interval <= 0 {
		return
	}
	ticker := time.NewTicker(m.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := m.Take(); err != nil {
				log.Printf("snapshot: %v", err)
			}
		}
	}
}
