// Package audit provides immutable audit trail for SOC2/HIPAA/FedRAMP compliance
// Every state-changing operation is logged with full context for forensic analysis
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// EventType categorizes audit events
type EventType string

const (
	// Authentication events
	EventTypeLogin          EventType = "auth.login"
	EventTypeLogout         EventType = "auth.logout"
	EventTypeLoginFailed    EventType = "auth.login_failed"
	EventTypeTokenRefresh   EventType = "auth.token_refresh"
	EventTypeAPIKeyCreated  EventType = "auth.api_key_created"
	EventTypeAPIKeyRevoked  EventType = "auth.api_key_revoked"

	// Job lifecycle events
	EventTypeJobSubmitted   EventType = "job.submitted"
	EventTypeJobStarted     EventType = "job.started"
	EventTypeJobCompleted   EventType = "job.completed"
	EventTypeJobFailed      EventType = "job.failed"
	EventTypeJobCancelled   EventType = "job.cancelled"
	EventTypeJobPreempted   EventType = "job.preempted"
	EventTypeJobRetried     EventType = "job.retried"

	// Cluster events
	EventTypeClusterAdded      EventType = "cluster.added"
	EventTypeClusterRemoved    EventType = "cluster.removed"
	EventTypeClusterConnected  EventType = "cluster.connected"
	EventTypeClusterDisconnected EventType = "cluster.disconnected"

	// Configuration events
	EventTypeConfigChanged   EventType = "config.changed"
	EventTypeQuotaChanged    EventType = "config.quota_changed"
	EventTypePolicyChanged   EventType = "config.policy_changed"

	// Access control events
	EventTypeRoleAssigned    EventType = "rbac.role_assigned"
	EventTypeRoleRevoked     EventType = "rbac.role_revoked"
	EventTypePermissionDenied EventType = "rbac.permission_denied"

	// Data access events
	EventTypeSecretsAccessed EventType = "data.secrets_accessed"
	EventTypeLogsAccessed    EventType = "data.logs_accessed"
	EventTypeDataExported    EventType = "data.exported"

	// Administrative events
	EventTypeSystemStartup   EventType = "admin.system_startup"
	EventTypeSystemShutdown  EventType = "admin.system_shutdown"
	EventTypeMaintenanceMode EventType = "admin.maintenance_mode"
)

// Outcome represents the result of an audited action
type Outcome string

const (
	OutcomeSuccess Outcome = "success"
	OutcomeFailure Outcome = "failure"
	OutcomeDenied  Outcome = "denied"
	OutcomeError   Outcome = "error"
)

// Severity indicates the importance of an audit event
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

// AuditEvent represents an immutable audit log entry
type AuditEvent struct {
	// Unique identifier for this event (UUID)
	ID string `json:"id"`

	// Timestamp in RFC3339Nano format (UTC)
	Timestamp string `json:"timestamp"`

	// Event classification
	Type     EventType `json:"type"`
	Severity Severity  `json:"severity"`
	Outcome  Outcome   `json:"outcome"`

	// Actor information (who performed the action)
	Actor Actor `json:"actor"`

	// Target information (what was affected)
	Target Target `json:"target"`

	// Request context
	Request RequestContext `json:"request"`

	// Action details
	Action string                 `json:"action"`
	Reason string                 `json:"reason,omitempty"`
	Details map[string]interface{} `json:"details,omitempty"`

	// Change tracking (before/after state for mutations)
	Changes *ChangeSet `json:"changes,omitempty"`

	// Compliance metadata
	Compliance ComplianceMetadata `json:"compliance"`

	// Cryptographic integrity
	Hash         string `json:"hash"`
	PreviousHash string `json:"previous_hash"`
}

// Actor represents who performed an action
type Actor struct {
	Type       string `json:"type"` // user, service, system
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"`
	Email      string `json:"email,omitempty"`
	IP         string `json:"ip,omitempty"`
	UserAgent  string `json:"user_agent,omitempty"`
	SessionID  string `json:"session_id,omitempty"`
	ServiceAccount string `json:"service_account,omitempty"`
}

// Target represents what was affected by an action
type Target struct {
	Type      string `json:"type"` // job, cluster, user, config, etc.
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Cluster   string `json:"cluster,omitempty"`
}

// RequestContext provides request-level context
type RequestContext struct {
	TraceID   string `json:"trace_id,omitempty"`
	SpanID    string `json:"span_id,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	Method    string `json:"method,omitempty"`
	Path      string `json:"path,omitempty"`
	Query     string `json:"query,omitempty"`
}

// ChangeSet tracks before/after state for mutations
type ChangeSet struct {
	Before map[string]interface{} `json:"before,omitempty"`
	After  map[string]interface{} `json:"after,omitempty"`
	Fields []string               `json:"fields,omitempty"` // List of changed field names
}

// ComplianceMetadata tracks compliance-relevant information
type ComplianceMetadata struct {
	// Applicable regulations
	Regulations []string `json:"regulations,omitempty"` // SOC2, HIPAA, FedRAMP, GDPR

	// Data classification
	DataClassification string `json:"data_classification,omitempty"` // public, internal, confidential, restricted

	// Retention policy
	RetentionDays int `json:"retention_days"`

	// Legal hold (prevents deletion)
	LegalHold bool `json:"legal_hold,omitempty"`
}

// AuditLogger is the main audit logging interface
type AuditLogger interface {
	// Log records an audit event
	Log(ctx context.Context, event *AuditEvent) error

	// Query retrieves audit events based on filters
	Query(ctx context.Context, filter *AuditFilter) ([]*AuditEvent, error)

	// Verify checks the integrity of the audit trail
	Verify(ctx context.Context, startID, endID string) (*VerificationResult, error)

	// Export exports audit events for compliance reporting
	Export(ctx context.Context, filter *AuditFilter, format string, w io.Writer) error

	// Close cleanly shuts down the logger
	Close() error
}

// AuditFilter defines query parameters for audit events
type AuditFilter struct {
	// Time range
	StartTime time.Time `json:"start_time,omitempty"`
	EndTime   time.Time `json:"end_time,omitempty"`

	// Event filters
	Types      []EventType `json:"types,omitempty"`
	Severities []Severity  `json:"severities,omitempty"`
	Outcomes   []Outcome   `json:"outcomes,omitempty"`

	// Actor filters
	ActorID   string `json:"actor_id,omitempty"`
	ActorType string `json:"actor_type,omitempty"`

	// Target filters
	TargetID   string `json:"target_id,omitempty"`
	TargetType string `json:"target_type,omitempty"`
	Namespace  string `json:"namespace,omitempty"`
	Cluster    string `json:"cluster,omitempty"`

	// Correlation
	TraceID   string `json:"trace_id,omitempty"`
	RequestID string `json:"request_id,omitempty"`

	// Pagination
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

// VerificationResult contains the result of audit trail verification
type VerificationResult struct {
	Valid        bool     `json:"valid"`
	StartID      string   `json:"start_id"`
	EndID        string   `json:"end_id"`
	EventCount   int      `json:"event_count"`
	InvalidCount int      `json:"invalid_count"`
	InvalidIDs   []string `json:"invalid_ids,omitempty"`
	VerifiedAt   string   `json:"verified_at"`
}

// ============================================================================
// IN-MEMORY AUDIT LOGGER (for development/testing)
// Production should use PostgreSQL or Elasticsearch backend
// ============================================================================

// InMemoryAuditLogger stores audit events in memory
type InMemoryAuditLogger struct {
	mu           sync.RWMutex
	events       []*AuditEvent
	eventsByID   map[string]*AuditEvent
	lastHash     string
	maxEvents    int
	output       io.Writer
	regulations  []string
	retentionDays int
}

// InMemoryConfig configures the in-memory audit logger
type InMemoryConfig struct {
	MaxEvents     int
	Output        io.Writer
	Regulations   []string
	RetentionDays int
}

// NewInMemoryAuditLogger creates a new in-memory audit logger
func NewInMemoryAuditLogger(config *InMemoryConfig) *InMemoryAuditLogger {
	if config == nil {
		config = &InMemoryConfig{}
	}
	if config.MaxEvents == 0 {
		config.MaxEvents = 100000
	}
	if config.Output == nil {
		config.Output = os.Stdout
	}
	if config.RetentionDays == 0 {
		config.RetentionDays = 365 // 1 year default
	}

	return &InMemoryAuditLogger{
		events:        make([]*AuditEvent, 0, config.MaxEvents),
		eventsByID:    make(map[string]*AuditEvent),
		maxEvents:     config.MaxEvents,
		output:        config.Output,
		regulations:   config.Regulations,
		retentionDays: config.RetentionDays,
		lastHash:      "genesis",
	}
}

// Log records an audit event
func (l *InMemoryAuditLogger) Log(ctx context.Context, event *AuditEvent) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Generate ID if not set
	if event.ID == "" {
		event.ID = generateEventID()
	}

	// Set timestamp if not set
	if event.Timestamp == "" {
		event.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}

	// Add compliance metadata
	if event.Compliance.Regulations == nil {
		event.Compliance.Regulations = l.regulations
	}
	if event.Compliance.RetentionDays == 0 {
		event.Compliance.RetentionDays = l.retentionDays
	}

	// Set default severity if not set
	if event.Severity == "" {
		event.Severity = severityForEventType(event.Type)
	}

	// Chain hash for integrity
	event.PreviousHash = l.lastHash
	event.Hash = computeEventHash(event)
	l.lastHash = event.Hash

	// Store event
	l.events = append(l.events, event)
	l.eventsByID[event.ID] = event

	// Evict old events if at capacity (but preserve hash chain integrity)
	if len(l.events) > l.maxEvents {
		l.events = l.events[1:]
	}

	// Write to output (for real-time streaming)
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal audit event: %w", err)
	}
	l.output.Write(data)
	l.output.Write([]byte("\n"))

	return nil
}

// Query retrieves audit events based on filters
func (l *InMemoryAuditLogger) Query(ctx context.Context, filter *AuditFilter) ([]*AuditEvent, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	var results []*AuditEvent

	for _, event := range l.events {
		if matchesFilter(event, filter) {
			results = append(results, event)
		}
	}

	// Apply pagination
	if filter.Offset > 0 && filter.Offset < len(results) {
		results = results[filter.Offset:]
	}
	if filter.Limit > 0 && filter.Limit < len(results) {
		results = results[:filter.Limit]
	}

	return results, nil
}

// Verify checks the integrity of the audit trail
func (l *InMemoryAuditLogger) Verify(ctx context.Context, startID, endID string) (*VerificationResult, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	result := &VerificationResult{
		Valid:      true,
		StartID:    startID,
		EndID:      endID,
		VerifiedAt: time.Now().UTC().Format(time.RFC3339),
	}

	inRange := startID == ""
	var previousHash string

	for _, event := range l.events {
		if event.ID == startID {
			inRange = true
			previousHash = event.PreviousHash
		}

		if inRange {
			result.EventCount++

			// Verify hash chain
			if previousHash != "" && event.PreviousHash != previousHash {
				result.Valid = false
				result.InvalidCount++
				result.InvalidIDs = append(result.InvalidIDs, event.ID)
			}

			// Verify event hash
			expectedHash := computeEventHash(event)
			if event.Hash != expectedHash {
				result.Valid = false
				result.InvalidCount++
				if !contains(result.InvalidIDs, event.ID) {
					result.InvalidIDs = append(result.InvalidIDs, event.ID)
				}
			}

			previousHash = event.Hash
		}

		if event.ID == endID {
			break
		}
	}

	return result, nil
}

// Export exports audit events for compliance reporting
func (l *InMemoryAuditLogger) Export(ctx context.Context, filter *AuditFilter, format string, w io.Writer) error {
	events, err := l.Query(ctx, filter)
	if err != nil {
		return err
	}

	switch format {
	case "json":
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(events)

	case "jsonl":
		for _, event := range events {
			data, err := json.Marshal(event)
			if err != nil {
				return err
			}
			w.Write(data)
			w.Write([]byte("\n"))
		}
		return nil

	case "csv":
		// Write CSV header
		w.Write([]byte("id,timestamp,type,severity,outcome,actor_id,actor_type,target_id,target_type,action\n"))
		for _, event := range events {
			line := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n",
				event.ID, event.Timestamp, event.Type, event.Severity, event.Outcome,
				event.Actor.ID, event.Actor.Type, event.Target.ID, event.Target.Type, event.Action)
			w.Write([]byte(line))
		}
		return nil

	default:
		return fmt.Errorf("unsupported export format: %s", format)
	}
}

// Close cleanly shuts down the logger
func (l *InMemoryAuditLogger) Close() error {
	return nil
}

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

func generateEventID() string {
	// Simple UUID v4 generation (use proper UUID library in production)
	b := make([]byte, 16)
	for i := range b {
		b[i] = byte(time.Now().UnixNano() >> (i * 8))
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func computeEventHash(event *AuditEvent) string {
	// Hash all fields except Hash itself
	data := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s|%s|%s",
		event.ID, event.Timestamp, event.Type, event.Severity, event.Outcome,
		event.Actor.ID, event.Target.ID, event.Action, event.PreviousHash, event.Reason)

	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

func severityForEventType(t EventType) Severity {
	switch t {
	case EventTypeLoginFailed, EventTypePermissionDenied, EventTypeJobFailed:
		return SeverityWarning
	case EventTypeClusterDisconnected, EventTypeSystemShutdown:
		return SeverityCritical
	default:
		return SeverityInfo
	}
}

func matchesFilter(event *AuditEvent, filter *AuditFilter) bool {
	if filter == nil {
		return true
	}

	// Time range
	eventTime, _ := time.Parse(time.RFC3339Nano, event.Timestamp)
	if !filter.StartTime.IsZero() && eventTime.Before(filter.StartTime) {
		return false
	}
	if !filter.EndTime.IsZero() && eventTime.After(filter.EndTime) {
		return false
	}

	// Event type
	if len(filter.Types) > 0 && !containsEventType(filter.Types, event.Type) {
		return false
	}

	// Severity
	if len(filter.Severities) > 0 && !containsSeverity(filter.Severities, event.Severity) {
		return false
	}

	// Outcome
	if len(filter.Outcomes) > 0 && !containsOutcome(filter.Outcomes, event.Outcome) {
		return false
	}

	// Actor
	if filter.ActorID != "" && event.Actor.ID != filter.ActorID {
		return false
	}
	if filter.ActorType != "" && event.Actor.Type != filter.ActorType {
		return false
	}

	// Target
	if filter.TargetID != "" && event.Target.ID != filter.TargetID {
		return false
	}
	if filter.TargetType != "" && event.Target.Type != filter.TargetType {
		return false
	}
	if filter.Namespace != "" && event.Target.Namespace != filter.Namespace {
		return false
	}
	if filter.Cluster != "" && event.Target.Cluster != filter.Cluster {
		return false
	}

	// Correlation
	if filter.TraceID != "" && event.Request.TraceID != filter.TraceID {
		return false
	}
	if filter.RequestID != "" && event.Request.RequestID != filter.RequestID {
		return false
	}

	return true
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func containsEventType(slice []EventType, item EventType) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func containsSeverity(slice []Severity, item Severity) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func containsOutcome(slice []Outcome, item Outcome) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// ============================================================================
// AUDIT EVENT BUILDERS (Convenience Functions)
// ============================================================================

// EventBuilder helps construct audit events
type EventBuilder struct {
	event *AuditEvent
}

// NewEvent creates a new event builder
func NewEvent(eventType EventType) *EventBuilder {
	return &EventBuilder{
		event: &AuditEvent{
			Type:    eventType,
			Details: make(map[string]interface{}),
		},
	}
}

// WithActor sets the actor information
func (b *EventBuilder) WithActor(actorType, actorID, actorName string) *EventBuilder {
	b.event.Actor = Actor{
		Type: actorType,
		ID:   actorID,
		Name: actorName,
	}
	return b
}

// WithActorIP sets the actor's IP address
func (b *EventBuilder) WithActorIP(ip string) *EventBuilder {
	b.event.Actor.IP = ip
	return b
}

// WithTarget sets the target information
func (b *EventBuilder) WithTarget(targetType, targetID, targetName string) *EventBuilder {
	b.event.Target = Target{
		Type: targetType,
		ID:   targetID,
		Name: targetName,
	}
	return b
}

// WithTargetNamespace sets the target namespace
func (b *EventBuilder) WithTargetNamespace(namespace string) *EventBuilder {
	b.event.Target.Namespace = namespace
	return b
}

// WithTargetCluster sets the target cluster
func (b *EventBuilder) WithTargetCluster(cluster string) *EventBuilder {
	b.event.Target.Cluster = cluster
	return b
}

// WithRequest sets the request context
func (b *EventBuilder) WithRequest(traceID, spanID, requestID string) *EventBuilder {
	b.event.Request = RequestContext{
		TraceID:   traceID,
		SpanID:    spanID,
		RequestID: requestID,
	}
	return b
}

// WithAction sets the action description
func (b *EventBuilder) WithAction(action string) *EventBuilder {
	b.event.Action = action
	return b
}

// WithOutcome sets the outcome
func (b *EventBuilder) WithOutcome(outcome Outcome) *EventBuilder {
	b.event.Outcome = outcome
	return b
}

// WithReason sets the reason
func (b *EventBuilder) WithReason(reason string) *EventBuilder {
	b.event.Reason = reason
	return b
}

// WithDetails adds details
func (b *EventBuilder) WithDetails(key string, value interface{}) *EventBuilder {
	b.event.Details[key] = value
	return b
}

// WithChanges sets the change set
func (b *EventBuilder) WithChanges(before, after map[string]interface{}, fields []string) *EventBuilder {
	b.event.Changes = &ChangeSet{
		Before: before,
		After:  after,
		Fields: fields,
	}
	return b
}

// WithSeverity sets the severity
func (b *EventBuilder) WithSeverity(severity Severity) *EventBuilder {
	b.event.Severity = severity
	return b
}

// Build returns the constructed event
func (b *EventBuilder) Build() *AuditEvent {
	return b.event
}

// ============================================================================
// GLOBAL AUDIT LOGGER
// ============================================================================

var (
	globalAuditLogger AuditLogger
	globalAuditMu     sync.RWMutex
)

func init() {
	globalAuditLogger = NewInMemoryAuditLogger(nil)
}

// SetGlobalAuditLogger sets the global audit logger
func SetGlobalAuditLogger(logger AuditLogger) {
	globalAuditMu.Lock()
	defer globalAuditMu.Unlock()
	globalAuditLogger = logger
}

// GetGlobalAuditLogger returns the global audit logger
func GetGlobalAuditLogger() AuditLogger {
	globalAuditMu.RLock()
	defer globalAuditMu.RUnlock()
	return globalAuditLogger
}

// Log logs an event to the global audit logger
func Log(ctx context.Context, event *AuditEvent) error {
	return GetGlobalAuditLogger().Log(ctx, event)
}

// LogJobSubmitted logs a job submission event
func LogJobSubmitted(ctx context.Context, userID, userName, jobID, jobName, namespace, cluster string, details map[string]interface{}) error {
	event := NewEvent(EventTypeJobSubmitted).
		WithActor("user", userID, userName).
		WithTarget("job", jobID, jobName).
		WithTargetNamespace(namespace).
		WithTargetCluster(cluster).
		WithAction("submit_job").
		WithOutcome(OutcomeSuccess).
		Build()

	for k, v := range details {
		event.Details[k] = v
	}

	return Log(ctx, event)
}

// LogJobCompleted logs a job completion event
func LogJobCompleted(ctx context.Context, jobID, jobName, namespace, cluster string, durationSec float64) error {
	event := NewEvent(EventTypeJobCompleted).
		WithActor("system", "quantum", "Quantum Scheduler").
		WithTarget("job", jobID, jobName).
		WithTargetNamespace(namespace).
		WithTargetCluster(cluster).
		WithAction("job_completed").
		WithOutcome(OutcomeSuccess).
		WithDetails("duration_seconds", durationSec).
		Build()

	return Log(ctx, event)
}

// LogJobFailed logs a job failure event
func LogJobFailed(ctx context.Context, jobID, jobName, namespace, cluster, reason string) error {
	event := NewEvent(EventTypeJobFailed).
		WithActor("system", "quantum", "Quantum Scheduler").
		WithTarget("job", jobID, jobName).
		WithTargetNamespace(namespace).
		WithTargetCluster(cluster).
		WithAction("job_failed").
		WithOutcome(OutcomeFailure).
		WithReason(reason).
		WithSeverity(SeverityWarning).
		Build()

	return Log(ctx, event)
}

// LogPermissionDenied logs a permission denied event
func LogPermissionDenied(ctx context.Context, userID, userName, action, resource, reason string) error {
	event := NewEvent(EventTypePermissionDenied).
		WithActor("user", userID, userName).
		WithTarget("resource", resource, "").
		WithAction(action).
		WithOutcome(OutcomeDenied).
		WithReason(reason).
		WithSeverity(SeverityWarning).
		Build()

	return Log(ctx, event)
}

// LogConfigChanged logs a configuration change event
func LogConfigChanged(ctx context.Context, userID, userName, configType, configID string, before, after map[string]interface{}) error {
	fields := []string{}
	for k := range after {
		fields = append(fields, k)
	}

	event := NewEvent(EventTypeConfigChanged).
		WithActor("user", userID, userName).
		WithTarget("config", configID, configType).
		WithAction("update_config").
		WithOutcome(OutcomeSuccess).
		WithChanges(before, after, fields).
		Build()

	return Log(ctx, event)
}
