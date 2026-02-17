package events

import (
	"time"
)

// JobSubmittedPayload is the data for job.submitted events
type JobSubmittedPayload struct {
	JobID        string            `json:"job_id"`
	JobName      string            `json:"job_name"`
	User         string            `json:"user"`
	Account      string            `json:"account,omitempty"`
	Cluster      string            `json:"cluster,omitempty"`
	Backend      string            `json:"backend"` // slurm, kueue, volcano, native-k8s
	WorkloadType string            `json:"workload_type"`
	GPUs         int               `json:"gpus"`
	Nodes        int               `json:"nodes"`
	CPUs         int               `json:"cpus"`
	Memory       string            `json:"memory,omitempty"`
	TimeLimit    time.Duration     `json:"time_limit,omitempty"`
	Priority     int               `json:"priority,omitempty"`
	Queue        string            `json:"queue,omitempty"`
	Labels       map[string]string `json:"labels,omitempty"`
	SubmitTime   time.Time         `json:"submit_time"`
}

// JobQueuedPayload is the data for job.queued events
type JobQueuedPayload struct {
	JobID         string    `json:"job_id"`
	Queue         string    `json:"queue"`
	Position      int       `json:"position"`
	EstimatedWait time.Duration `json:"estimated_wait,omitempty"`
	QueuedAt      time.Time `json:"queued_at"`
}

// JobScheduledPayload is the data for job.scheduled events
type JobScheduledPayload struct {
	JobID         string    `json:"job_id"`
	Cluster       string    `json:"cluster"`
	Backend       string    `json:"backend"`
	NodeList      []string  `json:"node_list,omitempty"`
	ScheduledAt   time.Time `json:"scheduled_at"`
	EstimatedStart time.Time `json:"estimated_start,omitempty"`
}

// JobStartedPayload is the data for job.started events
type JobStartedPayload struct {
	JobID       string    `json:"job_id"`
	Cluster     string    `json:"cluster"`
	NodeList    []string  `json:"node_list"`
	WorkerPods  []string  `json:"worker_pods,omitempty"`
	MasterPod   string    `json:"master_pod,omitempty"`
	StartTime   time.Time `json:"start_time"`
	WaitDuration time.Duration `json:"wait_duration"`
}

// JobRunningPayload is the data for job.running events (progress updates)
type JobRunningPayload struct {
	JobID           string    `json:"job_id"`
	Progress        float64   `json:"progress,omitempty"` // 0.0 to 1.0
	CurrentEpoch    int       `json:"current_epoch,omitempty"`
	TotalEpochs     int       `json:"total_epochs,omitempty"`
	CurrentStep     int       `json:"current_step,omitempty"`
	TotalSteps      int       `json:"total_steps,omitempty"`
	Loss            float64   `json:"loss,omitempty"`
	LearningRate    float64   `json:"learning_rate,omitempty"`
	ThroughputSamples float64 `json:"throughput_samples,omitempty"`
	GPUUtilization  float64   `json:"gpu_utilization,omitempty"`
	MemoryUsage     string    `json:"memory_usage,omitempty"`
	UpdateTime      time.Time `json:"update_time"`
}

// JobCompletedPayload is the data for job.completed events
type JobCompletedPayload struct {
	JobID       string        `json:"job_id"`
	ExitCode    int           `json:"exit_code"`
	Duration    time.Duration `json:"duration"`
	StartTime   time.Time     `json:"start_time"`
	EndTime     time.Time     `json:"end_time"`
	NodeHours   float64       `json:"node_hours"`
	GPUHours    float64       `json:"gpu_hours"`
	Cost        float64       `json:"cost,omitempty"`
	OutputPath  string        `json:"output_path,omitempty"`
	CheckpointPath string     `json:"checkpoint_path,omitempty"`
}

// JobFailedPayload is the data for job.failed events
type JobFailedPayload struct {
	JobID        string        `json:"job_id"`
	ExitCode     int           `json:"exit_code"`
	ErrorMessage string        `json:"error_message"`
	ErrorType    string        `json:"error_type"` // oom, timeout, node_failure, user_error, etc.
	FailedNode   string        `json:"failed_node,omitempty"`
	FailedPod    string        `json:"failed_pod,omitempty"`
	Duration     time.Duration `json:"duration"`
	StartTime    time.Time     `json:"start_time"`
	EndTime      time.Time     `json:"end_time"`
	LastCheckpoint string      `json:"last_checkpoint,omitempty"`
	Retryable    bool          `json:"retryable"`
	RetryCount   int           `json:"retry_count"`
}

// JobCancelledPayload is the data for job.cancelled events
type JobCancelledPayload struct {
	JobID        string    `json:"job_id"`
	CancelledBy  string    `json:"cancelled_by"` // user, system, admin
	Reason       string    `json:"reason,omitempty"`
	CancelledAt  time.Time `json:"cancelled_at"`
	WasRunning   bool      `json:"was_running"`
	Duration     time.Duration `json:"duration,omitempty"`
}

// JobPreemptedPayload is the data for job.preempted events
type JobPreemptedPayload struct {
	JobID           string    `json:"job_id"`
	PreemptedBy     string    `json:"preempted_by"` // job ID of preempting job
	PreemptedAt     time.Time `json:"preempted_at"`
	Reason          string    `json:"reason"` // higher_priority, resource_limit, spot_interruption
	LastCheckpoint  string    `json:"last_checkpoint,omitempty"`
	Duration        time.Duration `json:"duration"`
	WillRetry       bool      `json:"will_retry"`
	RetryDelay      time.Duration `json:"retry_delay,omitempty"`
}

// JobCheckpointPayload is the data for job.checkpoint events
type JobCheckpointPayload struct {
	JobID         string    `json:"job_id"`
	CheckpointID  string    `json:"checkpoint_id"`
	CheckpointPath string   `json:"checkpoint_path"`
	Size          int64     `json:"size"`
	Epoch         int       `json:"epoch,omitempty"`
	Step          int       `json:"step,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	Duration      time.Duration `json:"duration"` // Time to create checkpoint
}

// JobRestartedPayload is the data for job.restarted events
type JobRestartedPayload struct {
	JobID           string    `json:"job_id"`
	RestartCount    int       `json:"restart_count"`
	FromCheckpoint  string    `json:"from_checkpoint,omitempty"`
	RestartReason   string    `json:"restart_reason"` // preemption, failure, user_request
	RestartedAt     time.Time `json:"restarted_at"`
	PreviousDuration time.Duration `json:"previous_duration"`
}

// ClusterRegisteredPayload is the data for cluster.registered events
type ClusterRegisteredPayload struct {
	ClusterID     string            `json:"cluster_id"`
	ClusterName   string            `json:"cluster_name"`
	Provider      string            `json:"provider"` // aws, gcp, azure, coreweave, nebius
	Region        string            `json:"region"`
	KubeVersion   string            `json:"kube_version"`
	Backend       string            `json:"backend"` // slurm, kueue, volcano, native-k8s
	GPUTypes      []string          `json:"gpu_types"`
	TotalGPUs     int               `json:"total_gpus"`
	TotalNodes    int               `json:"total_nodes"`
	Labels        map[string]string `json:"labels,omitempty"`
	RegisteredAt  time.Time         `json:"registered_at"`
}

// ClusterCapacityPayload is the data for cluster.capacity events
type ClusterCapacityPayload struct {
	ClusterID       string    `json:"cluster_id"`
	TotalGPUs       int       `json:"total_gpus"`
	AvailableGPUs   int       `json:"available_gpus"`
	TotalNodes      int       `json:"total_nodes"`
	AvailableNodes  int       `json:"available_nodes"`
	PendingJobs     int       `json:"pending_jobs"`
	RunningJobs     int       `json:"running_jobs"`
	QueuedJobs      int       `json:"queued_jobs"`
	GPUUtilization  float64   `json:"gpu_utilization"`  // 0.0 to 1.0
	NodeUtilization float64   `json:"node_utilization"` // 0.0 to 1.0
	UpdatedAt       time.Time `json:"updated_at"`
}

// SchedulingDecisionPayload is the data for scheduling.decision events
type SchedulingDecisionPayload struct {
	JobID            string            `json:"job_id"`
	SelectedCluster  string            `json:"selected_cluster"`
	SelectedBackend  string            `json:"selected_backend"`
	DecisionReason   string            `json:"decision_reason"`
	ScoredClusters   []ClusterScore    `json:"scored_clusters"`
	DecisionTime     time.Duration     `json:"decision_time"`
	Constraints      map[string]string `json:"constraints,omitempty"`
	DecidedAt        time.Time         `json:"decided_at"`
}

// ClusterScore represents a cluster's score during scheduling
type ClusterScore struct {
	ClusterID      string  `json:"cluster_id"`
	Score          float64 `json:"score"`
	AvailableGPUs  int     `json:"available_gpus"`
	EstimatedWait  time.Duration `json:"estimated_wait"`
	EstimatedCost  float64 `json:"estimated_cost"`
	Reason         string  `json:"reason,omitempty"` // Why this score
}

// CostUpdatePayload is the data for cost.update events
type CostUpdatePayload struct {
	JobID        string    `json:"job_id,omitempty"`
	ClusterID    string    `json:"cluster_id,omitempty"`
	Account      string    `json:"account,omitempty"`
	Period       string    `json:"period"` // hour, day, week, month
	GPUHours     float64   `json:"gpu_hours"`
	NodeHours    float64   `json:"node_hours"`
	ComputeCost  float64   `json:"compute_cost"`
	StorageCost  float64   `json:"storage_cost"`
	NetworkCost  float64   `json:"network_cost"`
	TotalCost    float64   `json:"total_cost"`
	Currency     string    `json:"currency"` // USD, EUR, etc.
	UpdatedAt    time.Time `json:"updated_at"`
}

// SpotInterruptionPayload is the data for cost.spot_interruption events
type SpotInterruptionPayload struct {
	ClusterID       string    `json:"cluster_id"`
	NodeID          string    `json:"node_id"`
	InstanceType    string    `json:"instance_type"`
	InterruptionTime time.Time `json:"interruption_time"`
	WarningTime     time.Duration `json:"warning_time"` // How much advance notice
	AffectedJobs    []string  `json:"affected_jobs"`
	Action          string    `json:"action"` // checkpoint, migrate, terminate
}
