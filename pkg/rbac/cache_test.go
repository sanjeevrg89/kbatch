package rbac

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// ============================================================================
// PERMISSION CACHE TESTS
// ============================================================================

func TestNewPermissionCache(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	assert.NotNil(t, cache)
	assert.NotNil(t, cache.data)
	assert.NotNil(t, cache.stopChan)
	assert.NotNil(t, cache.shards)
	assert.Equal(t, defaultShards, len(cache.shards))
}

func TestPermissionCache_SetAndGet(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	result := &AuthorizationResult{
		Allowed:     true,
		Denied:      false,
		Reason:      "test",
		GrantedBy:   RoleUser,
		EvaluatedAt: time.Now(),
	}

	// Set in cache
	cache.Set(req, result)

	// Get from cache
	cachedResult := cache.Get(req)

	assert.NotNil(t, cachedResult)
	assert.True(t, cachedResult.Allowed)
	assert.Equal(t, "test", cachedResult.Reason)
	assert.Equal(t, RoleUser, cachedResult.GrantedBy)
}

func TestPermissionCache_Get_Miss(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	// Get without setting
	cachedResult := cache.Get(req)

	assert.Nil(t, cachedResult)
}

func TestPermissionCache_Expiration(t *testing.T) {
	cache := NewPermissionCache(100*time.Millisecond, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	result := &AuthorizationResult{
		Allowed:     true,
		EvaluatedAt: time.Now(),
	}

	cache.Set(req, result)

	// Should be cached immediately
	cachedResult := cache.Get(req)
	assert.NotNil(t, cachedResult)

	// Wait for expiration
	time.Sleep(150 * time.Millisecond)

	// Should be expired
	cachedResult = cache.Get(req)
	assert.Nil(t, cachedResult)
}

func TestPermissionCache_InvalidateUser(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user1 := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser},
	}

	user2 := &User{
		ID:       "user-2",
		Username: "user2",
		Roles:    []string{RoleUser},
	}

	req1 := &AuthorizationRequest{
		User:       user1,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	req2 := &AuthorizationRequest{
		User:       user2,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-2",
	}

	result := &AuthorizationResult{
		Allowed:     true,
		EvaluatedAt: time.Now(),
	}

	// Cache both
	cache.Set(req1, result)
	cache.Set(req2, result)

	// Both should be cached
	assert.NotNil(t, cache.Get(req1))
	assert.NotNil(t, cache.Get(req2))

	// Invalidate user1
	cache.InvalidateUser("user-1")

	// user1 should be invalidated
	assert.Nil(t, cache.Get(req1))

	// user2 should still be cached
	assert.NotNil(t, cache.Get(req2))
}

func TestPermissionCache_InvalidateResource(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	reqJobs := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	reqQueues := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceQueues,
		ResourceID: "queue-1",
	}

	result := &AuthorizationResult{
		Allowed:     true,
		EvaluatedAt: time.Now(),
	}

	// Cache both
	cache.Set(reqJobs, result)
	cache.Set(reqQueues, result)

	// Both should be cached
	assert.NotNil(t, cache.Get(reqJobs))
	assert.NotNil(t, cache.Get(reqQueues))

	// Invalidate jobs
	cache.InvalidateResource(ResourceJobs)

	// jobs should be invalidated
	assert.Nil(t, cache.Get(reqJobs))

	// queues should still be cached
	assert.NotNil(t, cache.Get(reqQueues))
}

func TestPermissionCache_Clear(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	result := &AuthorizationResult{
		Allowed:     true,
		EvaluatedAt: time.Now(),
	}

	// Set in cache
	cache.Set(req, result)
	assert.NotNil(t, cache.Get(req))

	// Clear cache
	cache.Clear()

	// Should be empty
	assert.Nil(t, cache.Get(req))
}

func TestPermissionCache_Stats(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	result := &AuthorizationResult{
		Allowed:     true,
		EvaluatedAt: time.Now(),
	}

	// Initial stats
	stats := cache.Stats()
	assert.Equal(t, int64(0), stats.Hits)
	assert.Equal(t, int64(0), stats.Misses)
	assert.Equal(t, int64(0), stats.Size)

	// Miss
	cache.Get(req)
	stats = cache.Stats()
	assert.Equal(t, int64(0), stats.Hits)
	assert.Equal(t, int64(1), stats.Misses)

	// Set and hit
	cache.Set(req, result)
	cache.Get(req)
	stats = cache.Stats()
	assert.Equal(t, int64(1), stats.Hits)
	assert.Equal(t, int64(1), stats.Misses)
	assert.Greater(t, stats.Size, int64(0))

	// Check hit rate
	assert.Greater(t, stats.HitRate, 0.0)
}

func TestPermissionCache_Stop(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	// Should not panic
	assert.NotPanics(t, func() {
		cache.Stop()
	})
}

func TestPermissionCache_Sharding(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	// Add many entries
	for i := 0; i < 1000; i++ {
		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{RoleUser},
		}

		req := &AuthorizationRequest{
			User:       user,
			Action:     ActionRead,
			Resource:   ResourceJobs,
			ResourceID: "job-" + string(rune(i)),
		}

		result := &AuthorizationResult{
			Allowed:     true,
			EvaluatedAt: time.Now(),
		}

		cache.Set(req, result)
	}

	stats := cache.Stats()
	assert.Equal(t, int64(1000), stats.Size)
}

func TestPermissionCache_Eviction(t *testing.T) {
	// Create cache with small shard size
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	// Fill up the cache (would need to exceed maxCacheSizePerShard)
	// This is a basic test - real eviction testing would require
	// adding more entries than the shard can hold
	for i := 0; i < 100; i++ {
		req := &AuthorizationRequest{
			User:       user,
			Action:     ActionRead,
			Resource:   ResourceJobs,
			ResourceID: "job-" + string(rune(i)),
		}

		result := &AuthorizationResult{
			Allowed:     true,
			EvaluatedAt: time.Now(),
		}

		cache.Set(req, result)
	}

	stats := cache.Stats()
	assert.Greater(t, stats.Size, int64(0))
}

func TestPermissionCache_NilRequest(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	// Should not panic
	assert.NotPanics(t, func() {
		result := cache.Get(nil)
		assert.Nil(t, result)
	})

	assert.NotPanics(t, func() {
		cache.Set(nil, &AuthorizationResult{Allowed: true})
	})
}

func TestPermissionCache_NilUserInRequest(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	req := &AuthorizationRequest{
		User:     nil, // Nil user
		Action:   ActionRead,
		Resource: ResourceJobs,
	}

	result := cache.Get(req)
	assert.Nil(t, result, "should return nil for request with nil user")
}

// ============================================================================
// CACHE KEY TESTS
// ============================================================================

func TestCacheKey(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
		Namespace:  "default",
		ClusterID:  "cluster-1",
	}

	key := cache.cacheKey(req)

	assert.Contains(t, key, "user-1")
	assert.Contains(t, key, "read")
	assert.Contains(t, key, "jobs")
	assert.Contains(t, key, "job-1")
	assert.Contains(t, key, "default")
	assert.Contains(t, key, "cluster-1")
}

func TestCacheKey_SameRequest_SameKey(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	req1 := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
		Namespace:  "default",
		ClusterID:  "cluster-1",
	}

	req2 := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
		Namespace:  "default",
		ClusterID:  "cluster-1",
	}

	key1 := cache.cacheKey(req1)
	key2 := cache.cacheKey(req2)

	assert.Equal(t, key1, key2, "same request should produce same cache key")
}

func TestCacheKey_DifferentRequest_DifferentKey(t *testing.T) {
	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)

	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	req1 := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	req2 := &AuthorizationRequest{
		User:       user,
		Action:     ActionCreate, // Different action
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	key1 := cache.cacheKey(req1)
	key2 := cache.cacheKey(req2)

	assert.NotEqual(t, key1, key2, "different request should produce different cache key")
}

// ============================================================================
// DISTRIBUTED CACHE TESTS (placeholder)
// ============================================================================

func TestDistributedPermissionCache(t *testing.T) {
	// This is a placeholder for testing distributed cache functionality
	// In a real implementation, you would mock the DistributedCacheInterface

	cache := NewPermissionCache(5*time.Minute, 10*time.Minute)
	assert.NotNil(t, cache)

	// Test that basic cache operations work
	stats := cache.Stats()
	assert.NotNil(t, stats)
}
