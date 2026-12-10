package bolt

import (
	"errors"
	"sort"
	"testing"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/share"
)

func newTestShareBackend(t *testing.T) shareBackend {
	t.Helper()
	return shareBackend{db: newTestDB(t)}
}

func remainingHashes(t *testing.T, s shareBackend) []string {
	t.Helper()

	links, err := s.All()
	if err != nil {
		t.Fatalf("All returned error: %v", err)
	}

	hashes := make([]string, 0, len(links))
	for _, link := range links {
		hashes = append(hashes, link.Hash)
	}
	sort.Strings(hashes)
	return hashes
}

func TestDeleteWithPathPrefix(t *testing.T) {
	t.Parallel()

	s := newTestShareBackend(t)

	links := []*share.Link{
		// user 1's links
		{Hash: "u1-a", Path: "/a", UserID: 1},
		{Hash: "u1-a-child", Path: "/a/child.txt", UserID: 1},
		{Hash: "u1-abc", Path: "/abc", UserID: 1}, // not a descendant of /a
		{Hash: "u1-other", Path: "/other", UserID: 1},
		// user 2's links — must never be touched when user 1 deletes
		{Hash: "u2-a", Path: "/a", UserID: 2},
		{Hash: "u2-a-child", Path: "/a/child.txt", UserID: 2},
	}
	for _, l := range links {
		if err := s.Save(l); err != nil {
			t.Fatalf("failed to save link %s: %v", l.Hash, err)
		}
	}

	// User 1 deletes their directory /a. Only user 1's /a and its descendants
	// should be removed; /abc (sibling sharing a byte prefix) and all of user
	// 2's links must remain.
	if err := s.DeleteWithPathPrefix("/a", 1); err != nil {
		t.Fatalf("DeleteWithPathPrefix returned error: %v", err)
	}

	got := remainingHashes(t, s)
	want := []string{"u1-abc", "u1-other", "u2-a", "u2-a-child"}
	if len(got) != len(want) {
		t.Fatalf("remaining hashes = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("remaining hashes = %v, want %v", got, want)
		}
	}
}

// Regression for the trailing-slash delete leaving a stale share
// (GHSA-pp88-jhwj-5qh5): deleting "/a/" must remove the exact "/a" share and its
// descendants, not just the descendants. Siblings and other users are untouched.
func TestDeleteWithPathPrefixTrailingSlash(t *testing.T) {
	t.Parallel()

	s := newTestShareBackend(t)

	links := []*share.Link{
		{Hash: "u1-a", Path: "/a", UserID: 1},
		{Hash: "u1-a-child", Path: "/a/child.txt", UserID: 1},
		{Hash: "u1-abc", Path: "/abc", UserID: 1}, // sibling sharing a byte prefix
		{Hash: "u2-a", Path: "/a", UserID: 2},     // other user, must remain
	}
	for _, l := range links {
		if err := s.Save(l); err != nil {
			t.Fatalf("failed to save link %s: %v", l.Hash, err)
		}
	}

	// Delete with a trailing slash, as the resource delete handler does for a
	// directory request like DELETE /api/resources/a/.
	if err := s.DeleteWithPathPrefix("/a/", 1); err != nil {
		t.Fatalf("DeleteWithPathPrefix returned error: %v", err)
	}

	got := remainingHashes(t, s)
	want := []string{"u1-abc", "u2-a"}
	if len(got) != len(want) {
		t.Fatalf("remaining hashes = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("remaining hashes = %v, want %v", got, want)
		}
	}
}

func TestDeleteWithPathPrefixNoMatch(t *testing.T) {
	t.Parallel()

	s := newTestShareBackend(t)

	// No links exist at all: this must be a no-op rather than an error.
	if err := s.DeleteWithPathPrefix("/a", 1); err != nil {
		t.Fatalf("DeleteWithPathPrefix on empty store returned error: %v", err)
	}
}

func TestShareQueries(t *testing.T) {
	t.Parallel()

	s := newTestShareBackend(t)
	links := []*share.Link{
		{Hash: "h1", Path: "/shared", UserID: 1, Expire: 0, PasswordHash: "bcrypt-hash", Token: "tok"},
		{Hash: "h2", Path: "/shared", UserID: 1, Expire: 123},
		{Hash: "h3", Path: "/shared", UserID: 2, Expire: 0},
		{Hash: "h4", Path: "/other", UserID: 1, Expire: 456},
	}
	for _, l := range links {
		if err := s.Save(l); err != nil {
			t.Fatalf("save %s: %v", l.Hash, err)
		}
	}

	got, err := s.GetByHash("h1")
	if err != nil {
		t.Fatalf("GetByHash: %v", err)
	}
	if got.PasswordHash != "bcrypt-hash" || got.Token != "tok" {
		t.Fatalf("secrets were not persisted: %+v", got)
	}
	if _, err := s.GetByHash("missing"); !errors.Is(err, fberrors.ErrNotExist) {
		t.Errorf("GetByHash(missing) = %v, want ErrNotExist", err)
	}

	perm, err := s.GetPermanent("/shared", 1)
	if err != nil {
		t.Fatalf("GetPermanent: %v", err)
	}
	if perm.Hash != "h1" {
		t.Errorf("GetPermanent hash = %q, want h1", perm.Hash)
	}
	if _, err := s.GetPermanent("/shared", 99); !errors.Is(err, fberrors.ErrNotExist) {
		t.Errorf("GetPermanent(other user) = %v, want ErrNotExist", err)
	}

	for name, tc := range map[string]struct {
		got  []*share.Link
		want []string
	}{
		"Gets": {func() []*share.Link {
			v, err := s.Gets("/shared", 1)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}(), []string{"h1", "h2"}},
		"FindByUserID": {func() []*share.Link {
			v, err := s.FindByUserID(1)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}(), []string{"h1", "h2", "h4"}},
	} {
		hashes := make([]string, 0, len(tc.got))
		for _, l := range tc.got {
			hashes = append(hashes, l.Hash)
		}
		sort.Strings(hashes)
		if len(hashes) != len(tc.want) {
			t.Errorf("%s hashes = %v, want %v", name, hashes, tc.want)
			continue
		}
		for i := range tc.want {
			if hashes[i] != tc.want[i] {
				t.Errorf("%s hashes = %v, want %v", name, hashes, tc.want)
				break
			}
		}
	}

	if err := s.Delete("h2"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := s.GetByHash("h2"); !errors.Is(err, fberrors.ErrNotExist) {
		t.Errorf("deleted hash still found: %v", err)
	}
	if err := s.Delete("missing"); err != nil {
		t.Errorf("Delete(missing) = %v, want nil", err)
	}
}

func TestAllEmptyIsNotExist(t *testing.T) {
	t.Parallel()
	s := newTestShareBackend(t)
	if _, err := s.All(); !errors.Is(err, fberrors.ErrNotExist) {
		t.Errorf("All on empty store = %v, want ErrNotExist", err)
	}
}
