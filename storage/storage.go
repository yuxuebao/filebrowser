package storage

import (
	"errors"
	"io"

	"github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/share"
	"github.com/filebrowser/filebrowser/v2/users"
)

// Storage is a storage powered by a Backend which makes the necessary
// verifications when fetching and saving data to ensure consistency.
type Storage struct {
	Users    users.Store
	Share    *share.Storage
	Auth     *auth.Storage
	Settings *settings.Storage

	// SnapshotFunc writes a consistent snapshot of the underlying database to
	// w. It is optional; backends that do not support snapshots leave it nil.
	SnapshotFunc func(io.Writer) error
}

// WriteSnapshot writes a consistent snapshot of the database to w.
func (s *Storage) WriteSnapshot(w io.Writer) error {
	if s.SnapshotFunc == nil {
		return errors.New("database snapshots are not supported by this storage backend")
	}
	return s.SnapshotFunc(w)
}
