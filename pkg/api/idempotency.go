// Package api provides idempotency key management for preventing duplicate operations
// Ensures exactly-once semantics for job submissions and other mutating operations
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// IdempotencyKeyHeader is the HTTP header for idempotency keys
const IdempotencyKeyHeader = "X-Idempotency-Key"

// IdempotencyStatus represents the status of an idempotent request
type IdempotencyStatus string

const (
	IdempotencyStatusPending    IdempotencyStatus = "pending"    // Request is being processed
	IdempotencyStatusCompleted  IdempotencyStatus = "completed"  // Request completed successfully
	IdempotencyStatusFailed     IdempotencyStatus = "failed"     // Request failed
)

// IdempotencyRecord stores the state of an idempotent request
type IdempotencyRecord struct {
	// Key is the unique idempotency key
	Key string `json:"key"`

	// Request fingerprint (hash of method + path + body)
	RequestFingerprint string `json:"request_fingerprint"`

	// Status of the request
	Status IdempotencyStatus `json:"status"`

	// Response (stored when completed)
	ResponseCode   int             `json:"response_code,omitempty"`
	ResponseBody   json.RawMessage `json:"response_body,omitempty"`
	ResponseHeaders map[string]string `json:"response_headers,omitempty"`

	// Error (stored when failed)
	ErrorMessage string `json:"error_message,omitempty"`
	ErrorCode    string `json:"error_code,omitempty"`

	// Timestamps
	CreatedAt  time.Time `json:"created_at"`
	CompletedAt time.Time `json:"completed_at,omitempty"`
	ExpiresAt  time.Time `json:"expires_at"`

	// Request metadata
	UserID    string `json:"user_id"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	TraceID   string `json:"trace_id,omitempty"`
}

// IdempotencyResult represents the result of checking an idempotency key
type IdempotencyResult struct {
	// IsNew indicates this is a new request (not seen before)
	IsNew bool `json:"is_new"`

	// Record contains the existing record if IsNew is false
	Record *IdempotencyRecord `json:"record,omitempty"`

	// Conflict indicates a key was reused with different request fingerprint
	Conflict bool `json:"conflict"`
}

// IdempotencyStore stores idempotency records
type IdempotencyStore interface {
	// Get retrieves an idempotency record by key
	Get(ctx context.Context, key string) (*IdempotencyRecord, error)

	// Create creates a new idempotency record (returns error if key exists)
	Create(ctx context.Context, record *IdempotencyRecord) error

	// Update updates an existing idempotency record
	Update(ctx context.Context, record *IdempotencyRecord) error

	// Delete removes an idempotency record
	Delete(ctx context.Context, key string) error

	// Cleanup removes expired records
	Cleanup(ctx context.Context) error
}

// ============================================================================
// IN-MEMORY IDEMPOTENCY STORE
// ============================================================================

// InMemoryIdempotencyStore stores records in memory
type InMemoryIdempotencyStore struct {
	mu      sync.RWMutex
	records map[string]*IdempotencyRecord
}

// NewInMemoryIdempotencyStore creates a new in-memory store
func NewInMemoryIdempotencyStore() *InMemoryIdempotencyStore {
	store := &InMemoryIdempotencyStore{
		records: make(map[string]*IdempotencyRecord),
	}

	// Start cleanup goroutine
	go store.cleanupLoop()

	return store
}

// Get retrieves a record
func (s *InMemoryIdempotencyStore) Get(ctx context.Context, key string) (*IdempotencyRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	record, ok := s.records[key]
	if !ok {
		return nil, nil
	}

	// Check if expired
	if time.Now().After(record.ExpiresAt) {
		return nil, nil
	}

	return record, nil
}

// Create creates a new record
func (s *InMemoryIdempotencyStore) Create(ctx context.Context, record *IdempotencyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.records[record.Key]; exists {
		return fmt.Errorf("idempotency key already exists: %s", record.Key)
	}

	s.records[record.Key] = record
	return nil
}

// Update updates an existing record
func (s *InMemoryIdempotencyStore) Update(ctx context.Context, record *IdempotencyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.records[record.Key]; !exists {
		return fmt.Errorf("idempotency key not found: %s", record.Key)
	}

	s.records[record.Key] = record
	return nil
}

// Delete removes a record
func (s *InMemoryIdempotencyStore) Delete(ctx context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.records, key)
	return nil
}

// Cleanup removes expired records
func (s *InMemoryIdempotencyStore) Cleanup(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for key, record := range s.records {
		if now.After(record.ExpiresAt) {
			delete(s.records, key)
		}
	}

	return nil
}

func (s *InMemoryIdempotencyStore) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		s.Cleanup(context.Background())
	}
}

// ============================================================================
// IDEMPOTENCY MANAGER
// ============================================================================

// IdempotencyManager manages idempotency for HTTP requests
type IdempotencyManager struct {
	store     IdempotencyStore
	ttl       time.Duration
	lockTTL   time.Duration
	mu        sync.RWMutex
	locks     map[string]chan struct{}
}

// IdempotencyConfig configures the idempotency manager
type IdempotencyConfig struct {
	Store   IdempotencyStore
	TTL     time.Duration // How long to keep idempotency records
	LockTTL time.Duration // How long to wait for concurrent request processing
}

// DefaultIdempotencyConfig returns sensible defaults
func DefaultIdempotencyConfig() *IdempotencyConfig {
	return &IdempotencyConfig{
		TTL:     24 * time.Hour,
		LockTTL: 30 * time.Second,
	}
}

// NewIdempotencyManager creates a new idempotency manager
func NewIdempotencyManager(config *IdempotencyConfig) *IdempotencyManager {
	if config == nil {
		config = DefaultIdempotencyConfig()
	}
	if config.Store == nil {
		config.Store = NewInMemoryIdempotencyStore()
	}

	return &IdempotencyManager{
		store:   config.Store,
		ttl:     config.TTL,
		lockTTL: config.LockTTL,
		locks:   make(map[string]chan struct{}),
	}
}

// Check checks an idempotency key and returns whether this is a new request
func (m *IdempotencyManager) Check(ctx context.Context, key, userID, method, path string, body []byte) (*IdempotencyResult, error) {
	if key == "" {
		// No idempotency key provided, treat as new request
		return &IdempotencyResult{IsNew: true}, nil
	}

	// Calculate request fingerprint
	fingerprint := calculateFingerprint(method, path, body)

	// Try to get existing record
	record, err := m.store.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed to check idempotency key: %w", err)
	}

	if record == nil {
		// New request - try to acquire lock and create record
		if err := m.acquireLock(ctx, key); err != nil {
			return nil, fmt.Errorf("failed to acquire idempotency lock: %w", err)
		}

		// Double-check after acquiring lock
		record, err = m.store.Get(ctx, key)
		if err != nil {
			m.releaseLock(key)
			return nil, fmt.Errorf("failed to check idempotency key: %w", err)
		}

		if record == nil {
			// Still new - create record
			record = &IdempotencyRecord{
				Key:                key,
				RequestFingerprint: fingerprint,
				Status:             IdempotencyStatusPending,
				CreatedAt:          time.Now(),
				ExpiresAt:          time.Now().Add(m.ttl),
				UserID:             userID,
				Method:             method,
				Path:               path,
			}

			if err := m.store.Create(ctx, record); err != nil {
				m.releaseLock(key)
				return nil, fmt.Errorf("failed to create idempotency record: %w", err)
			}

			return &IdempotencyResult{IsNew: true}, nil
		}
	}

	// Existing record found
	// Verify request fingerprint matches
	if record.RequestFingerprint != fingerprint {
		return &IdempotencyResult{
			IsNew:    false,
			Record:   record,
			Conflict: true,
		}, nil
	}

	// Check if request is still pending
	if record.Status == IdempotencyStatusPending {
		// Wait for it to complete or timeout
		select {
		case <-time.After(m.lockTTL):
			// Timeout - return the pending record
		case <-ctx.Done():
			return nil, ctx.Err()
		}

		// Re-fetch record
		record, err = m.store.Get(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("failed to check idempotency key: %w", err)
		}
	}

	return &IdempotencyResult{
		IsNew:  false,
		Record: record,
	}, nil
}

// Complete marks an idempotent request as completed with response
func (m *IdempotencyManager) Complete(ctx context.Context, key string, responseCode int, responseBody []byte, responseHeaders map[string]string) error {
	defer m.releaseLock(key)

	record, err := m.store.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to get idempotency record: %w", err)
	}

	if record == nil {
		return fmt.Errorf("idempotency record not found: %s", key)
	}

	record.Status = IdempotencyStatusCompleted
	record.ResponseCode = responseCode
	record.ResponseBody = responseBody
	record.ResponseHeaders = responseHeaders
	record.CompletedAt = time.Now()

	if err := m.store.Update(ctx, record); err != nil {
		return fmt.Errorf("failed to update idempotency record: %w", err)
	}

	return nil
}

// Fail marks an idempotent request as failed
func (m *IdempotencyManager) Fail(ctx context.Context, key, errorMessage, errorCode string) error {
	defer m.releaseLock(key)

	record, err := m.store.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to get idempotency record: %w", err)
	}

	if record == nil {
		return fmt.Errorf("idempotency record not found: %s", key)
	}

	record.Status = IdempotencyStatusFailed
	record.ErrorMessage = errorMessage
	record.ErrorCode = errorCode
	record.CompletedAt = time.Now()

	if err := m.store.Update(ctx, record); err != nil {
		return fmt.Errorf("failed to update idempotency record: %w", err)
	}

	return nil
}

func (m *IdempotencyManager) acquireLock(ctx context.Context, key string) error {
	m.mu.Lock()
	ch, exists := m.locks[key]
	if !exists {
		ch = make(chan struct{})
		m.locks[key] = ch
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	// Wait for existing lock
	select {
	case <-ch:
		return m.acquireLock(ctx, key) // Retry
	case <-time.After(m.lockTTL):
		return fmt.Errorf("timeout waiting for idempotency lock")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *IdempotencyManager) releaseLock(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if ch, exists := m.locks[key]; exists {
		close(ch)
		delete(m.locks, key)
	}
}

func calculateFingerprint(method, path string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(method))
	h.Write([]byte(path))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// ============================================================================
// HTTP MIDDLEWARE
// ============================================================================

// IdempotencyMiddleware wraps an HTTP handler with idempotency support
type IdempotencyMiddleware struct {
	manager *IdempotencyManager
	getUserID func(r *http.Request) string
}

// NewIdempotencyMiddleware creates new middleware
func NewIdempotencyMiddleware(manager *IdempotencyManager, getUserID func(r *http.Request) string) *IdempotencyMiddleware {
	return &IdempotencyMiddleware{
		manager:   manager,
		getUserID: getUserID,
	}
}

// responseRecorder captures the response for idempotency storage
type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	body       []byte
	headers    map[string]string
}

func newResponseRecorder(w http.ResponseWriter) *responseRecorder {
	return &responseRecorder{
		ResponseWriter: w,
		statusCode:     200,
		headers:        make(map[string]string),
	}
}

func (r *responseRecorder) WriteHeader(code int) {
	r.statusCode = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	r.body = append(r.body, b...)
	return r.ResponseWriter.Write(b)
}

// Wrap wraps an HTTP handler with idempotency support
func (m *IdempotencyMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only apply to mutating methods
		if r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodDelete {
			next.ServeHTTP(w, r)
			return
		}

		// Get idempotency key
		key := r.Header.Get(IdempotencyKeyHeader)
		if key == "" {
			// No idempotency key - proceed normally
			next.ServeHTTP(w, r)
			return
		}

		// Read request body
		body, err := readRequestBody(r)
		if err != nil {
			http.Error(w, "Failed to read request body", http.StatusBadRequest)
			return
		}

		// Get user ID
		userID := ""
		if m.getUserID != nil {
			userID = m.getUserID(r)
		}

		// Check idempotency
		result, err := m.manager.Check(r.Context(), key, userID, r.Method, r.URL.Path, body)
		if err != nil {
			http.Error(w, "Failed to check idempotency", http.StatusInternalServerError)
			return
		}

		// Handle conflict
		if result.Conflict {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{
				"error":   "idempotency_conflict",
				"message": "Idempotency key was already used with different request parameters",
			})
			return
		}

		// Return cached response if available
		if !result.IsNew && result.Record != nil {
			switch result.Record.Status {
			case IdempotencyStatusCompleted:
				// Return cached response
				for k, v := range result.Record.ResponseHeaders {
					w.Header().Set(k, v)
				}
				w.WriteHeader(result.Record.ResponseCode)
				w.Write(result.Record.ResponseBody)
				return

			case IdempotencyStatusFailed:
				// Return the failure
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{
					"error":   result.Record.ErrorCode,
					"message": result.Record.ErrorMessage,
				})
				return

			case IdempotencyStatusPending:
				// Still processing - this shouldn't happen after waiting
				w.WriteHeader(http.StatusAccepted)
				json.NewEncoder(w).Encode(map[string]string{
					"message": "Request is still being processed",
				})
				return
			}
		}

		// Process new request
		recorder := newResponseRecorder(w)
		next.ServeHTTP(recorder, r)

		// Store response
		if recorder.statusCode >= 200 && recorder.statusCode < 300 {
			m.manager.Complete(r.Context(), key, recorder.statusCode, recorder.body, recorder.headers)
		} else {
			m.manager.Fail(r.Context(), key, string(recorder.body), fmt.Sprintf("%d", recorder.statusCode))
		}
	})
}

func readRequestBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}

	body := make([]byte, 0, 1024)
	buf := make([]byte, 1024)

	for {
		n, err := r.Body.Read(buf)
		if n > 0 {
			body = append(body, buf[:n]...)
		}
		if err != nil {
			break
		}
	}

	return body, nil
}

// ============================================================================
// GLOBAL IDEMPOTENCY MANAGER
// ============================================================================

var (
	globalIdempotency   *IdempotencyManager
	globalIdempotencyMu sync.RWMutex
)

func init() {
	globalIdempotency = NewIdempotencyManager(nil)
}

// SetGlobalIdempotency sets the global idempotency manager
func SetGlobalIdempotency(m *IdempotencyManager) {
	globalIdempotencyMu.Lock()
	defer globalIdempotencyMu.Unlock()
	globalIdempotency = m
}

// GetGlobalIdempotency returns the global idempotency manager
func GetGlobalIdempotency() *IdempotencyManager {
	globalIdempotencyMu.RLock()
	defer globalIdempotencyMu.RUnlock()
	return globalIdempotency
}

// CheckIdempotency checks idempotency using the global manager
func CheckIdempotency(ctx context.Context, key, userID, method, path string, body []byte) (*IdempotencyResult, error) {
	return GetGlobalIdempotency().Check(ctx, key, userID, method, path, body)
}
