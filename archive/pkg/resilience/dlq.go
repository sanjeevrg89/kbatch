// Package resilience provides Dead Letter Queue (DLQ) for failed job handling
// Jobs that fail permanently are moved to DLQ for manual review or automatic retry
package resilience

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// FailureReason categorizes why a job failed
type FailureReason string

const (
	// System failures
	FailureReasonClusterUnavailable FailureReason = "cluster_unavailable"
	FailureReasonQuotaExceeded      FailureReason = "quota_exceeded"
	FailureReasonSchedulerError     FailureReason = "scheduler_error"
	FailureReasonNetworkError       FailureReason = "network_error"
	FailureReasonTimeout            FailureReason = "timeout"
	FailureReasonInternalError      FailureReason = "internal_error"

	// User failures
	FailureReasonInvalidScript    FailureReason = "invalid_script"
	FailureReasonInvalidConfig    FailureReason = "invalid_config"
	FailureReasonPermissionDenied FailureReason = "permission_denied"
	FailureReasonResourceNotFound FailureReason = "resource_not_found"

	// Job failures
	FailureReasonOOMKilled        FailureReason = "oom_killed"
	FailureReasonNodeFailure      FailureReason = "node_failure"
	FailureReasonGPUError         FailureReason = "gpu_error"
	FailureReasonCheckpointFailed FailureReason = "checkpoint_failed"
	FailureReasonApplicationError FailureReason = "application_error"

	// Unknown
	FailureReasonUnknown FailureReason = "unknown"
)

// RetryPolicy defines how a failed job should be retried
type RetryPolicy string

const (
	RetryPolicyNone         RetryPolicy = "none"         // No retry, keep in DLQ
	RetryPolicyImmediate    RetryPolicy = "immediate"    // Retry immediately
	RetryPolicyExponential  RetryPolicy = "exponential"  // Retry with exponential backoff
	RetryPolicyManual       RetryPolicy = "manual"       // Requires manual intervention
)

// DLQEntry represents a job in the dead letter queue
type DLQEntry struct {
	// Unique ID for this DLQ entry
	ID string `json:"id"`

	// Original job information
	JobID       string            `json:"job_id"`
	JobName     string            `json:"job_name"`
	UserID      string            `json:"user_id"`
	Namespace   string            `json:"namespace"`
	ClusterID   string            `json:"cluster_id"`
	OriginalJob json.RawMessage   `json:"original_job"`
	Metadata    map[string]string `json:"metadata,omitempty"`

	// Failure information
	FailureReason  FailureReason `json:"failure_reason"`
	ErrorMessage   string        `json:"error_message"`
	ErrorCode      string        `json:"error_code,omitempty"`
	StackTrace     string        `json:"stack_trace,omitempty"`
	FailedAt       time.Time     `json:"failed_at"`

	// Retry information
	RetryCount     int         `json:"retry_count"`
	MaxRetries     int         `json:"max_retries"`
	RetryPolicy    RetryPolicy `json:"retry_policy"`
	LastRetryAt    time.Time   `json:"last_retry_at,omitempty"`
	NextRetryAt    time.Time   `json:"next_retry_at,omitempty"`

	// Status
	Status         DLQStatus `json:"status"`
	ResolvedAt     time.Time `json:"resolved_at,omitempty"`
	ResolvedBy     string    `json:"resolved_by,omitempty"`
	ResolutionNote string    `json:"resolution_note,omitempty"`

	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Tracing
	TraceID   string `json:"trace_id,omitempty"`
	SpanID    string `json:"span_id,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// DLQStatus represents the status of a DLQ entry
type DLQStatus string

const (
	DLQStatusPending   DLQStatus = "pending"    // Waiting for action
	DLQStatusRetrying  DLQStatus = "retrying"   // Being retried
	DLQStatusResolved  DLQStatus = "resolved"   // Successfully resolved
	DLQStatusDiscarded DLQStatus = "discarded"  // Manually discarded
	DLQStatusExpired   DLQStatus = "expired"    // Retention period exceeded
)

// DLQFilter defines filters for querying DLQ entries
type DLQFilter struct {
	UserID        string          `json:"user_id,omitempty"`
	Namespace     string          `json:"namespace,omitempty"`
	ClusterID     string          `json:"cluster_id,omitempty"`
	Status        DLQStatus       `json:"status,omitempty"`
	FailureReason FailureReason   `json:"failure_reason,omitempty"`
	FromTime      time.Time       `json:"from_time,omitempty"`
	ToTime        time.Time       `json:"to_time,omitempty"`
	Limit         int             `json:"limit,omitempty"`
	Offset        int             `json:"offset,omitempty"`
}

// DLQStats provides statistics about the DLQ
type DLQStats struct {
	TotalEntries     int64                      `json:"total_entries"`
	PendingEntries   int64                      `json:"pending_entries"`
	RetryingEntries  int64                      `json:"retrying_entries"`
	ResolvedEntries  int64                      `json:"resolved_entries"`
	DiscardedEntries int64                      `json:"discarded_entries"`
	ExpiredEntries   int64                      `json:"expired_entries"`
	ByFailureReason  map[FailureReason]int64    `json:"by_failure_reason"`
	ByCluster        map[string]int64           `json:"by_cluster"`
	ByNamespace      map[string]int64           `json:"by_namespace"`
	OldestEntry      time.Time                  `json:"oldest_entry"`
	NewestEntry      time.Time                  `json:"newest_entry"`
	AverageRetries   float64                    `json:"average_retries"`
}

// ============================================================================
// DLQ MANAGER
// ============================================================================

// DLQManager manages the dead letter queue
type DLQManager struct {
	mu              sync.RWMutex
	entries         map[string]*DLQEntry
	entriesByJob    map[string][]*DLQEntry
	entriesByUser   map[string][]*DLQEntry

	// Configuration
	maxRetries      int
	retryInterval   time.Duration
	retentionPeriod time.Duration
	maxQueueSize    int

	// Callbacks
	onEnqueue       func(entry *DLQEntry)
	onRetry         func(entry *DLQEntry)
	onResolve       func(entry *DLQEntry)

	// Background processing
	stopCh          chan struct{}
}

// DLQConfig configures the DLQ manager
type DLQConfig struct {
	MaxRetries      int
	RetryInterval   time.Duration
	RetentionPeriod time.Duration
	MaxQueueSize    int
}

// DefaultDLQConfig returns sensible defaults
func DefaultDLQConfig() *DLQConfig {
	return &DLQConfig{
		MaxRetries:      3,
		RetryInterval:   5 * time.Minute,
		RetentionPeriod: 7 * 24 * time.Hour, // 7 days
		MaxQueueSize:    100000,
	}
}

// NewDLQManager creates a new DLQ manager
func NewDLQManager(config *DLQConfig) *DLQManager {
	if config == nil {
		config = DefaultDLQConfig()
	}

	m := &DLQManager{
		entries:         make(map[string]*DLQEntry),
		entriesByJob:    make(map[string][]*DLQEntry),
		entriesByUser:   make(map[string][]*DLQEntry),
		maxRetries:      config.MaxRetries,
		retryInterval:   config.RetryInterval,
		retentionPeriod: config.RetentionPeriod,
		maxQueueSize:    config.MaxQueueSize,
		stopCh:          make(chan struct{}),
	}

	// Start background processor
	go m.processLoop()

	return m
}

// Enqueue adds a failed job to the DLQ
func (m *DLQManager) Enqueue(ctx context.Context, entry *DLQEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Check queue size
	if len(m.entries) >= m.maxQueueSize {
		return fmt.Errorf("DLQ is full (max %d entries)", m.maxQueueSize)
	}

	// Generate ID if not set
	if entry.ID == "" {
		entry.ID = generateDLQID()
	}

	// Set timestamps
	now := time.Now()
	entry.CreatedAt = now
	entry.UpdatedAt = now
	entry.FailedAt = now

	// Set defaults
	if entry.Status == "" {
		entry.Status = DLQStatusPending
	}
	if entry.MaxRetries == 0 {
		entry.MaxRetries = m.maxRetries
	}
	if entry.RetryPolicy == "" {
		entry.RetryPolicy = determineRetryPolicy(entry.FailureReason)
	}

	// Calculate next retry time
	if entry.RetryPolicy != RetryPolicyNone && entry.RetryPolicy != RetryPolicyManual {
		entry.NextRetryAt = m.calculateNextRetry(entry)
	}

	// Store entry
	m.entries[entry.ID] = entry
	m.entriesByJob[entry.JobID] = append(m.entriesByJob[entry.JobID], entry)
	m.entriesByUser[entry.UserID] = append(m.entriesByUser[entry.UserID], entry)

	// Fire callback
	if m.onEnqueue != nil {
		go m.onEnqueue(entry)
	}

	return nil
}

// Get retrieves a DLQ entry by ID
func (m *DLQManager) Get(id string) (*DLQEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	entry, ok := m.entries[id]
	if !ok {
		return nil, fmt.Errorf("DLQ entry not found: %s", id)
	}

	return entry, nil
}

// Query retrieves DLQ entries based on filters
func (m *DLQManager) Query(filter *DLQFilter) ([]*DLQEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var results []*DLQEntry

	for _, entry := range m.entries {
		if matchesDLQFilter(entry, filter) {
			results = append(results, entry)
		}
	}

	// Apply pagination
	if filter != nil {
		if filter.Offset > 0 && filter.Offset < len(results) {
			results = results[filter.Offset:]
		}
		if filter.Limit > 0 && filter.Limit < len(results) {
			results = results[:filter.Limit]
		}
	}

	return results, nil
}

// Retry attempts to retry a DLQ entry
func (m *DLQManager) Retry(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("DLQ entry not found: %s", id)
	}

	if entry.Status != DLQStatusPending {
		return fmt.Errorf("entry is not in pending status: %s", entry.Status)
	}

	if entry.RetryCount >= entry.MaxRetries {
		return fmt.Errorf("max retries exceeded: %d/%d", entry.RetryCount, entry.MaxRetries)
	}

	entry.Status = DLQStatusRetrying
	entry.RetryCount++
	entry.LastRetryAt = time.Now()
	entry.UpdatedAt = time.Now()

	// Fire callback
	if m.onRetry != nil {
		go m.onRetry(entry)
	}

	return nil
}

// Resolve marks a DLQ entry as resolved
func (m *DLQManager) Resolve(ctx context.Context, id, resolvedBy, note string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("DLQ entry not found: %s", id)
	}

	entry.Status = DLQStatusResolved
	entry.ResolvedAt = time.Now()
	entry.ResolvedBy = resolvedBy
	entry.ResolutionNote = note
	entry.UpdatedAt = time.Now()

	// Fire callback
	if m.onResolve != nil {
		go m.onResolve(entry)
	}

	return nil
}

// Discard marks a DLQ entry as discarded
func (m *DLQManager) Discard(ctx context.Context, id, discardedBy, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("DLQ entry not found: %s", id)
	}

	entry.Status = DLQStatusDiscarded
	entry.ResolvedAt = time.Now()
	entry.ResolvedBy = discardedBy
	entry.ResolutionNote = reason
	entry.UpdatedAt = time.Now()

	return nil
}

// MarkRetryFailed marks a retry as failed and schedules next retry if applicable
func (m *DLQManager) MarkRetryFailed(ctx context.Context, id, errorMessage string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("DLQ entry not found: %s", id)
	}

	entry.ErrorMessage = errorMessage
	entry.UpdatedAt = time.Now()

	if entry.RetryCount >= entry.MaxRetries {
		// Max retries exhausted, keep in pending for manual review
		entry.Status = DLQStatusPending
		entry.RetryPolicy = RetryPolicyManual
	} else {
		entry.Status = DLQStatusPending
		entry.NextRetryAt = m.calculateNextRetry(entry)
	}

	return nil
}

// Stats returns statistics about the DLQ
func (m *DLQManager) Stats() *DLQStats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats := &DLQStats{
		ByFailureReason: make(map[FailureReason]int64),
		ByCluster:       make(map[string]int64),
		ByNamespace:     make(map[string]int64),
	}

	var totalRetries int64
	var oldestEntry, newestEntry time.Time

	for _, entry := range m.entries {
		stats.TotalEntries++

		switch entry.Status {
		case DLQStatusPending:
			stats.PendingEntries++
		case DLQStatusRetrying:
			stats.RetryingEntries++
		case DLQStatusResolved:
			stats.ResolvedEntries++
		case DLQStatusDiscarded:
			stats.DiscardedEntries++
		case DLQStatusExpired:
			stats.ExpiredEntries++
		}

		stats.ByFailureReason[entry.FailureReason]++
		stats.ByCluster[entry.ClusterID]++
		stats.ByNamespace[entry.Namespace]++

		totalRetries += int64(entry.RetryCount)

		if oldestEntry.IsZero() || entry.CreatedAt.Before(oldestEntry) {
			oldestEntry = entry.CreatedAt
		}
		if newestEntry.IsZero() || entry.CreatedAt.After(newestEntry) {
			newestEntry = entry.CreatedAt
		}
	}

	stats.OldestEntry = oldestEntry
	stats.NewestEntry = newestEntry

	if stats.TotalEntries > 0 {
		stats.AverageRetries = float64(totalRetries) / float64(stats.TotalEntries)
	}

	return stats
}

// SetCallbacks sets callback functions
func (m *DLQManager) SetCallbacks(onEnqueue, onRetry, onResolve func(*DLQEntry)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onEnqueue = onEnqueue
	m.onRetry = onRetry
	m.onResolve = onResolve
}

// Stop stops the DLQ manager
func (m *DLQManager) Stop() {
	close(m.stopCh)
}

// ============================================================================
// INTERNAL METHODS
// ============================================================================

func (m *DLQManager) processLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.processRetries()
			m.expireOldEntries()
		}
	}
}

func (m *DLQManager) processRetries() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for _, entry := range m.entries {
		if entry.Status == DLQStatusPending &&
			entry.RetryPolicy != RetryPolicyManual &&
			entry.RetryPolicy != RetryPolicyNone &&
			!entry.NextRetryAt.IsZero() &&
			now.After(entry.NextRetryAt) &&
			entry.RetryCount < entry.MaxRetries {

			entry.Status = DLQStatusRetrying
			entry.RetryCount++
			entry.LastRetryAt = now
			entry.UpdatedAt = now

			if m.onRetry != nil {
				go m.onRetry(entry)
			}
		}
	}
}

func (m *DLQManager) expireOldEntries() {
	m.mu.Lock()
	defer m.mu.Unlock()

	cutoff := time.Now().Add(-m.retentionPeriod)
	for id, entry := range m.entries {
		if entry.Status == DLQStatusResolved || entry.Status == DLQStatusDiscarded {
			if entry.ResolvedAt.Before(cutoff) {
				delete(m.entries, id)
			}
		}
	}
}

func (m *DLQManager) calculateNextRetry(entry *DLQEntry) time.Time {
	switch entry.RetryPolicy {
	case RetryPolicyImmediate:
		return time.Now()
	case RetryPolicyExponential:
		// Exponential backoff: 1min, 2min, 4min, 8min, ...
		backoff := time.Duration(1<<uint(entry.RetryCount)) * time.Minute
		if backoff > 1*time.Hour {
			backoff = 1 * time.Hour // Cap at 1 hour
		}
		return time.Now().Add(backoff)
	default:
		return time.Now().Add(m.retryInterval)
	}
}

func generateDLQID() string {
	return fmt.Sprintf("dlq-%d", time.Now().UnixNano())
}

func determineRetryPolicy(reason FailureReason) RetryPolicy {
	switch reason {
	// Retryable system errors
	case FailureReasonClusterUnavailable,
		FailureReasonNetworkError,
		FailureReasonTimeout,
		FailureReasonSchedulerError:
		return RetryPolicyExponential

	// Retryable infrastructure errors
	case FailureReasonNodeFailure,
		FailureReasonGPUError:
		return RetryPolicyExponential

	// Non-retryable user errors
	case FailureReasonInvalidScript,
		FailureReasonInvalidConfig,
		FailureReasonPermissionDenied:
		return RetryPolicyManual

	// Non-retryable quota errors
	case FailureReasonQuotaExceeded:
		return RetryPolicyManual

	// Application errors need investigation
	case FailureReasonOOMKilled,
		FailureReasonApplicationError:
		return RetryPolicyManual

	default:
		return RetryPolicyManual
	}
}

func matchesDLQFilter(entry *DLQEntry, filter *DLQFilter) bool {
	if filter == nil {
		return true
	}

	if filter.UserID != "" && entry.UserID != filter.UserID {
		return false
	}
	if filter.Namespace != "" && entry.Namespace != filter.Namespace {
		return false
	}
	if filter.ClusterID != "" && entry.ClusterID != filter.ClusterID {
		return false
	}
	if filter.Status != "" && entry.Status != filter.Status {
		return false
	}
	if filter.FailureReason != "" && entry.FailureReason != filter.FailureReason {
		return false
	}
	if !filter.FromTime.IsZero() && entry.CreatedAt.Before(filter.FromTime) {
		return false
	}
	if !filter.ToTime.IsZero() && entry.CreatedAt.After(filter.ToTime) {
		return false
	}

	return true
}

// ============================================================================
// CONVENIENCE FUNCTIONS
// ============================================================================

// CreateDLQEntry creates a DLQ entry from a failed job
func CreateDLQEntry(jobID, jobName, userID, namespace, clusterID string, originalJob interface{}, reason FailureReason, err error) *DLQEntry {
	var originalJobJSON json.RawMessage
	if originalJob != nil {
		data, _ := json.Marshal(originalJob)
		originalJobJSON = data
	}

	errorMsg := ""
	if err != nil {
		errorMsg = err.Error()
	}

	return &DLQEntry{
		JobID:         jobID,
		JobName:       jobName,
		UserID:        userID,
		Namespace:     namespace,
		ClusterID:     clusterID,
		OriginalJob:   originalJobJSON,
		FailureReason: reason,
		ErrorMessage:  errorMsg,
	}
}

// ============================================================================
// GLOBAL DLQ MANAGER
// ============================================================================

var (
	globalDLQ   *DLQManager
	globalDLQMu sync.RWMutex
)

func init() {
	globalDLQ = NewDLQManager(nil)
}

// SetGlobalDLQ sets the global DLQ manager
func SetGlobalDLQ(m *DLQManager) {
	globalDLQMu.Lock()
	defer globalDLQMu.Unlock()
	globalDLQ = m
}

// GetGlobalDLQ returns the global DLQ manager
func GetGlobalDLQ() *DLQManager {
	globalDLQMu.RLock()
	defer globalDLQMu.RUnlock()
	return globalDLQ
}

// EnqueueToDLQ adds a failed job to the global DLQ
func EnqueueToDLQ(ctx context.Context, entry *DLQEntry) error {
	return GetGlobalDLQ().Enqueue(ctx, entry)
}
