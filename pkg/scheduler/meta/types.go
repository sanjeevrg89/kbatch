// Package meta provides a unified meta-scheduler that orchestrates across
// multiple backend schedulers (Kueue, Volcano, Armada, Slurm, Yunikorn)
//
// The insight: Different workloads need different schedulers
// - Large-scale training → Slurm or Volcano (gang scheduling, topology)
// - Inference → Kueue or Yunikorn (autoscaling, fast scheduling)
// - Batch ETL → Armada (multi-cluster, fair share)
//
// The meta-scheduler analyzes workload characteristics and routes to
// the optimal backend scheduler.
package meta

import (
	"context"
	"time"
)

// SchedulerBackend represents a backend scheduler
type SchedulerBackend string

const (
	// Kubernetes-native schedulers (batch/HPC style)
	BackendKueue    SchedulerBackend = "kueue"    // Best for: batch training, queued workloads
	BackendVolcano  SchedulerBackend = "volcano"  // Best for: gang scheduling, topology
	BackendArmada   SchedulerBackend = "armada"   // Best for: multi-cluster, large batch
	BackendYunikorn SchedulerBackend = "yunikorn" // Best for: hierarchical queues

	// Native Kubernetes (for inference)
	BackendNativeK8s SchedulerBackend = "native-k8s" // Best for: inference (Deployment+HPA+Karpenter+MIG+DRA)

	// HPC schedulers (for hybrid deployments)
	BackendSlurm     SchedulerBackend = "slurm"        // Best for: large training, HPC
	BackendPBS       SchedulerBackend = "pbs"          // Best for: traditional HPC
	BackendKubeSluRM SchedulerBackend = "kubeslurmctld" // Slurm on K8s (SUNK/Slinky)
)

// WorkloadClass categorizes workloads for scheduling decisions
type WorkloadClass string

const (
	// Training workloads
	ClassLargeTraining  WorkloadClass = "large-training"  // 100+ GPUs, days/weeks
	ClassMediumTraining WorkloadClass = "medium-training" // 8-100 GPUs, hours/days
	ClassSmallTraining  WorkloadClass = "small-training"  // 1-8 GPUs, hours

	// Inference workloads
	ClassRealtimeInference WorkloadClass = "realtime-inference" // Low latency critical
	ClassBatchInference    WorkloadClass = "batch-inference"    // Throughput optimized
	ClassStreamInference   WorkloadClass = "stream-inference"   // Continuous processing

	// Data processing
	ClassETL      WorkloadClass = "etl"      // Extract-transform-load
	ClassAnalytic WorkloadClass = "analytic" // Interactive analytics

	// Generic
	ClassGenericBatch WorkloadClass = "generic-batch"
)

// WorkloadCharacteristics describes workload properties for scheduling
type WorkloadCharacteristics struct {
	// Resource requirements
	GPUCount        int
	GPUType         string // h100, a100, l4, etc.
	CPUCores        int
	MemoryGB        int
	NodeCount       int

	// Topology requirements
	RequiresGangScheduling   bool
	RequiresTopologyAware    bool
	NVLinkRequired           bool
	InfiniBandRequired       bool
	SameRackPreferred        bool

	// Timing characteristics
	EstimatedDuration  time.Duration
	Deadline           *time.Time
	Preemptible        bool
	CheckpointInterval time.Duration

	// Workload class
	Class             WorkloadClass
	Framework         string // pytorch, tensorflow, ray, spark, vllm, etc.

	// Priority and fairness
	Priority          int
	UserID            string
	ProjectID         string
	QueueName         string

	// Multi-cluster preferences
	PreferredClusters []string
	ExcludedClusters  []string
	CostSensitive     bool
}

// SchedulingDecision represents the meta-scheduler's routing decision
type SchedulingDecision struct {
	Backend         SchedulerBackend
	Cluster         string
	Queue           string
	Priority        int
	Reason          string

	// Backend-specific configuration
	BackendConfig   map[string]interface{}

	// Estimated metrics
	EstimatedWaitTime    time.Duration
	EstimatedCost        float64
	TopologyPlacement    string
}

// BackendCapabilities describes what a backend scheduler can do
type BackendCapabilities struct {
	Backend SchedulerBackend

	// Scheduling features (batch/HPC)
	SupportsGangScheduling bool
	SupportsTopologyAware  bool
	SupportsPreemption     bool
	SupportsCheckpointing  bool
	SupportsFairShare      bool
	SupportsBackfill       bool
	SupportsMultiCluster   bool

	// Inference-specific features (native K8s)
	SupportsDRA         bool // Dynamic Resource Allocation (K8s 1.30+)
	SupportsMIG         bool // NVIDIA Multi-Instance GPU
	SupportsTimeSlicing bool // GPU time-slicing
	SupportsKarpenter   bool // Karpenter node autoscaling

	// Scale limits
	MaxNodesPerJob       int
	MaxGPUsPerJob        int
	SchedulingLatencyP99 time.Duration

	// Best for
	OptimalWorkloadClasses []WorkloadClass
}

// BackendHealth represents the health of a backend scheduler
type BackendHealth struct {
	Backend        SchedulerBackend
	Cluster        string
	Healthy        bool
	QueueDepth     int
	AvailableGPUs  int
	PendingJobs    int
	LastHeartbeat  time.Time
}

// MetaSchedulerConfig configures the meta-scheduler
type MetaSchedulerConfig struct {
	// Enabled backends
	EnabledBackends []SchedulerBackend

	// Default routing rules
	DefaultTrainingBackend  SchedulerBackend
	DefaultInferenceBackend SchedulerBackend

	// Thresholds for routing decisions
	LargeTrainingGPUThreshold int // GPUs >= this → large training
	TopologyAwareThreshold    int // GPUs >= this → require topology awareness

	// Cost optimization
	EnableCostOptimization bool
	SpotInstancePreferred  bool

	// Multi-cluster
	Clusters []ClusterConfig
}

// ClusterConfig describes a cluster available for scheduling
type ClusterConfig struct {
	Name            string
	Provider        string // coreweave, aws, gcp, azure
	Region          string
	Backends        []SchedulerBackend
	GPUTypes        []string
	TotalGPUs       int
	CostPerGPUHour  float64
	SupportsSpot    bool
	Priority        int // Higher = preferred
}

// MetaScheduler is the unified scheduling interface
type MetaScheduler interface {
	// Analyze workload and determine optimal backend
	ClassifyWorkload(ctx context.Context, workload *WorkloadCharacteristics) (*SchedulingDecision, error)

	// Submit to the selected backend
	Submit(ctx context.Context, workload interface{}, decision *SchedulingDecision) (string, error)

	// Get status from any backend
	GetStatus(ctx context.Context, jobID string) (*JobStatus, error)

	// Cancel on any backend
	Cancel(ctx context.Context, jobID string) error

	// List jobs across all backends
	ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error)

	// Get backend health
	GetBackendHealth(ctx context.Context, backend SchedulerBackend) ([]*BackendHealth, error)

	// Register a new backend
	RegisterBackend(ctx context.Context, backend SchedulerBackend, config interface{}) error
}

// JobStatus represents status across any backend
type JobStatus struct {
	JobID           string
	Name            string
	Namespace       string
	Backend         SchedulerBackend
	Cluster         string
	Status          string
	StartTime       *time.Time
	EndTime         *time.Time
	GPUsAllocated   int
	NodesAllocated  int
	Message         string

	// Volcano/K8s specific fields
	Queue             string
	Labels            map[string]string
	CreatedAt         time.Time
	StartedAt         time.Time
	CompletedAt       time.Time
	TotalReplicas     int32
	RunningReplicas   int32
	SucceededReplicas int32
	FailedReplicas    int32
	PendingReplicas   int32
	MinAvailable      int32
	GPUCount          int
}

// JobFilter for listing jobs
type JobFilter struct {
	Backend    *SchedulerBackend
	Cluster    *string
	Status     *string
	UserID     *string
	User       string
	Namespace  string
	Queue      string
	ProjectID  *string
	Since      *time.Time
}
