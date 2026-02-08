package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test InMemoryIdempotencyStore
func TestInMemoryIdempotencyStore_Get(t *testing.T) {
	store := NewInMemoryIdempotencyStore()
	ctx := context.Background()

	record := &IdempotencyRecord{
		Key:                "test-key",
		RequestFingerprint: "finger123",
		Status:             IdempotencyStatusPending,
		CreatedAt:          time.Now(),
		ExpiresAt:          time.Now().Add(1 * time.Hour),
		UserID:             "user1",
		Method:             "POST",
		Path:               "/v1/jobs",
	}

	// Get non-existent record
	result, err := store.Get(ctx, "nonexistent")
	require.NoError(t, err)
	assert.Nil(t, result)

	// Create record
	err = store.Create(ctx, record)
	require.NoError(t, err)

	// Get existing record
	result, err = store.Get(ctx, "test-key")
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "test-key", result.Key)
	assert.Equal(t, "finger123", result.RequestFingerprint)

	// Get expired record
	expiredRecord := &IdempotencyRecord{
		Key:                "expired-key",
		RequestFingerprint: "finger456",
		Status:             IdempotencyStatusPending,
		CreatedAt:          time.Now().Add(-2 * time.Hour),
		ExpiresAt:          time.Now().Add(-1 * time.Hour),
		UserID:             "user1",
		Method:             "POST",
		Path:               "/v1/jobs",
	}
	err = store.Create(ctx, expiredRecord)
	require.NoError(t, err)

	result, err = store.Get(ctx, "expired-key")
	require.NoError(t, err)
	assert.Nil(t, result) // Expired records return nil
}

func TestInMemoryIdempotencyStore_Create(t *testing.T) {
	store := NewInMemoryIdempotencyStore()
	ctx := context.Background()

	record := &IdempotencyRecord{
		Key:                "test-key",
		RequestFingerprint: "finger123",
		Status:             IdempotencyStatusPending,
		CreatedAt:          time.Now(),
		ExpiresAt:          time.Now().Add(1 * time.Hour),
		UserID:             "user1",
		Method:             "POST",
		Path:               "/v1/jobs",
	}

	// Create new record
	err := store.Create(ctx, record)
	require.NoError(t, err)

	// Try to create duplicate
	err = store.Create(ctx, record)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestInMemoryIdempotencyStore_Update(t *testing.T) {
	store := NewInMemoryIdempotencyStore()
	ctx := context.Background()

	record := &IdempotencyRecord{
		Key:                "test-key",
		RequestFingerprint: "finger123",
		Status:             IdempotencyStatusPending,
		CreatedAt:          time.Now(),
		ExpiresAt:          time.Now().Add(1 * time.Hour),
		UserID:             "user1",
		Method:             "POST",
		Path:               "/v1/jobs",
	}

	// Update non-existent record
	err := store.Update(ctx, record)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	// Create record first
	err = store.Create(ctx, record)
	require.NoError(t, err)

	// Update existing record
	record.Status = IdempotencyStatusCompleted
	record.ResponseCode = 201
	record.ResponseBody = json.RawMessage(`{"job_id":"123"}`)

	err = store.Update(ctx, record)
	require.NoError(t, err)

	// Verify update
	result, err := store.Get(ctx, "test-key")
	require.NoError(t, err)
	assert.Equal(t, IdempotencyStatusCompleted, result.Status)
	assert.Equal(t, 201, result.ResponseCode)
}

func TestInMemoryIdempotencyStore_Delete(t *testing.T) {
	store := NewInMemoryIdempotencyStore()
	ctx := context.Background()

	record := &IdempotencyRecord{
		Key:                "test-key",
		RequestFingerprint: "finger123",
		Status:             IdempotencyStatusPending,
		CreatedAt:          time.Now(),
		ExpiresAt:          time.Now().Add(1 * time.Hour),
		UserID:             "user1",
		Method:             "POST",
		Path:               "/v1/jobs",
	}

	// Create record
	err := store.Create(ctx, record)
	require.NoError(t, err)

	// Verify it exists
	result, err := store.Get(ctx, "test-key")
	require.NoError(t, err)
	assert.NotNil(t, result)

	// Delete record
	err = store.Delete(ctx, "test-key")
	require.NoError(t, err)

	// Verify it's gone
	result, err = store.Get(ctx, "test-key")
	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestInMemoryIdempotencyStore_Cleanup(t *testing.T) {
	store := NewInMemoryIdempotencyStore()
	ctx := context.Background()

	// Create active record
	activeRecord := &IdempotencyRecord{
		Key:                "active-key",
		RequestFingerprint: "finger123",
		Status:             IdempotencyStatusPending,
		CreatedAt:          time.Now(),
		ExpiresAt:          time.Now().Add(1 * time.Hour),
		UserID:             "user1",
		Method:             "POST",
		Path:               "/v1/jobs",
	}
	err := store.Create(ctx, activeRecord)
	require.NoError(t, err)

	// Create expired record
	expiredRecord := &IdempotencyRecord{
		Key:                "expired-key",
		RequestFingerprint: "finger456",
		Status:             IdempotencyStatusPending,
		CreatedAt:          time.Now().Add(-2 * time.Hour),
		ExpiresAt:          time.Now().Add(-1 * time.Hour),
		UserID:             "user1",
		Method:             "POST",
		Path:               "/v1/jobs",
	}
	err = store.Create(ctx, expiredRecord)
	require.NoError(t, err)

	// Cleanup
	err = store.Cleanup(ctx)
	require.NoError(t, err)

	// Verify active record still exists
	result, err := store.Get(ctx, "active-key")
	require.NoError(t, err)
	assert.NotNil(t, result)

	// Verify expired record is gone
	result, err = store.Get(ctx, "expired-key")
	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestInMemoryIdempotencyStore_ConcurrentAccess(t *testing.T) {
	store := NewInMemoryIdempotencyStore()
	ctx := context.Background()

	var wg sync.WaitGroup
	numGoroutines := 100

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			key := "key-" + string(rune(idx))
			record := &IdempotencyRecord{
				Key:                key,
				RequestFingerprint: "finger" + string(rune(idx)),
				Status:             IdempotencyStatusPending,
				CreatedAt:          time.Now(),
				ExpiresAt:          time.Now().Add(1 * time.Hour),
				UserID:             "user1",
				Method:             "POST",
				Path:               "/v1/jobs",
			}

			store.Create(ctx, record)
			store.Get(ctx, key)
			store.Cleanup(ctx)
		}(i)
	}

	wg.Wait()
}

// Test IdempotencyManager
func TestNewIdempotencyManager(t *testing.T) {
	// With default config
	manager := NewIdempotencyManager(nil)
	assert.NotNil(t, manager)
	assert.NotNil(t, manager.store)

	// With custom config
	config := &IdempotencyConfig{
		TTL:     1 * time.Hour,
		LockTTL: 10 * time.Second,
	}
	manager = NewIdempotencyManager(config)
	assert.NotNil(t, manager)
	assert.Equal(t, 1*time.Hour, manager.ttl)
	assert.Equal(t, 10*time.Second, manager.lockTTL)
}

func TestIdempotencyManager_Check(t *testing.T) {
	manager := NewIdempotencyManager(nil)
	ctx := context.Background()

	body := []byte(`{"script":"test"}`)
	method := "POST"
	path := "/v1/jobs"

	// Check with no idempotency key (should return IsNew=true)
	result, err := manager.Check(ctx, "", "user1", method, path, body)
	require.NoError(t, err)
	assert.True(t, result.IsNew)

	// Check with new idempotency key
	key := "test-key-123"
	result, err = manager.Check(ctx, key, "user1", method, path, body)
	require.NoError(t, err)
	assert.True(t, result.IsNew)
	assert.Nil(t, result.Record)
	assert.False(t, result.Conflict)

	// Check with same idempotency key (should return existing record)
	result, err = manager.Check(ctx, key, "user1", method, path, body)
	require.NoError(t, err)
	assert.False(t, result.IsNew)
	assert.NotNil(t, result.Record)
	assert.False(t, result.Conflict)

	// Check with same key but different fingerprint (conflict)
	differentBody := []byte(`{"script":"different"}`)
	result, err = manager.Check(ctx, key, "user1", method, path, differentBody)
	require.NoError(t, err)
	assert.False(t, result.IsNew)
	assert.True(t, result.Conflict)
}

func TestIdempotencyManager_Complete(t *testing.T) {
	manager := NewIdempotencyManager(nil)
	ctx := context.Background()

	key := "test-key-complete"
	body := []byte(`{"script":"test"}`)

	// First create a pending request
	result, err := manager.Check(ctx, key, "user1", "POST", "/v1/jobs", body)
	require.NoError(t, err)
	assert.True(t, result.IsNew)

	// Complete the request
	responseCode := 201
	responseBody := []byte(`{"job_id":"123"}`)
	responseHeaders := map[string]string{"Content-Type": "application/json"}

	err = manager.Complete(ctx, key, responseCode, responseBody, responseHeaders)
	require.NoError(t, err)

	// Verify completion
	result, err = manager.Check(ctx, key, "user1", "POST", "/v1/jobs", body)
	require.NoError(t, err)
	assert.False(t, result.IsNew)
	assert.Equal(t, IdempotencyStatusCompleted, result.Record.Status)
	assert.Equal(t, 201, result.Record.ResponseCode)
}

func TestIdempotencyManager_Fail(t *testing.T) {
	manager := NewIdempotencyManager(nil)
	ctx := context.Background()

	key := "test-key-fail"
	body := []byte(`{"script":"test"}`)

	// First create a pending request
	result, err := manager.Check(ctx, key, "user1", "POST", "/v1/jobs", body)
	require.NoError(t, err)
	assert.True(t, result.IsNew)

	// Fail the request
	err = manager.Fail(ctx, key, "validation error", "VALIDATION_ERROR")
	require.NoError(t, err)

	// Verify failure
	result, err = manager.Check(ctx, key, "user1", "POST", "/v1/jobs", body)
	require.NoError(t, err)
	assert.False(t, result.IsNew)
	assert.Equal(t, IdempotencyStatusFailed, result.Record.Status)
	assert.Equal(t, "validation error", result.Record.ErrorMessage)
	assert.Equal(t, "VALIDATION_ERROR", result.Record.ErrorCode)
}

func TestIdempotencyManager_ConcurrentRequests(t *testing.T) {
	manager := NewIdempotencyManager(&IdempotencyConfig{
		TTL:     1 * time.Hour,
		LockTTL: 100 * time.Millisecond,
	})
	ctx := context.Background()

	key := "concurrent-key"
	body := []byte(`{"script":"test"}`)

	var wg sync.WaitGroup
	numRequests := 10
	successCount := 0

	for i := 0; i < numRequests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			result, err := manager.Check(ctx, key, "user1", "POST", "/v1/jobs", body)
			if err != nil {
				return
			}

			if result.IsNew {
				// This goroutine won the race
				successCount++
				// Simulate processing
				time.Sleep(50 * time.Millisecond)
				manager.Complete(ctx, key, 201, []byte(`{"job_id":"123"}`), nil)
			}
		}()
	}

	wg.Wait()
	assert.Equal(t, 1, successCount, "Only one request should be marked as new")
}

// Test IdempotencyMiddleware
func TestNewIdempotencyMiddleware(t *testing.T) {
	manager := NewIdempotencyManager(nil)
	getUserID := func(r *http.Request) string { return "test-user" }

	middleware := NewIdempotencyMiddleware(manager, getUserID)
	assert.NotNil(t, middleware)
	assert.Equal(t, manager, middleware.manager)
	assert.Equal(t, getUserID, middleware.getUserID)
}

func TestIdempotencyMiddleware_Wrap(t *testing.T) {
	manager := NewIdempotencyManager(nil)
	getUserID := func(r *http.Request) string { return "test-user" }
	middleware := NewIdempotencyMiddleware(manager, getUserID)

	// Create a test handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"job_id":"123"}`))
	})

	wrapped := middleware.Wrap(handler)

	t.Run("GET request bypasses idempotency", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/jobs", nil)
		w := httptest.NewRecorder()

		wrapped.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		assert.Equal(t, `{"job_id":"123"}`, w.Body.String())
	})

	t.Run("POST without idempotency key proceeds normally", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(`{"test":"data"}`))
		w := httptest.NewRecorder()

		wrapped.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		assert.Equal(t, `{"job_id":"123"}`, w.Body.String())
	})

	t.Run("POST with new idempotency key creates record", func(t *testing.T) {
		body := strings.NewReader(`{"script":"test"}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/jobs", body)
		req.Header.Set(IdempotencyKeyHeader, "unique-key-123")
		w := httptest.NewRecorder()

		wrapped.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)

		// Second request with same key should return cached response
		body2 := strings.NewReader(`{"script":"test"}`)
		req2 := httptest.NewRequest(http.MethodPost, "/v1/jobs", body2)
		req2.Header.Set(IdempotencyKeyHeader, "unique-key-123")
		w2 := httptest.NewRecorder()

		wrapped.ServeHTTP(w2, req2)

		assert.Equal(t, http.StatusCreated, w2.Code)
		assert.Equal(t, `{"job_id":"123"}`, w2.Body.String())
	})

	t.Run("POST with conflicting fingerprint returns conflict", func(t *testing.T) {
		// First request
		body := strings.NewReader(`{"script":"test1"}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/jobs", body)
		req.Header.Set(IdempotencyKeyHeader, "conflict-key")
		w := httptest.NewRecorder()

		handler2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"job_id":"456"}`))
		})
		wrapped2 := middleware.Wrap(handler2)
		wrapped2.ServeHTTP(w, req)

		// Second request with same key but different body
		body2 := strings.NewReader(`{"script":"test2"}`)
		req2 := httptest.NewRequest(http.MethodPost, "/v1/jobs", body2)
		req2.Header.Set(IdempotencyKeyHeader, "conflict-key")
		w2 := httptest.NewRecorder()

		wrapped2.ServeHTTP(w2, req2)

		assert.Equal(t, http.StatusConflict, w2.Code)
		var resp map[string]string
		err := json.NewDecoder(w2.Body).Decode(&resp)
		require.NoError(t, err)
		assert.Equal(t, "idempotency_conflict", resp["error"])
	})
}

func TestResponseRecorder(t *testing.T) {
	t.Run("WriteHeader captures status code", func(t *testing.T) {
		w := httptest.NewRecorder()
		recorder := newResponseRecorder(w)

		recorder.WriteHeader(http.StatusCreated)

		assert.Equal(t, http.StatusCreated, recorder.statusCode)
		assert.Equal(t, http.StatusCreated, w.Code)
	})

	t.Run("Write captures body", func(t *testing.T) {
		w := httptest.NewRecorder()
		recorder := newResponseRecorder(w)

		data := []byte(`{"test":"data"}`)
		n, err := recorder.Write(data)

		require.NoError(t, err)
		assert.Equal(t, len(data), n)
		assert.Equal(t, data, recorder.body)
		assert.Equal(t, data, w.Body.Bytes())
	})
}

func TestDefaultIdempotencyConfig(t *testing.T) {
	config := DefaultIdempotencyConfig()

	assert.Equal(t, 24*time.Hour, config.TTL)
	assert.Equal(t, 30*time.Second, config.LockTTL)
}

func TestCalculateFingerprint(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   []byte
	}{
		{
			name:   "POST with body",
			method: "POST",
			path:   "/v1/jobs",
			body:   []byte(`{"script":"test"}`),
		},
		{
			name:   "GET without body",
			method: "GET",
			path:   "/v1/jobs/123",
			body:   nil,
		},
		{
			name:   "PUT with different body",
			method: "PUT",
			path:   "/v1/jobs/123",
			body:   []byte(`{"status":"running"}`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fingerprint := calculateFingerprint(tt.method, tt.path, tt.body)

			assert.NotEmpty(t, fingerprint)
			assert.Len(t, fingerprint, 64) // SHA256 hex encoding

			// Same input should produce same fingerprint
			fingerprint2 := calculateFingerprint(tt.method, tt.path, tt.body)
			assert.Equal(t, fingerprint, fingerprint2)

			// Different input should produce different fingerprint
			if tt.body != nil {
				differentBody := []byte(`{"script":"different"}`)
				fingerprint3 := calculateFingerprint(tt.method, tt.path, differentBody)
				assert.NotEqual(t, fingerprint, fingerprint3)
			}
		})
	}
}

func TestReadRequestBody(t *testing.T) {
	t.Run("read non-empty body", func(t *testing.T) {
		body := strings.NewReader(`{"test":"data"}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/jobs", body)

		data, err := readRequestBody(req)
		require.NoError(t, err)
		assert.Equal(t, `{"test":"data"}`, string(data))
	})

	t.Run("read empty body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/jobs", nil)

		data, err := readRequestBody(req)
		require.NoError(t, err)
		assert.Nil(t, data)
	})
}

func TestGlobalIdempotency(t *testing.T) {
	t.Run("get global idempotency manager", func(t *testing.T) {
		manager := GetGlobalIdempotency()
		assert.NotNil(t, manager)
	})

	t.Run("set and get global idempotency manager", func(t *testing.T) {
		config := &IdempotencyConfig{
			TTL:     2 * time.Hour,
			LockTTL: 60 * time.Second,
		}
		manager := NewIdempotencyManager(config)

		SetGlobalIdempotency(manager)

		retrieved := GetGlobalIdempotency()
		assert.Equal(t, manager, retrieved)
	})

	t.Run("check idempotency using global manager", func(t *testing.T) {
		ctx := context.Background()
		key := "global-test-key"
		body := []byte(`{"test":"data"}`)

		result, err := CheckIdempotency(ctx, key, "user1", "POST", "/v1/jobs", body)
		require.NoError(t, err)
		assert.True(t, result.IsNew)
	})
}

func TestIdempotencyStatus(t *testing.T) {
	tests := []struct {
		status IdempotencyStatus
		valid  bool
	}{
		{IdempotencyStatusPending, true},
		{IdempotencyStatusCompleted, true},
		{IdempotencyStatusFailed, true},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			assert.NotEmpty(t, tt.status)
			if tt.valid {
				assert.Contains(t, []IdempotencyStatus{
					IdempotencyStatusPending,
					IdempotencyStatusCompleted,
					IdempotencyStatusFailed,
				}, tt.status)
			}
		})
	}
}
