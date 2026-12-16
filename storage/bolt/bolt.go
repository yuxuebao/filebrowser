package bolt

import (
	"errors"
	"io"

	bolt "go.etcd.io/bbolt"

	"github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/share"
	"github.com/filebrowser/filebrowser/v2/storage"
	"github.com/filebrowser/filebrowser/v2/users"
)

var errLegacyStormDatabase = errors.New("database uses the legacy storm/v3 layout; back it up and initialize a fresh database (see docs/upgrading.md)")

// checkDatabaseFormat refuses legacy storm/v3 databases before writing
// anything, so opening an old database with the new binary cannot partially
// mutate it.
func checkDatabaseFormat(db *bolt.DB) error {
	return db.View(func(tx *bolt.Tx) error {
		if tx.Bucket([]byte("__storm_db")) != nil {
			return errLegacyStormDatabase
		}
		for _, name := range []string{"User", "Link"} {
			if tx.Bucket([]byte(name)) != nil {
				return errLegacyStormDatabase
			}
		}
		return nil
	})
}

// NewStorage creates a storage.Storage backed by a native bbolt database.
func NewStorage(db *bolt.DB) (*storage.Storage, error) {
	if err := checkDatabaseFormat(db); err != nil {
		return nil, err
	}

	userStore := users.NewStorage(usersBackend{db: db})
	shareStore := share.NewStorage(shareBackend{db: db})
	settingsStore := settings.NewStorage(settingsBackend{db: db})
	authStore := auth.NewStorage(authBackend{db: db}, userStore)

	if err := ensureUserIndex(db); err != nil {
		return nil, err
	}

	err := save(db, "version", 2)
	if err != nil {
		return nil, err
	}

	return &storage.Storage{
		Auth:     authStore,
		Users:    userStore,
		Share:    shareStore,
		Settings: settingsStore,
		SnapshotFunc: func(w io.Writer) error {
			return db.View(func(tx *bolt.Tx) error {
				_, err := tx.WriteTo(w)
				return err
			})
		},
	}, nil
}
