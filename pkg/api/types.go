package api

import (
	"fmt"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// ============================================
// Request Types
// ============================================

// JobSubmitRequest represents a job submission request
type JobSubmitRequest struct {
	// Script content or path
	Script string `json:"script" validate:"required"`

	// Job configuration (optional overrides)
	Name        string `json:"name,omitempty"`
	Namespace   string `json:"namespace,omitempty"` // K8s namespace (defaults to "default")
	Nodes       int    `json:"nodes,omitempty"`
	GPUs        int    `json:"gpus,omitempty"`
	GPUType     string `json:"gpu_type,omitempty"`
	CPUsPerTask int    `json:"cpus_per_task,omitempty"`
	Memory      string `json:"memory,omitempty"`
	TimeLimit   string `json:"time_limit,omitempty"`
	Partition   string `json:"partition,omitempty"`
	Account     string `json:"account,omitempty"`

	// Framework hint (optional, will be auto-detected)
	Framework string `json:"framework,omitempty"`

	// Cloud preferences (optional)
	CloudProvider string `json:"cloud_provider,omitempty"` // aws, azure, gcp
	Region        string `json:"region,omitempty"`
	SpotInstances bool   `json:"spot_instances,omitempty"`
}

// JobListRequest represents filters for listing jobs
type JobListRequest struct {
	User      string   `json:"user,omitempty"`
	Account   string   `json:"account,omitempty"`
	Partition string   `json:"partition,omitempty"`
	States    []string `json:"states,omitempty"`
	Limit     int      `json:"limit,omitempty"`
	Offset    int      `json:"offset,omitempty"`
}

// PricingRequest represents a pricing query
type PricingRequest struct {
	GPUs      int    `json:"gpus,omitempty"`
	GPUType   string `json:"gpu_type,omitempty"`
	Nodes     int    `json:"nodes,omitempty"`
	Region    string `json:"region,omitempty"`
	UseCase   string `json:"use_case,omitempty"` // training, inference, hpc
}

// ============================================
// Response Types
// ============================================

// JobResponse represents a job status response
type JobResponse struct {
	JobID            string              `json:"job_id"`
	JobName          string              `json:"job_name"`
	User             string              `json:"user"`
	Account          string              `json:"account"`
	Partition        string              `json:"partition"`
	QOS              string              `json:"qos"`
	State            string              `json:"state"`
	Reason           string              `json:"reason,omitempty"`
	SubmitTime       time.Time           `json:"submit_time"`
	StartTime        *time.Time          `json:"start_time,omitempty"`
	EndTime          *time.Time          `json:"end_time,omitempty"`
	TimeLimit        string              `json:"time_limit,omitempty"`
	ElapsedTime      string              `json:"elapsed_time,omitempty"`
	Nodes            int                 `json:"nodes"`
	CPUs             int                 `json:"cpus"`
	GPUs             int                 `json:"gpus"`
	Memory           int                 `json:"memory_gb"`
	WorkloadType     string              `json:"workload_type"`
	NodeList         []string            `json:"node_list,omitempty"`
	ExitCode         int                 `json:"exit_code,omitempty"`

	// Cloud information
	CloudProvider    string              `json:"cloud_provider,omitempty"`
	InstanceType     string              `json:"instance_type,omitempty"`
	EstimatedCost    float64             `json:"estimated_cost_usd,omitempty"`

	// Kubernetes details
	Namespace        string              `json:"namespace"`
	WorkloadName     string              `json:"workload_name"`
}

// JobListResponse represents a paginated list of jobs
type JobListResponse struct {
	Jobs       []JobResponse `json:"jobs"`
	Total      int           `json:"total"`
	Offset     int           `json:"offset"`
	Limit      int           `json:"limit"`
	HasMore    bool          `json:"has_more"`
}

// JobSubmitResponse represents a successful job submission
type JobSubmitResponse struct {
	JobID        string    `json:"job_id"`
	JobName      string    `json:"job_name"`
	Status       string    `json:"status"`
	SubmitTime   time.Time `json:"submit_time"`
	Message      string    `json:"message"`

	// Links
	StatusURL    string    `json:"status_url"`
	LogsURL      string    `json:"logs_url"`
	CancelURL    string    `json:"cancel_url"`
}

// JobCancelResponse represents a job cancellation response
type JobCancelResponse struct {
	JobID   string `json:"job_id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// LogEntry represents a single log line
type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"` // stdout, stderr
	Line      string    `json:"line"`
}

// JobLogsResponse represents job logs
type JobLogsResponse struct {
	JobID  string     `json:"job_id"`
	Logs   []LogEntry `json:"logs"`
	Follow bool       `json:"follow"`
}

// ============================================
// Pricing Response Types
// ============================================

// InstancePricing represents pricing for a specific instance type
type InstancePricing struct {
	Provider         string  `json:"provider"`
	InstanceType     string  `json:"instance_type"`
	DisplayName      string  `json:"display_name"`
	GPUType          string  `json:"gpu_type"`
	GPUCount         int     `json:"gpu_count"`
	GPUMemoryGB      int     `json:"gpu_memory_gb"`
	VCPUs            int     `json:"vcpus"`
	MemoryGB         int     `json:"memory_gb"`
	OnDemandPrice    float64 `json:"on_demand_price_usd"`
	SpotPrice        float64 `json:"spot_price_usd,omitempty"`
	SavingsPercent   float64 `json:"savings_percent,omitempty"`
	BestFor          []string `json:"best_for"`
	Region           string  `json:"region,omitempty"`
}

// PricingResponse represents pricing comparison across clouds
type PricingResponse struct {
	Query       PricingRequest    `json:"query"`
	Instances   []InstancePricing `json:"instances"`
	Cheapest    *InstancePricing  `json:"cheapest,omitempty"`
	Recommended *InstancePricing  `json:"recommended,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
}

// ============================================
// Error Response Types
// ============================================

// ErrorResponse represents an RFC 7807 problem details response
type ErrorResponse struct {
	Type     string            `json:"type"`
	Title    string            `json:"title"`
	Status   int               `json:"status"`
	Detail   string            `json:"detail,omitempty"`
	Instance string            `json:"instance,omitempty"`
	Errors   map[string]string `json:"errors,omitempty"`
}

// ============================================
// Health & Metrics Types
// ============================================

// HealthResponse represents the health check response
type HealthResponse struct {
	Status    string            `json:"status"` // ok, degraded, error
	Version   string            `json:"version"`
	Timestamp time.Time         `json:"timestamp"`
	Checks    map[string]string `json:"checks,omitempty"`
}

// ============================================
// Helper Functions
// ============================================

// NewJobResponse converts a JobRecord to JobResponse
func NewJobResponse(job *JobRecord) *JobResponse {
	resp := &JobResponse{
		JobID:         job.JobID,
		JobName:       job.JobName,
		User:          job.User,
		Account:       job.Account,
		Partition:     job.Partition,
		QOS:           job.QOS,
		State:         string(job.State),
		Reason:        job.Reason,
		SubmitTime:    job.SubmitTime,
		Nodes:         job.Nodes,
		CPUs:          job.CPUs,
		GPUs:          job.GPUs,
		Memory:        job.Memory,
		WorkloadType:  job.WorkloadType.String(),
		NodeList:      job.NodeList,
		ExitCode:      job.ExitCode,
		Namespace:     job.Namespace,
		WorkloadName:  job.WorkloadName,
	}

	if !job.StartTime.IsZero() {
		resp.StartTime = &job.StartTime
	}
	if !job.EndTime.IsZero() {
		resp.EndTime = &job.EndTime
	}
	if job.TimeLimit > 0 {
		resp.TimeLimit = job.TimeLimit.String()
	}

	// Calculate elapsed time
	resp.ElapsedTime = calculateElapsedTime(job)

	return resp
}

// calculateElapsedTime formats elapsed time as HH:MM:SS or D-HH:MM:SS
func calculateElapsedTime(job *JobRecord) string {
	var elapsed time.Duration

	switch job.State {
	case scheduler.JobStatePending:
		return "0:00"
	case scheduler.JobStateRunning:
		if !job.StartTime.IsZero() {
			elapsed = time.Since(job.StartTime)
		}
	default:
		// Terminal state
		if !job.StartTime.IsZero() && !job.EndTime.IsZero() {
			elapsed = job.EndTime.Sub(job.StartTime)
		}
	}

	if elapsed == 0 {
		return "0:00"
	}

	hours := int(elapsed.Hours())
	minutes := int(elapsed.Minutes()) % 60
	seconds := int(elapsed.Seconds()) % 60

	if hours >= 24 {
		days := hours / 24
		hours = hours % 24
		return fmt.Sprintf("%dd%dh%dm", days, hours, minutes)
	}

	return fmt.Sprintf("%dh%dm%ds", hours, minutes, seconds)
}

// JobRecord is imported from jobs package for type conversion
// This is a temporary struct to avoid circular dependencies
type JobRecord struct {
	JobID         string
	JobName       string
	User          string
	Account       string
	Partition     string
	QOS           string
	State         scheduler.JobState
	Reason        string
	SubmitTime    time.Time
	StartTime     time.Time
	EndTime       time.Time
	TimeLimit     time.Duration
	Nodes         int
	CPUs          int
	GPUs          int
	Memory        int
	WorkloadType  slurm.WorkloadType
	NodeList      []string
	ExitCode      int
	Namespace     string
	WorkloadName  string
}
