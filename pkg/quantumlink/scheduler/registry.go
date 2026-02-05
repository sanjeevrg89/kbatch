// Package scheduler provides a pluggable scheduler registry for QuantumLink
// Supports multiple scheduling backends: Kueue, Native K8s, QuantumSlurm
package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Registry manages all registered schedulers
type Registry struct {
	mu              sync.RWMutex
	logger          *zap.Logger
	schedulers      map[string]Scheduler
	defaultScheduler string

	// Scheduler selection strategy
	selectionStrategy SelectionStrategy
}

// SelectionStrategy defines how to select a scheduler
type SelectionStrategy string

const (
	SelectionStrategyStatic      SelectionStrategy = "static"       // Always use default scheduler
	SelectionStrategyJobSize     SelectionStrategy = "job_size"     // Select based on job size
	SelectionStrategyTopology    SelectionStrategy = "topology"     // Select based on topology requirements
	SelectionStrategyPriority    SelectionStrategy = "priority"     // Select based on job priority
	SelectionStrategyCustom      SelectionStrategy = "custom"       // Custom selection logic
)

// Scheduler defines the interface for all scheduling backends
type Scheduler interface {
	// Name returns the scheduler name
	Name() string

	// Submit submits a job to the scheduler
	Submit(ctx context.Context, req *SubmitRequest) (*SubmitResponse, error)

	// Cancel cancels a running job
	Cancel(ctx context.Context, jobID string) error

	// Status gets the status of a job
	Status(ctx context.Context, jobID string) (*JobStatus, error)

	// List lists all jobs
	List(ctx context.Context, filter *ListFilter) ([]*JobStatus, error)

	// Update updates a job (priority, resource requirements, etc.)
	Update(ctx context.Context, jobID string, req *UpdateRequest) error

	// HealthCheck checks if the scheduler is healthy
	HealthCheck(ctx context.Context) error

	// Capabilities returns the scheduler's capabilities
	Capabilities() *Capabilities
}

// SubmitRequest contains job submission parameters
type SubmitRequest struct {
	JobID            string                 `json:"job_id"`
	Name             string                 `json:"name"`
	Namespace        string                 `json:"namespace"`
	Priority         int32                  `json:"priority"`
	User             string                 `json:"user"`
	Group            string                 `json:"group"`
	WorkingDir       string                 `json:"working_dir,omitempty"`

	// Resource requirements
	ResourceRequirements *ResourceRequirements `json:"resource_requirements"`

	// Constraints and requirements
	Constraints          []Constraint          `json:"constraints"`
	Affinity             *Affinity             `json:"affinity"`
	Tolerations          []Toleration          `json:"tolerations"`

	// Pod specification
	PodTemplate          *PodTemplate          `json:"pod_template"`

	// Labels and annotations
	Labels               map[string]string     `json:"labels"`
	Annotations          map[string]string     `json:"annotations"`

	// Timeout
	Timeout              time.Duration         `json:"timeout"`
}

// SubmitResponse contains job submission result
type SubmitResponse struct {
	JobID        string           `json:"job_id"`
	SubmissionID string           `json:"submission_id"`
	Status       JobStatusCode    `json:"status"`
	Message      string           `json:"message"`
	ScheduledAt  time.Time        `json:"scheduled_at"`
	EstimatedStart *time.Time     `json:"estimated_start,omitempty"`
}

// JobStatus represents the status of a job
type JobStatus struct {
	JobID            string           `json:"job_id"`
	Name             string           `json:"name"`
	Namespace        string           `json:"namespace"`
	Status           JobStatusCode    `json:"status"`
	Priority         int32            `json:"priority"`
	User             string           `json:"user"`

	// Timing
	SubmittedAt      time.Time        `json:"submitted_at"`
	StartedAt        *time.Time       `json:"started_at,omitempty"`
	CompletedAt      *time.Time       `json:"completed_at,omitempty"`

	// Scheduling info
	QueuePosition    int              `json:"queue_position,omitempty"`
	AssignedNodes    []string         `json:"assigned_nodes,omitempty"`

	// Resources
	AllocatedResources *ResourceRequirements `json:"allocated_resources,omitempty"`

	// Error info
	Error            string           `json:"error,omitempty"`
}

type JobStatusCode string

const (
	JobStatusPending   JobStatusCode = "pending"
	JobStatusQueued    JobStatusCode = "queued"
	JobStatusRunning   JobStatusCode = "running"
	JobStatusSucceeded JobStatusCode = "succeeded"
	JobStatusFailed    JobStatusCode = "failed"
	JobStatusCancelled JobStatusCode = "cancelled"
	JobStatusUnknown   JobStatusCode = "unknown"
)

// ListFilter defines filters for listing jobs
type ListFilter struct {
	User      string          `json:"user,omitempty"`
	Status    JobStatusCode   `json:"status,omitempty"`
	Namespace string          `json:"namespace,omitempty"`
	LabelSelector []string    `json:"label_selector,omitempty"`
}

// UpdateRequest contains job update parameters
type UpdateRequest struct {
	Priority             *int32                 `json:"priority,omitempty"`
	ResourceRequirements *ResourceRequirements  `json:"resource_requirements,omitempty"`
	Labels               map[string]string      `json:"labels,omitempty"`
	Annotations          map[string]string      `json:"annotations,omitempty"`
}

// Capabilities defines what a scheduler can do
type Capabilities struct {
	// Gang scheduling support
	GangScheduling           bool `json:"gang_scheduling"`
	MinGangSize             int  `json:"min_gang_size,omitempty"`

	// Preemption support
	SupportsPreemption       bool `json:"supports_preemption"`
	PreemptionPolicy        string `json:"preemption_policy,omitempty"`

	// Fair-share scheduling
	SupportsFairShare       bool `json:"supports_fair_share"`

	// Priority classes
	SupportsPriority        bool `json:"supports_priority"`

	// Quota management
	SupportsQuota           bool `json:"supports_quota"`

	// Topology awareness
	SupportsTopology        bool `json:"supports_topology"`
	TopologyLevels         []string `json:"topology_levels,omitempty"`

	// Backfilling
	SupportsBackfill        bool `json:"supports_backfill"`

	// Job arrays
	SupportsJobArrays       bool `json:"supports_job_arrays"`
	MaxJobArraySize        int  `json:"max_job_array_size,omitempty"`
}

// ResourceRequirements defines resource requirements
type ResourceRequirements struct {
	CPU        string `json:"cpu"`
	Memory     string `json:"memory"`
	GPU        string `json:"gpu,omitempty"`
	TPU        string `json:"tpu,omitempty"`

	// Extended resources
	Resources  map[string]string `json:"resources,omitempty"`
}

// Constraint represents a scheduling constraint
type Constraint struct {
	Type       ConstraintType `json:"type"`
	Key        string         `json:"key"`
	Operator   string         `json:"operator"`
	Values     []string       `json:"values,omitempty"`
}

type ConstraintType string

const (
	ConstraintNodeSelector    ConstraintType = "node_selector"
	ConstraintNodeAffinity    ConstraintType = "node_affinity"
	ConstraintPodAffinity     ConstraintType = "pod_affinity"
	ConstraintPodAntiAffinity ConstraintType = "pod_anti_affinity"
	ConstraintTopology       ConstraintType = "topology"
)

// Affinity defines pod affinity rules
type Affinity struct {
	NodeAffinity    *NodeAffinity    `json:"node_affinity,omitempty"`
	PodAffinity     *PodAffinity     `json:"pod_affinity,omitempty"`
	PodAntiAffinity *PodAffinity     `json:"pod_anti_affinity,omitempty"`
}

// NodeAffinity defines node affinity rules
type NodeAffinity struct {
	RequiredDuringScheduling  *NodeSelector  `json:"required,omitempty"`
	PreferredDuringScheduling []NodeSelector `json:"preferred,omitempty"`
}

// NodeSelector defines node selection criteria
type NodeSelector struct {
	MatchExpressions []NodeSelectorRequirement `json:"match_expressions,omitempty"`
}

// NodeSelectorRequirement defines a node selector requirement
type NodeSelectorRequirement struct {
	Key      string   `json:"key"`
	Operator string   `json:"operator"`
	Values   []string `json:"values,omitempty"`
}

// PodAffinity defines pod affinity rules
type PodAffinity struct {
	Required  []PodAffinityTerm `json:"required,omitempty"`
	Preferred []PodAffinityTerm `json:"preferred,omitempty"`
}

// PodAffinityTerm defines a pod affinity term
type PodAffinityTerm struct {
	LabelSelector  map[string]string `json:"label_selector,omitempty"`
	Namespaces     []string          `json:"namespaces,omitempty"`
	TopologyKey    string            `json:"topology_key"`
}

// Toleration defines a pod toleration
type Toleration struct {
	Key               string        `json:"key"`
	Operator          string        `json:"operator"`
	Value             string        `json:"value,omitempty"`
	Effect            string        `json:"effect"`
	TolerationSeconds *int64        `json:"toleration_seconds,omitempty"`
}

// PodTemplate defines the pod template
type PodTemplate struct {
	Containers       []ContainerSpec `json:"containers"`
	InitContainers   []ContainerSpec `json:"init_containers,omitempty"`
	RestartPolicy    string          `json:"restart_policy"`
	NodeSelector     map[string]string `json:"node_selector,omitempty"`
}

// ContainerSpec defines a container specification
type ContainerSpec struct {
	Name            string                 `json:"name"`
	Image           string                 `json:"image"`
	Command         []string               `json:"command,omitempty"`
	Args            []string               `json:"args,omitempty"`
	WorkingDir      string                 `json:"working_dir,omitempty"`
	Env             []EnvVar               `json:"env,omitempty"`
	Resources       *ResourceRequirements  `json:"resources,omitempty"`
	VolumeMounts    []VolumeMount          `json:"volume_mounts,omitempty"`
}

// EnvVar defines an environment variable
type EnvVar struct {
	Name      string  `json:"name"`
	Value     string  `json:"value,omitempty"`
	ValueFrom *ValueFrom `json:"value_from,omitempty"`
}

// ValueFrom defines env value source
type ValueFrom struct {
	ConfigMapRef  string `json:"config_map_ref,omitempty"`
	SecretRef     string `json:"secret_ref,omitempty"`
	FieldRef      string `json:"field_ref,omitempty"`
}

// VolumeMount defines a volume mount
type VolumeMount struct {
	Name       string `json:"name"`
	MountPath  string `json:"mount_path"`
	ReadOnly   bool   `json:"read_only,omitempty"`
}

// NewRegistry creates a new scheduler registry
func NewRegistry(logger *zap.Logger) *Registry {
	return &Registry{
		logger:            logger.Named("scheduler_registry"),
		schedulers:        make(map[string]Scheduler),
		defaultScheduler:  "kueue",
		selectionStrategy: SelectionStrategyJobSize,
	}
}

// Register registers a scheduler
func (r *Registry) Register(scheduler Scheduler) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := scheduler.Name()
	if name == "" {
		return fmt.Errorf("scheduler name cannot be empty")
	}

	if _, exists := r.schedulers[name]; exists {
		return fmt.Errorf("scheduler already registered: %s", name)
	}

	r.schedulers[name] = scheduler
	r.logger.Info("Registered scheduler", zap.String("name", name))

	return nil
}

// Unregister unregisters a scheduler
func (r *Registry) Unregister(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.schedulers[name]; !exists {
		return fmt.Errorf("scheduler not found: %s", name)
	}

	delete(r.schedulers, name)
	r.logger.Info("Unregistered scheduler", zap.String("name", name))

	return nil
}

// Get gets a scheduler by name
func (r *Registry) Get(name string) (Scheduler, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	scheduler, exists := r.schedulers[name]
	if !exists {
		return nil, fmt.Errorf("scheduler not found: %s", name)
	}

	return scheduler, nil
}

// List lists all registered schedulers
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.schedulers))
	for name := range r.schedulers {
		names = append(names, name)
	}

	return names
}

// SetDefault sets the default scheduler
func (r *Registry) SetDefault(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.schedulers[name]; !exists {
		return fmt.Errorf("scheduler not found: %s", name)
	}

	r.defaultScheduler = name
	r.logger.Info("Set default scheduler", zap.String("name", name))

	return nil
}

// GetDefault gets the default scheduler
func (r *Registry) GetDefault() (Scheduler, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	scheduler, exists := r.schedulers[r.defaultScheduler]
	if !exists {
		return nil, fmt.Errorf("default scheduler not found: %s", r.defaultScheduler)
	}

	return scheduler, nil
}

// Select selects a scheduler based on the request
func (r *Registry) Select(ctx context.Context, req *SubmitRequest) (Scheduler, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	switch r.selectionStrategy {
	case SelectionStrategyStatic:
		return r.GetDefault()

	case SelectionStrategyJobSize:
		return r.selectByJobSize(req)

	case SelectionStrategyTopology:
		return r.selectByTopology(req)

	case SelectionStrategyPriority:
		return r.selectByPriority(req)

	case SelectionStrategyCustom:
		return r.selectCustom(req)

	default:
		return r.GetDefault()
	}
}

// SetSelectionStrategy sets the scheduler selection strategy
func (r *Registry) SetSelectionStrategy(strategy SelectionStrategy) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.selectionStrategy = strategy
	r.logger.Info("Set scheduler selection strategy", zap.String("strategy", string(strategy)))
}

// selectByJobSize selects scheduler based on job size
// Small jobs (< 4 GPUs) → Native K8s
// Medium jobs (4-32 GPUs) → Kueue
// Large jobs (> 32 GPUs) → QuantumSlurm
func (r *Registry) selectByJobSize(req *SubmitRequest) (Scheduler, error) {
	// Parse GPU count
	gpuCount := 0
	if req.ResourceRequirements != nil && req.ResourceRequirements.GPU != "" {
		// Simple parse - can be enhanced
		gpuCount = parseGPUCount(req.ResourceRequirements.GPU)
	}

	// Select based on GPU count
	if gpuCount == 0 {
		// CPU-only job, use native K8s
		return r.getScheduler("kubernetes")
	} else if gpuCount < 4 {
		// Small GPU job, use native K8s with gang scheduling
		return r.getScheduler("kubernetes")
	} else if gpuCount < 32 {
		// Medium GPU job, use Kueue
		return r.getScheduler("kueue")
	} else {
		// Large GPU job, use QuantumSlurm
		return r.getScheduler("quantumslurm")
	}
}

// selectByTopology selects scheduler based on topology requirements
func (r *Registry) selectByTopology(req *SubmitRequest) (Scheduler, error) {
	// Check if job has topology constraints
	hasTopologyConstraint := false
	requiresNVLink := false
	requiresNVSwitch := false

	for _, constraint := range req.Constraints {
		if constraint.Type == ConstraintTopology {
			hasTopologyConstraint = true
			if constraint.Key == "nvlink" {
				requiresNVLink = true
			}
			if constraint.Key == "nvswitch" {
				requiresNVSwitch = true
			}
		}
	}

	// If topology requirements exist, use QuantumSlurm for best support
	if hasTopologyConstraint && (requiresNVLink || requiresNVSwitch) {
		return r.getScheduler("quantumslurm")
	}

	// Otherwise fall back to job size selection
	return r.selectByJobSize(req)
}

// selectByPriority selects scheduler based on job priority
func (r *Registry) selectByPriority(req *SubmitRequest) (Scheduler, error) {
	// High priority jobs go to Kueue for better quota management
	// Lower priority jobs use native K8s
	if req.Priority > 1000 {
		return r.getScheduler("kueue")
	}

	return r.selectByJobSize(req)
}

// selectCustom implements custom selection logic
func (r *Registry) selectCustom(req *SubmitRequest) (Scheduler, error) {
	// Custom logic can be injected here
	// For now, fall back to job size
	return r.selectByJobSize(req)
}

// getScheduler gets a scheduler by name, falling back to default if not found
func (r *Registry) getScheduler(name string) (Scheduler, error) {
	if scheduler, exists := r.schedulers[name]; exists {
		return scheduler, nil
	}

	// Fall back to default
	r.logger.Warn("Scheduler not found, using default", zap.String("requested", name), zap.String("default", r.defaultScheduler))
	return r.GetDefault()
}

// HealthCheck checks the health of all registered schedulers
func (r *Registry) HealthCheck(ctx context.Context) map[string]error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	results := make(map[string]error)

	for name, scheduler := range r.schedulers {
		results[name] = scheduler.HealthCheck(ctx)
	}

	return results
}

// GetCapabilities returns capabilities of all registered schedulers
func (r *Registry) GetCapabilities() map[string]*Capabilities {
	r.mu.RLock()
	defer r.mu.RUnlock()

	capabilities := make(map[string]*Capabilities)

	for name, scheduler := range r.schedulers {
		capabilities[name] = scheduler.Capabilities()
	}

	return capabilities
}

// parseGPUCount parses GPU count from resource string
func parseGPUCount(gpuStr string) int {
	// Simple implementation - handles "4", "4Gi", etc.
	var count int
	if _, err := fmt.Sscanf(gpuStr, "%d", &count); err == nil {
		return count
	}
	return 0
}
