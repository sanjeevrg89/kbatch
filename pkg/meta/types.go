package meta

import (
	"time"
)

// WorkloadType represents the type of HPC workload.
type WorkloadType string

const (
	WorkloadTypeMPI        WorkloadType = "mpi"
	WorkloadTypeSpark      WorkloadType = "spark"
	WorkloadTypeTensorFlow WorkloadType = "tensorflow"
	WorkloadTypePyTorch    WorkloadType = "pytorch"
	WorkloadTypeBatch      WorkloadType = "batch"
	WorkloadTypeService    WorkloadType = "service"
)

// SchedulerName represents the underlying scheduler.
type SchedulerName string

const (
	SchedulerVolcano  SchedulerName = "volcano"
	SchedulerKueue    SchedulerName = "kueue"
	SchedulerYuniKorn SchedulerName = "yunikorn"
	SchedulerNative   SchedulerName = "native"
)

// Workload represents a HPC workload to be scheduled.
type Workload struct {
	// ID is the unique identifier for the workload
	ID string
	// Name is the workload name
	Name string
	// Namespace is the Kubernetes namespace
	Namespace string
	// Type is the workload type
	Type WorkloadType
	// Tasks are the individual tasks in the workload
	Tasks []Task
	// SchedulingPolicy defines scheduling requirements
	SchedulingPolicy SchedulingPolicy
	// Constraints are scheduling constraints
	Constraints []Constraint
	// Labels for workload identification
	Labels map[string]string
	// Annotations for metadata
	Annotations map[string]string
	// Owner is the user or service account that owns the workload
	Owner string
	// Priority for scheduling (higher = more important)
	Priority int32
	// Timeout is the maximum runtime
	Timeout time.Duration
	// CreatedAt timestamp
	CreatedAt time.Time
}

// Task represents a single task in a workload.
type Task struct {
	// Name is the task name
	Name string
	// Replicas is the number of instances
	Replicas int32
	// CPU request/limit
	CPU string
	// Memory request/limit
	Memory string
	// GPU requirements
	GPU int32
	// GPUModel specifies required GPU model (V100, A100, etc.)
	GPUModel string
	// Image is the container image
	Image string
	// Command to run
	Command []string
	// Arguments
	Args []string
	// Environment variables
	Env map[string]string
	// Working directory
	WorkingDir string
	// Volume mounts
	VolumeMounts []VolumeMount
	// Resource requirements
	Resources ResourceRequirements
	// Affinity rules
	Affinity Affinity
	// Tolerations
	Tolerations []Toleration
	// Sidecar containers
	Sidecars []Container
}

// ResourceRequirements defines task resource requirements.
type ResourceRequirements struct {
	// Requests are minimum resources
	Requests ResourceList
	// Limits are maximum resources
	Limits ResourceList
}

// ResourceList is a map of resource names to quantities.
type ResourceList map[string]string

// VolumeMount represents a volume mount.
type VolumeMount struct {
	// Name is the volume name
	Name string
	// Mount path
	MountPath string
	// ReadOnly flag
	ReadOnly bool
}

// Affinity defines pod affinity rules.
type Affinity struct {
	// NodeAffinity for node selection
	NodeAffinity *NodeAffinity
	// PodAffinity for pod co-location
	PodAffinity *PodAffinity
	// PodAntiAffinity for pod separation
	PodAntiAffinity *PodAffinity
}

// NodeAffinity defines node selection constraints.
type NodeAffinity struct {
	// RequiredDuringScheduling must be satisfied
	RequiredDuringScheduling *NodeSelector
	// PreferredDuringScheduling are preferences
	PreferredDuringScheduling []PreferredSchedulingTerm
}

// NodeSelector defines node labels.
type NodeSelector struct {
	// NodeSelectorTerms are label requirements
	NodeSelectorTerms []NodeSelectorTerm
}

// NodeSelectorTerm defines a single selector term.
type NodeSelectorTerm struct {
	// MatchExpressions are label requirements
	MatchExpressions []NodeSelectorRequirement
}

// NodeSelectorRequirement defines a label requirement.
type NodeSelectorRequirement struct {
	// Key is the label key
	Key string
	// Operator is the comparison operator
	Operator string
	// Values are the label values
	Values []string
}

// PreferredSchedulingTerm defines a preferred scheduling term.
type PreferredSchedulingTerm struct {
	// Weight is preference weight (1-100)
	Weight int32
	// Preference is the selector
	Preference NodeSelectorTerm
}

// PodAffinity defines pod affinity rules.
type PodAffinity struct {
	// RequiredDuringScheduling must be satisfied
	RequiredDuringScheduling []PodAffinityTerm
	// PreferredDuringScheduling are preferences
	PreferredDuringScheduling []WeightedPodAffinityTerm
}

// PodAffinityTerm defines a pod affinity term.
type PodAffinityTerm struct {
	// LabelSelector matches pod labels
	LabelSelector map[string]string
	// Namespaces restricts pod namespace search
	Namespaces []string
	// TopologyKey is the topology domain key
	TopologyKey string
}

// WeightedPodAffinityTerm defines a weighted pod affinity term.
type WeightedPodAffinityTerm struct {
	// Weight is preference weight (1-100)
	Weight int32
	// PodAffinityTerm is the affinity term
	PodAffinityTerm PodAffinityTerm
}

// Toleration defines a toleration for taints.
type Toleration struct {
	// Key is the taint key
	Key string
	// Operator is the comparison operator
	Operator string
	// Value is the taint value
	Value string
	// Effect is the taint effect
	Effect string
	// TolerationSeconds is how long to tolerate
	TolerationSeconds int64
}

// Container defines a container in a pod.
type Container struct {
	// Name is the container name
	Name string
	// Image is the container image
	Image string
	// Command to run
	Command []string
	// Args
	Args []string
	// Working directory
	WorkingDir string
	// Environment variables
	Env map[string]string
	// Resource requirements
	Resources ResourceRequirements
	// Volume mounts
	VolumeMounts []VolumeMount
}

// SchedulingPolicy defines scheduling policies.
type SchedulingPolicy struct {
	// Scheduler specifies preferred scheduler (empty = auto-select)
	Scheduler SchedulerName
	// GangScheduling requires all tasks start together
	GangScheduling bool
	// FairSharing enables fair sharing among users
	FairSharing bool
	// Preemptive allows this workload to preempt others
	Preemptive bool
	// QueueName is the scheduling queue
	QueueName string
	// PriorityClass is the Kubernetes priority class
	PriorityClass string
	// MinAvailable tasks for gang scheduling
	MinAvailable int32
	// MaxUnavailable tasks during upgrade
	MaxUnavailable int32
	// Deadline for scheduling
	Deadline *time.Time
	// RetryPolicy defines task retry behavior
	RetryPolicy RetryPolicy
}

// RetryPolicy defines retry behavior.
type RetryPolicy struct {
	// MaxRetries is maximum retry count
	MaxRetries int32
	// RetryDelay is delay between retries
	RetryDelay time.Duration
	// BackoffLimit is maximum backoff attempts
	BackoffLimit int32
}

// Constraint represents a scheduling constraint.
type Constraint struct {
	// Type of constraint
	Type ConstraintType
	// Key for the constraint
	Key string
	// Operator for comparison
	Operator string
	// Values for the constraint
	Values []string
	// Weight for soft constraints
	Weight int32
}

// ConstraintType represents constraint type.
type ConstraintType string

const (
	ConstraintTypeNodeLabel      ConstraintType = "node_label"
	ConstraintTypePodLabel       ConstraintType = "pod_label"
	ConstraintTypeTopology       ConstraintType = "topology"
	ConstraintTypeResource       ConstraintType = "resource"
	ConstraintTypeScheduler      ConstraintType = "scheduler"
	ConstraintTypeWorkloadType   ConstraintType = "workload_type"
)

// SchedulerConfig represents configuration for a scheduler.
type SchedulerConfig struct {
	// Name is the scheduler name
	Name SchedulerName
	// Enabled indicates if scheduler is active
	Enabled bool
	// Weight for scheduler selection (higher = preferred)
	Weight int32
	// MinPriority is minimum workload priority accepted
	MinPriority int32
	// MaxPriority is maximum workload priority accepted
	MaxPriority int32
	// SupportedWorkloadTypes are workload types this scheduler handles
	SupportedWorkloadTypes []WorkloadType
	// Features are scheduler-specific features
	Features map[string]bool
	// Resources available to this scheduler
	Resources SchedulerResources
	// HealthCheck configuration
	HealthCheck HealthCheckConfig
	// FailoverPolicy defines failover behavior
	FailoverPolicy FailoverPolicy
}

// SchedulerResources represents scheduler resource capacity.
type SchedulerResources struct {
	// TotalCPU in millicores
	TotalCPU int64
	// TotalMemory in bytes
	TotalMemory int64
	// TotalGPU in count
	TotalGPU int64
	// AvailableCPU in millicores
	AvailableCPU int64
	// AvailableMemory in bytes
	AvailableMemory int64
	// AvailableGPU in count
	AvailableGPU int64
	// ReservedCPU for system workloads
	ReservedCPU int64
	// ReservedMemory for system workloads
	ReservedMemory int64
}

// HealthCheckConfig defines health check parameters.
type HealthCheckConfig struct {
	// Enabled enables health checks
	Enabled bool
	// Interval between health checks
	Interval time.Duration
	// Timeout for health check response
	Timeout time.Duration
	// Threshold is consecutive failures before marking unhealthy
	Threshold int32
}

// FailoverPolicy defines failover behavior.
type FailoverPolicy struct {
	// Enabled enables automatic failover
	Enabled bool
	// MaxAttempts is maximum failover attempts
	MaxAttempts int32
	// RetryDelay is delay between failover attempts
	RetryDelay time.Duration
	// BackupSchedulers are alternative schedulers
	BackupSchedulers []SchedulerName
}

// SchedulerStatus represents the current status of a scheduler.
type SchedulerStatus struct {
	// Name is the scheduler name
	Name SchedulerName
	// Healthy indicates if scheduler is healthy
	Healthy bool
	// LastHealthCheck timestamp
	LastHealthCheck time.Time
	// WorkloadCount is number of active workloads
	WorkloadCount int32
	// ResourceUtilization
	ResourceUtilization ResourceUtilization
}

// ResourceUtilization represents resource usage.
type ResourceUtilization struct {
	// CPUUtilization percentage (0-100)
	CPUUtilization float64
	// MemoryUtilization percentage (0-100)
	MemoryUtilization float64
	// GPUUtilization percentage (0-100)
	GPUUtilization float64
	// PendingWorkloads count
	PendingWorkloads int32
}

// WorkloadStatus represents workload status.
type WorkloadStatus struct {
	// ID is the workload ID
	ID string
	// Phase is the current phase
	Phase WorkloadPhase
	// Scheduler is the selected scheduler
	Scheduler SchedulerName
	// StartTime timestamp
	StartTime time.Time
	// CompletionTime timestamp
	CompletionTime *time.Time
	// TasksStatus per task
	TasksStatus []TaskStatus
	// Conditions are current conditions
	Conditions []WorkloadCondition
	// Message describes current status
	Message string
	// RetryCount
	RetryCount int32
}

// WorkloadPhase represents workload phase.
type WorkloadPhase string

const (
	WorkloadPhasePending    WorkloadPhase = "pending"
	WorkloadPhaseScheduled  WorkloadPhase = "scheduled"
	WorkloadPhaseRunning    WorkloadPhase = "running"
	WorkloadPhaseSucceeded  WorkloadPhase = "succeeded"
	WorkloadPhaseFailed     WorkloadPhase = "failed"
	WorkloadPhaseRetrying   WorkloadPhase = "retrying"
	WorkloadPhaseFailingOver WorkloadPhase = "failing-over"
)

// TaskStatus represents status of a task.
type TaskStatus struct {
	// Name is the task name
	Name string
	// Phase is the task phase
	Phase WorkloadPhase
	// Replicas total
	Replicas int32
	// Ready replicas
	Ready int32
	// Available replicas
	Available int32
	// Failed replicas
	Failed int32
	// Message describes status
	Message string
}

// WorkloadCondition represents a workload condition.
type WorkloadCondition struct {
	// Type is the condition type
	Type WorkloadConditionType
	// Status is True/False
	Status string
	// Reason for the condition
	Reason string
	// Message describing condition
	Message string
	// LastTransitionTime
	LastTransitionTime time.Time
}

// WorkloadConditionType represents condition type.
type WorkloadConditionType string

const (
	ConditionTypeScheduled   WorkloadConditionType = "scheduled"
	ConditionTypeGangSched   WorkloadConditionType = "gang-scheduled"
	ConditionTypeResourcesAvailable WorkloadConditionType = "resources-available"
	ConditionTypeRetryExhausted WorkloadConditionType = "retry-exhausted"
	ConditionTypeFailover    WorkloadConditionType = "failover"
)

// SchedulerSelectionResult represents the result of scheduler selection.
type SchedulerSelectionResult struct {
	// Selected is the chosen scheduler
	Selected SchedulerName
	// Reason for selection
	Reason string
	// Score of selected scheduler
	Score float64
	// Alternatives are backup schedulers
	Alternatives []SchedulerScore
	// Warnings during selection
	Warnings []string
}

// SchedulerScore represents a scheduler with its selection score.
type SchedulerScore struct {
	// Name is the scheduler name
	Name SchedulerName
	// Score is the selection score (0-100)
	Score float64
	// Reasons explain the score
	Reasons []string
}

// SubmitResult represents workload submission result.
type SubmitResult struct {
	// WorkloadID is the assigned workload ID
	WorkloadID string
	// Scheduler is the selected scheduler
	Scheduler SchedulerName
	// Status is the submission status
	Status WorkloadPhase
	// Message describes result
	Message string
}

// FailoverResult represents failover operation result.
type FailoverResult struct {
	// OriginalScheduler is the scheduler that failed
	OriginalScheduler SchedulerName
	// NewScheduler is the failover target
	NewScheduler SchedulerName
	// Reason for failover
	Reason string
	// Success indicates if failover succeeded
	Success bool
	// Message describes result
	Message string
}

// MetaSchedulerConfig is the meta-scheduler configuration.
type MetaSchedulerConfig struct {
	// Schedulers are configured schedulers
	Schedulers []SchedulerConfig
	// DefaultScheduler is used when no scheduler is specified
	DefaultScheduler SchedulerName
	// FailoverEnabled enables automatic failover
	FailoverEnabled bool
	// HealthCheckInterval for scheduler health
	HealthCheckInterval time.Duration
	// SelectionPolicy defines scheduler selection rules
	SelectionPolicy SelectionPolicy
	// MetricsEnabled enables metrics collection
	MetricsEnabled bool
}

// SelectionPolicy defines scheduler selection policy.
type SelectionPolicy struct {
	// Mode is the selection mode (score, priority, round-robin)
	Mode SelectionMode
	// Weights for different factors
	Weights SelectionWeights
	// Thresholds for selection
	Thresholds SelectionThresholds
}

// SelectionMode represents scheduler selection mode.
type SelectionMode string

const (
	SelectionModeScore      SelectionMode = "score"
	SelectionModePriority   SelectionMode = "priority"
	SelectionModeRoundRobin SelectionMode = "round-robin"
	SelectionModeLeastLoaded SelectionMode = "least-loaded"
)

// SelectionWeights defines weights for selection factors.
type SelectionWeights struct {
	// WorkloadTypeMatch weight
	WorkloadTypeMatch float64
	// ResourceAvailability weight
	ResourceAvailability float64
	// SchedulerHealth weight
	SchedulerHealth float64
	// UserPreference weight
	UserPreference float64
	// PriorityMatch weight
	PriorityMatch float64
}

// SelectionThresholds defines thresholds for scheduler selection.
type SelectionThresholds struct {
	// MinHealthScore minimum health score (0-100)
	MinHealthScore float64
	// MinResourceAvailability minimum resource availability (0-100)
	MinResourceAvailability float64
	// MaxScoreDifference maximum score difference between schedulers
	MaxScoreDifference float64
}
