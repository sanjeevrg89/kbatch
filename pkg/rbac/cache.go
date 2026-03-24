package rbac

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================================
// PERMISSION CACHE
// ============================================================================

// PermissionCache provides high-performance caching for authorization decisions
// Cache keys are based on (userID, action, resource, resourceID, namespace, clusterID)
type PermissionCache struct {
	mu       sync.RWMutex
	data     map[string]*cacheEntry
	ttl      time.Duration
	stats    CacheStats
	stopChan chan struct{}
	wg       sync.WaitGroup // Track goroutines

	// Sharding for better concurrent performance
	shards    []*cacheShard
	shardMask uint32
}

// cacheEntry represents a single cache entry
type cacheEntry struct {
	result      *AuthorizationResult
	expiresAt   time.Time
	accessCount int64
	lastAccess  time.Time
}

// cacheShard represents a shard of the cache for reduced lock contention
type cacheShard struct {
	sync.RWMutex
	data map[string]*cacheEntry
}

// CacheStats contains cache statistics
type CacheStats struct {
	Hits       int64 `json:"hits"`
	Misses     int64 `json:"misses"`
	Evictions  int64 `json:"evictions"`
	Size       int64 `json:"size"`
	MaxSize    int64 `json:"max_size"`
	HitRate    float64 `json:"hit_rate"`
	Age        time.Duration `json:"avg_age"`
}

const (
	// Default number of shards (power of 2 for efficient hashing)
	defaultShards = 32
	// Maximum cache size per shard
	maxCacheSizePerShard = 10000
)

// NewPermissionCache creates a new permission cache
func NewPermissionCache(ttl time.Duration, cleanupInterval time.Duration) *PermissionCache {
	shards := make([]*cacheShard, defaultShards)
	for i := range shards {
		shards[i] = &cacheShard{
			data: make(map[string]*cacheEntry),
		}
	}

	cache := &PermissionCache{
		ttl:       ttl,
		shards:    shards,
		shardMask: uint32(defaultShards - 1),
		stopChan:  make(chan struct{}),
	}

	// Start cleanup goroutine
	cache.wg.Add(1)
	go cache.cleanupLoop(cleanupInterval)

	return cache
}

// Get retrieves a cached authorization result
func (c *PermissionCache) Get(req *AuthorizationRequest) *AuthorizationResult {
	if req == nil || req.User == nil {
		return nil
	}

	key := c.cacheKey(req)
	shard := c.getShard(key)

	shard.RLock()
	entry, exists := shard.data[key]
	shard.RUnlock()

	if !exists {
		atomic.AddInt64(&c.stats.Misses, 1)
		return nil
	}

	// Check if expired
	if time.Now().After(entry.expiresAt) {
		c.removeEntry(key)
		atomic.AddInt64(&c.stats.Misses, 1)
		atomic.AddInt64(&c.stats.Evictions, 1)
		return nil
	}

	// Update access statistics
	atomic.AddInt64(&c.stats.Hits, 1)
	atomic.AddInt64(&entry.accessCount, 1)
	entry.lastAccess = time.Now()

	// Return a copy to prevent external modifications
	resultCopy := *entry.result
	return &resultCopy
}

// Set stores an authorization result in the cache
func (c *PermissionCache) Set(req *AuthorizationRequest, result *AuthorizationResult) {
	if req == nil || req.User == nil || result == nil {
		return
	}

	key := c.cacheKey(req)
	shard := c.getShard(key)

	shard.Lock()
	defer shard.Unlock()

	// Check if we need to evict entries
	if len(shard.data) >= maxCacheSizePerShard {
		c.evictOldest(shard)
	}

	// Store the entry
	entry := &cacheEntry{
		result:      result,
		expiresAt:   time.Now().Add(c.ttl),
		accessCount: 1,
		lastAccess:  time.Now(),
	}
	shard.data[key] = entry

	// Update stats - increment size atomically (don't call totalSize while holding lock)
	atomic.AddInt64(&c.stats.Size, 1)
}

// InvalidateUser removes all cache entries for a specific user
func (c *PermissionCache) InvalidateUser(userID string) {
	removed := int64(0)
	for _, shard := range c.shards {
		shard.Lock()
		for key := range shard.data {
			if c.keyBelongsToUser(key, userID) {
				delete(shard.data, key)
				removed++
			}
		}
		shard.Unlock()
	}
	atomic.AddInt64(&c.stats.Size, -removed)
}

// InvalidateRole removes all cache entries that involve a specific role
func (c *PermissionCache) InvalidateRole(roleName string) {
	// This is expensive - we need to scan all entries
	// In practice, you might want to track which roles are in which cache entries
	removed := int64(0)
	for _, shard := range c.shards {
		shard.Lock()
		for key, entry := range shard.data {
			if c.entryUsesRole(entry, roleName) {
				delete(shard.data, key)
				removed++
			}
		}
		shard.Unlock()
	}
	atomic.AddInt64(&c.stats.Size, -removed)
}

// InvalidateResource removes all cache entries for a specific resource
func (c *PermissionCache) InvalidateResource(resource Resource) {
	removed := int64(0)
	for _, shard := range c.shards {
		shard.Lock()
		for key := range shard.data {
			if c.keyHasResource(key, string(resource)) {
				delete(shard.data, key)
				removed++
			}
		}
		shard.Unlock()
	}
	atomic.AddInt64(&c.stats.Size, -removed)
}

// Clear removes all entries from the cache
func (c *PermissionCache) Clear() {
	for _, shard := range c.shards {
		shard.Lock()
		shard.data = make(map[string]*cacheEntry)
		shard.Unlock()
	}

	atomic.StoreInt64(&c.stats.Size, 0)
}

// Stats returns the current cache statistics
func (c *PermissionCache) Stats() *CacheStats {
	hits := atomic.LoadInt64(&c.stats.Hits)
	misses := atomic.LoadInt64(&c.stats.Misses)
	total := hits + misses

	hitRate := 0.0
	if total > 0 {
		hitRate = float64(hits) / float64(total)
	}

	return &CacheStats{
		Hits:      hits,
		Misses:    misses,
		Evictions: atomic.LoadInt64(&c.stats.Evictions),
		Size:      atomic.LoadInt64(&c.stats.Size),
		MaxSize:   int64(maxCacheSizePerShard * defaultShards),
		HitRate:   hitRate,
	}
}

// Stop stops the cleanup goroutine
func (c *PermissionCache) Stop() {
	c.mu.Lock()

	select {
	case <-c.stopChan:
		// Already closed
		c.mu.Unlock()
		return
	default:
		close(c.stopChan)
	}
	c.mu.Unlock()

	c.wg.Wait()
}

// ============================================================================
// INTERNAL METHODS
// ============================================================================

// cacheKey generates a cache key from the request
func (c *PermissionCache) cacheKey(req *AuthorizationRequest) string {
	// Format: userID:action:resource:resourceID:namespace:clusterID
	// This is a simple format - in production you might want to use a hash
	return req.User.ID + ":" +
		string(req.Action) + ":" +
		string(req.Resource) + ":" +
		req.ResourceID + ":" +
		req.Namespace + ":" +
		req.ClusterID
}

// getShard returns the shard for a given key
func (c *PermissionCache) getShard(key string) *cacheShard {
	// Simple hash of the key
	hash := uint32(0)
	for _, ch := range key {
		hash = hash*31 + uint32(ch)
	}
	return c.shards[hash&c.shardMask]
}

// removeEntry removes an entry from the cache
func (c *PermissionCache) removeEntry(key string) {
	shard := c.getShard(key)
	shard.Lock()
	delete(shard.data, key)
	shard.Unlock()
	atomic.AddInt64(&c.stats.Size, -1)
}

// totalSize returns the total size of all shards
func (c *PermissionCache) totalSize() int {
	total := 0
	for _, shard := range c.shards {
		shard.RLock()
		total += len(shard.data)
		shard.RUnlock()
	}
	return total
}

// evictOldest evicts the oldest entry from a shard
func (c *PermissionCache) evictOldest(shard *cacheShard) {
	var oldestKey string
	var oldestTime time.Time

	for key, entry := range shard.data {
		if oldestKey == "" || entry.lastAccess.Before(oldestTime) {
			oldestKey = key
			oldestTime = entry.lastAccess
		}
	}

	if oldestKey != "" {
		delete(shard.data, oldestKey)
		atomic.AddInt64(&c.stats.Evictions, 1)
	}
}

// keyBelongsToUser checks if a cache key belongs to a specific user
func (c *PermissionCache) keyBelongsToUser(key, userID string) bool {
	// Key format: userID:action:resource:...
	idx := indexByte(key, ':')
	if idx == -1 {
		return false
	}
	return key[:idx] == userID
}

// keyHasResource checks if a cache key is for a specific resource
func (c *PermissionCache) keyHasResource(key, resource string) bool {
	// Key format: userID:action:resource:...
	// Need to skip userID and action
	parts := splitKey(key, 4)
	if len(parts) < 4 {
		return false
	}
	return parts[2] == resource
}

// entryUsesRole checks if an entry was granted by a specific role
func (c *PermissionCache) entryUsesRole(entry *cacheEntry, roleName string) bool {
	if entry.result.GrantedBy == roleName {
		return true
	}
	for _, policy := range entry.result.Policies {
		if policy == roleName {
			return true
		}
	}
	return false
}

// cleanupLoop periodically cleans up expired entries
func (c *PermissionCache) cleanupLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	defer c.wg.Done()

	for {
		select {
		case <-ticker.C:
			c.cleanup()
		case <-c.stopChan:
			return
		}
	}
}

// cleanup removes expired entries from all shards
func (c *PermissionCache) cleanup() {
	now := time.Now()
	evicted := int64(0)

	for _, shard := range c.shards {
		shard.Lock()
		for key, entry := range shard.data {
			if now.After(entry.expiresAt) {
				delete(shard.data, key)
				evicted++
			}
		}
		shard.Unlock()
	}

	if evicted > 0 {
		atomic.AddInt64(&c.stats.Evictions, evicted)
		atomic.AddInt64(&c.stats.Size, -evicted)
	}
}

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

// indexByte is like strings.IndexByte but works on strings
func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// splitKey splits a key into n parts
func splitKey(key string, n int) []string {
	parts := make([]string, 0, n)
	start := 0
	count := 0

	for i := 0; i < len(key) && count < n-1; i++ {
		if key[i] == ':' {
			parts = append(parts, key[start:i])
			start = i + 1
			count++
		}
	}

	if count < n {
		parts = append(parts, key[start:])
	}

	return parts
}

// ============================================================================
// DISTRIBUTED CACHE (for future use)
// ============================================================================

// DistributedCacheInterface defines the interface for a distributed cache
// This can be implemented using Redis, Memcached, etc.
type DistributedCacheInterface interface {
	// Get retrieves a value from the distributed cache
	Get(ctx context.Context, key string) ([]byte, error)

	// Set stores a value in the distributed cache with TTL
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error

	// Delete removes a value from the distributed cache
	Delete(ctx context.Context, key string) error

	// InvalidateByPattern removes all keys matching a pattern
	InvalidateByPattern(ctx context.Context, pattern string) error
}

// DistributedPermissionCache extends PermissionCache with distributed backing
type DistributedPermissionCache struct {
	*PermissionCache
	distCache DistributedCacheInterface
}

// NewDistributedPermissionCache creates a new distributed permission cache
func NewDistributedPermissionCache(
	ttl time.Duration,
	cleanupInterval time.Duration,
	distCache DistributedCacheInterface,
) *DistributedPermissionCache {
	return &DistributedPermissionCache{
		PermissionCache: NewPermissionCache(ttl, cleanupInterval),
		distCache:       distCache,
	}
}

// Get retrieves from distributed cache first, then local cache
func (c *DistributedPermissionCache) Get(ctx context.Context, req *AuthorizationRequest) *AuthorizationResult {
	// Try local cache first
	if result := c.PermissionCache.Get(req); result != nil {
		return result
	}

	if req == nil || req.User == nil {
		return nil
	}

	// Try distributed cache
	key := c.cacheKey(req)
	data, err := c.distCache.Get(ctx, key)
	if err != nil || data == nil {
		return nil
	}

	var result AuthorizationResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil
	}

	// Populate the local cache so subsequent lookups are faster
	c.PermissionCache.Set(req, &result)

	resultCopy := result
	return &resultCopy
}

// Set stores in both local and distributed cache
func (c *DistributedPermissionCache) Set(ctx context.Context, req *AuthorizationRequest, result *AuthorizationResult) {
	if req == nil || req.User == nil || result == nil {
		return
	}

	// Store in local cache
	c.PermissionCache.Set(req, result)

	// Serialize and store in distributed cache
	data, err := json.Marshal(result)
	if err != nil {
		return
	}

	key := c.cacheKey(req)
	c.distCache.Set(ctx, key, data, c.ttl)
}
