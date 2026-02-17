// Package relay implements world-class agent-based relay for external schedulers
// Key design principles:
// - Agent connects OUTBOUND (no inbound firewall rules on customer clusters)
// - Minimal egress (only metadata flows over wire, scripts cached locally)
// - gRPC streaming (low latency, bidirectional, automatic reconnect)
package relay

import (
	"sync"
	"time"
)

// AgentState represents the health state of an agent
type AgentState string

const (
	AgentStateUnknown       AgentState = "unknown"
	AgentStateHealthy       AgentState = "healthy"
	AgentStateDegraded      AgentState = "degraded"
	AgentStateUnhealthy     AgentState = "unhealthy"
	AgentStateDisconnecting AgentState = "disconnecting"
)

// JobState represents the state of a job
type JobState string

const (
	JobStateUnknown    JobState = "unknown"
	JobStatePending    JobState = "pending"
	JobStateRunning    JobState = "running"
	JobStateCompleting JobState = "completing"
	JobStateCompleted  JobState = "completed"
	JobStateFailed     JobState = "failed"
	JobStateCancelled  JobState = "cancelled"
	JobStateTimeout    JobState = "timeout"
	JobStateNodeFail   JobState = "node_fail"
	JobStatePreempted  JobState = "preempted"
	JobStateSuspended  JobState = "suspended"
)

// LogType represents the type of log output
type LogType string

const (
	LogTypeStdout LogType = "stdout"
	LogTypeStderr LogType = "stderr"
)

// AgentInfo represents a connected agent
type AgentInfo struct {
	AgentID        string
	ClusterID      string
	ClusterName    string
	AgentVersion   string
	State          AgentState
	ConnectedAt    time.Time
	LastHeartbeat  time.Time
	Capabilities   []string
	ClusterInfo    *ClusterInfo
	Metrics        *AgentMetrics
	ActiveJobs     int
	PendingJobs    int

	// Internal (exported for cross-package access within relay)
	Mu         sync.RWMutex
	SendChan   chan *ControlPlaneMessage
	CloseChan  chan struct{}
	Closed     bool
}

// ClusterInfo contains information about a Slurm cluster
type ClusterInfo struct {
	SlurmVersion string
	Partitions   []PartitionInfo
	Nodes        []NodeInfo
	GresTypes    []GresType
}

// PartitionInfo describes a Slurm partition
type PartitionInfo struct {
	Name        string
	TotalNodes  int
	TotalGPUs   int
	State       string // UP, DOWN, DRAIN
	DefaultTime string
	MaxTime     string
}

// NodeInfo describes a Slurm node
type NodeInfo struct {
	Name      string
	State     string
	CPUs      int
	MemoryMB  int64
	Gres      []string // e.g., ["gpu:h100:8"]
	Partition string
}

// GresType describes a generic resource type (GPU)
type GresType struct {
	Name  string // e.g., "gpu"
	Type  string // e.g., "h100"
	Count int    // Total in cluster
}

// AgentMetrics contains performance metrics from an agent
type AgentMetrics struct {
	// Slurm cluster metrics
	TotalNodes     int
	IdleNodes      int
	AllocatedNodes int
	DownNodes      int

	TotalGPUs     int
	IdleGPUs      int
	AllocatedGPUs int

	PendingJobs int
	RunningJobs int

	// Agent performance metrics
	SubmitLatencyP50Ms float64
	SubmitLatencyP99Ms float64
	JobsSubmittedTotal int64
	JobsCompletedTotal int64
	JobsFailedTotal    int64

	// Connection metrics
	MessagesSent     int64
	MessagesReceived int64
	ReconnectCount   int64
}

// ResourceUtilization describes resource usage
type ResourceUtilization struct {
	CPUPercent     float64
	MemoryPercent  float64
	GPUsTotal      int
	GPUsAllocated  int
	NodesTotal     int
	NodesAllocated int
}

// ============================================================================
// AGENT -> CONTROL PLANE MESSAGES
// ============================================================================

// AgentMessage is sent from agent to control plane
type AgentMessage struct {
	AgentID     string
	ClusterID   string
	SequenceNum int64
	TimestampMs int64

	// Payload (one of)
	Heartbeat       *AgentHeartbeat
	JobSubmitResult *JobSubmitResult
	StatusUpdate    *JobStatusUpdate
	CancelResult    *JobCancelResult
	Metrics         *AgentMetrics
	Error           *AgentError
	ClusterInfo     *ClusterInfo
	LogChunk        *JobLogChunk
}

// AgentHeartbeat is sent periodically by the agent
type AgentHeartbeat struct {
	State       AgentState
	ActiveJobs  int
	PendingJobs int
	QueueDepth  int
	Resources   *ResourceUtilization
}

// JobSubmitResult is sent after a job submission attempt
type JobSubmitResult struct {
	RequestID    string
	Success      bool
	SlurmJobID   string
	ErrorMessage string
	ErrorCode    string
}

// JobStatusUpdate is sent when a job's status changes
type JobStatusUpdate struct {
	SlurmJobID      string
	QuantumJobID    string
	State           JobState
	ExitCode        int
	NodeList        string
	NodesAllocated  int
	CPUsAllocated   int
	GPUsAllocated   int
	StartTimeMs     int64
	EndTimeMs       int64
	ProgressPercent int
	Reason          string
}

// JobCancelResult is sent after a job cancellation attempt
type JobCancelResult struct {
	RequestID    string
	SlurmJobID   string
	Success      bool
	ErrorMessage string
}

// AgentError reports an error from the agent
type AgentError struct {
	ErrorCode    string
	ErrorMessage string
	Context      string
	Fatal        bool
}

// JobLogChunk contains a chunk of job log output
type JobLogChunk struct {
	SlurmJobID string
	LogType    LogType
	Data       []byte
	Offset     int64
	EOF        bool
}

// ============================================================================
// CONTROL PLANE -> AGENT MESSAGES
// ============================================================================

// ControlPlaneMessage is sent from control plane to agent
type ControlPlaneMessage struct {
	RequestID   string
	TimestampMs int64

	// Payload (one of)
	SubmitJob    *SubmitJobRequest
	CancelJob    *CancelJobRequest
	GetStatus    *GetStatusRequest
	GetLogs      *GetLogsRequest
	ConfigUpdate *ConfigUpdate
	Ping         *Ping
	Shutdown     *Shutdown
}

// SubmitJobRequest requests the agent to submit a job
type SubmitJobRequest struct {
	QuantumJobID string

	// Script delivery (one of)
	ScriptContent string // Full script (first time)
	ScriptHash    string // Hash for cached script

	// Environment variables
	Environment map[string]string

	// Slurm overrides
	Overrides *SlurmOverrides

	// Metadata
	UserID    string
	Namespace string
	Labels    map[string]string
}

// SlurmOverrides allows overriding Slurm directives
type SlurmOverrides struct {
	Partition   string
	Account     string
	QOS         string
	Reservation string
	Nodes       int
	GPUs        int
	TimeLimit   string
	Constraint  string
	Priority    int
}

// CancelJobRequest requests the agent to cancel a job
type CancelJobRequest struct {
	SlurmJobID   string
	QuantumJobID string
	Reason       string
	Force        bool
}

// GetStatusRequest requests status of jobs
type GetStatusRequest struct {
	SlurmJobIDs      []string
	IncludeCompleted bool
}

// GetLogsRequest requests job logs
type GetLogsRequest struct {
	SlurmJobID string
	LogType    LogType
	Offset     int64
	Limit      int
	Follow     bool
}

// ConfigUpdate contains dynamic configuration updates
type ConfigUpdate struct {
	HeartbeatIntervalSec   int
	StatusPollIntervalSec  int
	MetricsIntervalSec     int
	MaxConcurrentSubmits   int
	AllowedPartitions      []string
	BlockedPartitions      []string
}

// Ping is a keepalive message
type Ping struct {
	TimestampMs int64
}

// Shutdown requests the agent to shut down
type Shutdown struct {
	Reason   string
	Graceful bool
}

// ============================================================================
// REGISTRATION
// ============================================================================

// RegisterAgentRequest is sent to register a new agent
type RegisterAgentRequest struct {
	ClusterID         string
	ClusterName       string
	AgentVersion      string
	ClusterInfo       *ClusterInfo
	RegistrationToken string
	Capabilities      []string
}

// RegisterAgentResponse is returned after registration
type RegisterAgentResponse struct {
	Success       bool
	AgentID       string
	AgentToken    string
	ErrorMessage  string
	InitialConfig *ConfigUpdate
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// Send sends a message to the agent (non-blocking)
func (a *AgentInfo) Send(msg *ControlPlaneMessage) bool {
	a.Mu.RLock()
	defer a.Mu.RUnlock()

	if a.Closed {
		return false
	}

	select {
	case a.SendChan <- msg:
		return true
	default:
		// Channel full, drop message
		return false
	}
}

// Close closes the agent connection
func (a *AgentInfo) Close() {
	a.Mu.Lock()
	defer a.Mu.Unlock()

	if !a.Closed {
		a.Closed = true
		close(a.CloseChan)
	}
}

// IsClosed returns true if the agent connection is closed
func (a *AgentInfo) IsClosed() bool {
	a.Mu.RLock()
	defer a.Mu.RUnlock()
	return a.Closed
}

// UpdateHeartbeat updates the agent's heartbeat info
func (a *AgentInfo) UpdateHeartbeat(hb *AgentHeartbeat) {
	a.Mu.Lock()
	defer a.Mu.Unlock()

	a.LastHeartbeat = time.Now()
	a.State = hb.State
	a.ActiveJobs = hb.ActiveJobs
	a.PendingJobs = hb.PendingJobs
}

// UpdateMetrics updates the agent's metrics
func (a *AgentInfo) UpdateMetrics(m *AgentMetrics) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Metrics = m
}

// NewAgentInfo creates a new AgentInfo
func NewAgentInfo(agentID, clusterID, clusterName, version string) *AgentInfo {
	return &AgentInfo{
		AgentID:       agentID,
		ClusterID:     clusterID,
		ClusterName:   clusterName,
		AgentVersion:  version,
		State:         AgentStateHealthy,
		ConnectedAt:   time.Now(),
		LastHeartbeat: time.Now(),
		SendChan:      make(chan *ControlPlaneMessage, 100),
		CloseChan:     make(chan struct{}),
	}
}
