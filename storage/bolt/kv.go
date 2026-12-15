package bolt

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	bolt "go.etcd.io/bbolt"
)

var (
	bucketConfig    = []byte("config")
	bucketUsers     = []byte("users")
	bucketUsernames = []byte("usernames")
	bucketShares    = []byte("shares")
)

// Open opens (or creates) a bbolt database at path. It is the single entry
// single entry point used by the server and by tests.
func Open(path string, mode os.FileMode) (*bolt.DB, error) {
	return bolt.Open(path, mode, &bolt.Options{Timeout: 0})
}

// u64key encodes a uint primary key into a fixed-width big-endian bucket key.
func u64key(id uint) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, uint64(id))
	return b
}

// kvGet reads a JSON value by string key from the given bucket.
func kvGet(db *bolt.DB, bucket []byte, key string, to interface{}) error {
	err := db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucket)
		if b == nil {
			return fberrors.ErrNotExist
		}
		v := b.Get([]byte(key))
		if v == nil {
			return fberrors.ErrNotExist
		}
		return json.Unmarshal(v, to)
	})
	return err
}

// kvPut writes a JSON value under a string key.
func kvPut(db *bolt.DB, bucket []byte, key string, from interface{}) error {
	encoded, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucket)
		if err != nil {
			return err
		}
		return b.Put([]byte(key), encoded)
	})
}

// kvAll decodes every value in a bucket into out (a pointer to a slice).
// Callers provide a fresh slice element via newElem.
func kvAll(db *bolt.DB, bucket []byte, newElem func() interface{}, appendElem func(interface{})) error {
	return db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucket)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			elem := newElem()
			if err := json.Unmarshal(v, elem); err != nil {
				return err
			}
			appendElem(elem)
			return nil
		})
	})
}

func notExist(err error) bool {
	return errors.Is(err, fberrors.ErrNotExist)
}
