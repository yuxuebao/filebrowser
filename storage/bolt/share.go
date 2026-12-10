package bolt

import (
	"encoding/json"
	"errors"
	"strings"

	bolt "go.etcd.io/bbolt"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/share"
)

type shareBackend struct {
	db *bolt.DB
}

// shareAll decodes every link in the bucket. An empty bucket is reported as
// ErrNotExist to preserve the behavior the HTTP handlers rely on.
func shareAll(db *bolt.DB) ([]*share.Link, error) {
	var v []*share.Link
	if err := kvAll(db, bucketShares,
		func() interface{} { return &share.Link{} },
		func(elem interface{}) { v = append(v, elem.(*share.Link)) }); err != nil {
		return nil, err
	}
	if len(v) == 0 {
		return nil, fberrors.ErrNotExist
	}
	return v, nil
}

func (s shareBackend) All() ([]*share.Link, error) {
	return shareAll(s.db)
}

func (s shareBackend) FindByUserID(id uint) ([]*share.Link, error) {
	var v []*share.Link
	if err := kvAll(s.db, bucketShares,
		func() interface{} { return &share.Link{} },
		func(elem interface{}) {
			l := elem.(*share.Link)
			if l.UserID == id {
				v = append(v, l)
			}
		}); err != nil {
		return nil, err
	}
	if len(v) == 0 {
		return v, fberrors.ErrNotExist
	}
	return v, nil
}

func (s shareBackend) GetByHash(hash string) (*share.Link, error) {
	var v share.Link
	if err := kvGet(s.db, bucketShares, hash, &v); err != nil {
		if notExist(err) {
			return nil, fberrors.ErrNotExist
		}
		return nil, err
	}
	return &v, nil
}

func (s shareBackend) GetPermanent(path string, id uint) (*share.Link, error) {
	var found *share.Link
	if err := kvAll(s.db, bucketShares,
		func() interface{} { return &share.Link{} },
		func(elem interface{}) {
			l := elem.(*share.Link)
			if found == nil && l.Path == path && l.Expire == 0 && l.UserID == id {
				found = l
			}
		}); err != nil {
		return nil, err
	}
	if found == nil {
		return nil, fberrors.ErrNotExist
	}
	return found, nil
}

func (s shareBackend) Gets(path string, id uint) ([]*share.Link, error) {
	var v []*share.Link
	if err := kvAll(s.db, bucketShares,
		func() interface{} { return &share.Link{} },
		func(elem interface{}) {
			l := elem.(*share.Link)
			if l.Path == path && l.UserID == id {
				v = append(v, l)
			}
		}); err != nil {
		return nil, err
	}
	if len(v) == 0 {
		return v, fberrors.ErrNotExist
	}
	return v, nil
}

func (s shareBackend) Save(l *share.Link) error {
	encoded, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketShares)
		if err != nil {
			return err
		}
		return b.Put([]byte(l.Hash), encoded)
	})
}

func (s shareBackend) Delete(hash string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketShares)
		if b == nil {
			return nil
		}
		return b.Delete([]byte(hash))
	})
}

func (s shareBackend) DeleteWithPathPrefix(pathPrefix string, userID uint) error {
	// Share paths are stored without a trailing slash.
	prefix := strings.TrimRight(pathPrefix, "/")

	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketShares)
		if b == nil {
			return nil
		}

		var keys [][]byte
		if err := b.ForEach(func(k, v []byte) error {
			var link share.Link
			if err := json.Unmarshal(v, &link); err != nil {
				return err
			}
			if link.UserID != userID {
				return nil
			}
			if link.Path != prefix && !strings.HasPrefix(link.Path, prefix+"/") {
				return nil
			}
			keys = append(keys, append([]byte(nil), k...))
			return nil
		}); err != nil {
			return err
		}

		var err error
		for _, k := range keys {
			err = errors.Join(err, b.Delete(k))
		}
		return err
	})
}
