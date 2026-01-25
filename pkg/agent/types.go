// Package agent provides cluster agent functionality for multi-cluster orchestration
package agent

import (
	"time"
)

// AgentConfig holds configuration for the cluster agent
type AgentConfig struct {
	// ClusterID is the unique identifier for this cluster
	ClusterID string

	// ClusterName is the human-readable name
	ClusterName string

	// ControlPlaneURL is the URL of the Quantum control plane
	ControlPlaneURL string

	// ControlPlaneToken is the authentication token
	ControlPlaneToken string

	// Namespace is the Kubernetes namespace to watch
	Namespace string

	// HeartbeatInterval is how often to send heartbeats to control plane
	HeartbeatInterval time.Duration

	// MetricsInterval is how often to collect and report metrics
	MetricsInterval time.Duration

	// SyncInterval is how often to sync job states
	SyncInterval time.Duration

	// CloudProvider is the cloud provider (aws, gcp, azure, coreweave)
	CloudProvider string

	// Region is the cloud region
	Region string

	// GPUTypes is the list of available GPU types in this cluster
	GPUTypes []string
}

// DefaultAgentConfig returns default agent configuration
func DefaultAgentConfig() *AgentConfig {
	return &AgentConfig{
		Namespace:         "default",
		HeartbeatInterval: 30 * time.Second,
		MetricsInterval:   60 * time.Second,
		SyncInterval:      10 * time.Second,
	}
}

// ClusterStatus represents the current status of the cluster
type ClusterStatus struct {
	ClusterID       string             `json:"cluster_id"`
	ClusterName     string             `json:"cluster_name"`
	Status          string             `json:"status"` // online, offline, degraded
	CloudProvider   string             `json:"cloud_provider"`
	Region          string             `json:"region"`
	LastHeartbeat   time.Time          `json:"last_heartbeat"`
	GPUCapacity     GPUCapacity        `json:"gpu_capacity"`
	JobStats        JobStats           `json:"job_stats"`
	NodeStats       NodeStats          `json:"node_stats"`
	Labels          map[string]string  `json:"labels,omitempty"`
}

// GPUCapacity represents GPU resources in the cluster
type GPUCapacity struct {
	TotalGPUs     int            `json:"total_gpus"`
	AvailableGPUs int            `json:"available_gpus"`
	AllocatedGPUs int            `json:"allocated_gpus"`
	GPUsByType    map[string]int `json:"gpus_by_type"` // e.g., {"H100": 8, "A100": 16}
}

// JobStats represents job statistics for the cluster
type JobStats struct {
	RunningJobs   int `json:"running_jobs"`
	PendingJobs   int `json:"pending_jobs"`
	CompletedJobs int `json:"completed_jobs"` // In last 24 hours
	FailedJobs    int `json:"failed_jobs"`    // In last 24 hours
}

// NodeStats represents node statistics
type NodeStats struct {
	TotalNodes    int `json:"total_nodes"`
	ReadyNodes    int `json:"ready_nodes"`
	GPUNodes      int `json:"gpu_nodes"`
	CPUUtilization float64 `json:"cpu_utilization"`
	MemoryUtilization float64 `json:"memory_utilization"`
}

// JobAssignment represents a job assigned to this cluster by the control plane
type JobAssignment struct {
	JobID           string            `json:"job_id"`
	JobNumber       int64             `json:"job_number"`
	Script          string            `json:"script"`
	Framework       string            `json:"framework"`
	WorkloadType    string            `json:"workload_type"`
	Namespace       string            `json:"namespace"`
	Priority        int               `json:"priority"`
	Resources       JobResources      `json:"resources"`
	Environment     map[string]string `json:"environment,omitempty"`
	Labels          map[string]string `json:"labels,omitempty"`
	AssignedAt      time.Time         `json:"assigned_at"`
}

// JobResources specifies resource requirements
type JobResources struct {
	Nodes     int    `json:"nodes"`
	GPUs      int    `json:"gpus"`
	GPUType   string `json:"gpu_type,omitempty"`
	CPUs      int    `json:"cpus"`
	MemoryGB  int    `json:"memory_gb"`
	TimeLimit int    `json:"time_limit_seconds,omitempty"`
}

// JobStatusUpdate is sent from agent to control plane
type JobStatusUpdate struct {
	JobID         string    `json:"job_id"`
	ClusterID     string    `json:"cluster_id"`
	Status        string    `json:"status"`
	K8sResourceType string  `json:"k8s_resource_type"`
	K8sResourceName string  `json:"k8s_resource_name"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	ExitCode      *int       `json:"exit_code,omitempty"`
	ErrorMessage  string     `json:"error_message,omitempty"`
	NodeList      []string   `json:"node_list,omitempty"`
}

// LogEntry represents a log line from a job
type LogEntry struct {
	JobID     string    `json:"job_id"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"` // stdout, stderr
	Line      string    `json:"line"`
}

// MetricsReport is sent from agent to control plane
type MetricsReport struct {
	ClusterID   string                `json:"cluster_id"`
	Timestamp   time.Time             `json:"timestamp"`
	GPUMetrics  []GPUMetrics          `json:"gpu_metrics"`
	JobMetrics  map[string]JobMetrics `json:"job_metrics"` // jobID -> metrics
}

// GPUMetrics represents metrics for a single GPU
type GPUMetrics struct {
	NodeName       string  `json:"node_name"`
	GPUUUID        string  `json:"gpu_uuid"`
	GPUIndex       int     `json:"gpu_index"`
	GPUType        string  `json:"gpu_type"`
	Utilization    float64 `json:"utilization"`       // 0-100
	MemoryUsed     int64   `json:"memory_used_bytes"`
	MemoryTotal    int64   `json:"memory_total_bytes"`
	Temperature    int     `json:"temperature_celsius"`
	PowerUsage     int     `json:"power_usage_watts"`
	JobID          string  `json:"job_id,omitempty"` // Job using this GPU
}

// JobMetrics represents resource usage metrics for a job
type JobMetrics struct {
	JobID              string  `json:"job_id"`
	CPUUtilization     float64 `json:"cpu_utilization"`
	MemoryUsedBytes    int64   `json:"memory_used_bytes"`
	GPUUtilization     float64 `json:"gpu_utilization"`
	GPUMemoryUsedBytes int64   `json:"gpu_memory_used_bytes"`
}

// JobProgress represents job training progress
type JobProgress struct {
	Percent        float64 `json:"percent"`
	CurrentEpoch   int     `json:"current_epoch,omitempty"`
	TotalEpochs    int     `json:"total_epochs,omitempty"`
	CurrentStep    int     `json:"current_step,omitempty"`
	TotalSteps     int     `json:"total_steps,omitempty"`
	Loss           float64 `json:"loss,omitempty"`
	GPUUtilization float64 `json:"gpu_utilization,omitempty"`
	MemoryUsage    string  `json:"memory_usage,omitempty"`
}

// QueueStats represents job queue statistics
type QueueStats struct {
	PendingJobs int           `json:"pending_jobs"`
	RunningJobs int           `json:"running_jobs"`
	QueuedJobs  int           `json:"queued_jobs"`
	AvgWaitTime time.Duration `json:"avg_wait_time,omitempty"`
	AvgRunTime  time.Duration `json:"avg_run_time,omitempty"`
}
