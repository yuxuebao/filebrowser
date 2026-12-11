package share

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
)

type memoryBackend struct {
	links   map[string]*Link
	deleted []string
}

func newMemoryBackend(links ...*Link) *memoryBackend {
	b := &memoryBackend{links: map[string]*Link{}}
	for _, l := range links {
		b.links[l.Hash] = l
	}
	return b
}

func (b *memoryBackend) All() ([]*Link, error) {
	return b.list(nil, 0), nil
}

func (b *memoryBackend) FindByUserID(id uint) ([]*Link, error) {
	var out []*Link
	for _, l := range b.links {
		if l.UserID == id {
			out = append(out, l)
		}
	}
	return out, nil
}

func (b *memoryBackend) GetByHash(hash string) (*Link, error) {
	l, ok := b.links[hash]
	if !ok {
		return nil, fberrors.ErrNotExist
	}
	return l, nil
}

func (b *memoryBackend) GetPermanent(path string, id uint) (*Link, error) {
	for _, l := range b.links {
		if l.Path == path && l.UserID == id && l.Expire == 0 {
			return l, nil
		}
	}
	return nil, fberrors.ErrNotExist
}

func (b *memoryBackend) Gets(path string, id uint) ([]*Link, error) {
	return b.list(func(l *Link) bool { return l.Path == path && l.UserID == id }, 0), nil
}

func (b *memoryBackend) list(match func(*Link) bool, _ uint) []*Link {
	var out []*Link
	for _, l := range b.links {
		if match == nil || match(l) {
			out = append(out, l)
		}
	}
	return out
}

func (b *memoryBackend) Save(l *Link) error {
	b.links[l.Hash] = l
	return nil
}

func (b *memoryBackend) Delete(hash string) error {
	delete(b.links, hash)
	b.deleted = append(b.deleted, hash)
	return nil
}

func (b *memoryBackend) DeleteWithPathPrefix(path string, userID uint) error {
	for hash, l := range b.links {
		if l.UserID == userID && strings.HasPrefix(l.Path, path) {
			_ = b.Delete(hash)
		}
	}
	return nil
}

func expiredLink(hash, path string) *Link {
	return &Link{Hash: hash, Path: path, UserID: 1, Expire: time.Now().Add(-time.Hour).Unix()}
}

func liveLink(hash, path string) *Link {
	return &Link{Hash: hash, Path: path, UserID: 1, Expire: 0}
}

func TestStoragePurgesEveryExpiredLink(t *testing.T) {
	back := newMemoryBackend(
		expiredLink("expired-1", "/a"),
		expiredLink("expired-2", "/b"),
		liveLink("live", "/c"),
	)
	st := NewStorage(back)

	links, err := st.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(links) != 1 || links[0].Hash != "live" {
		t.Fatalf("All returned %v, want only the live link", links)
	}
	if len(back.deleted) != 2 {
		t.Errorf("deleted %v, want both expired hashes", back.deleted)
	}
	if _, ok := back.links["expired-2"]; ok {
		t.Error("second expired link was left in the backend")
	}
}

func TestStorageGetByHashExpiredIsNotExist(t *testing.T) {
	back := newMemoryBackend(expiredLink("expired", "/a"), liveLink("live", "/b"))
	st := NewStorage(back)

	link, err := st.GetByHash("expired")
	if !errors.Is(err, fberrors.ErrNotExist) {
		t.Fatalf("GetByHash(expired) err = %v, want ErrNotExist; link=%v", err, link)
	}
	if len(back.deleted) != 1 || back.deleted[0] != "expired" {
		t.Errorf("deleted %v, want [expired]", back.deleted)
	}

	link, err = st.GetByHash("live")
	if err != nil || link.Hash != "live" {
		t.Fatalf("GetByHash(live) = %v, %v", link, err)
	}
}

func TestStorageGetsAndFindByUserIDPurgeExpired(t *testing.T) {
	back := newMemoryBackend(
		expiredLink("expired", "/a"),
		liveLink("live-1", "/a"),
		liveLink("live-2", "/b"),
	)
	st := NewStorage(back)

	cases := map[string]struct {
		get  func() ([]*Link, error)
		want []string
	}{
		"Gets":         {func() ([]*Link, error) { return st.Gets("/a", 1) }, []string{"live-1"}},
		"FindByUserID": {func() ([]*Link, error) { return st.FindByUserID(1) }, []string{"live-1", "live-2"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// Re-seed because the first call deletes the expired link.
			back.links["expired"] = expiredLink("expired", "/a")
			back.deleted = nil
			links, err := tc.get()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			hashes := make([]string, 0, len(links))
			for _, l := range links {
				hashes = append(hashes, l.Hash)
			}
			// The in-memory backend iterates a map, so the order is not
			// guaranteed. Sort both sides to compare them as sets; the
			// contract here is which links are returned, not their order.
			sort.Strings(hashes)
			want := append([]string(nil), tc.want...)
			sort.Strings(want)
			if len(hashes) != len(want) {
				t.Fatalf("%s returned %v, want %v", name, hashes, want)
			}
			for i, hash := range want {
				if hashes[i] != hash {
					t.Fatalf("%s returned %v, want %v", name, hashes, want)
				}
			}
			if len(back.deleted) != 1 {
				t.Errorf("%s deleted %v, want one expired link", name, back.deleted)
			}
		})
	}
}

func TestLinkJSONKeepsServerSideSecrets(t *testing.T) {
	original := &Link{
		Hash:         "hash",
		Path:         "/file.txt",
		UserID:       7,
		Expire:       0,
		PasswordHash: "$2a$10$stored-hash",
		Token:        "bypass-token",
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, field := range []string{"password_hash", "token"} {
		if !strings.Contains(string(data), field) {
			t.Errorf("stored JSON lost %q: %s", field, data)
		}
	}

	var decoded Link
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.PasswordHash != original.PasswordHash || decoded.Token != original.Token {
		t.Errorf("round-trip lost secrets: %+v", decoded)
	}
}
