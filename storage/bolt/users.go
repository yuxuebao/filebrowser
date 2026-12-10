package bolt

import (
	"encoding/binary"
	"encoding/json"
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
	var match func(*users.User) bool
	switch v := i.(type) {
	case uint:
		match = func(u *users.User) bool { return u.ID == v }
	case string:
		match = func(u *users.User) bool { return u.Username == v }
	default:
		return nil, fberrors.ErrInvalidDataType
	}

	var found *users.User
	err := kvAll(st.db, bucketUsers,
		func() interface{} { return &users.User{} },
		func(elem interface{}) {
			u := elem.(*users.User)
			if found == nil && match(u) {
				found = u
			}
		})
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
	err := kvAll(st.db, bucketUsers,
		func() interface{} { return &users.User{} },
		func(elem interface{}) {
			u := elem.(*users.User)
			if found == nil && pattern.MatchString(u.Scope) {
				found = u
			}
		})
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

		encoded, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		return b.Put(u64key(stored.ID), encoded)
	})
}

func (st usersBackend) Save(user *users.User) error {
	return st.db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucketUsers)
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

		// Username is unique across users.
		if err := b.ForEach(func(_, v []byte) error {
			var existing users.User
			if err := json.Unmarshal(v, &existing); err != nil {
				return err
			}
			if existing.ID != user.ID && existing.Username == user.Username {
				return fberrors.ErrExist
			}
			return nil
		}); err != nil {
			return err
		}

		encoded, err := json.Marshal(user)
		if err != nil {
			return err
		}
		return b.Put(u64key(user.ID), encoded)
	})
}

func (st usersBackend) DeleteByID(id uint) error {
	return st.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketUsers)
		if b == nil {
			return nil
		}
		return b.Delete(u64key(id))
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
