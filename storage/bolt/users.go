package bolt

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"

	bolt "go.etcd.io/bbolt"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/users"
)

type usersBackend struct {
	db *bolt.DB
}

var errStopIteration = errors.New("stop iteration")

// ensureUserIndexTx creates the username->user ID index if it is missing and
// populates it from the users bucket, so existing databases keep working
// after upgrading.
func ensureUserIndexTx(tx *bolt.Tx) (*bolt.Bucket, error) {
	if ib := tx.Bucket(bucketUsernames); ib != nil {
		return ib, nil
	}

	ib, err := tx.CreateBucket(bucketUsernames)
	if err != nil {
		return nil, err
	}

	ub := tx.Bucket(bucketUsers)
	if ub == nil {
		return ib, nil
	}

	err = ub.ForEach(func(k, v []byte) error {
		var u users.User
		if err := json.Unmarshal(v, &u); err != nil {
			return err
		}
		return ib.Put([]byte(u.Username), k)
	})
	if err != nil {
		return nil, err
	}
	return ib, nil
}

func ensureUserIndex(db *bolt.DB) error {
	return db.Update(func(tx *bolt.Tx) error {
		_, err := ensureUserIndexTx(tx)
		return err
	})
}

// nextUserID allocates an auto-increment user ID from a dedicated sequence
// key so deleting the highest-ID user never recycles an ID.
func nextUserID(tx *bolt.Tx) (uint, error) {
	cb, err := tx.CreateBucketIfNotExists(bucketConfig)
	if err != nil {
		return 0, err
	}

	var seq uint64
	if raw := cb.Get([]byte("userSeq")); raw != nil {
		seq = binary.BigEndian.Uint64(raw)
	}
	seq++

	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, seq)
	if err := cb.Put([]byte("userSeq"), encoded); err != nil {
		return 0, err
	}
	return uint(seq), nil
}

func (st usersBackend) GetBy(i interface{}) (*users.User, error) {
	switch v := i.(type) {
	case uint:
		u := &users.User{}
		if err := kvGet(st.db, bucketUsers, string(u64key(v)), u); err != nil {
			return nil, err
		}
		return u, nil
	case string:
		return st.getByUsername(v)
	default:
		return nil, fberrors.ErrInvalidDataType
	}
}

func (st usersBackend) getByUsername(username string) (*users.User, error) {
	var found *users.User
	err := st.db.View(func(tx *bolt.Tx) error {
		ub := tx.Bucket(bucketUsers)
		if ub == nil {
			return fberrors.ErrNotExist
		}

		if ib := tx.Bucket(bucketUsernames); ib != nil {
			rawID := ib.Get([]byte(username))
			if rawID == nil {
				return fberrors.ErrNotExist
			}
			raw := ub.Get(rawID)
			if raw == nil {
				return fberrors.ErrNotExist
			}
			u := &users.User{}
			if err := json.Unmarshal(raw, u); err != nil {
				return err
			}
			found = u
			return nil
		}

		// Legacy database without an index: scan and stop at the first match.
		return ub.ForEach(func(_, v []byte) error {
			var u users.User
			if err := json.Unmarshal(v, &u); err != nil {
				return err
			}
			if u.Username == username {
				found = &u
				return errStopIteration
			}
			return nil
		})
	})
	if errors.Is(err, errStopIteration) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, fberrors.ErrNotExist
	}
	return found, nil
}

func (st usersBackend) GetByScope(scope string) (*users.User, error) {
	// Match case-insensitively: on a case-insensitive filesystem two scopes
	// that differ only in case (e.g. /users/Alice and /users/alice) resolve to
	// the same home directory, so they must be treated as a collision.
	pattern := regexp.MustCompile("(?i)^" + regexp.QuoteMeta(scope) + "$")

	var found *users.User
	err := st.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b == nil {
			return nil
		}
		return b.ForEach(func(_, v []byte) error {
			u := &users.User{}
			if err := json.Unmarshal(v, u); err != nil {
				return err
			}
			if pattern.MatchString(u.Scope) {
				found = u
				return errStopIteration
			}
			return nil
		})
	})
	if errors.Is(err, errStopIteration) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, fberrors.ErrNotExist
	}
	return found, nil
}

func (st usersBackend) Gets() ([]*users.User, error) {
	var all []*users.User
	err := kvAll(st.db, bucketUsers,
		func() interface{} { return &users.User{} },
		func(elem interface{}) { all = append(all, elem.(*users.User)) })
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, fberrors.ErrNotExist
	}
	return all, nil
}

func (st usersBackend) Update(user *users.User, fields ...string) error {
	if len(fields) == 0 {
		return st.Save(user)
	}

	// Load the persisted copy so fields not listed in `fields` keep their
	// stored values, then apply only the requested fields.
	return st.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b == nil {
			return fberrors.ErrNotExist
		}
		raw := b.Get(u64key(user.ID))
		if raw == nil {
			return fberrors.ErrNotExist
		}

		stored := &users.User{}
		if err := json.Unmarshal(raw, stored); err != nil {
			return err
		}
		ib, err := ensureUserIndexTx(tx)
		if err != nil {
			return err
		}
		oldUsername := stored.Username

		src := reflect.ValueOf(user).Elem()
		dst := reflect.ValueOf(stored).Elem()
		for _, field := range fields {
			srcField := src.FieldByName(field)
			dstField := dst.FieldByName(field)
			if !srcField.IsValid() || !dstField.IsValid() {
				return fmt.Errorf("invalid field: %s", field)
			}
			if !dstField.CanSet() {
				return fmt.Errorf("field cannot be set: %s", field)
			}
			dstField.Set(srcField)
		}

		key := u64key(stored.ID)
		if stored.Username != oldUsername {
			if rawID := ib.Get([]byte(stored.Username)); rawID != nil && !bytes.Equal(rawID, key) {
				return fberrors.ErrExist
			}
			if err := ib.Delete([]byte(oldUsername)); err != nil {
				return err
			}
			if err := ib.Put([]byte(stored.Username), key); err != nil {
				return err
			}
		}

		encoded, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		return b.Put(key, encoded)
	})
}

func (st usersBackend) Save(user *users.User) error {
	return st.db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketUsers)
		if err != nil {
			return err
		}
		ib, err := ensureUserIndexTx(tx)
		if err != nil {
			return err
		}

		if user.ID == 0 {
			id, err := nextUserID(tx)
			if err != nil {
				return err
			}
			user.ID = id
		}
		// Save is an upsert: an existing primary key is overwritten.
		// Only a collision on the unique Username field is an error.

		key := u64key(user.ID)

		// Username is unique across users.
		if rawID := ib.Get([]byte(user.Username)); rawID != nil && !bytes.Equal(rawID, key) {
			return fberrors.ErrExist
		}

		// If an existing user is being renamed by this upsert, drop its old
		// username index entry.
		if oldRaw := b.Get(key); oldRaw != nil {
			var old users.User
			if err := json.Unmarshal(oldRaw, &old); err != nil {
				return err
			}
			if old.Username != user.Username {
				if err := ib.Delete([]byte(old.Username)); err != nil {
					return err
				}
			}
		}

		if err := ib.Put([]byte(user.Username), key); err != nil {
			return err
		}

		encoded, err := json.Marshal(user)
		if err != nil {
			return err
		}
		return b.Put(key, encoded)
	})
}

func (st usersBackend) DeleteByID(id uint) error {
	return st.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b == nil {
			return nil
		}
		key := u64key(id)
		if raw := b.Get(key); raw != nil {
			var u users.User
			if err := json.Unmarshal(raw, &u); err != nil {
				return err
			}
			if ib := tx.Bucket(bucketUsernames); ib != nil {
				if err := ib.Delete([]byte(u.Username)); err != nil {
					return err
				}
			}
		}
		return b.Delete(key)
	})
}

func (st usersBackend) DeleteByUsername(username string) error {
	user, err := st.GetBy(username)
	if err != nil {
		return err
	}
	return st.DeleteByID(user.ID)
}

func (st usersBackend) CountAdmins() (int, error) {
	count := 0
	err := kvAll(st.db, bucketUsers,
		func() interface{} { return &users.User{} },
		func(elem interface{}) {
			if elem.(*users.User).Perm.Admin {
				count++
			}
		})
	return count, err
}
