package bolt

import (
	bolt "go.etcd.io/bbolt"
)

func get(db *bolt.DB, name string, to interface{}) error {
	return kvGet(db, bucketConfig, name, to)
}

func save(db *bolt.DB, name string, from interface{}) error {
	return kvPut(db, bucketConfig, name, from)
}
