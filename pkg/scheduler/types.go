package scheduler

import (
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// JobResources represents resource requirements for a job
type JobResources struct {
	GPUs      int32 `json:"gpus"`
	CPU       int32 `json:"cpu"`
	MemoryMB  int64 `json:"memory_mb"`
	StorageMB int64 `json:"storage_mb,omitempty"`
}

// SchedulingPolicy represents HPC scheduling semantics
type SchedulingPolicy struct {
	// Gang Scheduling (all-or-nothing)
	GangScheduling       bool              `json:"gangScheduling"`
	MinAvailable         int               `json:"minAvailable,omitempty"` // Minimum pods that must be ready

	// Priority & Preemption
	Priority             int32             `json:"priority"` // 0-1000 (higher = more important)
	PreemptionPolicy     PreemptionPolicy  `json:"preemptionPolicy"`
	AllowPreemption      bool              `json:"allowPreemption"` // Can this job preempt others?
	CanBePreempted       bool              `json:"canBePreempted"` // Can this job be preempted?

	// Fair-share & Multi-tenancy
	Account              string            `json:"account"` // Cost center / project
	Partition            string            `json:"partition"` // Queue name
	QOS                  string            `json:"qos"` // Quality of Service tier
	FairShareTarget      float64           `json:"fairShareTarget,omitempty"` // 0.0-1.0

	// Resource Limits
	ResourceQuota        *ResourceQuota    `json:"resourceQuota,omitempty"`

	// Job Dependencies
	DependsOn            []JobDependency   `json:"dependsOn,omitempty"`

	// Advanced Scheduling
	Reservation          *Reservation      `json:"reservation,omitempty"`
	BackfillEligible     bool              `json:"backfillEligible"` // Can be backfilled?
	ExclusiveNodes       bool              `json:"exclusiveNodes"` // Request exclusive node access

	// Time limits
	TimeLimit            time.Duration     `json:"timeLimit,omitempty"`
	BeginTime            time.Time         `json:"beginTime,omitempty"` // Earliest start time
	Deadline             time.Time         `json:"deadline,omitempty"` // Must complete by

	// Retry & Fault Tolerance
	MaxRetries           int               `json:"maxRetries"`
	RestartPolicy        RestartPolicy     `json:"restartPolicy"`
}

// PreemptionPolicy defines how jobs can preempt others
type PreemptionPolicy string

const (
	PreemptionNever          PreemptionPolicy = "Never"          // Cannot preempt
	PreemptionLowerPriority  PreemptionPolicy = "LowerPriority"  // Preempt lower priority only
	PreemptionAny            PreemptionPolicy = "Any"            // Preempt any job
)

// RestartPolicy defines job restart behavior
type RestartPolicy string

const (
	RestartNever         RestartPolicy = "Never"
	RestartOnFailure     RestartPolicy = "OnFailure"
	RestartAlways        RestartPolicy = "Always"
)

// ResourceQuota defines per-account resource limits
type ResourceQuota struct {
	MaxCPU               int     `json:"maxCPU"`           // vCPUs
	MaxMemory            int     `json:"maxMemory"`        // GB
	MaxGPUs              int     `json:"maxGPUs"`
	MaxNodes             int     `json:"maxNodes"`
	MaxRunningJobs       int     `json:"maxRunningJobs"`
	MaxTotalJobs         int     `json:"maxTotalJobs"`
	MaxWallTime          string  `json:"maxWallTime"`      // e.g., "24h"
}

// JobDependency represents a job dependency
type JobDependency struct {
	Type                 DependencyType `json:"type"`
	JobID                string         `json:"jobID"`
	State                string         `json:"state,omitempty"` // Required state (for afterany, afterok, etc.)
}

// DependencyType defines dependency semantics
type DependencyType string

const (
	DependencyAfter      DependencyType = "after"      // After job starts
	DependencyAfterOK    DependencyType = "afterok"    // After job completes successfully
	DependencyAfterNotOK DependencyType = "afternotok" // After job fails
	DependencyAfterAny   DependencyType = "afterany"   // After job completes (any state)
	DependencyExpand     DependencyType = "expand"     // After array job expands
	DependencySingleton  DependencyType = "singleton"  // Only one instance running
)

// Reservation represents an advanced reservation
type Reservation struct {
	Name                 string            `json:"name"`
	StartTime            time.Time         `json:"startTime"`
	EndTime              time.Time         `json:"endTime"`
	Nodes                int               `json:"nodes"`
	NodeList             []string          `json:"nodeList,omitempty"` // Specific nodes
	Features             map[string]string `json:"features,omitempty"` // Required node features
}

// QOSTier represents Quality of Service tiers
type QOSTier struct {
	Name                 string            `json:"name"`
	Priority             int32             `json:"priority"`
	MaxJobsPerUser       int               `json:"maxJobsPerUser"`
	MaxCPUsPerUser       int               `json:"maxCPUsPerUser"`
	MaxGPUsPerUser       int               `json:"maxGPUsPerUser"`
	MaxWallTimePerJob    time.Duration     `json:"maxWallTimePerJob"`
	MaxSubmitJobsPerUser int               `json:"maxSubmitJobsPerUser"`
	PreemptionMode       PreemptionPolicy  `json:"preemptionMode"`
	FairSharePriority    int32             `json:"fairSharePriority"`
}

// Partition represents a Slurm partition (queue)
type Partition struct {
	Name                 string            `json:"name"`
	State                string            `json:"state"` // UP, DOWN, DRAIN
	TotalNodes           int               `json:"totalNodes"`
	TotalCPUs            int               `json:"totalCPUs"`
	TotalGPUs            int               `json:"totalGPUs"`
	TotalMemory          int               `json:"totalMemory"` // GB
	DefaultTime          time.Duration     `json:"defaultTime"`
	MaxTime              time.Duration     `json:"maxTime"`
	MaxNodes             int               `json:"maxNodes"`
	AllowedAccounts      []string          `json:"allowedAccounts,omitempty"`
	AllowedQOS           []string          `json:"allowedQOS,omitempty"`
	DefaultQOS           string            `json:"defaultQOS"`
	Priority             int32             `json:"priority"`
	PreemptMode          PreemptionPolicy  `json:"preemptMode"`
	GraceTime            time.Duration     `json:"graceTime"` // Time before preemption
	OverSubscribe        string            `json:"overSubscribe"` // NO, FORCE, YES
}

// Account represents a cost center / project
type Account struct {
	Name                 string            `json:"name"`
	Description          string            `json:"description"`
	Organization         string            `json:"organization"`
	Partitions           []string          `json:"partitions"` // Allowed partitions
	DefaultQOS           string            `json:"defaultQOS"`
	AllowedQOS           []string          `json:"allowedQOS"`
	FairShare            int32             `json:"fairShare"` // 1-100000 (higher = more share)
	GrpTRES              *ResourceQuota    `json:"grpTRES,omitempty"` // Group resource limits
	MaxTRES              *ResourceQuota    `json:"maxTRES,omitempty"` // Per-job resource limits
	MaxJobs              int               `json:"maxJobs"`
	MaxSubmitJobs        int               `json:"maxSubmitJobs"`
	MaxWallDuration      time.Duration     `json:"maxWallDuration"`
}

// SchedulingDecision represents the scheduler's decision
type SchedulingDecision struct {
	Allowed              bool              `json:"allowed"`
	Reason               string            `json:"reason,omitempty"`
	EstimatedStartTime   time.Time         `json:"estimatedStartTime,omitempty"`
	EstimatedEndTime     time.Time         `json:"estimatedEndTime,omitempty"`
	QueuePosition        int               `json:"queuePosition"`
	BlockingJobs         []string          `json:"blockingJobs,omitempty"`
	ResourcesAvailable   bool              `json:"resourcesAvailable"`
	QuotaRemaining       *ResourceQuota    `json:"quotaRemaining,omitempty"`
	WillPreempt          []string          `json:"willPreempt,omitempty"` // Jobs that will be preempted
	BackfillOpportunity  bool              `json:"backfillOpportunity"` // Can backfill now?
}

// JobState represents the current state of a job
type JobState string

const (
	JobStatePending      JobState = "PENDING"       // Queued, waiting for resources
	JobStateRunning      JobState = "RUNNING"       // Currently executing
	JobStateCompleted    JobState = "COMPLETED"     // Finished successfully
	JobStateFailed       JobState = "FAILED"        // Failed
	JobStateCancelled    JobState = "CANCELLED"     // User cancelled
	JobStatePreempted    JobState = "PREEMPTED"     // Preempted by higher priority job
	JobStateTimeout      JobState = "TIMEOUT"       // Exceeded time limit
	JobStateSuspended    JobState = "SUSPENDED"     // Temporarily paused
	JobStateNodeFail     JobState = "NODE_FAIL"     // Node failure
	JobStateRequeued     JobState = "REQUEUED"      // Requeued after failure
)

// JobInfo represents comprehensive job information
type JobInfo struct {
	JobID                string            `json:"jobID"`
	JobName              string            `json:"jobName"`
	Account              string            `json:"account"`
	Partition            string            `json:"partition"`
	QOS                  string            `json:"qos"`
	User                 string            `json:"user"`

	State                JobState          `json:"state"`
	Reason               string            `json:"reason,omitempty"`

	Priority             int32             `json:"priority"`
	SubmitTime           time.Time         `json:"submitTime"`
	StartTime            time.Time         `json:"startTime,omitempty"`
	EndTime              time.Time         `json:"endTime,omitempty"`
	EligibleTime         time.Time         `json:"eligibleTime,omitempty"`

	TimeLimit            time.Duration     `json:"timeLimit"`
	TimeElapsed          time.Duration     `json:"timeElapsed"`
	TimeRemaining        time.Duration     `json:"timeRemaining"`

	Nodes                int               `json:"nodes"`
	CPUs                 int               `json:"cpus"`
	GPUs                 int               `json:"gpus"`
	Memory               int               `json:"memory"` // GB

	NodeList             []string          `json:"nodeList,omitempty"`
	WorkingDirectory     string            `json:"workingDirectory"`

	Dependencies         []JobDependency   `json:"dependencies,omitempty"`
	ArrayJobID           string            `json:"arrayJobID,omitempty"`
	ArrayTaskID          int               `json:"arrayTaskID,omitempty"`

	ExitCode             int               `json:"exitCode,omitempty"`
	DerivedExitCode      int               `json:"derivedExitCode,omitempty"`

	Requeued             int               `json:"requeued"` // Number of requeue attempts
	PreemptedCount       int               `json:"preemptedCount"`
}

// Scheduler interface for HPC scheduling
type Scheduler interface {
	// Job submission
	SubmitJob(spec *slurm.JobSpec, policy *SchedulingPolicy) (*JobInfo, error)
	CancelJob(jobID string) error
	HoldJob(jobID string) error
	ReleaseJob(jobID string) error
	RequeueJob(jobID string) error

	// Job queries
	GetJob(jobID string) (*JobInfo, error)
	ListJobs(filters JobFilters) ([]*JobInfo, error)
	GetQueuePosition(jobID string) (int, error)
	GetEstimatedStartTime(jobID string) (time.Time, error)

	// Scheduling decisions
	CheckPolicy(spec *slurm.JobSpec, policy *SchedulingPolicy) (*SchedulingDecision, error)
	SimulateSchedule(jobs []*slurm.JobSpec) ([]*SchedulingDecision, error)

	// Resource management
	GetAvailableResources(partition string) (*ResourceQuota, error)
	GetAccountUsage(account string) (*ResourceQuota, error)
	GetPartitionInfo(name string) (*Partition, error)
	ListPartitions() ([]*Partition, error)

	// Fair-share
	GetFairShareUsage(account string) (float64, error) // 0.0-1.0
	UpdateFairShare(account string, share int32) error

	// Reservations
	CreateReservation(res *Reservation) error
	DeleteReservation(name string) error
	ListReservations() ([]*Reservation, error)

	// Priority management
	UpdateJobPriority(jobID string, priority int32) error
	GetPriorityFactors(jobID string) (map[string]float64, error)

	// Preemption
	PreemptJob(jobID string, reason string) error
	GetPreemptionCandidates(priority int32, resources *ResourceQuota) ([]*JobInfo, error)

	// Backfill
	FindBackfillOpportunities(duration time.Duration, resources *ResourceQuota) ([]*JobInfo, error)

	// Multi-tenancy
	CreateAccount(account *Account) error
	UpdateAccount(name string, account *Account) error
	GetAccount(name string) (*Account, error)
	ListAccounts() ([]*Account, error)

	// QOS management
	CreateQOS(qos *QOSTier) error
	UpdateQOS(name string, qos *QOSTier) error
	GetQOS(name string) (*QOSTier, error)
	ListQOS() ([]*QOSTier, error)
}

// JobFilters for querying jobs
type JobFilters struct {
	Account              string            `json:"account,omitempty"`
	Partition            string            `json:"partition,omitempty"`
	QOS                  string            `json:"qos,omitempty"`
	User                 string            `json:"user,omitempty"`
	State                []JobState        `json:"state,omitempty"`
	StartTimeAfter       time.Time         `json:"startTimeAfter,omitempty"`
	StartTimeBefore      time.Time         `json:"startTimeBefore,omitempty"`
	MinPriority          int32             `json:"minPriority,omitempty"`
	MaxPriority          int32             `json:"maxPriority,omitempty"`
}

// DefaultQOSTiers returns standard QOS configuration
func DefaultQOSTiers() []*QOSTier {
	return []*QOSTier{
		{
			Name:                 "low",
			Priority:             100,
			MaxJobsPerUser:       100,
			MaxCPUsPerUser:       500,
			MaxGPUsPerUser:       8,
			MaxWallTimePerJob:    24 * time.Hour,
			MaxSubmitJobsPerUser: 500,
			PreemptionMode:       PreemptionNever,
			FairSharePriority:    100,
		},
		{
			Name:                 "normal",
			Priority:             500,
			MaxJobsPerUser:       50,
			MaxCPUsPerUser:       1000,
			MaxGPUsPerUser:       32,
			MaxWallTimePerJob:    7 * 24 * time.Hour,
			MaxSubmitJobsPerUser: 200,
			PreemptionMode:       PreemptionLowerPriority,
			FairSharePriority:    500,
		},
		{
			Name:                 "high",
			Priority:             800,
			MaxJobsPerUser:       20,
			MaxCPUsPerUser:       2000,
			MaxGPUsPerUser:       64,
			MaxWallTimePerJob:    14 * 24 * time.Hour,
			MaxSubmitJobsPerUser: 100,
			PreemptionMode:       PreemptionLowerPriority,
			FairSharePriority:    800,
		},
		{
			Name:                 "urgent",
			Priority:             1000,
			MaxJobsPerUser:       5,
			MaxCPUsPerUser:       500,
			MaxGPUsPerUser:       32,
			MaxWallTimePerJob:    48 * time.Hour,
			MaxSubmitJobsPerUser: 10,
			PreemptionMode:       PreemptionAny,
			FairSharePriority:    1000,
		},
	}
}

// DefaultPartitions returns standard partition configuration
func DefaultPartitions() []*Partition {
	return []*Partition{
		{
			Name:         "cpu-general",
			State:        "UP",
			DefaultTime:  1 * time.Hour,
			MaxTime:      24 * time.Hour,
			MaxNodes:     100,
			DefaultQOS:   "normal",
			AllowedQOS:   []string{"low", "normal", "high"},
			Priority:     100,
			PreemptMode:  PreemptionLowerPriority,
			GraceTime:    2 * time.Minute,
			OverSubscribe: "NO",
		},
		{
			Name:         "gpu-queue",
			State:        "UP",
			DefaultTime:  4 * time.Hour,
			MaxTime:      7 * 24 * time.Hour,
			MaxNodes:     50,
			DefaultQOS:   "normal",
			AllowedQOS:   []string{"normal", "high", "urgent"},
			Priority:     500,
			PreemptMode:  PreemptionLowerPriority,
			GraceTime:    5 * time.Minute,
			OverSubscribe: "NO",
		},
		{
			Name:         "interactive",
			State:        "UP",
			DefaultTime:  30 * time.Minute,
			MaxTime:      4 * time.Hour,
			MaxNodes:     10,
			DefaultQOS:   "normal",
			AllowedQOS:   []string{"normal", "high"},
			Priority:     900,
			PreemptMode:  PreemptionNever,
			GraceTime:    1 * time.Minute,
			OverSubscribe: "YES",
		},
	}
}
