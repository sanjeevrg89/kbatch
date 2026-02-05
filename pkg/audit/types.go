package audit

import (
	"encoding/json"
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
	Severity    EventSeverity     `json:"severity" db:"severity"`
	Result      EventResult       `json:"result" db:"result"`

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

	// Additional context
	Message     string            `json:"message,omitempty" db:"message"`
	Details     json.RawMessage   `json:"details,omitempty" db:"details"`
	Metadata    map[string]string `json:"metadata,omitempty" db:"metadata"`

	// Security fields
	Signature   string            `json:"signature,omitempty" db:"signature"`
	PrevHash    string            `json:"prev_hash,omitempty" db:"prev_hash"`
	EventHash   string            `json:"event_hash,omitempty" db:"event_hash"`

	// Latency tracking
	Duration    time.Duration     `json:"duration,omitempty" db:"duration"`

	// Cluster information
	ClusterID   string            `json:"cluster_id,omitempty" db:"cluster_id"`
	NodeID      string            `json:"node_id,omitempty" db:"node_id"`
	Namespace   string            `json:"namespace,omitempty" db:"namespace"`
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
