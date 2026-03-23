//go:build ignore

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

// Additional EventType constants beyond those in types.go
const (
	// Authentication events (extending types.go)
	EventTypeLogin          EventType = "auth.login"
	EventTypeLogout         EventType = "auth.logout"
	EventTypeLoginFailed    EventType = "auth.login_failed"
	EventTypeTokenRefresh   EventType = "auth.token_refresh"
	EventTypeAPIKeyCreated  EventType = "auth.api_key_created"
	EventTypeAPIKeyRevoked  EventType = "auth.api_key_revoked"

	// Job lifecycle events (extending types.go)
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

	// Access control events (extending types.go)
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
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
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
		event.Severity = severityForEventType(event.EventType)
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
		VerifiedAt: time.Now().UTC(),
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
			timestamp := event.Timestamp.Format(time.RFC3339Nano)
			line := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n",
				event.ID, timestamp, event.EventType, event.Severity, event.Result,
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
	timestamp := event.Timestamp.Format(time.RFC3339Nano)
	data := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s|%s|%s",
		event.ID, timestamp, event.EventType, event.Severity, event.Result,
		event.Actor.ID, event.Target.ID, event.Action, event.PreviousHash, event.Reason)

	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

func severityForEventType(t EventType) EventSeverity {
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
	eventTime := event.Timestamp
	if filter.StartTime != nil && eventTime.Before(*filter.StartTime) {
		return false
	}
	if filter.EndTime != nil && eventTime.After(*filter.EndTime) {
		return false
	}

	// Event type
	if len(filter.EventTypes) > 0 && !containsEventType(filter.EventTypes, event.EventType) {
		return false
	}

	// Severity
	if len(filter.Severities) > 0 && !containsSeverity(filter.Severities, event.Severity) {
		return false
	}

	// Outcome
	if len(filter.Results) > 0 && !containsResult(filter.Results, event.Result) {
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

func containsSeverity(slice []EventSeverity, item EventSeverity) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func containsResult(slice []EventResult, item EventResult) bool {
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
	b.event.Actor = AuditEntity{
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
	b.event.Target = AuditEntity{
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
	b.event.Request = &AuditRequest{
		TraceID:   traceID,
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
	b.event.Result = EventResult(outcome)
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
func (b *EventBuilder) WithSeverity(severity EventSeverity) *EventBuilder {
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
