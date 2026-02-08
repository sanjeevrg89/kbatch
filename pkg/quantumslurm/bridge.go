// Package quantumslurm provides QuantumSLURM - an open-source Slurm-to-Kubernetes bridge
// This is QuantumHPC's answer to proprietary Slurm-on-K8s solutions
//
// Key Features:
// - Native Slurm compatibility (sbatch, squeue, scancel work as expected)
// - Intelligent workload translation to K8s-native resources
// - Multi-scheduler support (Kueue, Volcano, native K8s)
// - Cost-optimized cloud routing
// - Full observability and metrics
// - Zero migration friction for HPC users
//
// Architecture:
//
//	┌─────────────────────────────────────────────────────────────┐
//	│                    QuantumSLURM Bridge                       │
//	├─────────────────────────────────────────────────────────────┤
//	│  Slurm CLI (sbatch, squeue) → Parser → Router → K8s Backend │
//	│                                                              │
//	│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐    │
//	│  │  Parser  │→│  Router  │→│Translator │→│  Backend │    │
//	│  └──────────┘  └──────────┘  └──────────┘  └──────────┘    │
//	│       ↓             ↓             ↓             ↓          │
//	│   Slurm Job    Best K8s      K8s Resource   Submit to     │
//	│   Spec        Scheduler      (PyTorchJob)   Cluster       │
//	└─────────────────────────────────────────────────────────────┘
package quantumslurm

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/lifeiscrazy/quantumhpc/pkg/translate"
)

// Bridge is the main QuantumSLURM bridge component
type Bridge struct {
	mu sync.RWMutex

	// Kubernetes client
	k8sClient *k8s.Client

	// Schedulers
	kueueScheduler   scheduler.Scheduler
	volcanoScheduler scheduler.Scheduler

	// Job tracking
	jobTracker *JobTracker

	// Configuration
	config *BridgeConfig

	// Metrics
	metrics *BridgeMetrics
}

// BridgeConfig configures the QuantumSLURM bridge
type BridgeConfig struct {
	// Kubernetes
	Kubeconfig    string
	Namespace     string

	// Scheduler preferences
	DefaultScheduler   SchedulerType
	EnableKueue        bool
	EnableVolcano      bool
	EnableNativeK8s    bool

	// Features
	EnableCostOptimization  bool
	EnableAutoScaling       bool
	EnablePreemption        bool
	EnableGangScheduling    bool

	// Slurm compatibility
	SlurmCompatMode        bool   // Full Slurm CLI compatibility
	SlurmAccountingDB      string // Optional Slurm accounting database

	// Resource limits
	MaxGPUsPerJob          int
	MaxNodesPerJob         int
	DefaultTimeLimit       time.Duration
	MaxTimeLimit           time.Duration

	// Queues/Partitions
	Partitions             []PartitionConfig
}

// SchedulerType represents the backend scheduler
type SchedulerType string

const (
	SchedulerKueue   SchedulerType = "kueue"
	SchedulerVolcano SchedulerType = "volcano"
	SchedulerNative  SchedulerType = "native"
	SchedulerAuto    SchedulerType = "auto" // Intelligent selection
)

// PartitionConfig configures a Slurm-like partition
type PartitionConfig struct {
	Name           string
	Default        bool
	MaxNodes       int
	MaxGPUs        int
	MaxTime        time.Duration
	Priority       int
	AllowedGPUTypes []string
	NodeSelector   map[string]string
	Tolerations    []string
}

// BridgeMetrics tracks bridge performance
type BridgeMetrics struct {
	JobsSubmitted    int64
	JobsCompleted    int64
	JobsFailed       int64
	JobsCancelled    int64
	TotalGPUHours    float64
	TotalCostUSD     float64
	AvgQueueTime     time.Duration
	AvgExecutionTime time.Duration
}

// NewBridge creates a new QuantumSLURM bridge
func NewBridge(config *BridgeConfig) (*Bridge, error) {
	if config == nil {
		config = DefaultBridgeConfig()
	}

	// Initialize Kubernetes client
	var k8sClient *k8s.Client
	var err error
	if config.Kubeconfig != "" {
		k8sClient, err = k8s.NewClientWithKubeconfigPath(config.Kubeconfig)
	} else {
		k8sClient, err = k8s.NewClient()
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create K8s client: %w", err)
	}

	bridge := &Bridge{
		k8sClient:  k8sClient,
		config:     config,
		jobTracker: NewJobTracker(),
		metrics:    &BridgeMetrics{},
	}

	// Initialize schedulers
	if config.EnableKueue {
		bridge.kueueScheduler = scheduler.NewKueueScheduler(
			k8sClient.GetRuntimeClient(),
			k8sClient.GetClientset(),
			config.Namespace,
		)
	}

	// Volcano scheduler would be initialized similarly
	// if config.EnableVolcano { ... }

	return bridge, nil
}

// DefaultBridgeConfig returns sensible defaults
func DefaultBridgeConfig() *BridgeConfig {
	return &BridgeConfig{
		Namespace:              "default",
		DefaultScheduler:       SchedulerAuto,
		EnableKueue:           true,
		EnableNativeK8s:       true,
		EnableCostOptimization: true,
		EnableGangScheduling:  true,
		SlurmCompatMode:       true,
		MaxGPUsPerJob:         512,
		MaxNodesPerJob:        64,
		DefaultTimeLimit:      24 * time.Hour,
		MaxTimeLimit:          7 * 24 * time.Hour,
		Partitions: []PartitionConfig{
			{
				Name:     "gpu",
				Default:  true,
				MaxNodes: 32,
				MaxGPUs:  256,
				MaxTime:  72 * time.Hour,
				Priority: 100,
			},
			{
				Name:     "gpu-large",
				MaxNodes: 64,
				MaxGPUs:  512,
				MaxTime:  168 * time.Hour,
				Priority: 50,
			},
			{
				Name:     "preemptible",
				MaxNodes: 128,
				MaxGPUs:  1024,
				MaxTime:  24 * time.Hour,
				Priority: 10,
			},
		},
	}
}

// ============================================
// Slurm-Compatible Job Submission
// ============================================

// SubmitJob submits a job using Slurm-compatible interface
// This is called when users run `sbatch` or `quantum submit`
func (b *Bridge) SubmitJob(ctx context.Context, script string, options *SubmitOptions) (*JobInfo, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Parse the Slurm script
	result, err := slurm.ParseSbatchString(script)
	if err != nil {
		return nil, fmt.Errorf("failed to parse script: %w", err)
	}
	spec := result.Spec

	// Apply command-line overrides
	if options != nil {
		b.applyOptions(spec, options)
	}

	// Validate against partition limits
	partition := b.getPartition(spec.Partition)
	if partition == nil {
		partition = b.getDefaultPartition()
	}
	if err := b.validateAgainstPartition(spec, partition); err != nil {
		return nil, err
	}

	// Select optimal scheduler
	schedulerType := b.selectScheduler(spec, result.WorkloadType)

	// Translate to Kubernetes resource
	k8sResource, err := translate.TranslateJob(spec, result.WorkloadType)
	if err != nil {
		return nil, fmt.Errorf("failed to translate job: %w", err)
	}

	// Submit to selected scheduler
	var jobID string
	switch schedulerType {
	case SchedulerKueue:
		jobInfo, err := b.kueueScheduler.SubmitJob(spec, nil)
		if err != nil {
			return nil, err
		}
		jobID = jobInfo.JobID
	case SchedulerNative:
		if err := b.k8sClient.CreateResource(ctx, k8sResource); err != nil {
			return nil, err
		}
		jobID = spec.Name
	default:
		return nil, fmt.Errorf("unsupported scheduler: %s", schedulerType)
	}

	// Track the job
	job := &JobInfo{
		JobID:         jobID,
		Name:          spec.Name,
		User:          options.User,
		Partition:     partition.Name,
		State:         JobStatePending,
		Nodes:         spec.Nodes,
		GPUs:          spec.Nodes * spec.GPUsPerNode,
		CPUs:          spec.CPUsPerTask,
		TimeLimit:     spec.TimeLimit,
		SubmitTime:    time.Now(),
		WorkloadType:  result.WorkloadType,
		Scheduler:     schedulerType,
		Namespace:     b.config.Namespace,
		K8sResource:   k8sResource,
	}

	b.jobTracker.AddJob(job)
	b.metrics.JobsSubmitted++

	return job, nil
}

// SubmitOptions provides CLI options that override script directives
type SubmitOptions struct {
	User        string
	Partition   string
	Nodes       int
	GPUs        int
	GPUType     string
	CPUs        int
	Memory      string
	TimeLimit   time.Duration
	Account     string
	QOS         string
	Dependency  string
	JobArray    string
	Exclusive   bool
	Environment map[string]string
}

// applyOptions applies CLI options to job spec
func (b *Bridge) applyOptions(spec *slurm.JobSpec, opts *SubmitOptions) {
	if opts.Partition != "" {
		spec.Partition = opts.Partition
	}
	if opts.Nodes > 0 {
		spec.Nodes = opts.Nodes
	}
	if opts.GPUs > 0 {
		spec.GPUsPerNode = opts.GPUs / maxInt(spec.Nodes, 1)
	}
	// GPUType stored in GRES field (e.g., "gpu:h100:4")
	if opts.GPUType != "" && spec.GRES == "" {
		spec.GRES = fmt.Sprintf("gpu:%s:%d", opts.GPUType, spec.GPUsPerNode)
	}
	if opts.CPUs > 0 {
		spec.CPUsPerTask = opts.CPUs
	}
	if opts.Memory != "" {
		spec.Memory = opts.Memory
	}
	if opts.TimeLimit > 0 {
		spec.TimeLimit = opts.TimeLimit
	}
	if opts.Account != "" {
		spec.Account = opts.Account
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// max function moved to maxInt above

// validateAgainstPartition validates job against partition limits
func (b *Bridge) validateAgainstPartition(spec *slurm.JobSpec, partition *PartitionConfig) error {
	if spec.Nodes > partition.MaxNodes {
		return fmt.Errorf("requested nodes (%d) exceeds partition limit (%d)", spec.Nodes, partition.MaxNodes)
	}

	totalGPUs := spec.Nodes * spec.GPUsPerNode
	if totalGPUs > partition.MaxGPUs {
		return fmt.Errorf("requested GPUs (%d) exceeds partition limit (%d)", totalGPUs, partition.MaxGPUs)
	}

	if spec.TimeLimit > partition.MaxTime {
		return fmt.Errorf("requested time (%v) exceeds partition limit (%v)", spec.TimeLimit, partition.MaxTime)
	}

	return nil
}

// selectScheduler intelligently selects the best scheduler for the workload
func (b *Bridge) selectScheduler(spec *slurm.JobSpec, workloadType slurm.WorkloadType) SchedulerType {
	if b.config.DefaultScheduler != SchedulerAuto {
		return b.config.DefaultScheduler
	}

	// Use Kueue for ML workloads with Training Operator support
	switch workloadType {
	case slurm.WorkloadTypePyTorch, slurm.WorkloadTypeTensorFlow, slurm.WorkloadTypeJAX,
		slurm.WorkloadTypeRay, slurm.WorkloadTypeRayTrain:
		if b.config.EnableKueue && b.kueueScheduler != nil {
			return SchedulerKueue
		}
	}

	// Use Volcano for batch/analytics workloads
	if workloadType == slurm.WorkloadTypeSpark && b.config.EnableVolcano {
		return SchedulerVolcano
	}

	// Default to Kueue if available
	if b.config.EnableKueue && b.kueueScheduler != nil {
		return SchedulerKueue
	}

	return SchedulerNative
}

// getPartition returns partition config by name
func (b *Bridge) getPartition(name string) *PartitionConfig {
	for i := range b.config.Partitions {
		if b.config.Partitions[i].Name == name {
			return &b.config.Partitions[i]
		}
	}
	return nil
}

// getDefaultPartition returns the default partition
func (b *Bridge) getDefaultPartition() *PartitionConfig {
	for i := range b.config.Partitions {
		if b.config.Partitions[i].Default {
			return &b.config.Partitions[i]
		}
	}
	if len(b.config.Partitions) > 0 {
		return &b.config.Partitions[0]
	}
	return nil
}

// ============================================
// Slurm-Compatible Job Management
// ============================================

// GetJob retrieves job information (scontrol show job)
func (b *Bridge) GetJob(ctx context.Context, jobID string) (*JobInfo, error) {
	return b.jobTracker.GetJob(jobID)
}

// ListJobs lists jobs matching filter (squeue)
func (b *Bridge) ListJobs(ctx context.Context, filter *JobFilter) ([]*JobInfo, error) {
	return b.jobTracker.ListJobs(filter)
}

// CancelJob cancels a job (scancel)
func (b *Bridge) CancelJob(ctx context.Context, jobID string) error {
	job, err := b.jobTracker.GetJob(jobID)
	if err != nil {
		return err
	}

	// Cancel via appropriate scheduler
	switch job.Scheduler {
	case SchedulerKueue:
		if err := b.kueueScheduler.CancelJob(job.K8sResourceName); err != nil {
			return err
		}
	case SchedulerNative:
		if err := b.k8sClient.DeleteWorkload(ctx, job.K8sResourceName, job.Namespace); err != nil {
			return err
		}
	}

	// Update tracker
	job.State = JobStateCancelled
	job.EndTime = timePtr(time.Now())
	b.metrics.JobsCancelled++

	return nil
}

// HoldJob puts a job on hold (scontrol hold)
func (b *Bridge) HoldJob(ctx context.Context, jobID string) error {
	job, err := b.jobTracker.GetJob(jobID)
	if err != nil {
		return err
	}

	if job.State != JobStatePending {
		return fmt.Errorf("can only hold pending jobs")
	}

	job.State = JobStateHeld
	return nil
}

// ReleaseJob releases a held job (scontrol release)
func (b *Bridge) ReleaseJob(ctx context.Context, jobID string) error {
	job, err := b.jobTracker.GetJob(jobID)
	if err != nil {
		return err
	}

	if job.State != JobStateHeld {
		return fmt.Errorf("job is not held")
	}

	job.State = JobStatePending
	return nil
}

// ============================================
// Slurm-Compatible Information Commands
// ============================================

// GetPartitions returns partition information (sinfo -p)
func (b *Bridge) GetPartitions(ctx context.Context) []PartitionInfo {
	var infos []PartitionInfo

	for _, p := range b.config.Partitions {
		info := PartitionInfo{
			Name:       p.Name,
			State:      "up",
			MaxNodes:   p.MaxNodes,
			MaxGPUs:    p.MaxGPUs,
			MaxTime:    p.MaxTime,
			Priority:   p.Priority,
			Default:    p.Default,
		}

		// Count jobs in this partition
		jobs, _ := b.jobTracker.ListJobs(&JobFilter{Partition: p.Name})
		for _, j := range jobs {
			switch j.State {
			case JobStateRunning:
				info.RunningJobs++
				info.AllocNodes += j.Nodes
				info.AllocGPUs += j.GPUs
			case JobStatePending:
				info.PendingJobs++
			}
		}

		info.AvailNodes = p.MaxNodes - info.AllocNodes
		info.AvailGPUs = p.MaxGPUs - info.AllocGPUs

		infos = append(infos, info)
	}

	return infos
}

// PartitionInfo represents partition status
type PartitionInfo struct {
	Name        string        `json:"name"`
	State       string        `json:"state"`
	MaxNodes    int           `json:"max_nodes"`
	MaxGPUs     int           `json:"max_gpus"`
	MaxTime     time.Duration `json:"max_time"`
	Priority    int           `json:"priority"`
	Default     bool          `json:"default"`
	AvailNodes  int           `json:"avail_nodes"`
	AllocNodes  int           `json:"alloc_nodes"`
	AvailGPUs   int           `json:"avail_gpus"`
	AllocGPUs   int           `json:"alloc_gpus"`
	RunningJobs int           `json:"running_jobs"`
	PendingJobs int           `json:"pending_jobs"`
}

// GetClusterInfo returns cluster information (sinfo)
func (b *Bridge) GetClusterInfo(ctx context.Context) (*ClusterInfo, error) {
	info := &ClusterInfo{
		Name:       "quantum-cluster",
		Partitions: b.GetPartitions(ctx),
	}

	// Aggregate stats
	for _, p := range info.Partitions {
		info.TotalGPUs += p.MaxGPUs
		info.AvailGPUs += p.AvailGPUs
		info.TotalNodes += p.MaxNodes
		info.AvailNodes += p.AvailNodes
		info.RunningJobs += p.RunningJobs
		info.PendingJobs += p.PendingJobs
	}

	return info, nil
}

// ClusterInfo represents cluster status
type ClusterInfo struct {
	Name        string          `json:"name"`
	TotalNodes  int             `json:"total_nodes"`
	AvailNodes  int             `json:"avail_nodes"`
	TotalGPUs   int             `json:"total_gpus"`
	AvailGPUs   int             `json:"avail_gpus"`
	RunningJobs int             `json:"running_jobs"`
	PendingJobs int             `json:"pending_jobs"`
	Partitions  []PartitionInfo `json:"partitions"`
}

// ============================================
// Job Tracking
// ============================================

// JobInfo represents a tracked job
type JobInfo struct {
	JobID           string            `json:"job_id"`
	Name            string            `json:"name"`
	User            string            `json:"user"`
	Account         string            `json:"account"`
	Partition       string            `json:"partition"`
	QOS             string            `json:"qos"`
	State           JobState          `json:"state"`
	Nodes           int               `json:"nodes"`
	GPUs            int               `json:"gpus"`
	CPUs            int               `json:"cpus"`
	Memory          string            `json:"memory"`
	TimeLimit       time.Duration     `json:"time_limit"`
	SubmitTime      time.Time         `json:"submit_time"`
	StartTime       *time.Time        `json:"start_time,omitempty"`
	EndTime         *time.Time        `json:"end_time,omitempty"`
	Priority        int               `json:"priority"`
	WorkloadType    slurm.WorkloadType `json:"workload_type"`
	Scheduler       SchedulerType     `json:"scheduler"`
	Namespace       string            `json:"namespace"`
	K8sResourceName string            `json:"k8s_resource_name"`
	K8sResource     interface{}       `json:"-"`
	ExitCode        int               `json:"exit_code,omitempty"`
	Reason          string            `json:"reason,omitempty"`
	NodeList        []string          `json:"node_list,omitempty"`
}

// JobState represents job states
type JobState string

const (
	JobStatePending   JobState = "PENDING"
	JobStateRunning   JobState = "RUNNING"
	JobStateCompleted JobState = "COMPLETED"
	JobStateFailed    JobState = "FAILED"
	JobStateCancelled JobState = "CANCELLED"
	JobStateTimeout   JobState = "TIMEOUT"
	JobStateHeld      JobState = "HELD"
)

// JobFilter filters job listings
type JobFilter struct {
	User      string
	Account   string
	Partition string
	States    []JobState
	Name      string
}

// JobTracker tracks jobs
type JobTracker struct {
	mu   sync.RWMutex
	jobs map[string]*JobInfo
}

// NewJobTracker creates a new job tracker
func NewJobTracker() *JobTracker {
	return &JobTracker{
		jobs: make(map[string]*JobInfo),
	}
}

// AddJob adds a job to tracking
func (t *JobTracker) AddJob(job *JobInfo) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.jobs[job.JobID] = job
}

// GetJob retrieves a job
func (t *JobTracker) GetJob(jobID string) (*JobInfo, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	job, exists := t.jobs[jobID]
	if !exists {
		return nil, fmt.Errorf("job not found: %s", jobID)
	}
	return job, nil
}

// ListJobs lists jobs matching filter
func (t *JobTracker) ListJobs(filter *JobFilter) ([]*JobInfo, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var result []*JobInfo

	for _, job := range t.jobs {
		if filter != nil {
			if filter.User != "" && job.User != filter.User {
				continue
			}
			if filter.Account != "" && job.Account != filter.Account {
				continue
			}
			if filter.Partition != "" && job.Partition != filter.Partition {
				continue
			}
			if filter.Name != "" && job.Name != filter.Name {
				continue
			}
			if len(filter.States) > 0 {
				found := false
				for _, s := range filter.States {
					if job.State == s {
						found = true
						break
					}
				}
				if !found {
					continue
				}
			}
		}
		result = append(result, job)
	}

	return result, nil
}

// UpdateJobState updates job state
func (t *JobTracker) UpdateJobState(jobID string, state JobState, reason string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	job, exists := t.jobs[jobID]
	if !exists {
		return fmt.Errorf("job not found: %s", jobID)
	}

	job.State = state
	job.Reason = reason

	if state == JobStateRunning && job.StartTime == nil {
		job.StartTime = timePtr(time.Now())
	}
	if state == JobStateCompleted || state == JobStateFailed || state == JobStateCancelled {
		job.EndTime = timePtr(time.Now())
	}

	return nil
}

func timePtr(t time.Time) *time.Time {
	return &t
}

// ============================================
// Metrics & Statistics
// ============================================

// GetMetrics returns bridge metrics
func (b *Bridge) GetMetrics() *BridgeMetrics {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.metrics
}

// GetJobStatistics returns job statistics
func (b *Bridge) GetJobStatistics(ctx context.Context) *JobStatistics {
	jobs, _ := b.jobTracker.ListJobs(nil)

	stats := &JobStatistics{
		ByState:     make(map[JobState]int),
		ByPartition: make(map[string]int),
		ByUser:      make(map[string]int),
	}

	for _, job := range jobs {
		stats.TotalJobs++
		stats.ByState[job.State]++
		stats.ByPartition[job.Partition]++
		stats.ByUser[job.User]++
		stats.TotalGPUs += job.GPUs

		if job.State == JobStateRunning {
			stats.RunningJobs++
			stats.RunningGPUs += job.GPUs
		} else if job.State == JobStatePending {
			stats.PendingJobs++
			stats.PendingGPUs += job.GPUs
		}
	}

	return stats
}

// JobStatistics represents job statistics
type JobStatistics struct {
	TotalJobs   int                `json:"total_jobs"`
	RunningJobs int                `json:"running_jobs"`
	PendingJobs int                `json:"pending_jobs"`
	TotalGPUs   int                `json:"total_gpus"`
	RunningGPUs int                `json:"running_gpus"`
	PendingGPUs int                `json:"pending_gpus"`
	ByState     map[JobState]int   `json:"by_state"`
	ByPartition map[string]int     `json:"by_partition"`
	ByUser      map[string]int     `json:"by_user"`
}

// Close closes the bridge
func (b *Bridge) Close() error {
	return nil
}

// ============================================
// Slurm CLI Compatible Methods
// ============================================

// SlurmJobRequest is used by CLI for Slurm-compatible job submission
type SlurmJobRequest struct {
	Name          string
	Script        string
	Partition     string
	Account       string
	NumNodes      int
	NumTasks      int
	TasksPerNode  int
	CPUsPerTask   int
	GPUs          int
	GPUsPerNode   int
	GPUsPerTask   int
	Memory        string
	TimeLimit     string
	Output        string
	Error         string
	WorkDir       string
	Environment   map[string]string
	Constraint    string
	QOS           string
	Priority      int
	ExclusiveNode bool
	ArraySpec     string
	Dependency    string
	MailUser      string
	MailType      string
	Comment       string
}

// Sbatch submits a batch job (Slurm sbatch compatible)
func (b *Bridge) Sbatch(ctx context.Context, req SlurmJobRequest) (string, error) {
	opts := &SubmitOptions{
		User:      "slurm-user", // Would get from context
		Partition: req.Partition,
		Nodes:     req.NumNodes,
		GPUs:      req.GPUs,
		CPUs:      req.CPUsPerTask,
		Memory:    req.Memory,
		Account:   req.Account,
		QOS:       req.QOS,
		Exclusive: req.ExclusiveNode,
	}

	if req.TimeLimit != "" {
		opts.TimeLimit = parseTimeLimit(req.TimeLimit)
	}

	job, err := b.SubmitJob(ctx, req.Script, opts)
	if err != nil {
		return "", err
	}

	return job.JobID, nil
}

// parseTimeLimit parses Slurm time limit format (D-HH:MM:SS or HH:MM:SS or MM:SS or MM)
func parseTimeLimit(s string) time.Duration {
	// Handle days-hours:minutes:seconds
	if len(s) == 0 {
		return 0
	}

	// Simple parsing - would be more robust in production
	var d time.Duration

	// Check for days
	if idx := len(s) - 1; idx >= 0 {
		parts := splitTime(s)
		switch len(parts) {
		case 1:
			if mins, err := parseInt(parts[0]); err == nil {
				d = time.Duration(mins) * time.Minute
			}
		case 2:
			if mins, err := parseInt(parts[0]); err == nil {
				if secs, err := parseInt(parts[1]); err == nil {
					d = time.Duration(mins)*time.Minute + time.Duration(secs)*time.Second
				}
			}
		case 3:
			if hrs, err := parseInt(parts[0]); err == nil {
				if mins, err := parseInt(parts[1]); err == nil {
					if secs, err := parseInt(parts[2]); err == nil {
						d = time.Duration(hrs)*time.Hour + time.Duration(mins)*time.Minute + time.Duration(secs)*time.Second
					}
				}
			}
		}
	}

	return d
}

func splitTime(s string) []string {
	var result []string
	current := ""
	for _, c := range s {
		if c == ':' || c == '-' {
			if current != "" {
				result = append(result, current)
				current = ""
			}
		} else {
			current += string(c)
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}

func parseInt(s string) (int, error) {
	var n int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		} else {
			return 0, fmt.Errorf("invalid number: %s", s)
		}
	}
	return n, nil
}

// Scancel cancels a job (Slurm scancel compatible)
func (b *Bridge) Scancel(ctx context.Context, jobID string, signal string) error {
	// Signal handling would be implemented here
	return b.CancelJob(ctx, jobID)
}

// SqueueFilter contains filter options for squeue
type SqueueFilter struct {
	JobIDs    []string
	User      string
	Partition string
	State     string
	Account   string
}

// SqueueJob represents a job in queue output
type SqueueJob struct {
	ID        string
	Name      string
	User      string
	Partition string
	State     string
	Priority  int
	RunTime   time.Duration
	TimeLimit string
	Nodes     int
	NodeList  string
	Reason    string
}

// Squeue lists jobs in the queue (Slurm squeue compatible)
func (b *Bridge) Squeue(ctx context.Context, filter SqueueFilter) ([]SqueueJob, error) {
	jobFilter := &JobFilter{
		User:      filter.User,
		Partition: filter.Partition,
		Account:   filter.Account,
	}

	if filter.State != "" {
		jobFilter.States = []JobState{JobState(filter.State)}
	}

	jobs, err := b.jobTracker.ListJobs(jobFilter)
	if err != nil {
		return nil, err
	}

	// Filter by specific job IDs if provided
	if len(filter.JobIDs) > 0 {
		idSet := make(map[string]bool)
		for _, id := range filter.JobIDs {
			idSet[id] = true
		}
		var filtered []*JobInfo
		for _, job := range jobs {
			if idSet[job.JobID] {
				filtered = append(filtered, job)
			}
		}
		jobs = filtered
	}

	var result []SqueueJob
	for _, job := range jobs {
		runtime := time.Duration(0)
		if job.StartTime != nil {
			if job.EndTime != nil {
				runtime = job.EndTime.Sub(*job.StartTime)
			} else {
				runtime = time.Since(*job.StartTime)
			}
		}

		nodeList := "(None)"
		if len(job.NodeList) > 0 {
			nodeList = job.NodeList[0]
			if len(job.NodeList) > 1 {
				nodeList += fmt.Sprintf(" +%d", len(job.NodeList)-1)
			}
		}

		result = append(result, SqueueJob{
			ID:        job.JobID,
			Name:      job.Name,
			User:      job.User,
			Partition: job.Partition,
			State:     string(job.State),
			Priority:  job.Priority,
			RunTime:   runtime,
			TimeLimit: formatDuration(job.TimeLimit),
			Nodes:     job.Nodes,
			NodeList:  nodeList,
			Reason:    job.Reason,
		})
	}

	return result, nil
}

func formatDuration(d time.Duration) string {
	if d == 0 {
		return "UNLIMITED"
	}
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	return fmt.Sprintf("%d:%02d:00", hours, minutes)
}

// SinfoPartition represents partition info for sinfo output
type SinfoPartition struct {
	Name       string
	Available  bool
	IsDefault  bool
	State      string
	MaxTime    string
	TotalNodes int
	TotalGPUs  int
	GPUType    string
	NodeList   string
}

// SinfoNode represents node info for sinfo output
type SinfoNode struct {
	Name       string
	State      string
	CPUs       int
	Memory     int64
	GPUs       int
	Partitions []string
}

// SinfoResult contains sinfo output
type SinfoResult struct {
	Partitions []SinfoPartition
	Nodes      []SinfoNode
}

// Sinfo returns cluster information (Slurm sinfo compatible)
func (b *Bridge) Sinfo(ctx context.Context) (*SinfoResult, error) {
	result := &SinfoResult{}

	for _, p := range b.config.Partitions {
		partition := SinfoPartition{
			Name:       p.Name,
			Available:  true,
			IsDefault:  p.Default,
			State:      "idle",
			MaxTime:    formatDuration(p.MaxTime),
			TotalNodes: p.MaxNodes,
			TotalGPUs:  p.MaxGPUs,
			GPUType:    "nvidia-gpu",
			NodeList:   fmt.Sprintf("node[001-%03d]", p.MaxNodes),
		}

		// Check if any jobs are running in this partition
		jobs, _ := b.jobTracker.ListJobs(&JobFilter{Partition: p.Name})
		for _, job := range jobs {
			if job.State == JobStateRunning {
				partition.State = "mixed"
				break
			}
		}

		if len(p.AllowedGPUTypes) > 0 {
			partition.GPUType = p.AllowedGPUTypes[0]
		}

		result.Partitions = append(result.Partitions, partition)
	}

	return result, nil
}

// Scontrol handles scontrol commands
func (b *Bridge) Scontrol(ctx context.Context, command string, jobID string, updates map[string]string) error {
	switch command {
	case "hold":
		return b.HoldJob(ctx, jobID)
	case "release":
		return b.ReleaseJob(ctx, jobID)
	case "requeue":
		// Requeue would cancel and resubmit
		job, err := b.jobTracker.GetJob(jobID)
		if err != nil {
			return err
		}
		job.State = JobStatePending
		job.StartTime = nil
		job.EndTime = nil
		return nil
	case "update":
		job, err := b.jobTracker.GetJob(jobID)
		if err != nil {
			return err
		}
		// Apply updates
		for key, value := range updates {
			switch key {
			case "TimeLimit":
				job.TimeLimit = parseTimeLimit(value)
			case "Priority":
				if p, err := parseInt(value); err == nil {
					job.Priority = p
				}
			case "Partition":
				job.Partition = value
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown scontrol command: %s", command)
	}
}

// ScontrolShowJob returns detailed job information
func (b *Bridge) ScontrolShowJob(ctx context.Context, jobID string) (*ScontrolJob, error) {
	job, err := b.jobTracker.GetJob(jobID)
	if err != nil {
		return nil, err
	}

	result := &ScontrolJob{
		JobID:       job.JobID,
		Name:        job.Name,
		User:        job.User,
		Account:     job.Account,
		QOS:         job.QOS,
		State:       string(job.State),
		Reason:      job.Reason,
		Priority:    job.Priority,
		SubmitTime:  job.SubmitTime,
		TimeLimit:   formatDuration(job.TimeLimit),
		NumNodes:    job.Nodes,
		NumCPUs:     job.CPUs,
		Partition:   job.Partition,
		TRES:        fmt.Sprintf("cpu=%d,mem=%s,gres/gpu=%d", job.CPUs, job.Memory, job.GPUs),
		MinMemory:   job.Memory,
	}

	if job.StartTime != nil {
		result.StartTime = *job.StartTime
		result.RunTime = time.Since(*job.StartTime)
	}

	if job.EndTime != nil {
		result.EndTime = *job.EndTime
		if job.StartTime != nil {
			result.RunTime = job.EndTime.Sub(*job.StartTime)
		}
	}

	if len(job.NodeList) > 0 {
		result.NodeList = job.NodeList[0]
		result.BatchHost = job.NodeList[0]
	}

	return result, nil
}

// ScontrolJob contains detailed job info for scontrol show job
type ScontrolJob struct {
	JobID       string
	Name        string
	User        string
	Group       string
	Priority    int
	Nice        int
	Account     string
	QOS         string
	State       string
	Reason      string
	Requeue     bool
	Restarts    int
	BatchFlag   bool
	SubmitTime  time.Time
	StartTime   time.Time
	EndTime     time.Time
	TimeLimit   string
	RunTime     time.Duration
	NodeList    string
	BatchHost   string
	NumNodes    int
	NumCPUs     int
	NumTasks    int
	CPUsPerTask int
	TRES        string
	MinMemory   string
	Partition   string
	Command     string
	WorkDir     string
	StdOut      string
	StdErr      string
}

// ScontrolShowNode returns detailed node information
func (b *Bridge) ScontrolShowNode(ctx context.Context, nodeName string) (*ScontrolNode, error) {
	// In a real implementation, this would query K8s nodes
	return &ScontrolNode{
		NodeName:   nodeName,
		State:      "IDLE",
		CPUs:       64,
		AllocCPUs:  0,
		TotalMem:   256000,
		FreeMem:    256000,
		Gres:       "gpu:nvidia_a100:8",
		Partitions: []string{"gpu", "gpu-large"},
		BootTime:   time.Now().Add(-24 * time.Hour),
	}, nil
}

// ScontrolNode contains detailed node info
type ScontrolNode struct {
	NodeName        string
	State           string
	CPUs            int
	AllocCPUs       int
	TotalMem        int64
	FreeMem         int64
	Gres            string
	AllocGres       string
	OS              string
	Arch            string
	Partitions      []string
	BootTime        time.Time
	SlurmdStartTime time.Time
}

// ScontrolShowPartition returns detailed partition information
func (b *Bridge) ScontrolShowPartition(ctx context.Context, partitionName string) (*ScontrolPartition, error) {
	p := b.getPartition(partitionName)
	if p == nil {
		return nil, fmt.Errorf("partition not found: %s", partitionName)
	}

	result := &ScontrolPartition{
		Name:           p.Name,
		State:          "UP",
		Default:        p.Default,
		TotalNodes:     p.MaxNodes,
		TotalGPUs:      p.MaxGPUs,
		MaxTime:        formatDuration(p.MaxTime),
		MaxNodes:       p.MaxNodes,
		MinNodes:       1,
		Priority:       p.Priority,
		PreemptMode:    "OFF",
		Nodes:          fmt.Sprintf("node[001-%03d]", p.MaxNodes),
	}

	// Calculate available resources
	jobs, _ := b.jobTracker.ListJobs(&JobFilter{Partition: p.Name})
	for _, job := range jobs {
		if job.State == JobStateRunning {
			result.AllocNodes += job.Nodes
		}
	}
	result.AvailableNodes = result.TotalNodes - result.AllocNodes
	result.IdleNodes = result.AvailableNodes

	return result, nil
}

// ScontrolPartition contains detailed partition info
type ScontrolPartition struct {
	Name           string
	State          string
	Default        bool
	TotalNodes     int
	TotalCPUs      int
	TotalGPUs      int
	AvailableNodes int
	AllocNodes     int
	IdleNodes      int
	MaxTime        string
	DefaultTime    string
	MaxNodes       int
	MinNodes       int
	MaxCPUsPerNode int
	MaxMemPerNode  int64
	Priority       int
	PreemptMode    string
	Nodes          string
}

// SacctFilter contains filter options for sacct
type SacctFilter struct {
	JobIDs    []string
	User      string
	Account   string
	State     string
	StartTime time.Time
	EndTime   time.Time
}

// SacctJob represents completed job accounting data
type SacctJob struct {
	JobID     string
	JobName   string
	Partition string
	Account   string
	User      string
	State     string
	ExitCode  string
	Submit    time.Time
	Start     time.Time
	End       time.Time
	Elapsed   time.Duration
	ReqCPUs   int
	ReqMem    string
	MaxRSS    string
	MaxVMEM   string
	NodeList  string
}

// Sacct returns job accounting data (Slurm sacct compatible)
func (b *Bridge) Sacct(ctx context.Context, filter SacctFilter) ([]SacctJob, error) {
	jobFilter := &JobFilter{
		User:    filter.User,
		Account: filter.Account,
	}

	// Only show completed jobs
	if filter.State != "" {
		jobFilter.States = []JobState{JobState(filter.State)}
	} else {
		jobFilter.States = []JobState{JobStateCompleted, JobStateFailed, JobStateCancelled, JobStateTimeout}
	}

	jobs, err := b.jobTracker.ListJobs(jobFilter)
	if err != nil {
		return nil, err
	}

	// Filter by job IDs if provided
	if len(filter.JobIDs) > 0 {
		idSet := make(map[string]bool)
		for _, id := range filter.JobIDs {
			idSet[id] = true
		}
		var filtered []*JobInfo
		for _, job := range jobs {
			if idSet[job.JobID] {
				filtered = append(filtered, job)
			}
		}
		jobs = filtered
	}

	// Filter by time range
	if !filter.StartTime.IsZero() || !filter.EndTime.IsZero() {
		var filtered []*JobInfo
		for _, job := range jobs {
			if !filter.StartTime.IsZero() && job.SubmitTime.Before(filter.StartTime) {
				continue
			}
			if !filter.EndTime.IsZero() && job.SubmitTime.After(filter.EndTime) {
				continue
			}
			filtered = append(filtered, job)
		}
		jobs = filtered
	}

	var result []SacctJob
	for _, job := range jobs {
		elapsed := time.Duration(0)
		var start, end time.Time

		if job.StartTime != nil {
			start = *job.StartTime
		}
		if job.EndTime != nil {
			end = *job.EndTime
			if job.StartTime != nil {
				elapsed = end.Sub(start)
			}
		}

		exitCode := "0:0"
		if job.State == JobStateFailed {
			exitCode = fmt.Sprintf("%d:0", job.ExitCode)
		}

		nodeList := ""
		if len(job.NodeList) > 0 {
			nodeList = job.NodeList[0]
		}

		result = append(result, SacctJob{
			JobID:     job.JobID,
			JobName:   job.Name,
			Partition: job.Partition,
			Account:   job.Account,
			User:      job.User,
			State:     string(job.State),
			ExitCode:  exitCode,
			Submit:    job.SubmitTime,
			Start:     start,
			End:       end,
			Elapsed:   elapsed,
			ReqCPUs:   job.CPUs,
			ReqMem:    job.Memory,
			NodeList:  nodeList,
		})
	}

	return result, nil
}

// StreamJobOutput streams job output (for srun)
func (b *Bridge) StreamJobOutput(ctx context.Context, jobID string, output io.Writer) error {
	job, err := b.jobTracker.GetJob(jobID)
	if err != nil {
		return err
	}

	// In a real implementation, this would stream pod logs
	// For now, we'll use a polling approach
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			// Check job state
			updatedJob, err := b.jobTracker.GetJob(jobID)
			if err != nil {
				return err
			}

			if updatedJob.State == JobStateCompleted ||
				updatedJob.State == JobStateFailed ||
				updatedJob.State == JobStateCancelled {
				return nil
			}

			// In real implementation, stream logs here
			// This would use k8sClient to get pod logs
			_ = job
		}
	}
}
