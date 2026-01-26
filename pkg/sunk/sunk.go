// Package sunk implements SUNK (Slurm on UNKubernetes) - a native Slurm-compatible
// interface for Kubernetes that allows existing HPC workloads to run unchanged.
//
// Architecture:
// - Virtual slurmctld: Accepts sbatch, squeue, scancel commands via REST API
// - Job translator: Converts SLURM jobs to Kubernetes workloads (PyTorchJob, MPIJob, etc.)
// - State synchronizer: Maps K8s job states back to Slurm states
// - Partition mapper: Maps Slurm partitions to Kueue ClusterQueues
// - Accounting bridge: Feeds job data to Slurm accounting (optional)
//
// This enables zero-friction migration: users keep using sbatch, squeue, scancel
// while workloads run on Kubernetes with modern scheduling (Kueue/Volcano).
package sunk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================================
// Core Types
// ============================================================================

// JobState represents Slurm job states
type JobState string

const (
	StatePending    JobState = "PENDING"
	StateRunning    JobState = "RUNNING"
	StateCompleted  JobState = "COMPLETED"
	StateFailed     JobState = "FAILED"
	StateCancelled  JobState = "CANCELLED"
	StateTimeout    JobState = "TIMEOUT"
	StateNodeFail   JobState = "NODE_FAIL"
	StatePreempted  JobState = "PREEMPTED"
	StateSuspended  JobState = "SUSPENDED"
	StateConfiguring JobState = "CONFIGURING"
)

// PendingReason explains why a job is pending
type PendingReason string

const (
	ReasonResources      PendingReason = "Resources"
	ReasonPriority       PendingReason = "Priority"
	ReasonQueueLimit     PendingReason = "QOSMaxJobsPerUserLimit"
	ReasonPartitionLimit PendingReason = "PartitionNodeLimit"
	ReasonDependency     PendingReason = "Dependency"
	ReasonReqNodeNotAvail PendingReason = "ReqNodeNotAvail"
	ReasonAssocGrpCPULimit PendingReason = "AssocGrpCPULimit"
	ReasonAssocGrpGRES    PendingReason = "AssocGrpGRES"
)

// SlurmJob represents a Slurm job with all standard fields
type SlurmJob struct {
	// Identity
	JobID    uint32 `json:"job_id"`
	ArrayJobID uint32 `json:"array_job_id,omitempty"`
	ArrayTaskID uint32 `json:"array_task_id,omitempty"`
	Name     string `json:"name"`
	UserID   uint32 `json:"user_id"`
	UserName string `json:"user_name"`
	GroupID  uint32 `json:"group_id"`
	Account  string `json:"account"`

	// Submission
	Partition   string    `json:"partition"`
	QOS         string    `json:"qos,omitempty"`
	SubmitTime  time.Time `json:"submit_time"`
	StartTime   time.Time `json:"start_time,omitempty"`
	EndTime     time.Time `json:"end_time,omitempty"`
	Deadline    time.Time `json:"deadline,omitempty"`

	// Resources
	NumNodes    int    `json:"num_nodes"`
	NumCPUs     int    `json:"num_cpus"`
	NumTasks    int    `json:"num_tasks"`
	CPUsPerTask int    `json:"cpus_per_task"`
	MemoryMB    int64  `json:"memory_mb"`
	GPUs        int    `json:"gpus"`
	GPUType     string `json:"gpu_type,omitempty"`
	TimeLimit   time.Duration `json:"time_limit"`
	Exclusive   bool   `json:"exclusive"`

	// Execution
	Command     string   `json:"command"`
	WorkDir     string   `json:"work_dir"`
	StdOut      string   `json:"stdout"`
	StdErr      string   `json:"stderr"`
	Environment []string `json:"environment,omitempty"`

	// State
	State        JobState      `json:"state"`
	StateReason  PendingReason `json:"state_reason,omitempty"`
	ExitCode     int           `json:"exit_code,omitempty"`
	DerivedExitCode int        `json:"derived_exit_code,omitempty"`

	// Scheduling
	Priority     uint32 `json:"priority"`
	Nice         int32  `json:"nice"`
	Dependency   string `json:"dependency,omitempty"`
	ReqNodes     string `json:"req_nodes,omitempty"`
	ExcNodes     string `json:"exc_nodes,omitempty"`
	Features     string `json:"features,omitempty"`
	Licenses     string `json:"licenses,omitempty"`
	Reservation  string `json:"reservation,omitempty"`

	// Allocated resources
	AllocNodes   []string `json:"alloc_nodes,omitempty"`
	AllocCPUs    int      `json:"alloc_cpus,omitempty"`
	AllocGPUs    int      `json:"alloc_gpus,omitempty"`

	// Internal
	K8sNamespace string `json:"k8s_namespace,omitempty"`
	K8sJobName   string `json:"k8s_job_name,omitempty"`
	K8sJobKind   string `json:"k8s_job_kind,omitempty"`
}

// SlurmPartition represents a Slurm partition (mapped to Kueue ClusterQueue)
type SlurmPartition struct {
	Name          string   `json:"name"`
	State         string   `json:"state"` // UP, DOWN, DRAIN, INACTIVE
	TotalNodes    int      `json:"total_nodes"`
	TotalCPUs     int      `json:"total_cpus"`
	TotalGPUs     int      `json:"total_gpus"`
	AvailNodes    int      `json:"avail_nodes"`
	MaxTime       time.Duration `json:"max_time"`
	DefaultTime   time.Duration `json:"default_time"`
	MaxNodes      int      `json:"max_nodes"`
	MinNodes      int      `json:"min_nodes"`
	MaxMemPerNode int64    `json:"max_mem_per_node"`
	MaxMemPerCPU  int64    `json:"max_mem_per_cpu"`
	DefMemPerCPU  int64    `json:"def_mem_per_cpu"`
	AllowAccounts []string `json:"allow_accounts,omitempty"`
	DenyAccounts  []string `json:"deny_accounts,omitempty"`
	Priority      int      `json:"priority"`
	Preempt       string   `json:"preempt"` // YES, NO, REQUEUE
	Features      []string `json:"features,omitempty"`
	GPUTypes      []string `json:"gpu_types,omitempty"`

	// K8s mapping
	KueueClusterQueue string `json:"kueue_cluster_queue"`
	KueueLocalQueue   string `json:"kueue_local_queue"`
	K8sNodeSelector   map[string]string `json:"k8s_node_selector,omitempty"`
}

// SlurmNode represents a compute node
type SlurmNode struct {
	Name        string   `json:"name"`
	State       string   `json:"state"` // IDLE, ALLOCATED, MIXED, DOWN, DRAIN
	Partitions  []string `json:"partitions"`
	CPUs        int      `json:"cpus"`
	RealMemory  int64    `json:"real_memory"`
	GPUs        int      `json:"gpus"`
	GPUType     string   `json:"gpu_type,omitempty"`
	AllocCPUs   int      `json:"alloc_cpus"`
	AllocMem    int64    `json:"alloc_mem"`
	AllocGPUs   int      `json:"alloc_gpus"`
	Features    []string `json:"features,omitempty"`
	Weight      int      `json:"weight"`
	Reason      string   `json:"reason,omitempty"`

	// K8s mapping
	K8sNodeName string `json:"k8s_node_name"`
}

// SlurmQOS represents Quality of Service
type SlurmQOS struct {
	Name         string  `json:"name"`
	Priority     int     `json:"priority"`
	GrpTRES      string  `json:"grp_tres,omitempty"` // e.g., "cpu=100,gres/gpu=10"
	MaxTRES      string  `json:"max_tres,omitempty"`
	MaxTRESPerUser string `json:"max_tres_per_user,omitempty"`
	MaxJobsPerUser int    `json:"max_jobs_per_user"`
	MaxWall      time.Duration `json:"max_wall"`
	Preempt      string  `json:"preempt"`
	PreemptMode  string  `json:"preempt_mode"` // cluster, cancel, requeue
	UsageFactor  float64 `json:"usage_factor"`
}

// ============================================================================
// SUNK Controller
// ============================================================================

// SUNKController is the main Slurm-on-Kubernetes controller
type SUNKController struct {
	config *SUNKConfig

	// Job management
	jobs      map[uint32]*SlurmJob
	jobsByK8s map[string]uint32 // k8s_namespace/k8s_name -> job_id
	nextJobID uint32
	jobMu     sync.RWMutex

	// Cluster state
	partitions map[string]*SlurmPartition
	nodes      map[string]*SlurmNode
	qos        map[string]*SlurmQOS
	clusterMu  sync.RWMutex

	// Backend
	k8sClient   K8sJobClient
	kueueClient KueueClient

	// State sync
	syncTicker *time.Ticker
	stopCh     chan struct{}

	// Metrics
	metrics *SUNKMetrics
}

// SUNKConfig configures the SUNK controller
type SUNKConfig struct {
	// Cluster identity
	ClusterName string `json:"cluster_name"`
	Namespace   string `json:"namespace"` // Default K8s namespace

	// Partitions (Slurm partition -> Kueue queue mapping)
	Partitions []SlurmPartition `json:"partitions"`

	// QOS definitions
	QOSList []SlurmQOS `json:"qos_list"`

	// Default values
	DefaultPartition string        `json:"default_partition"`
	DefaultTimeLimit time.Duration `json:"default_time_limit"`
	MaxArraySize     int           `json:"max_array_size"`

	// Sync settings
	SyncInterval time.Duration `json:"sync_interval"`

	// Feature flags
	EnableArrayJobs    bool `json:"enable_array_jobs"`
	EnableDependencies bool `json:"enable_dependencies"`
	EnablePreemption   bool `json:"enable_preemption"`
	EnableAccounting   bool `json:"enable_accounting"`
}

// K8sJobClient interface for Kubernetes job operations
type K8sJobClient interface {
	// Create creates a K8s workload from a Slurm job
	Create(ctx context.Context, job *SlurmJob) (namespace, name, kind string, err error)

	// Delete deletes a K8s workload
	Delete(ctx context.Context, namespace, name, kind string) error

	// GetStatus gets the status of a K8s workload
	GetStatus(ctx context.Context, namespace, name, kind string) (*K8sJobStatus, error)

	// List lists K8s workloads matching labels
	List(ctx context.Context, namespace string, labels map[string]string) ([]*K8sJobStatus, error)
}

// K8sJobStatus represents K8s job status
type K8sJobStatus struct {
	Namespace   string
	Name        string
	Kind        string
	State       string // Running, Succeeded, Failed, Pending
	StartTime   *time.Time
	EndTime     *time.Time
	Replicas    int32
	ReadyReplicas int32
	FailedReplicas int32
	Message     string
	ExitCode    int
	NodeNames   []string
}

// KueueClient interface for Kueue operations
type KueueClient interface {
	// GetClusterQueueStatus gets status of a ClusterQueue
	GetClusterQueueStatus(ctx context.Context, name string) (*KueueQueueStatus, error)

	// GetWorkloadStatus gets status of a Kueue Workload
	GetWorkloadStatus(ctx context.Context, namespace, name string) (*KueueWorkloadStatus, error)
}

// KueueQueueStatus represents Kueue ClusterQueue status
type KueueQueueStatus struct {
	Name              string
	PendingWorkloads  int
	AdmittedWorkloads int
	UsedCPUs          int64
	UsedMemory        int64
	UsedGPUs          int
}

// KueueWorkloadStatus represents Kueue Workload status
type KueueWorkloadStatus struct {
	Namespace string
	Name      string
	Admitted  bool
	Position  int
	Reason    string
}

// SUNKMetrics tracks SUNK operational metrics
type SUNKMetrics struct {
	JobsSubmitted   uint64
	JobsCompleted   uint64
	JobsFailed      uint64
	JobsCancelled   uint64
	JobsRunning     int64
	JobsPending     int64
	AvgWaitTime     time.Duration
	AvgRunTime      time.Duration
}

// NewSUNKController creates a new SUNK controller
func NewSUNKController(config *SUNKConfig, k8sClient K8sJobClient, kueueClient KueueClient) *SUNKController {
	if config == nil {
		config = defaultSUNKConfig()
	}

	ctrl := &SUNKController{
		config:      config,
		jobs:        make(map[uint32]*SlurmJob),
		jobsByK8s:   make(map[string]uint32),
		nextJobID:   1000, // Start at 1000 like many Slurm clusters
		partitions:  make(map[string]*SlurmPartition),
		nodes:       make(map[string]*SlurmNode),
		qos:         make(map[string]*SlurmQOS),
		k8sClient:   k8sClient,
		kueueClient: kueueClient,
		stopCh:      make(chan struct{}),
		metrics:     &SUNKMetrics{},
	}

	// Initialize partitions
	for _, p := range config.Partitions {
		pCopy := p
		ctrl.partitions[p.Name] = &pCopy
	}

	// Initialize QOS
	for _, q := range config.QOSList {
		qCopy := q
		ctrl.qos[q.Name] = &qCopy
	}

	return ctrl
}

func defaultSUNKConfig() *SUNKConfig {
	return &SUNKConfig{
		ClusterName: "quantum",
		Namespace:   "default",
		Partitions: []SlurmPartition{
			{
				Name:              "gpu",
				State:             "UP",
				TotalNodes:        100,
				TotalCPUs:         6400,
				TotalGPUs:         800,
				MaxTime:           7 * 24 * time.Hour,
				DefaultTime:       1 * time.Hour,
				MaxNodes:          64,
				MinNodes:          1,
				Priority:          100,
				Preempt:           "YES",
				GPUTypes:          []string{"h100", "a100", "l4"},
				KueueClusterQueue: "gpu-queue",
				KueueLocalQueue:   "default-gpu",
			},
			{
				Name:              "cpu",
				State:             "UP",
				TotalNodes:        200,
				TotalCPUs:         12800,
				MaxTime:           7 * 24 * time.Hour,
				DefaultTime:       1 * time.Hour,
				MaxNodes:          128,
				MinNodes:          1,
				Priority:          50,
				Preempt:           "NO",
				KueueClusterQueue: "cpu-queue",
				KueueLocalQueue:   "default-cpu",
			},
		},
		QOSList: []SlurmQOS{
			{Name: "normal", Priority: 50, MaxWall: 24 * time.Hour, MaxJobsPerUser: 100},
			{Name: "high", Priority: 100, MaxWall: 7 * 24 * time.Hour, MaxJobsPerUser: 50},
			{Name: "low", Priority: 10, MaxWall: 24 * time.Hour, MaxJobsPerUser: 1000, Preempt: "YES"},
		},
		DefaultPartition: "gpu",
		DefaultTimeLimit: 1 * time.Hour,
		MaxArraySize:     1000,
		SyncInterval:     5 * time.Second,
		EnableArrayJobs:    true,
		EnableDependencies: true,
		EnablePreemption:   true,
		EnableAccounting:   true,
	}
}

// Start begins the controller background sync
func (c *SUNKController) Start() {
	c.syncTicker = time.NewTicker(c.config.SyncInterval)

	go func() {
		for {
			select {
			case <-c.syncTicker.C:
				c.syncJobStates()
			case <-c.stopCh:
				return
			}
		}
	}()
}

// Stop halts the controller
func (c *SUNKController) Stop() {
	close(c.stopCh)
	if c.syncTicker != nil {
		c.syncTicker.Stop()
	}
}

// ============================================================================
// Job Submission (sbatch equivalent)
// ============================================================================

// SubmitJob submits a new job (sbatch)
func (c *SUNKController) SubmitJob(ctx context.Context, req *SubmitRequest) (*SubmitResponse, error) {
	// Validate request
	if err := c.validateSubmitRequest(req); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	// Parse job script if provided
	job, err := c.parseJobScript(req)
	if err != nil {
		return nil, fmt.Errorf("failed to parse job script: %w", err)
	}

	// Apply defaults
	c.applyDefaults(job)

	// Check partition limits
	partition := c.partitions[job.Partition]
	if partition == nil {
		return nil, fmt.Errorf("invalid partition: %s", job.Partition)
	}

	// Check QOS limits
	if job.QOS != "" {
		if _, ok := c.qos[job.QOS]; !ok {
			return nil, fmt.Errorf("invalid QOS: %s", job.QOS)
		}
	}

	// Handle array jobs
	if req.ArraySpec != "" && c.config.EnableArrayJobs {
		return c.submitArrayJob(ctx, job, req.ArraySpec)
	}

	// Assign job ID
	c.jobMu.Lock()
	job.JobID = c.nextJobID
	c.nextJobID++
	job.State = StatePending
	job.SubmitTime = time.Now()
	job.K8sNamespace = c.config.Namespace
	c.jobs[job.JobID] = job
	c.jobMu.Unlock()

	// Create K8s workload
	namespace, name, kind, err := c.k8sClient.Create(ctx, job)
	if err != nil {
		c.jobMu.Lock()
		job.State = StateFailed
		job.StateReason = ""
		c.jobMu.Unlock()
		return nil, fmt.Errorf("failed to create K8s workload: %w", err)
	}

	// Update job with K8s reference
	c.jobMu.Lock()
	job.K8sNamespace = namespace
	job.K8sJobName = name
	job.K8sJobKind = kind
	c.jobsByK8s[fmt.Sprintf("%s/%s", namespace, name)] = job.JobID
	c.jobMu.Unlock()

	atomic.AddUint64(&c.metrics.JobsSubmitted, 1)
	atomic.AddInt64(&c.metrics.JobsPending, 1)

	return &SubmitResponse{
		JobID:   job.JobID,
		Message: fmt.Sprintf("Submitted batch job %d", job.JobID),
	}, nil
}

// submitArrayJob handles array job submission
func (c *SUNKController) submitArrayJob(ctx context.Context, job *SlurmJob, arraySpec string) (*SubmitResponse, error) {
	// Parse array specification (e.g., "0-9", "1,3,5", "0-100%10")
	tasks, throttle, err := parseArraySpec(arraySpec)
	if err != nil {
		return nil, fmt.Errorf("invalid array specification: %w", err)
	}

	if len(tasks) > c.config.MaxArraySize {
		return nil, fmt.Errorf("array size %d exceeds maximum %d", len(tasks), c.config.MaxArraySize)
	}

	c.jobMu.Lock()
	arrayJobID := c.nextJobID
	c.nextJobID++

	var jobIDs []uint32
	for _, taskID := range tasks {
		taskJob := *job
		taskJob.JobID = c.nextJobID
		c.nextJobID++
		taskJob.ArrayJobID = arrayJobID
		taskJob.ArrayTaskID = uint32(taskID)
		taskJob.Name = fmt.Sprintf("%s_%d", job.Name, taskID)
		taskJob.State = StatePending
		taskJob.SubmitTime = time.Now()
		taskJob.K8sNamespace = c.config.Namespace

		c.jobs[taskJob.JobID] = &taskJob
		jobIDs = append(jobIDs, taskJob.JobID)
	}
	c.jobMu.Unlock()

	// Submit tasks (respecting throttle)
	submittedCount := 0
	for _, jobID := range jobIDs {
		if throttle > 0 && submittedCount >= throttle {
			// Remaining jobs stay pending until others complete
			break
		}

		c.jobMu.RLock()
		taskJob := c.jobs[jobID]
		c.jobMu.RUnlock()

		namespace, name, kind, err := c.k8sClient.Create(ctx, taskJob)
		if err != nil {
			continue // Log error but continue with other tasks
		}

		c.jobMu.Lock()
		taskJob.K8sNamespace = namespace
		taskJob.K8sJobName = name
		taskJob.K8sJobKind = kind
		c.jobsByK8s[fmt.Sprintf("%s/%s", namespace, name)] = taskJob.JobID
		c.jobMu.Unlock()

		submittedCount++
	}

	atomic.AddUint64(&c.metrics.JobsSubmitted, uint64(len(jobIDs)))

	return &SubmitResponse{
		JobID:   arrayJobID,
		Message: fmt.Sprintf("Submitted batch job %d with %d array tasks", arrayJobID, len(tasks)),
	}, nil
}

// SubmitRequest represents sbatch request
type SubmitRequest struct {
	Script      string            `json:"script"`      // Job script content
	ScriptPath  string            `json:"script_path"` // Or path to script
	JobName     string            `json:"job_name"`
	Partition   string            `json:"partition"`
	Account     string            `json:"account"`
	QOS         string            `json:"qos"`
	NumNodes    int               `json:"nodes"`
	NumTasks    int               `json:"ntasks"`
	CPUsPerTask int               `json:"cpus_per_task"`
	MemoryMB    int64             `json:"mem"`
	GPUs        int               `json:"gpus"`
	GPUType     string            `json:"gpu_type"`
	TimeLimit   string            `json:"time"` // "HH:MM:SS" or minutes
	Exclusive   bool              `json:"exclusive"`
	Output      string            `json:"output"`
	Error       string            `json:"error"`
	WorkDir     string            `json:"chdir"`
	Dependency  string            `json:"dependency"`
	ArraySpec   string            `json:"array"` // e.g., "0-9", "1,3,5"
	Environment map[string]string `json:"export"`
	Constraint  string            `json:"constraint"` // Node features
}

// SubmitResponse represents sbatch response
type SubmitResponse struct {
	JobID   uint32 `json:"job_id"`
	Message string `json:"message"`
}

func (c *SUNKController) validateSubmitRequest(req *SubmitRequest) error {
	if req.Script == "" && req.ScriptPath == "" {
		return fmt.Errorf("script or script_path required")
	}
	return nil
}

func (c *SUNKController) parseJobScript(req *SubmitRequest) (*SlurmJob, error) {
	job := &SlurmJob{
		Name:        req.JobName,
		Partition:   req.Partition,
		Account:     req.Account,
		QOS:         req.QOS,
		NumNodes:    req.NumNodes,
		NumTasks:    req.NumTasks,
		CPUsPerTask: req.CPUsPerTask,
		MemoryMB:    req.MemoryMB,
		GPUs:        req.GPUs,
		GPUType:     req.GPUType,
		Exclusive:   req.Exclusive,
		StdOut:      req.Output,
		StdErr:      req.Error,
		WorkDir:     req.WorkDir,
		Dependency:  req.Dependency,
		Features:    req.Constraint,
	}

	// Parse time limit
	if req.TimeLimit != "" {
		duration, err := parseTimeLimit(req.TimeLimit)
		if err != nil {
			return nil, fmt.Errorf("invalid time format: %w", err)
		}
		job.TimeLimit = duration
	}

	// Parse environment
	for k, v := range req.Environment {
		job.Environment = append(job.Environment, fmt.Sprintf("%s=%s", k, v))
	}

	// Parse script for SBATCH directives
	script := req.Script
	if script != "" {
		c.parseScriptDirectives(job, script)
		job.Command = script
	}

	return job, nil
}

func (c *SUNKController) parseScriptDirectives(job *SlurmJob, script string) {
	// Parse #SBATCH directives from script
	lines := strings.Split(script, "\n")
	directiveRe := regexp.MustCompile(`^#SBATCH\s+(-[-\w]+)(?:=|\s+)(.+)$`)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		matches := directiveRe.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		flag := matches[1]
		value := strings.TrimSpace(matches[2])

		switch flag {
		case "-J", "--job-name":
			if job.Name == "" {
				job.Name = value
			}
		case "-p", "--partition":
			if job.Partition == "" {
				job.Partition = value
			}
		case "-A", "--account":
			if job.Account == "" {
				job.Account = value
			}
		case "-q", "--qos":
			if job.QOS == "" {
				job.QOS = value
			}
		case "-N", "--nodes":
			if job.NumNodes == 0 {
				job.NumNodes, _ = strconv.Atoi(value)
			}
		case "-n", "--ntasks":
			if job.NumTasks == 0 {
				job.NumTasks, _ = strconv.Atoi(value)
			}
		case "-c", "--cpus-per-task":
			if job.CPUsPerTask == 0 {
				job.CPUsPerTask, _ = strconv.Atoi(value)
			}
		case "--mem":
			if job.MemoryMB == 0 {
				job.MemoryMB = parseMemory(value)
			}
		case "-G", "--gpus":
			if job.GPUs == 0 {
				// Parse "type:count" or just "count"
				gpuType, gpuCount := parseGPUSpec(value)
				job.GPUs = gpuCount
				if job.GPUType == "" {
					job.GPUType = gpuType
				}
			}
		case "--gpus-per-node":
			// Similar parsing
		case "-t", "--time":
			if job.TimeLimit == 0 {
				job.TimeLimit, _ = parseTimeLimit(value)
			}
		case "--exclusive":
			job.Exclusive = true
		case "-o", "--output":
			if job.StdOut == "" {
				job.StdOut = value
			}
		case "-e", "--error":
			if job.StdErr == "" {
				job.StdErr = value
			}
		case "-D", "--chdir":
			if job.WorkDir == "" {
				job.WorkDir = value
			}
		case "-d", "--dependency":
			if job.Dependency == "" {
				job.Dependency = value
			}
		case "-C", "--constraint":
			if job.Features == "" {
				job.Features = value
			}
		}
	}
}

func (c *SUNKController) applyDefaults(job *SlurmJob) {
	if job.Partition == "" {
		job.Partition = c.config.DefaultPartition
	}
	if job.TimeLimit == 0 {
		job.TimeLimit = c.config.DefaultTimeLimit
	}
	if job.NumNodes == 0 {
		job.NumNodes = 1
	}
	if job.NumTasks == 0 {
		job.NumTasks = 1
	}
	if job.CPUsPerTask == 0 {
		job.CPUsPerTask = 1
	}
	if job.Name == "" {
		job.Name = "job"
	}
}

// ============================================================================
// Job Query (squeue equivalent)
// ============================================================================

// QueryJobs queries jobs (squeue)
func (c *SUNKController) QueryJobs(ctx context.Context, filter *JobFilter) ([]*SlurmJob, error) {
	c.jobMu.RLock()
	defer c.jobMu.RUnlock()

	var results []*SlurmJob
	for _, job := range c.jobs {
		if c.matchesFilter(job, filter) {
			results = append(results, job)
		}
	}

	return results, nil
}

// JobFilter for squeue queries
type JobFilter struct {
	JobIDs     []uint32    `json:"job_ids"`
	UserName   string      `json:"user"`
	Account    string      `json:"account"`
	Partition  string      `json:"partition"`
	State      []JobState  `json:"state"`
	Name       string      `json:"name"`
	ArrayJobID *uint32     `json:"array_job_id"`
}

func (c *SUNKController) matchesFilter(job *SlurmJob, filter *JobFilter) bool {
	if filter == nil {
		return true
	}

	// Filter by job IDs
	if len(filter.JobIDs) > 0 {
		found := false
		for _, id := range filter.JobIDs {
			if job.JobID == id {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	// Filter by user
	if filter.UserName != "" && job.UserName != filter.UserName {
		return false
	}

	// Filter by account
	if filter.Account != "" && job.Account != filter.Account {
		return false
	}

	// Filter by partition
	if filter.Partition != "" && job.Partition != filter.Partition {
		return false
	}

	// Filter by state
	if len(filter.State) > 0 {
		found := false
		for _, s := range filter.State {
			if job.State == s {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	// Filter by name
	if filter.Name != "" && !strings.Contains(job.Name, filter.Name) {
		return false
	}

	// Filter by array job ID
	if filter.ArrayJobID != nil && job.ArrayJobID != *filter.ArrayJobID {
		return false
	}

	return true
}

// GetJob gets a specific job by ID
func (c *SUNKController) GetJob(ctx context.Context, jobID uint32) (*SlurmJob, error) {
	c.jobMu.RLock()
	defer c.jobMu.RUnlock()

	job, ok := c.jobs[jobID]
	if !ok {
		return nil, fmt.Errorf("job not found: %d", jobID)
	}
	return job, nil
}

// ============================================================================
// Job Control (scancel, scontrol)
// ============================================================================

// CancelJob cancels a job (scancel)
func (c *SUNKController) CancelJob(ctx context.Context, jobID uint32, signal string) error {
	c.jobMu.Lock()
	job, ok := c.jobs[jobID]
	if !ok {
		c.jobMu.Unlock()
		return fmt.Errorf("job not found: %d", jobID)
	}

	// Check if already terminal
	if isTerminalState(job.State) {
		c.jobMu.Unlock()
		return fmt.Errorf("job %d already in terminal state: %s", jobID, job.State)
	}

	namespace := job.K8sNamespace
	name := job.K8sJobName
	kind := job.K8sJobKind
	c.jobMu.Unlock()

	// Delete K8s workload
	if name != "" {
		if err := c.k8sClient.Delete(ctx, namespace, name, kind); err != nil {
			return fmt.Errorf("failed to cancel K8s workload: %w", err)
		}
	}

	// Update job state
	c.jobMu.Lock()
	job.State = StateCancelled
	job.EndTime = time.Now()
	c.jobMu.Unlock()

	atomic.AddUint64(&c.metrics.JobsCancelled, 1)

	return nil
}

// CancelJobsByFilter cancels multiple jobs matching filter
func (c *SUNKController) CancelJobsByFilter(ctx context.Context, filter *JobFilter) ([]uint32, error) {
	jobs, err := c.QueryJobs(ctx, filter)
	if err != nil {
		return nil, err
	}

	var cancelled []uint32
	for _, job := range jobs {
		if err := c.CancelJob(ctx, job.JobID, "SIGTERM"); err != nil {
			continue // Log error but continue
		}
		cancelled = append(cancelled, job.JobID)
	}

	return cancelled, nil
}

// HoldJob puts a job on hold
func (c *SUNKController) HoldJob(ctx context.Context, jobID uint32) error {
	c.jobMu.Lock()
	defer c.jobMu.Unlock()

	job, ok := c.jobs[jobID]
	if !ok {
		return fmt.Errorf("job not found: %d", jobID)
	}

	if job.State != StatePending {
		return fmt.Errorf("can only hold pending jobs")
	}

	job.State = StateSuspended
	job.StateReason = "JobHeldUser"
	return nil
}

// ReleaseJob releases a held job
func (c *SUNKController) ReleaseJob(ctx context.Context, jobID uint32) error {
	c.jobMu.Lock()
	defer c.jobMu.Unlock()

	job, ok := c.jobs[jobID]
	if !ok {
		return fmt.Errorf("job not found: %d", jobID)
	}

	if job.State != StateSuspended {
		return fmt.Errorf("job not held")
	}

	job.State = StatePending
	job.StateReason = ""
	return nil
}

// RequeueJob requeues a job
func (c *SUNKController) RequeueJob(ctx context.Context, jobID uint32) error {
	c.jobMu.Lock()
	job, ok := c.jobs[jobID]
	if !ok {
		c.jobMu.Unlock()
		return fmt.Errorf("job not found: %d", jobID)
	}

	if !isTerminalState(job.State) {
		c.jobMu.Unlock()
		return fmt.Errorf("can only requeue completed/failed jobs")
	}

	// Reset state
	job.State = StatePending
	job.StateReason = ""
	job.StartTime = time.Time{}
	job.EndTime = time.Time{}
	job.ExitCode = 0
	job.AllocNodes = nil
	c.jobMu.Unlock()

	// Create new K8s workload
	namespace, name, kind, err := c.k8sClient.Create(ctx, job)
	if err != nil {
		return fmt.Errorf("failed to requeue: %w", err)
	}

	c.jobMu.Lock()
	job.K8sNamespace = namespace
	job.K8sJobName = name
	job.K8sJobKind = kind
	c.jobsByK8s[fmt.Sprintf("%s/%s", namespace, name)] = job.JobID
	c.jobMu.Unlock()

	return nil
}

// ============================================================================
// Cluster Info (sinfo, scontrol show partition)
// ============================================================================

// GetPartitions returns partition information
func (c *SUNKController) GetPartitions(ctx context.Context) ([]*SlurmPartition, error) {
	c.clusterMu.RLock()
	defer c.clusterMu.RUnlock()

	var partitions []*SlurmPartition
	for _, p := range c.partitions {
		partitions = append(partitions, p)
	}
	return partitions, nil
}

// GetNodes returns node information
func (c *SUNKController) GetNodes(ctx context.Context, partition string) ([]*SlurmNode, error) {
	c.clusterMu.RLock()
	defer c.clusterMu.RUnlock()

	var nodes []*SlurmNode
	for _, n := range c.nodes {
		if partition != "" {
			found := false
			for _, p := range n.Partitions {
				if p == partition {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		nodes = append(nodes, n)
	}
	return nodes, nil
}

// GetQOS returns QOS definitions
func (c *SUNKController) GetQOS(ctx context.Context) ([]*SlurmQOS, error) {
	c.clusterMu.RLock()
	defer c.clusterMu.RUnlock()

	var qosList []*SlurmQOS
	for _, q := range c.qos {
		qosList = append(qosList, q)
	}
	return qosList, nil
}

// ============================================================================
// State Synchronization
// ============================================================================

func (c *SUNKController) syncJobStates() {
	c.jobMu.RLock()
	jobs := make([]*SlurmJob, 0, len(c.jobs))
	for _, job := range c.jobs {
		if !isTerminalState(job.State) && job.K8sJobName != "" {
			jobs = append(jobs, job)
		}
	}
	c.jobMu.RUnlock()

	ctx := context.Background()

	for _, job := range jobs {
		status, err := c.k8sClient.GetStatus(ctx, job.K8sNamespace, job.K8sJobName, job.K8sJobKind)
		if err != nil {
			continue
		}

		c.updateJobFromK8sStatus(job, status)
	}
}

func (c *SUNKController) updateJobFromK8sStatus(job *SlurmJob, status *K8sJobStatus) {
	c.jobMu.Lock()
	defer c.jobMu.Unlock()

	oldState := job.State

	// Map K8s state to Slurm state
	switch status.State {
	case "Running":
		job.State = StateRunning
		if status.StartTime != nil {
			job.StartTime = *status.StartTime
		}
		job.AllocNodes = status.NodeNames
	case "Succeeded":
		job.State = StateCompleted
		job.ExitCode = 0
		if status.EndTime != nil {
			job.EndTime = *status.EndTime
		}
	case "Failed":
		job.State = StateFailed
		job.ExitCode = status.ExitCode
		if status.EndTime != nil {
			job.EndTime = *status.EndTime
		}
	case "Pending":
		job.State = StatePending
		// Check Kueue for pending reason
		if c.kueueClient != nil {
			wlStatus, err := c.kueueClient.GetWorkloadStatus(ctx, job.K8sNamespace, job.K8sJobName)
			if err == nil && wlStatus != nil {
				job.StateReason = mapKueueReasonToSlurm(wlStatus.Reason)
			}
		}
	}

	// Update metrics on state transition
	if oldState != job.State {
		if oldState == StatePending {
			atomic.AddInt64(&c.metrics.JobsPending, -1)
		}
		if oldState == StateRunning {
			atomic.AddInt64(&c.metrics.JobsRunning, -1)
		}

		if job.State == StateRunning {
			atomic.AddInt64(&c.metrics.JobsRunning, 1)
		}
		if job.State == StateCompleted {
			atomic.AddUint64(&c.metrics.JobsCompleted, 1)
		}
		if job.State == StateFailed {
			atomic.AddUint64(&c.metrics.JobsFailed, 1)
		}
	}
}

var ctx = context.Background()

func mapKueueReasonToSlurm(reason string) PendingReason {
	switch {
	case strings.Contains(reason, "quota"):
		return ReasonAssocGrpCPULimit
	case strings.Contains(reason, "resource"):
		return ReasonResources
	case strings.Contains(reason, "priority"):
		return ReasonPriority
	default:
		return ReasonResources
	}
}

// ============================================================================
// REST API Server
// ============================================================================

// APIServer provides Slurm-compatible REST API
type APIServer struct {
	ctrl   *SUNKController
	server *http.Server
}

// NewAPIServer creates a new API server
func NewAPIServer(ctrl *SUNKController, addr string) *APIServer {
	s := &APIServer{ctrl: ctrl}

	mux := http.NewServeMux()

	// Slurm REST API compatible endpoints
	mux.HandleFunc("/slurm/v0.0.39/job/submit", s.handleSubmit)
	mux.HandleFunc("/slurm/v0.0.39/jobs", s.handleJobs)
	mux.HandleFunc("/slurm/v0.0.39/job/", s.handleJob)
	mux.HandleFunc("/slurm/v0.0.39/partitions", s.handlePartitions)
	mux.HandleFunc("/slurm/v0.0.39/nodes", s.handleNodes)

	// Simplified endpoints
	mux.HandleFunc("/api/v1/submit", s.handleSubmit)
	mux.HandleFunc("/api/v1/jobs", s.handleJobs)
	mux.HandleFunc("/api/v1/cancel", s.handleCancel)

	s.server = &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	return s
}

// Start starts the API server
func (s *APIServer) Start() error {
	return s.server.ListenAndServe()
}

// Stop stops the API server
func (s *APIServer) Stop(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

func (s *APIServer) handleSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SubmitRequest
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	resp, err := s.ctrl.SubmitJob(r.Context(), &req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (s *APIServer) handleJobs(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters into filter
	filter := &JobFilter{}

	if user := r.URL.Query().Get("user"); user != "" {
		filter.UserName = user
	}
	if partition := r.URL.Query().Get("partition"); partition != "" {
		filter.Partition = partition
	}
	if states := r.URL.Query().Get("states"); states != "" {
		for _, s := range strings.Split(states, ",") {
			filter.State = append(filter.State, JobState(strings.ToUpper(s)))
		}
	}

	jobs, err := s.ctrl.QueryJobs(r.Context(), filter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"jobs":  jobs,
		"count": len(jobs),
	})
}

func (s *APIServer) handleJob(w http.ResponseWriter, r *http.Request) {
	// Extract job ID from path
	path := strings.TrimPrefix(r.URL.Path, "/slurm/v0.0.39/job/")
	path = strings.TrimPrefix(path, "/api/v1/job/")
	jobID, err := strconv.ParseUint(path, 10, 32)
	if err != nil {
		http.Error(w, "Invalid job ID", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		job, err := s.ctrl.GetJob(r.Context(), uint32(jobID))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(job)

	case http.MethodDelete:
		if err := s.ctrl.CancelJob(r.Context(), uint32(jobID), "SIGTERM"); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *APIServer) handleCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		JobID  uint32 `json:"job_id"`
		Signal string `json:"signal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := s.ctrl.CancelJob(r.Context(), req.JobID, req.Signal); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *APIServer) handlePartitions(w http.ResponseWriter, r *http.Request) {
	partitions, err := s.ctrl.GetPartitions(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"partitions": partitions,
	})
}

func (s *APIServer) handleNodes(w http.ResponseWriter, r *http.Request) {
	partition := r.URL.Query().Get("partition")
	nodes, err := s.ctrl.GetNodes(r.Context(), partition)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"nodes": nodes,
	})
}

// ============================================================================
// Utility Functions
// ============================================================================

func isTerminalState(state JobState) bool {
	switch state {
	case StateCompleted, StateFailed, StateCancelled, StateTimeout, StateNodeFail:
		return true
	default:
		return false
	}
}

func parseTimeLimit(s string) (time.Duration, error) {
	// Handle formats: "HH:MM:SS", "D-HH:MM:SS", minutes
	s = strings.TrimSpace(s)

	// Try minutes first
	if mins, err := strconv.Atoi(s); err == nil {
		return time.Duration(mins) * time.Minute, nil
	}

	// Parse HH:MM:SS or D-HH:MM:SS
	var days, hours, minutes, seconds int

	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		days, _ = strconv.Atoi(parts[0])
		s = parts[1]
	}

	parts := strings.Split(s, ":")
	switch len(parts) {
	case 3:
		hours, _ = strconv.Atoi(parts[0])
		minutes, _ = strconv.Atoi(parts[1])
		seconds, _ = strconv.Atoi(parts[2])
	case 2:
		hours, _ = strconv.Atoi(parts[0])
		minutes, _ = strconv.Atoi(parts[1])
	case 1:
		minutes, _ = strconv.Atoi(parts[0])
	}

	total := time.Duration(days)*24*time.Hour +
		time.Duration(hours)*time.Hour +
		time.Duration(minutes)*time.Minute +
		time.Duration(seconds)*time.Second

	return total, nil
}

func parseMemory(s string) int64 {
	s = strings.ToUpper(strings.TrimSpace(s))

	multiplier := int64(1)
	if strings.HasSuffix(s, "G") || strings.HasSuffix(s, "GB") {
		multiplier = 1024
		s = strings.TrimSuffix(strings.TrimSuffix(s, "GB"), "G")
	} else if strings.HasSuffix(s, "M") || strings.HasSuffix(s, "MB") {
		multiplier = 1
		s = strings.TrimSuffix(strings.TrimSuffix(s, "MB"), "M")
	} else if strings.HasSuffix(s, "K") || strings.HasSuffix(s, "KB") {
		multiplier = 1
		s = strings.TrimSuffix(strings.TrimSuffix(s, "KB"), "K")
	}

	val, _ := strconv.ParseInt(s, 10, 64)
	return val * multiplier
}

func parseGPUSpec(s string) (gpuType string, count int) {
	// Parse "h100:4", "a100:8", or just "4"
	if strings.Contains(s, ":") {
		parts := strings.SplitN(s, ":", 2)
		gpuType = parts[0]
		count, _ = strconv.Atoi(parts[1])
	} else {
		count, _ = strconv.Atoi(s)
	}
	return
}

func parseArraySpec(spec string) ([]int, int, error) {
	// Parse array specifications like:
	// "0-9" -> [0,1,2,3,4,5,6,7,8,9]
	// "1,3,5,7" -> [1,3,5,7]
	// "0-100%10" -> [0..100] with throttle of 10

	throttle := 0
	if strings.Contains(spec, "%") {
		parts := strings.SplitN(spec, "%", 2)
		spec = parts[0]
		throttle, _ = strconv.Atoi(parts[1])
	}

	var tasks []int

	// Split by comma
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)

		if strings.Contains(part, "-") {
			// Range
			rangeParts := strings.SplitN(part, "-", 2)
			start, _ := strconv.Atoi(rangeParts[0])
			end, _ := strconv.Atoi(rangeParts[1])

			step := 1
			if strings.Contains(rangeParts[1], ":") {
				subParts := strings.SplitN(rangeParts[1], ":", 2)
				end, _ = strconv.Atoi(subParts[0])
				step, _ = strconv.Atoi(subParts[1])
			}

			for i := start; i <= end; i += step {
				tasks = append(tasks, i)
			}
		} else {
			// Single value
			val, _ := strconv.Atoi(part)
			tasks = append(tasks, val)
		}
	}

	return tasks, throttle, nil
}
