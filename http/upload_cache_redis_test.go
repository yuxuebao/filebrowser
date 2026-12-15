package fbhttp

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// testShadowTTL is short enough to let a timer fire inside a test and long
// enough not to race with the assertions that follow Register.
const testShadowTTL = 25 * time.Millisecond

// fakeRedisCommand is a redisCommander backed by a map. It only has to be
// faithful about which key exists, which is all the reclaim bookkeeping asks.
type fakeRedisCommand struct {
	mu        sync.Mutex
	data      map[string]string
	existsErr error
	closed    bool
}

func newFakeRedisCommand() *fakeRedisCommand {
	return &fakeRedisCommand{data: map[string]string{}}
}

func (f *fakeRedisCommand) Set(_ context.Context, key string, value interface{}, _ time.Duration) *redis.StatusCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[key] = toString(value)
	cmd := redis.NewStatusCmd(context.Background())
	cmd.SetVal("OK")
	return cmd
}

func (f *fakeRedisCommand) Del(_ context.Context, keys ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for _, key := range keys {
		if _, ok := f.data[key]; ok {
			delete(f.data, key)
			n++
		}
	}
	cmd := redis.NewIntCmd(context.Background())
	cmd.SetVal(n)
	return cmd
}

func (f *fakeRedisCommand) Get(_ context.Context, key string) *redis.StringCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := redis.NewStringCmd(context.Background())
	value, ok := f.data[key]
	if !ok {
		cmd.SetErr(redis.Nil)
		return cmd
	}
	cmd.SetVal(value)
	return cmd
}

func (f *fakeRedisCommand) Expire(_ context.Context, key string, _ time.Duration) *redis.BoolCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.data[key]
	cmd := redis.NewBoolCmd(context.Background())
	cmd.SetVal(ok)
	return cmd
}

func (f *fakeRedisCommand) Exists(_ context.Context, keys ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := redis.NewIntCmd(context.Background())
	if f.existsErr != nil {
		cmd.SetErr(f.existsErr)
		return cmd
	}
	var n int64
	for _, key := range keys {
		if _, ok := f.data[key]; ok {
			n++
		}
	}
	cmd.SetVal(n)
	return cmd
}

func (f *fakeRedisCommand) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func (f *fakeRedisCommand) has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.data[key]
	return ok
}

func (f *fakeRedisCommand) drop(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.data, key)
}

func toString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case int:
		return strconv.Itoa(v)
	default:
		return fmt.Sprint(v)
	}
}

func newTestRedisUploadCache(t *testing.T) (*redisUploadCache, *fakeRedisCommand) {
	t.Helper()
	fake := newFakeRedisCommand()
	c := newRedisUploadCacheWithTTL(fake, testShadowTTL)
	t.Cleanup(c.Close)
	return c, fake
}

// counter returns a removal callback that records how often it ran.
func counter(mu *sync.Mutex, n *int) func() error {
	return func() error {
		mu.Lock()
		defer mu.Unlock()
		*n++
		return nil
	}
}

func countOf(mu *sync.Mutex, n *int) int {
	mu.Lock()
	defer mu.Unlock()
	return *n
}

// trackedBy reports whether the cache still watches the given upload.
func trackedBy(c *redisUploadCache, filePath string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.pending[filePath]
	return ok
}

func waitFor(t *testing.T, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

// An abandoned upload leaves the key gone from redis, so the local timer must
// hand the staged file to the scoped removal callback.
func TestRedisUploadCacheReclaimsAbandonedUpload(t *testing.T) {
	c, fake := newTestRedisUploadCache(t)

	var mu sync.Mutex
	removed := 0
	c.Register("/scope/partial.upload", 42, counter(&mu, &removed))

	// The upload was abandoned, so its redis key expired before the timer did.
	fake.drop(c.filePathKey("/scope/partial.upload"))

	if !waitFor(t, func() bool { return countOf(&mu, &removed) == 1 }) {
		t.Fatalf("removal callback ran %d times, want 1", countOf(&mu, &removed))
	}

	if trackedBy(c, "/scope/partial.upload") {
		t.Fatal("abandoned upload is still tracked")
	}
}

// While the key exists another replica may still be writing, so the timer must
// re-arm and leave the file alone.
func TestRedisUploadCacheKeepsFileWhileUploadIsActive(t *testing.T) {
	c, _ := newTestRedisUploadCache(t)

	var mu sync.Mutex
	removed := 0
	c.Register("/scope/live.upload", 42, counter(&mu, &removed))

	// Several shadow TTLs pass with the redis key still present.
	time.Sleep(5 * testShadowTTL)

	if got := countOf(&mu, &removed); got != 0 {
		t.Fatalf("removal callback ran %d times while the upload was active", got)
	}
	if !trackedBy(c, "/scope/live.upload") {
		t.Fatal("active upload stopped being tracked instead of re-arming")
	}
}

// An inconclusive lookup must fail closed: keep the file rather than delete on a
// guess, and look again later.
func TestRedisUploadCacheKeepsFileWhenLookupFails(t *testing.T) {
	c, fake := newTestRedisUploadCache(t)
	fake.existsErr = errors.New("redis unavailable")

	var mu sync.Mutex
	removed := 0
	c.Register("/scope/unknown.upload", 42, counter(&mu, &removed))

	time.Sleep(5 * testShadowTTL)

	if got := countOf(&mu, &removed); got != 0 {
		t.Fatalf("removal callback ran %d times on a failed lookup", got)
	}
	if !trackedBy(c, "/scope/unknown.upload") {
		t.Fatal("entry was dropped even though the lookup failed")
	}
}

// Repeated lookup failures must eventually drop the local record so a long
// Redis outage cannot keep timers and callbacks around forever. The staged
// file is still left alone (fail closed).
func TestRedisUploadCacheGivesUpAfterRepeatedLookupFailures(t *testing.T) {
	c, fake := newTestRedisUploadCache(t)
	c.maxLookupRetries = 3
	fake.existsErr = errors.New("redis unavailable")

	var mu sync.Mutex
	removed := 0
	c.Register("/scope/outage.upload", 42, counter(&mu, &removed))

	if !waitFor(t, func() bool { return !trackedBy(c, "/scope/outage.upload") }) {
		t.Fatal("entry was never dropped after repeated lookup failures")
	}
	if got := countOf(&mu, &removed); got != 0 {
		t.Fatalf("removal callback ran %d times on failed lookups", got)
	}
}

// Completing the upload drops the local record without invoking removal, so the
// finished file survives.
func TestRedisUploadCacheCompleteDoesNotRemoveFile(t *testing.T) {
	c, fake := newTestRedisUploadCache(t)

	var mu sync.Mutex
	removed := 0
	c.Register("/scope/done.upload", 42, counter(&mu, &removed))
	c.Complete("/scope/done.upload")

	time.Sleep(5 * testShadowTTL)

	if got := countOf(&mu, &removed); got != 0 {
		t.Fatalf("completion ran the removal callback %d times", got)
	}
	if trackedBy(c, "/scope/done.upload") {
		t.Fatal("completed upload still tracked")
	}
	if fake.has(c.filePathKey("/scope/done.upload")) {
		t.Fatal("redis key was not deleted on completion")
	}
}

// A second Register for the same path (a re-upload) must cancel the previous
// timer, so the old callback cannot delete the new file.
func TestRedisUploadCacheReRegisterReplacesTimer(t *testing.T) {
	c, fake := newTestRedisUploadCache(t)

	var mu sync.Mutex
	oldRuns, newRuns := 0, 0
	c.Register("/scope/replaced.upload", 42, counter(&mu, &oldRuns))
	c.Register("/scope/replaced.upload", 42, counter(&mu, &newRuns))

	// Only the newest registration's key exists; the old timer must not fire.
	fake.drop(c.filePathKey("/scope/replaced.upload"))

	if !waitFor(t, func() bool { return countOf(&mu, &newRuns) == 1 }) {
		t.Fatalf("replacement callback ran %d times, want 1", countOf(&mu, &newRuns))
	}
	if got := countOf(&mu, &oldRuns); got != 0 {
		t.Fatalf("timer of the replaced upload ran %d times", got)
	}
}

// Register must keep the length readable through the shared key, and Touch must
// keep the local record alive.
func TestRedisUploadCacheRegisterAndGetLength(t *testing.T) {
	c, _ := newTestRedisUploadCache(t)

	c.Register("/scope/size.upload", 1234, func() error { return nil })

	size, err := c.GetLength("/scope/size.upload")
	if err != nil {
		t.Fatalf("GetLength: %v", err)
	}
	if size != 1234 {
		t.Fatalf("GetLength = %d, want 1234", size)
	}

	c.Touch("/scope/size.upload")
	if !trackedBy(c, "/scope/size.upload") {
		t.Fatal("Touch dropped the local record")
	}

	c.Complete("/scope/size.upload")
	if _, err := c.GetLength("/scope/size.upload"); err == nil {
		t.Fatal("GetLength still succeeds after Complete")
	}
}
