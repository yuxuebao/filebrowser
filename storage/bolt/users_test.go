package bolt

import (
	"errors"
	"path/filepath"
	"testing"

	bolt "go.etcd.io/bbolt"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/users"
)

func newTestDB(t *testing.T) *bolt.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "db"), 0600)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newTestUsersBackend(t *testing.T) usersBackend {
	t.Helper()
	return usersBackend{db: newTestDB(t)}
}

// GetByScope must match case-insensitively: on a case-insensitive filesystem
// two scopes that differ only in case resolve to the same home directory, so
// the provisioning collision check has to treat them as the same scope.
func TestGetByScopeCaseInsensitive(t *testing.T) {
	st, err := NewStorage(newTestDB(t))
	if err != nil {
		t.Fatalf("new storage: %v", err)
	}
	if err := st.Users.Save(&users.User{Username: "CaseVictim", Password: "pw", Scope: "/users/CaseVictim"}); err != nil {
		t.Fatalf("save: %v", err)
	}

	for _, scope := range []string{"/users/CaseVictim", "/users/casevictim", "/USERS/CASEVICTIM"} {
		u, err := st.Users.GetByScope(scope)
		if err != nil {
			t.Errorf("GetByScope(%q) unexpected error: %v", scope, err)
			continue
		}
		if u.Username != "CaseVictim" {
			t.Errorf("GetByScope(%q) returned %q, want CaseVictim", scope, u.Username)
		}
	}

	// A genuinely different scope must still miss (and the regex-escaped query
	// must not match a superstring).
	for _, scope := range []string{"/users/other", "/users/CaseVictimX"} {
		if _, err := st.Users.GetByScope(scope); !errors.Is(err, fberrors.ErrNotExist) {
			t.Errorf("GetByScope(%q) expected ErrNotExist, got %v", scope, err)
		}
	}
}

func TestSaveAutoIncrementDoesNotRecycleIDs(t *testing.T) {
	b := newTestUsersBackend(t)

	first := &users.User{Username: "first", Scope: "/users/first"}
	if err := b.Save(first); err != nil {
		t.Fatalf("save first: %v", err)
	}
	if first.ID != 1 {
		t.Fatalf("first.ID = %d, want 1", first.ID)
	}

	second := &users.User{Username: "second", Scope: "/users/second"}
	if err := b.Save(second); err != nil {
		t.Fatalf("save second: %v", err)
	}
	if second.ID != 2 {
		t.Fatalf("second.ID = %d, want 2", second.ID)
	}

	if err := b.DeleteByID(second.ID); err != nil {
		t.Fatalf("delete second: %v", err)
	}
	third := &users.User{Username: "third", Scope: "/users/third"}
	if err := b.Save(third); err != nil {
		t.Fatalf("save third: %v", err)
	}
	if third.ID != 3 {
		t.Fatalf("third.ID = %d, want 3 (IDs must not be recycled)", third.ID)
	}
}

func TestSaveRejectsDuplicateUsernameAndAllowsUpsert(t *testing.T) {
	b := newTestUsersBackend(t)

	u := &users.User{Username: "alice", Password: "old", Scope: "/users/alice"}
	if err := b.Save(u); err != nil {
		t.Fatalf("save: %v", err)
	}

	dup := &users.User{Username: "alice", Password: "other", Scope: "/users/other"}
	if err := b.Save(dup); !errors.Is(err, fberrors.ErrExist) {
		t.Fatalf("duplicate username: got %v, want ErrExist", err)
	}

	// Saving the same primary key is an upsert (used by full user updates).
	u.Password = "new"
	if err := b.Save(u); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := b.GetBy(u.ID)
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	if got.Password != "new" {
		t.Fatalf("password = %q, want new", got.Password)
	}
}

func TestUpdateOnlyTouchesRequestedFields(t *testing.T) {
	b := newTestUsersBackend(t)

	u := &users.User{Username: "bob", Password: "hash", Locale: "en", Scope: "/users/bob"}
	if err := b.Save(u); err != nil {
		t.Fatalf("save: %v", err)
	}

	partial := &users.User{ID: u.ID, Username: "bob", Locale: "zh"}
	if err := b.Update(partial, "Locale"); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := b.GetBy(u.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Locale != "zh" {
		t.Errorf("Locale = %q, want zh", got.Locale)
	}
	if got.Password != "hash" {
		t.Errorf("Password = %q, want hash (must be preserved)", got.Password)
	}
	if got.Scope != "/users/bob" {
		t.Errorf("Scope = %q, want /users/bob (must be preserved)", got.Scope)
	}
}

func TestNewStorageRejectsLegacyStormDatabase(t *testing.T) {
	db := newTestDB(t)
	if err := db.Update(func(tx *bolt.Tx) error {
		if _, err := tx.CreateBucket([]byte("__storm_db")); err != nil {
			return err
		}
		if _, err := tx.CreateBucket([]byte("User")); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("seed legacy buckets: %v", err)
	}

	if _, err := NewStorage(db); !errors.Is(err, errLegacyStormDatabase) {
		t.Fatalf("NewStorage on legacy db = %v, want errLegacyStormDatabase", err)
	}

	if err := db.View(func(tx *bolt.Tx) error {
		if tx.Bucket(bucketConfig) != nil {
			t.Error("legacy database was modified: config bucket was created")
		}
		return nil
	}); err != nil {
		t.Fatalf("inspect db: %v", err)
	}
}

func TestUsernameIndexUpdatedOnRenameAndDelete(t *testing.T) {
	b := newTestUsersBackend(t)

	u := &users.User{Username: "old", Scope: "/users/old"}
	if err := b.Save(u); err != nil {
		t.Fatalf("save: %v", err)
	}

	if err := b.Update(&users.User{ID: u.ID, Username: "new"}, "Username"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, err := b.GetBy("old"); !errors.Is(err, fberrors.ErrNotExist) {
		t.Errorf("old username still resolves: %v", err)
	}
	if got, err := b.GetBy("new"); err != nil || got.ID != u.ID {
		t.Errorf("GetBy(new) = %v, %v; want ID %d", got, err, u.ID)
	}

	other := &users.User{Username: "other", Scope: "/users/other"}
	if err := b.Save(other); err != nil {
		t.Fatalf("save other: %v", err)
	}
	if err := b.Update(&users.User{ID: other.ID, Username: "new"}, "Username"); !errors.Is(err, fberrors.ErrExist) {
		t.Errorf("duplicate rename: got %v, want ErrExist", err)
	}

	if err := b.DeleteByID(u.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := b.GetBy("new"); !errors.Is(err, fberrors.ErrNotExist) {
		t.Errorf("deleted username still resolves: %v", err)
	}
}

func TestCountAdminsAndDeleteByUsername(t *testing.T) {
	b := newTestUsersBackend(t)

	admin := &users.User{Username: "root", Scope: "/users/root"}
	admin.Perm.Admin = true
	plain := &users.User{Username: "guest", Scope: "/users/guest"}
	for _, u := range []*users.User{admin, plain} {
		if err := b.Save(u); err != nil {
			t.Fatalf("save %s: %v", u.Username, err)
		}
	}

	count, err := b.CountAdmins()
	if err != nil {
		t.Fatalf("count admins: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}

	if err := b.DeleteByUsername("guest"); err != nil {
		t.Fatalf("delete by username: %v", err)
	}
	if _, err := b.GetBy("guest"); !errors.Is(err, fberrors.ErrNotExist) {
		t.Errorf("deleted user still found: %v", err)
	}
	if _, err := b.GetBy(plain.ID); !errors.Is(err, fberrors.ErrNotExist) {
		t.Errorf("deleted ID still found: %v", err)
	}
}
