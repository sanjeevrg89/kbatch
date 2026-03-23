//go:build ignore

package audit

import (
	"context"
	"time"
)

// EventType represents the type of audit event
type EventType string

const (
	// Job events
	JobSubmit      EventType = "job.submit"
	JobStart       EventType = "job.start"
	JobComplete    EventType = "job.complete"
	JobFail        EventType = "job.fail"
	JobCancel      EventType = "job.cancel"
	JobResume      EventType = "job.resume"
	JobSuspend     EventType = "job.suspend"
	JobResize      EventType = "job.resize"

	// User events
	UserLogin      EventType = "user.login"
	UserLogout     EventType = "user.logout"
	UserCreate     EventType = "user.create"
	UserDelete     EventType = "user.delete"
	UserUpdate     EventType = "user.update"

	// Permission events
	PermissionChange   EventType = "permission.change"
	RoleCreate         EventType = "role.create"
	RoleDelete         EventType = "role.delete"
	RoleUpdate         EventType = "role.update"
	RoleAssign         EventType = "role.assign"
	RoleRevoke         EventType = "role.revoke"

	// Resource events
	ResourceCreate     EventType = "resource.create"
	ResourceDelete     EventType = "resource.delete"
	ResourceUpdate     EventType = "resource.update"
	ResourceAccess     EventType = "resource.access"

	// Configuration events
	ConfigChange       EventType = "config.change"
	ConfigRollback     EventType = "config.rollback"
	ConfigDeploy       EventType = "config.deploy"

	// Security events
	SecurityAlert      EventType = "security.alert"
	SecurityViolation  EventType = "security.violation"
	AuthFailure        EventType = "auth.failure"
	AuthSuccess        EventType = "auth.success"
	TokenIssue         EventType = "token.issue"
	TokenRevoke        EventType = "token.revoke"

	// System events
	SystemStart        EventType = "system.start"
	SystemStop         EventType = "system.stop"
	SystemUpgrade      EventType = "system.upgrade"
	SystemBackup       EventType = "system.backup"
	SystemRestore      EventType = "system.restore"

	// Kubernetes events
	PodCreate          EventType = "k8s.pod.create"
	PodDelete          EventType = "k8s.pod.delete"
	PodUpdate          EventType = "k8s.pod.update"
	ServiceCreate      EventType = "k8s.service.create"
	ServiceDelete      EventType = "k8s.service.delete"
	ConfigMapUpdate    EventType = "k8s.configmap.update"
	SecretAccess       EventType = "k8s.secret.access"

	// API events
	APICall            EventType = "api.call"
	APIError           EventType = "api.error"
	APIThrottle        EventType = "api.throttle"

	// Data events
	DataExport         EventType = "data.export"
	DataImport         EventType = "data.import"
	DataDelete         EventType = "data.delete"
	DataAccess         EventType = "data.access"

	// Compliance events
	ComplianceReport   EventType = "compliance.report"
	ComplianceAudit    EventType = "compliance.audit"
	ComplianceViolation EventType = "compliance.violation"
)

// EventSeverity represents the severity level of an audit event
type EventSeverity string

const (
	SeverityInfo     EventSeverity = "info"
	SeverityWarning  EventSeverity = "warning"
	SeverityError    EventSeverity = "error"
	SeverityCritical EventSeverity = "critical"
)

// EventResult represents the outcome of an event
type EventResult string

const (
	ResultSuccess EventResult = "success"
	ResultFailure EventResult = "failure"
	ResultPartial EventResult = "partial"
	ResultPending EventResult = "pending"
)

// AuditEvent represents a single audit log entry
type AuditEvent struct {
	// Core fields
	ID          string            `json:"id" db:"id"`
	Timestamp   time.Time         `json:"timestamp" db:"timestamp"`
	EventType   EventType         `json:"event_type" db:"event_type"`
	Type        EventType         `json:"type,omitempty" db:"type"` // Alias for EventType
	Severity    EventSeverity     `json:"severity" db:"severity"`
	Result      EventResult       `json:"result" db:"result"`
	Outcome     EventResult       `json:"outcome,omitempty" db:"outcome"` // Alias for Result

	// Actor information
	UserID      string            `json:"user_id,omitempty" db:"user_id"`
	Username    string            `json:"username,omitempty" db:"username"`
	SubjectID   string            `json:"subject_id,omitempty" db:"subject_id"`
	SubjectType string            `json:"subject_type,omitempty" db:"subject_type"`

	// Resource information
	ResourceID  string            `json:"resource_id,omitempty" db:"resource_id"`
	ResourceType string           `json:"resource_type,omitempty" db:"resource_type"`
	Action      string            `json:"action,omitempty" db:"action"`

	// Network information
	IPAddress   string            `json:"ip_address,omitempty" db:"ip_address"`
	UserAgent   string            `json:"user_agent,omitempty" db:"user_agent"`
	RequestID   string            `json:"request_id,omitempty" db:"request_id"`
	Request    *AuditRequest `json:"request,omitempty" db:"request"`
	Changes    *ChangeSet       `json:"changes,omitempty" db:"changes"`

	// Additional context
	Message     string                 `json:"message,omitempty" db:"message"`
	Details     map[string]interface{} `json:"details,omitempty" db:"details"`
	Metadata    map[string]string      `json:"metadata,omitempty" db:"metadata"`
	Reason      string                 `json:"reason,omitempty" db:"reason"`

	// Security fields
	Signature   string            `json:"signature,omitempty" db:"signature"`
	PrevHash    string            `json:"prev_hash,omitempty" db:"prev_hash"`
	PreviousHash string           `json:"previous_hash,omitempty" db:"previous_hash"` // Alias for PrevHash
	EventHash   string            `json:"event_hash,omitempty" db:"event_hash"`
	Hash        string            `json:"hash,omitempty" db:"hash"` // Alias for EventHash

	// Compliance fields
	Compliance  ComplianceInfo    `json:"compliance,omitempty" db:"compliance"`

	// Actor and Target (for relationship tracking)
	Actor       AuditEntity       `json:"actor,omitempty" db:"actor"`
	Target      AuditEntity       `json:"target,omitempty" db:"target"`

	// Latency tracking
	Duration    time.Duration     `json:"duration,omitempty" db:"duration"`

	// Cluster information
	ClusterID   string            `json:"cluster_id,omitempty" db:"cluster_id"`
	NodeID      string            `json:"node_id,omitempty" db:"node_id"`
	Namespace   string            `json:"namespace,omitempty" db:"namespace"`
}

// ComplianceInfo holds compliance-related information
type ComplianceInfo struct {
	Regulations   []string `json:"regulations,omitempty" db:"regulations"`
	RetentionDays int      `json:"retention_days,omitempty" db:"retention_days"`
	Compliant     bool     `json:"compliant,omitempty" db:"compliant"`
}

// AuditEntity represents an actor or target in an audit event
type AuditEntity struct {
	ID        string `json:"id,omitempty" db:"id"`
	Type      string `json:"type,omitempty" db:"type"`
	Name      string `json:"name,omitempty" db:"name"`
	Namespace string `json:"namespace,omitempty" db:"namespace"`
	IP        string `json:"ip,omitempty" db:"ip"`
	Cluster   string `json:"cluster,omitempty" db:"cluster"`
}

// AuditFilter defines filters for querying audit events
type AuditFilter struct {
	StartTime      *time.Time     `json:"start_time,omitempty"`
	EndTime        *time.Time     `json:"end_time,omitempty"`
	EventTypes     []EventType    `json:"event_types,omitempty"`
	Severities     []EventSeverity `json:"severities,omitempty"`
	UserIDs        []string       `json:"user_ids,omitempty"`
	Usernames      []string       `json:"usernames,omitempty"`
	ResourceIDs    []string       `json:"resource_ids,omitempty"`
	ResourceTypes  []string       `json:"resource_types,omitempty`
	Results        []EventResult  `json:"results,omitempty"`
	IPAddresses    []string       `json:"ip_addresses,omitempty"`
	ClusterIDs     []string       `json:"cluster_ids,omitempty"`
	Limit          int            `json:"limit,omitempty"`
	Offset         int            `json:"offset,omitempty"`
	SearchQuery    string         `json:"search_query,omitempty"`
	ActorID        string         `json:"actor_id,omitempty"`
	ActorType      string         `json:"actor_type,omitempty"`
	TargetID       string         `json:"target_id,omitempty"`
	TargetType     string         `json:"target_type,omitempty"`
	Namespace      string         `json:"namespace,omitempty"`
	RequestID      string         `json:"request_id,omitempty"`
	Cluster        string         `json:"cluster,omitempty"`
	TraceID        string         `json:"trace_id,omitempty"`
}

// AuditQueryOptions represents options for querying audit logs
type AuditQueryOptions struct {
	Filter         AuditFilter
	OrderBy        string
	OrderDirection string // ASC or DESC
	IncludeDetails bool
}

// RetentionPolicy defines how long to retain audit logs
type RetentionPolicy struct {
	Name           string        `json:"name"`
	Description    string        `json:"description"`
	RetentionPeriod time.Duration `json:"retention_period"`
	EventTypes     []EventType   `json:"event_types,omitempty"`
	Severities     []EventSeverity `json:"severities,omitempty"`
	ComplianceMode bool          `json:"compliance_mode"` // If true, cannot be deleted before retention period
}

// AuditStats represents statistics about audit events
type AuditStats struct {
	TotalEvents    int64             `json:"total_events"`
	EventsByType   map[EventType]int `json:"events_by_type"`
	EventsBySeverity map[EventSeverity]int `json:"events_by_severity"`
	EventsByUser   map[string]int    `json:"events_by_user"`
	EventsByResult map[EventResult]int `json:"events_by_result"`
	TimeRange      TimeRange         `json:"time_range"`
}

// TimeRange represents a time range for queries
type TimeRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// ExportFormat represents the format for exporting audit logs
type ExportFormat string

const (
	ExportFormatJSON ExportFormat = "json"
	ExportFormatCSV  ExportFormat = "csv"
	ExportFormatXML  ExportFormat = "xml"
)

// ExportOptions represents options for exporting audit logs
type ExportOptions struct {
	Format        ExportFormat `json:"format"`
	Filter        AuditFilter  `json:"filter,omitempty"`
	IncludeHashes bool         `json:"include_hashes"`
	Compress      bool         `json:"compress"`
	Encrypt       bool         `json:"encrypt"`
}

// SIEMFormat represents the format for SIEM integration
type SIEMFormat string

const (
	SIEMFormatElasticsearch SIEMFormat = "elasticsearch"
	SIEMFormatSplunk        SIEMFormat = "splunk"
	SIEMFormatCloudWatch    SIEMFormat = "cloudwatch"
	SIEMFormatFluentd       SIEMFormat = "fluentd"
	SIEMFormatSyslog        SIEMFormat = "syslog"
)

// SIEMConfig represents configuration for SIEM integration
type SIEMConfig struct {
	Format    SIEMFormat `json:"format"`
	Endpoint  string     `json:"endpoint"`
	Token     string     `json:"token,omitempty"`
	Index     string     `json:"index,omitempty"`
	Source    string     `json:"source,omitempty"`
	Sourcetype string    `json:"sourcetype,omitempty"`
	BatchSize int        `json:"batch_size"`
	Timeout   time.Duration `json:"timeout"`
}

// VerificationResult represents the result of audit trail verification
type VerificationResult struct {
	Valid         bool       `json:"valid"`
	StartID       string     `json:"start_id"`
	EndID         string     `json:"end_id"`
	FirstEventID  string     `json:"first_event_id"`
	LastEventID   string     `json:"last_event_id"`
	EventCount    int        `json:"event_count"`
	Violations    []string   `json:"violations,omitempty"`
	InvalidCount  int        `json:"invalid_count,omitempty"`
	InvalidIDs    []string   `json:"invalid_ids,omitempty"`
	VerifiedAt    time.Time  `json:"verified_at"`
}

// AuditLogger is the interface for audit logging implementations
type AuditLogger interface {
	Log(ctx context.Context, event *AuditEvent) error
	Query(ctx context.Context, filter *AuditFilter) ([]*AuditEvent, error)
	Verify(ctx context.Context, startID, endID string) (*VerificationResult, error)
	Close() error
}

// AuditRequest represents request information in an audit event
type AuditRequest struct {
	ID        string                 `json:"id,omitempty" db:"id"`
	Method    string                 `json:"method,omitempty" db:"method"`
	Path      string                 `json:"path,omitempty" db:"path"`
	TraceID   string                 `json:"trace_id,omitempty" db:"trace_id"`
	RequestID  string                 `json:"request_id,omitempty" db:"request_id"`
	Headers   map[string]string      `json:"headers,omitempty" db:"headers"`
	UserAgent string                 `json:"user_agent,omitempty" db:"user_agent"`
	Details   map[string]interface{} `json:"details,omitempty" db:"details"`
}

// RequestContext holds request context information
type RequestContext struct {
	Method       string                 `json:"method,omitempty"`
	Path         string                 `json:"path,omitempty"`
	QueryParams  map[string]string      `json:"query_params,omitempty"`
	Headers      map[string]string      `json:"headers,omitempty"`
	UserAgent    string                 `json:"user_agent,omitempty"`
	RemoteAddr   string                 `json:"remote_addr,omitempty"`
	Details      map[string]interface{} `json:"details,omitempty"`
	TraceID      string                 `json:"trace_id,omitempty"`
	SpanID       string                 `json:"span_id,omitempty"`
	RequestID    string                 `json:"request_id,omitempty"`
}

// ChangeSet represents changes made during an audited operation
type ChangeSet struct {
	Before      interface{} `json:"before,omitempty"`
	After       interface{} `json:"after,omitempty"`
	Changes     []Change     `json:"changes,omitempty"`
	Explanation string      `json:"explanation,omitempty"`
	Fields       []string       `json:"fields,omitempty"`
}

// Change represents a single field change
type Change struct {
	Field    string      `json:"field"`
	OldValue interface{} `json:"old_value,omitempty"`
	NewValue interface{} `json:"new_value,omitempty"`
}
