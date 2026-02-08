// Package security provides audit logging for QuantumHPC
package security

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// AuditEvent represents an audit log event
type AuditEvent struct {
	Timestamp   time.Time `json:"timestamp"`
	EventID     string    `json:"event_id"`
	EventType   string    `json:"event_type"`
	SubjectID   string    `json:"subject_id"`
	Username    string    `json:"username"`
	Action      string    `json:"action"`
	Resource    string    `json:"resource"`
	Allowed     bool      `json:"allowed"`
	Reason      string    `json:"reason,omitempty"`
	IPAddress   string    `json:"ip_address,omitempty"`
	UserAgent   string    `json:"user_agent,omitempty"`
	RequestID   string    `json:"request_id,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// AuditLogger is the interface for audit logging
type AuditLogger interface {
	// LogAuthz logs an authorization event
	LogAuthz(ctx context.Context, event AuditEvent)

	// LogAuthn logs an authentication event
	LogAuthn(ctx context.Context, event AuditEvent)

	// LogModification logs a resource modification event
	LogModification(ctx context.Context, event AuditEvent)

	// LogSystem logs a system event
	LogSystem(ctx context.Context, event AuditEvent)
}

// FileAuditLogger logs audit events to a file
type FileAuditLogger struct {
	mu       sync.Mutex
	file     *os.File
	path     string
	callback AuditCallback
}

// AuditCallback is called for each audit event
type AuditCallback func(event AuditEvent)

// NewFileAuditLogger creates a new file-based audit logger
func NewFileAuditLogger(path string) (*FileAuditLogger, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0640)
	if err != nil {
		return nil, fmt.Errorf("failed to open audit log file: %w", err)
	}

	return &FileAuditLogger{
		file: file,
		path: path,
	}, nil
}

// SetCallback sets a callback function for audit events
func (l *FileAuditLogger) SetCallback(callback AuditCallback) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.callback = callback
}

// LogAuthz logs an authorization event
func (l *FileAuditLogger) LogAuthz(ctx context.Context, event AuditEvent) {
	event.EventType = "authorization"
	event.EventID = generateEventID()
	l.logEvent(event)
}

// LogAuthn logs an authentication event
func (l *FileAuditLogger) LogAuthn(ctx context.Context, event AuditEvent) {
	event.EventType = "authentication"
	event.EventID = generateEventID()
	l.logEvent(event)
}

// LogModification logs a resource modification event
func (l *FileAuditLogger) LogModification(ctx context.Context, event AuditEvent) {
	event.EventType = "modification"
	event.EventID = generateEventID()
	l.logEvent(event)
}

// LogSystem logs a system event
func (l *FileAuditLogger) LogSystem(ctx context.Context, event AuditEvent) {
	event.EventType = "system"
	event.EventID = generateEventID()
	l.logEvent(event)
}

// logEvent writes an event to the audit log
func (l *FileAuditLogger) logEvent(event AuditEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Write to file
	data, err := json.Marshal(event)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to marshal audit event: %v\n", err)
		return
	}

	if _, err := l.file.Write(append(data, '\n')); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to write audit event: %v\n", err)
	}

	// Call callback if set
	if l.callback != nil {
		l.callback(event)
	}
}

// Close closes the audit logger
func (l *FileAuditLogger) Close() error {
	return l.file.Close()
}

// MemoryAuditLogger stores audit events in memory
type MemoryAuditLogger struct {
	mu     sync.RWMutex
	events []AuditEvent
	maxSize int
}

// NewMemoryAuditLogger creates a new in-memory audit logger
func NewMemoryAuditLogger(maxSize int) *MemoryAuditLogger {
	return &MemoryAuditLogger{
		events: make([]AuditEvent, 0, maxSize),
		maxSize: maxSize,
	}
}

// LogAuthz logs an authorization event
func (l *MemoryAuditLogger) LogAuthz(ctx context.Context, event AuditEvent) {
	event.EventType = "authorization"
	event.EventID = generateEventID()
	l.addEvent(event)
}

// LogAuthn logs an authentication event
func (l *MemoryAuditLogger) LogAuthn(ctx context.Context, event AuditEvent) {
	event.EventType = "authentication"
	event.EventID = generateEventID()
	l.addEvent(event)
}

// LogModification logs a resource modification event
func (l *MemoryAuditLogger) LogModification(ctx context.Context, event AuditEvent) {
	event.EventType = "modification"
	event.EventID = generateEventID()
	l.addEvent(event)
}

// LogSystem logs a system event
func (l *MemoryAuditLogger) LogSystem(ctx context.Context, event AuditEvent) {
	event.EventType = "system"
	event.EventID = generateEventID()
	l.addEvent(event)
}

// addEvent adds an event to the log
func (l *MemoryAuditLogger) addEvent(event AuditEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Maintain max size by removing oldest events if needed
	if len(l.events) >= l.maxSize {
		l.events = l.events[1:]
	}

	l.events = append(l.events, event)
}

// GetEvents returns all logged events
func (l *MemoryAuditLogger) GetEvents() []AuditEvent {
	l.mu.RLock()
	defer l.mu.RUnlock()

	events := make([]AuditEvent, len(l.events))
	copy(events, l.events)
	return events
}

// GetEventsByType returns events filtered by type
func (l *MemoryAuditLogger) GetEventsByType(eventType string) []AuditEvent {
	l.mu.RLock()
	defer l.mu.RUnlock()

	var filtered []AuditEvent
	for _, event := range l.events {
		if event.EventType == eventType {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

// GetEventsBySubject returns events for a specific subject
func (l *MemoryAuditLogger) GetEventsBySubject(subjectID string) []AuditEvent {
	l.mu.RLock()
	defer l.mu.RUnlock()

	var filtered []AuditEvent
	for _, event := range l.events {
		if event.SubjectID == subjectID {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

// GetEventsByTimeRange returns events within a time range
func (l *MemoryAuditLogger) GetEventsByTimeRange(start, end time.Time) []AuditEvent {
	l.mu.RLock()
	defer l.mu.RUnlock()

	var filtered []AuditEvent
	for _, event := range l.events {
		if event.Timestamp.After(start) && event.Timestamp.Before(end) {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

// GetDeniedAuthzEvents returns authorization denial events
func (l *MemoryAuditLogger) GetDeniedAuthzEvents() []AuditEvent {
	l.mu.RLock()
	defer l.mu.RUnlock()

	var denied []AuditEvent
	for _, event := range l.events {
		if event.EventType == "authorization" && !event.Allowed {
			denied = append(denied, event)
		}
	}
	return denied
}

// Clear clears all events from the log
func (l *MemoryAuditLogger) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = make([]AuditEvent, 0, l.maxSize)
}

// generateEventID generates a unique event ID
func generateEventID() string {
	return fmt.Sprintf("%d-%s", time.Now().UnixNano(), randomString(8))
}

// randomString generates a random string of specified length
func randomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[time.Now().UnixNano()%int64(len(charset))]
	}
	return string(b)
}

// CompositeAuditLogger combines multiple audit loggers
type CompositeAuditLogger struct {
	loggers []AuditLogger
}

// NewCompositeAuditLogger creates a composite audit logger
func NewCompositeAuditLogger(loggers ...AuditLogger) *CompositeAuditLogger {
	return &CompositeAuditLogger{
		loggers: loggers,
	}
}

// LogAuthz logs an authorization event to all loggers
func (c *CompositeAuditLogger) LogAuthz(ctx context.Context, event AuditEvent) {
	for _, logger := range c.loggers {
		logger.LogAuthz(ctx, event)
	}
}

// LogAuthn logs an authentication event to all loggers
func (c *CompositeAuditLogger) LogAuthn(ctx context.Context, event AuditEvent) {
	for _, logger := range c.loggers {
		logger.LogAuthn(ctx, event)
	}
}

// LogModification logs a resource modification event to all loggers
func (c *CompositeAuditLogger) LogModification(ctx context.Context, event AuditEvent) {
	for _, logger := range c.loggers {
		logger.LogModification(ctx, event)
	}
}

// LogSystem logs a system event to all loggers
func (c *CompositeAuditLogger) LogSystem(ctx context.Context, event AuditEvent) {
	for _, logger := range c.loggers {
		logger.LogSystem(ctx, event)
	}
}

// AuditQuery provides querying capabilities for audit logs
type AuditQuery struct {
	eventType   string
	subjectID   string
	resource    string
	action      string
	startTime   *time.Time
	endTime     *time.Time
	allowed     *bool
	ipAddress   string
	limit       int
	offset      int
}

// NewAuditQuery creates a new audit query
func NewAuditQuery() *AuditQuery {
	return &AuditQuery{
		limit: 100,
		offset: 0,
	}
}

// WithEventType filters by event type
func (q *AuditQuery) WithEventType(eventType string) *AuditQuery {
	q.eventType = eventType
	return q
}

// WithSubjectID filters by subject ID
func (q *AuditQuery) WithSubjectID(subjectID string) *AuditQuery {
	q.subjectID = subjectID
	return q
}

// WithResource filters by resource
func (q *AuditQuery) WithResource(resource string) *AuditQuery {
	q.resource = resource
	return q
}

// WithAction filters by action
func (q *AuditQuery) WithAction(action string) *AuditQuery {
	q.action = action
	return q
}

// WithTimeRange filters by time range
func (q *AuditQuery) WithTimeRange(start, end time.Time) *AuditQuery {
	q.startTime = &start
	q.endTime = &end
	return q
}

// WithAllowed filters by allowed/denied
func (q *AuditQuery) WithAllowed(allowed bool) *AuditQuery {
	q.allowed = &allowed
	return q
}

// WithIPAddress filters by IP address
func (q *AuditQuery) WithIPAddress(ipAddress string) *AuditQuery {
	q.ipAddress = ipAddress
	return q
}

// WithLimit sets the result limit
func (q *AuditQuery) WithLimit(limit int) *AuditQuery {
	q.limit = limit
	return q
}

// WithOffset sets the result offset
func (q *AuditQuery) WithOffset(offset int) *AuditQuery {
	q.offset = offset
	return q
}

// AuditQueryer provides querying for audit logs
type AuditQueryer interface {
	Query(ctx context.Context, query *AuditQuery) ([]AuditEvent, error)
	Count(ctx context.Context, query *AuditQuery) (int, error)
}

// MemoryAuditQueryer implements AuditQueryer for in-memory logs
type MemoryAuditQueryer struct {
	logger *MemoryAuditLogger
}

// NewMemoryAuditQueryer creates a new in-memory audit queryer
func NewMemoryAuditQueryer(logger *MemoryAuditLogger) *MemoryAuditQueryer {
	return &MemoryAuditQueryer{
		logger: logger,
	}
}

// Query performs an audit query
func (q *MemoryAuditQueryer) Query(ctx context.Context, query *AuditQuery) ([]AuditEvent, error) {
	events := q.logger.GetEvents()

	// Apply filters
	var filtered []AuditEvent
	for _, event := range events {
		if q.matchesQuery(event, query) {
			filtered = append(filtered, event)
		}
	}

	// Apply limit and offset
	start := query.offset
	if start > len(filtered) {
		return []AuditEvent{}, nil
	}

	end := start + query.limit
	if end > len(filtered) {
		end = len(filtered)
	}

	return filtered[start:end], nil
}

// Count returns the count of matching events
func (q *MemoryAuditQueryer) Count(ctx context.Context, query *AuditQuery) (int, error) {
	events := q.logger.GetEvents()

	count := 0
	for _, event := range events {
		if q.matchesQuery(event, query) {
			count++
		}
	}

	return count, nil
}

// matchesQuery checks if an event matches the query
func (q *MemoryAuditQueryer) matchesQuery(event AuditEvent, query *AuditQuery) bool {
	// Filter by event type
	if query.eventType != "" && event.EventType != query.eventType {
		return false
	}

	// Filter by subject ID
	if query.subjectID != "" && event.SubjectID != query.subjectID {
		return false
	}

	// Filter by resource
	if query.resource != "" && event.Resource != query.resource {
		return false
	}

	// Filter by action
	if query.action != "" && event.Action != query.action {
		return false
	}

	// Filter by time range
	if query.startTime != nil && event.Timestamp.Before(*query.startTime) {
		return false
	}
	if query.endTime != nil && event.Timestamp.After(*query.endTime) {
		return false
	}

	// Filter by allowed/denied
	if query.allowed != nil && event.Allowed != *query.allowed {
		return false
	}

	// Filter by IP address
	if query.ipAddress != "" && event.IPAddress != query.ipAddress {
		return false
	}

	return true
}

// SecurityMetrics tracks security-related metrics
type SecurityMetrics struct {
	mu                sync.RWMutex
	AuthnSuccess      int64
	AuthnFailure      int64
	AuthzAllow        int64
	AuthzDeny         int64
	FailedLogins      map[string]int64 // IP -> count
	SuspiciousIPs     map[string]time.Time
}

// NewSecurityMetrics creates a new security metrics tracker
func NewSecurityMetrics() *SecurityMetrics {
	return &SecurityMetrics{
		FailedLogins:  make(map[string]int64),
		SuspiciousIPs: make(map[string]time.Time),
	}
}

// RecordAuthnSuccess records a successful authentication
func (m *SecurityMetrics) RecordAuthnSuccess() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.AuthnSuccess++
}

// RecordAuthnFailure records a failed authentication
func (m *SecurityMetrics) RecordAuthnFailure(ipAddress string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.AuthnFailure++
	m.FailedLogins[ipAddress]++

	// Mark as suspicious if 5+ failed attempts
	if m.FailedLogins[ipAddress] >= 5 {
		m.SuspiciousIPs[ipAddress] = time.Now()
	}
}

// RecordAuthzAllow records an authorization allow
func (m *SecurityMetrics) RecordAuthzAllow() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.AuthzAllow++
}

// RecordAuthzDeny records an authorization deny
func (m *SecurityMetrics) RecordAuthzDeny() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.AuthzDeny++
}

// IsSuspiciousIP checks if an IP is marked as suspicious
func (m *SecurityMetrics) IsSuspiciousIP(ipAddress string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	_, suspicious := m.SuspiciousIPs[ipAddress]
	return suspicious
}

// GetMetrics returns a snapshot of current metrics
func (m *SecurityMetrics) GetMetrics() map[string]interface{} {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return map[string]interface{}{
		"authn_success": m.AuthnSuccess,
		"authn_failure": m.AuthnFailure,
		"authz_allow":   m.AuthzAllow,
		"authz_deny":    m.AuthzDeny,
		"suspicious_ips": len(m.SuspiciousIPs),
	}
}
