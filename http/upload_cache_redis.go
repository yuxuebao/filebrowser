package fbhttp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// redisCommander is the subset of go-redis this cache uses. Narrowing it keeps
// the reclaim bookkeeping testable without a live server.
type redisCommander interface {
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd
	Del(ctx context.Context, keys ...string) *redis.IntCmd
	Get(ctx context.Context, key string) *redis.StringCmd
	Expire(ctx context.Context, key string, expiration time.Duration) *redis.BoolCmd
	Exists(ctx context.Context, keys ...string) *redis.IntCmd
	Close() error
}

// defaultMaxLookupRetries bounds how many times an inconclusive Redis lookup
// is retried before the local shadow entry is dropped. It keeps a long Redis
// outage from accumulating timers and removal callbacks indefinitely.
const defaultMaxLookupRetries = 20

// shadowUpload is an upload this process registered: redis holds the length and
// the authoritative TTL, while this record keeps the removal callback, which
// closes over the uploading user's scoped filesystem and so cannot travel
// through redis.
type shadowUpload struct {
	remove         func() error
	timer          *time.Timer
	lookupFailures int
}

// redisUploadCache is an upload cache for multi replica deployments
type redisUploadCache struct {
	client           redisCommander
	ttl              time.Duration
	maxLookupRetries int

	mu      sync.Mutex
	pending map[string]*shadowUpload
}

func newRedisUploadCache(redisURL string) (*redisUploadCache, error) {
	if redisURL == "" {
		return nil, fmt.Errorf("redis URL is required")
	}

	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("invalid redis URL: %w", err)
	}

	client := redis.NewClient(opts)

	// Test connection
	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to redis: %w", err)
	}

	return newRedisUploadCacheWithTTL(client, uploadCacheTTL), nil
}

func newRedisUploadCacheWithTTL(client redisCommander, ttl time.Duration) *redisUploadCache {
	return &redisUploadCache{
		client:           client,
		ttl:              ttl,
		maxLookupRetries: defaultMaxLookupRetries,
		pending:          make(map[string]*shadowUpload),
	}
}

func (c *redisUploadCache) filePathKey(filePath string) string {
	return "filebrowser:upload:" + filePath
}

// Register stores the upload length and starts a local timer for the removal
// callback. The timer mirrors the redis TTL: when it fires, redis decides
// whether the upload is really over (see reclaimExpired).
func (c *redisUploadCache) Register(filePath string, fileSize int64, remove func() error) {
	err := c.client.Set(context.Background(), c.filePathKey(filePath), fileSize, c.ttl).Err()
	if err != nil {
		log.Printf("failed to register upload in redis cache: %v", err)
		// No replica can continue the upload without the redis entry, but the
		// local timer keeps the staged bytes from lingering forever.
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// A new upload over the same path replaces the old record; stop its timer so
	// the stale callback cannot act on the new upload's file.
	if previous, ok := c.pending[filePath]; ok {
		previous.timer.Stop()
	}

	entry := &shadowUpload{remove: remove}
	c.pending[filePath] = entry
	entry.timer = time.AfterFunc(c.ttl, func() {
		c.reclaimExpired(filePath, entry)
	})
}

// reclaimExpired runs when the local timer for filePath fires. Redis is the
// authority on whether the upload is still alive: while the key exists another
// replica may still be writing, so the timer is re-armed instead of deleting a
// file out from under it. Once the key is gone the upload ended - completed
// elsewhere or abandoned - and the staged file is handed to the scoped removal
// callback, which keeps files that already reached their declared length.
func (c *redisUploadCache) reclaimExpired(filePath string, entry *shadowUpload) {
	c.mu.Lock()
	current, ok := c.pending[filePath]
	if !ok || current != entry {
		// Completed, replaced or closed while this timer was due.
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()

	ctx := context.Background()
	exists, err := c.client.Exists(ctx, c.filePathKey(filePath)).Result()
	if err != nil {
		// Fail closed: never delete on an inconclusive lookup. Retry a bounded
		// number of times, then drop the local record so an extended Redis
		// outage cannot keep timers and callbacks alive forever.
		log.Printf("could not check whether upload %q is still active, keeping its staged file: %v", filePath, err)
		c.mu.Lock()
		if current, ok := c.pending[filePath]; ok && current == entry {
			entry.lookupFailures++
			if c.maxLookupRetries > 0 && entry.lookupFailures >= c.maxLookupRetries {
				delete(c.pending, filePath)
				log.Printf("giving up tracking upload %q after %d failed redis lookups; staged file left in place", filePath, entry.lookupFailures)
			} else {
				entry.timer.Reset(c.ttl)
			}
		}
		c.mu.Unlock()
		return
	}

	if exists > 0 {
		c.rearm(filePath, entry)
		return
	}

	c.mu.Lock()
	if current, ok := c.pending[filePath]; ok && current == entry {
		delete(c.pending, filePath)
	}
	c.mu.Unlock()

	if entry.remove != nil {
		if err := entry.remove(); err != nil {
			log.Printf("failed to delete incomplete upload file %q: %v", filePath, err)
		}
	}
}

// rearm restarts the timer of a still-live upload, so the removal callback is
// looked at again once the shadow TTL elapses.
func (c *redisUploadCache) rearm(filePath string, entry *shadowUpload) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if current, ok := c.pending[filePath]; ok && current == entry {
		entry.lookupFailures = 0
		entry.timer.Reset(c.ttl)
	}
}

func (c *redisUploadCache) Complete(filePath string) {
	// Drop the local record first: once the redis entry is gone another replica
	// could otherwise win a race and see a completed upload as abandoned.
	c.mu.Lock()
	if entry, ok := c.pending[filePath]; ok {
		entry.timer.Stop()
		delete(c.pending, filePath)
	}
	c.mu.Unlock()

	err := c.client.Del(context.Background(), c.filePathKey(filePath)).Err()
	if err != nil {
		log.Printf("failed to complete upload in redis cache: %v", err)
	}
}

func (c *redisUploadCache) GetLength(filePath string) (int64, error) {
	result, err := c.client.Get(context.Background(), c.filePathKey(filePath)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return 0, fmt.Errorf("no active upload found for the given path")
		}
		return 0, fmt.Errorf("redis error: %w", err)
	}

	size, err := strconv.ParseInt(result, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid upload length in cache: %w", err)
	}

	c.Touch(filePath)

	return size, nil
}

func (c *redisUploadCache) Touch(filePath string) {
	err := c.client.Expire(context.Background(), c.filePathKey(filePath), c.ttl).Err()
	if err != nil {
		log.Printf("failed to touch upload in redis cache: %v", err)
	}

	// Follow the redis TTL, but only for uploads this process registered.
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.pending[filePath]; ok {
		entry.lookupFailures = 0
		entry.timer.Reset(c.ttl)
	}
}

func (c *redisUploadCache) Close() {
	c.mu.Lock()
	for filePath, entry := range c.pending {
		entry.timer.Stop()
		delete(c.pending, filePath)
	}
	c.mu.Unlock()

	_ = c.client.Close()
}
