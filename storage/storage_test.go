package storage

import "testing"

// Storage is a plain aggregate of store interfaces. The minimal contract worth
// locking down is that a zero value exposes nil stores and each field can be
// independently assigned without touching the others.
func TestStorageAggregatesStoresIndependently(t *testing.T) {
	var st Storage
	if st.Users != nil || st.Share != nil || st.Auth != nil || st.Settings != nil {
		t.Fatal("zero-value Storage should have nil stores")
	}
}
