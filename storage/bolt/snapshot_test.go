package bolt

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	bolt "go.etcd.io/bbolt"

	"github.com/filebrowser/filebrowser/v2/users"
)

func TestWriteSnapshotProducesUsableDatabase(t *testing.T) {
	st, err := NewStorage(newTestDB(t))
	if err != nil {
		t.Fatalf("new storage: %v", err)
	}
	u := &users.User{Username: "snapuser", Password: "pw"}
	if err := st.Users.Save(u); err != nil {
		t.Fatalf("save user: %v", err)
	}

	var buf bytes.Buffer
	if err := st.WriteSnapshot(&buf); err != nil {
		t.Fatalf("WriteSnapshot: %v", err)
	}

	path := filepath.Join(t.TempDir(), "snapshot.db")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatalf("write snapshot file: %v", err)
	}
	db, err := bolt.Open(path, 0600, nil)
	if err != nil {
		t.Fatalf("open snapshot db: %v", err)
	}
	defer db.Close()

	snapStorage, err := NewStorage(db)
	if err != nil {
		t.Fatalf("new storage from snapshot: %v", err)
	}
	got, err := snapStorage.Users.Get("", false, u.ID)
	if err != nil {
		t.Fatalf("get user from snapshot: %v", err)
	}
	if got.Username != "snapuser" {
		t.Fatalf("username = %q, want snapuser", got.Username)
	}
}
