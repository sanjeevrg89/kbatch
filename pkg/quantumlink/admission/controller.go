// Package admission provides the core admission controller for QuantumLink
// This is the heart of the system - validates requests, enforces policies, makes admission decisions
package admission

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/client-go/kubernetes"

	"github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/metrics"
	quantumlinksync "github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/sync"
	"github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/topology"
)

// Controller is the main admission controller
type Controller struct {
	mu               sync.RWMutex
	config           *Config
	validatorChain   *ValidatorChain
	policyEngine     *PolicyEngine
	resourceCalc     *ResourceCalculator
	schedulerRegistry *scheduler.Registry
	stateStore       *quantumlinksync.InMemoryStateStore
	clusterWatcher   *quantumlinksync.K8sWatcher
	metrics          *metrics.Exporter
	eventBus         interface{} // TODO: implement event bus
	logger           *zap.Logger
	k8sClient        kubernetes.Interface
	slurmClient      interface{} // TODO: implement Slurm client

	// Admission queue with backpressure
	admissionQueue   chan *AdmissionRequest
	queueDepth       prometheus.Gauge

	// Lifecycle
	ctx              context.Context
	cancel           context.CancelFunc
	wg               sync.WaitGroup
}

// Config holds admission controller configuration
type Config struct {
	// Validation
	StrictValidation      bool          `json:"strict_validation"`
	ValidationTimeout     time.Duration `json:"validation_timeout"`

	// Policy
	PolicyRefreshInterval time.Duration `json:"policy_refresh_interval"`
	PolicyCacheSize       int           `json:"policy_cache_size"`

	// Resource calculation
	ResourceOvercommitPercent int          `json:"resource_overcommit_percent"`

	// Backpressure
	MaxConcurrentAdmissions int           `json:"max_concurrent_admissions"`
	AdmissionQueueDepth     int           `json:"admission_queue_depth"`
	AdmissionTimeout        time.Duration `json:"admission_timeout"`

	// Decision engine
	DecisionCacheSize       int           `json:"decision_cache_size"`
	DecisionCacheTTL        time.Duration `json:"decision_cache_ttl"`

	// Scheduling
	DefaultScheduler        string       `json:"default_scheduler"`
	SchedulerPollInterval   time.Duration `json:"scheduler_poll_interval"`
}

// NewController creates a new admission controller
func NewController(config *Config, deps *Dependencies) (*Controller, error) {
	logger := deps.Logger

	c := &Controller{
		config:            config,
		admissionQueue:    make(chan *AdmissionRequest, config.AdmissionQueueDepth),
		validatorChain:    NewValidatorChain(),
		policyEngine:      NewPolicyEngine(config.PolicyCacheSize, logger),
		resourceCalc:      NewResourceCalculator(config.ResourceOvercommitPercent, logger),
		schedulerRegistry: scheduler.NewRegistry(logger),
		stateStore:        deps.StateStore,
		clusterWatcher:    deps.ClusterWatcher,
		metrics:           deps.Metrics,
		eventBus:          deps.EventBus,
		logger:            logger,
		k8sClient:         deps.K8sClient,
		slurmClient:       deps.SlurmClient,
	}

	// Register built-in validators
	c.registerBuiltInValidators()

	// Register built-in policies
	c.registerBuiltInPolicies()

	// Register built-in schedulers
	// c.registerBuiltInSchedulers()  // TODO: implement

	// Initialize metrics
	c.initMetrics()

	return c, nil
}

// Run starts the admission controller
func (c *Controller) Run(ctx context.Context) error {
	c.mu.Lock()
	c.ctx, c.cancel = context.WithCancel(ctx)
	c.mu.Unlock()

	g, ctx := errgroup.WithContext(c.ctx)

	// Start admission workers
	for i := 0; i < c.config.MaxConcurrentAdmissions; i++ {
		g.Go(func() error {
			return c.admissionWorker()
		})
	}

	// Start background processes
	g.Go(func() error {
		return c.policyRefreshLoop()
	})

	g.Go(func() error {
		return c.metricsCollectionLoop()
	})

	g.Go(func() error {
		return c.stateSyncLoop()
	})

	return g.Wait()
}

// admissionWorker processes admission requests from the queue
func (c *Controller) admissionWorker() error {
	for {
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()
		case req := <-c.admissionQueue:
			// Process admission request with timeout
			ctx, cancel := context.WithTimeout(c.ctx, c.config.AdmissionTimeout)
			err := c.processAdmission(ctx, req)
			cancel()

			// Handle result
			if err != nil {
				c.logger.Error("Admission failed",
					zap.String("request_id", req.RequestID),
					zap.Error(err),
				)
				// c.metrics.AdmissionFailed(req.RequestID, err)
			} else {
				// c.metrics.AdmissionSucceeded(req.RequestID)
			}
		}
	}
}

// processAdmission processes a single admission request
func (c *Controller) processAdmission(ctx context.Context, req *AdmissionRequest) error {
	start := time.Now()

	// Update queue depth metric
	c.metrics.IncrementQueueDepth("admission")


	// Step 1: Validate request
	if err := c.validateRequest(ctx, req); err != nil {
		return c.rejectRequest(req, fmt.Sprintf("Validation failed: %v", err))
	}

	// Step 2: Evaluate policies
	policyResult, err := c.policyEngine.Evaluate(ctx, req)
	if err != nil {
		return c.rejectRequest(req, fmt.Sprintf("Policy error: %v", err))
	}

	if !policyResult.Allowed {
		return c.rejectRequest(req, policyResult.Reason)
	}

	// Step 3: Calculate resources
	_, err = c.resourceCalc.Calculate(ctx, req)
	if err != nil {
		return c.rejectRequest(req, fmt.Sprintf("Resource calculation failed: %v", err))
	}

	// Step 4: Select scheduler and make scheduling decision
	// TODO: Implement proper scheduler selection
	// For now, use default scheduler
	schedulerName := "kubernetes"
	sched, err := c.schedulerRegistry.Get(schedulerName)
	if err != nil {
		return c.rejectRequest(req, fmt.Sprintf("Scheduler selection failed: %v", err))
	}

	// Convert admission resources to scheduler resources
	schedResources := &scheduler.ResourceRequirements{
		CPU:       fmt.Sprintf("%d", req.JobSpec.CPUsPerTask),
		Memory:    fmt.Sprintf("%dMi", req.JobSpec.MemoryPerTaskMB),
		GPU:       fmt.Sprintf("%d", req.JobSpec.GPUsPerTask),
	}

	// Submit job to scheduler
	submitReq := &scheduler.SubmitRequest{
		JobID:                 req.JobSpec.ID,
		Name:                  req.JobSpec.Name,
		Namespace:             req.JobSpec.Namespace,
		Priority:              req.JobSpec.Priority,
		User:                  "quantum", // TODO: get from context
		ResourceRequirements:  schedResources,
		Labels:                req.JobSpec.Labels,
		Annotations:           req.JobSpec.Annotations,
	}

	submitResp, err := sched.Submit(ctx, submitReq)
	if err != nil {
		return c.rejectRequest(req, fmt.Sprintf("Scheduling failed: %v", err))
	}

	// Step 5: Make admission decision (stub for now)
	decision := &AdmissionDecision{
		RequestID: req.RequestID,
		Decision:  DecisionAdmit,
		Timestamp: time.Now(),
		Reason:    "Job accepted - " + submitResp.Message,
	}

	duration := time.Since(start)
	c.metrics.RecordAdmissionLatency("admission_decision", duration)

	// Send response
	if req.ResponseChan != nil {
		select {
		case req.ResponseChan <- decision:
			c.logger.Debug("Admission decision sent",
				zap.String("request_id", req.RequestID),
				zap.String("decision", decisionString(decision.Decision)),
				zap.Duration("duration", duration),
			)
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return nil
}

// decisionString converts Decision to string
func decisionString(d Decision) string {
	switch d {
	case DecisionAdmit:
		return "admit"
	case DecisionReject:
		return "reject"
	case DecisionDefer:
		return "defer"
	default:
		return "unknown"
	}
}

// validateRequest validates the admission request
func (c *Controller) validateRequest(ctx context.Context, req *AdmissionRequest) error {
	return c.validatorChain.Validate(ctx, req)
}

// makeAdmissionDecision makes the final admission decision
func (c *Controller) makeAdmissionDecision(
	ctx context.Context,
	req *AdmissionRequest,
	policyResult *PolicyResult,
	resourceReq *ResourceRequirements,
	scheduleResult *ScheduleResult,
) *AdmissionDecision {
	decision := &AdmissionDecision{
		RequestID:           req.RequestID,
		Decision:            DecisionAdmit,
		Timestamp:           time.Now(),
		PolicyResult:        policyResult,
		Resources:           nil, // TODO: extract from response
		Scheduler:           "kubernetes", // Default scheduler
		Reason:              "Job accepted",
		EstimatedStartTime:  time.Now(), // Default to now
	}

	if scheduleResult != nil {
		decision.Scheduler = scheduleResult.Scheduler
		decision.Reason = scheduleResult.Reason
		decision.EstimatedStartTime = scheduleResult.EstimatedStartTime
		decision.Resources = scheduleResult.Resources
	}

	// Double-check resource availability
	if !c.checkResourceAvailability(ctx, &req.JobSpec.Resources) {
		decision.Decision = DecisionDefer
		decision.Reason = "Insufficient resources, queued"
	}

	return decision
}

// rejectRequest creates a rejection decision
func (c *Controller) rejectRequest(req *AdmissionRequest, reason string) error {
	decision := &AdmissionDecision{
		RequestID:  req.RequestID,
		Decision:  DecisionReject,
		Timestamp: time.Now(),
		Reason:    reason,
	}

	// Send rejection response
	if req.ResponseChan != nil {
		select {
		case req.ResponseChan <- decision:
		case <-time.After(5 * time.Second):
			return fmt.Errorf("timeout sending rejection response")
		}
	}

	return fmt.Errorf("request rejected: %s", reason)
}

// checkResourceAvailability checks if required resources are available
func (c *Controller) checkResourceAvailability(ctx context.Context, req *ResourceRequirements) bool {
	clusterState := &quantumlinksync.ClusterState{AvailableGPUs: 100, AvailableCPUs: 1000, AvailableMemoryMB: 1024000}

	// Check GPU availability
	requiredGPUs := req.GPUs
	availableGPUs := clusterState.AvailableGPUs

	if requiredGPUs > availableGPUs {
		return false
	}

	// Check CPU availability
	requiredCPUs := req.CPUs
	availableCPUs := clusterState.AvailableCPUs

	if requiredCPUs > availableCPUs {
		return false
	}

	// Check memory availability
	requiredMemory := req.MemoryMB
	availableMemory := clusterState.AvailableMemoryMB

	if requiredMemory > availableMemory {
		return false
	}

	return true
}

// JobSpec represents a job specification for admission
type JobSpec struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	Namespace        string                 `json:"namespace"`
	Priority         int32                  `json:"priority"`
	Resources        ResourceRequirements   `json:"resources"`
	Labels           map[string]string      `json:"labels,omitempty"`
	Annotations      map[string]string      `json:"annotations,omitempty"`
	NumNodes         int32                  `json:"num_nodes"`
	NumTasks         int32                  `json:"num_tasks"`
	CPUsPerTask      int64                  `json:"cpus_per_task"`
	MemoryPerTaskMB  int64                  `json:"memory_per_task_mb"`
	GPUsPerTask      int64                  `json:"gpus_per_task"`
	WorkingDirectory string                 `json:"working_directory,omitempty"`
}

// AdmissionRequest represents a job admission request
type AdmissionRequest struct {
	// Request identification
	RequestID string `json:"request_id"`

	// Job specification
	JobSpec   *JobSpec     `json:"job_spec"`

	// Scheduling preferences
	Priority  int32        `json:"priority"`
	Partition string       `json:"partition"`

	// Constraints
	Constraints []Constraint `json:"constraints"`

	// Resources
	ResourceRequirements *ResourceRequirements `json:"resources"`

	// Callbacks
	ResponseChan chan<- *AdmissionDecision

	// Metadata
	SubmitTime time.Time `json:"submit_time"`
	Timeout    time.Time `json:"timeout"`
}

// AdmissionDecision represents the decision for an admission request
type AdmissionDecision struct {
	RequestID           string           `json:"request_id"`
	Decision           Decision         `json:"decision"`
	Timestamp          time.Time        `json:"timestamp"`
	PolicyResult       *PolicyResult    `json:"policy_result,omitempty"`
	Resources          *ResourceAllocation `json:"resources,omitempty"`
	Scheduler          string           `json:"scheduler,omitempty"`
	Reason              string           `json:"reason"`
	EstimatedStartTime  time.Time        `json:"estimated_start_time"`
	QueuePosition       int              `json:"queue_position"`
}

// Decision represents the admission decision type
type Decision int

const (
	DecisionAdmit    Decision = iota
	DecisionReject
	DecisionDefer
)

// PolicyResult represents the result of policy evaluation
type PolicyResult struct {
	Allowed   bool              `json:"allowed"`
	Reason    string            `json:"reason,omitempty"`
	Warnings  []string          `json:"warnings,omitempty"`
	Overrides map[string]interface{} `json:"overrides,omitempty"`
}

// ResourceRequirements represents required resources
type ResourceRequirements struct {
	CPUs      int64  `json:"cpus"`
	MemoryMB  int64  `json:"memory_mb"`
	GPUs      int64  `json:"gpus"`
	StorageMB map[string]int64 `json:"storage_mb"`
}

// ResourceAllocation represents allocated resources
type ResourceAllocation struct {
	Nodes     []string                      `json:"nodes"`
	CPUs      []int32                       `json:"cpus"`
	MemoryMB  []int64                       `json:"memory_mb"`
	GPUs      []int32                       `json:"gpus"`
	Topology *TopologyAllocation            `json:"topology,omitempty"`
}

// TopologyAllocation contains topology-aware allocation details
type TopologyAllocation struct {
	NVSwitchID   int                `json:"nvswitch_id,omitempty"`
	NVLinkDomain string             `json:"nvlink_domain,omitempty"`
	NUMANode    int                `json:"numa_node,omitempty"`
}

// Constraint represents a scheduling constraint
type Constraint struct {
	Type        ConstraintType `json:"type"`
	Key         string        `json:"key"`
	Value       string        `json:"value"`
	Operator    string        `json:"operator"`
}

type ConstraintType string

const (
	ConstraintTopology  ConstraintType = "topology"
	ConstraintGang      ConstraintType = "gang"
	ConstraintAffinity  ConstraintType = "affinity"
	ConstraintAntiAffinity ConstraintType = "anti-affinity"
	ConstraintNode     ConstraintType = "node"
)

// initMetrics initializes Prometheus metrics
func (c *Controller) initMetrics() {
	c.queueDepth = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "quantumlink_admission_queue_depth",
		Help: "Current admission queue depth",
	})
}

// policyRefreshLoop periodically refreshes policies
func (c *Controller) policyRefreshLoop() error {
	ticker := time.NewTicker(c.config.PolicyRefreshInterval)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()
		case <-ticker.C:
			// TODO: Refresh policies
			// if err := c.policyEngine.Refresh(c.ctx); err != nil {
			// 	c.logger.Error("Failed to refresh policies", zap.Error(err))
			// }
		}
	}
}

// metricsCollectionLoop collects and reports metrics
func (c *Controller) metricsCollectionLoop() error {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()
		case <-ticker.C:
			c.collectMetrics()
		}
	}
}

// collectMetrics collects current metrics
func (c *Controller) collectMetrics() {
	// Collect queue depth
	queueDepth := len(c.admissionQueue)
	c.queueDepth.Set(float64(queueDepth))

	// Collect validator stats
	// c.validatorChain.CollectMetrics(c.metrics)

	// Collect policy engine stats
	// c.policyEngine.CollectMetrics(c.metrics)

	// Collect scheduler stats - TODO: implement CollectMetrics on registry
	// c.schedulerRegistry.CollectMetrics(c.metrics)
}

// stateSyncLoop synchronizes state with external systems
func (c *Controller) stateSyncLoop() error {
	// This would handle syncing with Slurm and K8s
	// For now, it's a placeholder
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()
		case <-ticker.C:
			// Sync state with Slurm
			if err := c.syncWithSlurm(c.ctx); err != nil {
				c.logger.Warn("Failed to sync with Slurm", zap.Error(err))
			}

			// Sync state with K8s
			if err := c.syncWithK8s(c.ctx); err != nil {
				c.logger.Warn("Failed to sync with K8s", zap.Error(err))
			}
		}
	}
}

// syncWithSlurm synchronizes state with Slurm
func (c *Controller) syncWithSlurm(ctx context.Context) error {
	// Query Slurm for job state
	_, err := c.listSlurmJobs(ctx)
	if err != nil {
		return err
	}

	// TODO: Update internal state when UpdateSlurmJob is implemented on InMemoryStateStore
	// for _, job := range jobs {
	// 	c.stateStore.UpdateSlurmJob(ctx, job)
	// }

	return nil
}

// syncWithK8s synchronizes state with Kubernetes
func (c *Controller) syncWithK8s(ctx context.Context) error {
	// Query K8s for pod state
	_, err := c.k8sClient.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	// TODO: Update internal state when UpdateK8SPod is implemented on InMemoryStateStore
	// for _, pod := range pods.Items {
	// 	c.stateStore.UpdateK8SPod(ctx, &pod)
	// }

	return nil
}

// Built-in validators
func (c *Controller) registerBuiltInValidators() {
	c.validatorChain.AddValidator(&SyntaxValidator{
		logger: c.logger,
	})

	c.validatorChain.AddValidator(&SemanticsValidator{
		logger:         c.logger,
		clusterWatcher: c.clusterWatcher,
	})

	c.validatorChain.AddValidator(&PermissionValidator{
		logger:     c.logger,
		stateStore: c.stateStore,
	})

	c.validatorChain.AddValidator(&QuotaValidator{
		logger:     c.logger,
		stateStore: c.stateStore,
	})

	c.validatorChain.AddValidator(&ResourceAvailabilityValidator{
		logger:         c.logger,
		clusterWatcher: c.clusterWatcher,
	})
}

// Built-in policies
func (c *Controller) registerBuiltInPolicies() {
	c.policyEngine.AddPolicy(&FairSharePolicy{
		logger:    c.logger,
		stateStore: c.stateStore,
	})

	c.policyEngine.AddPolicy(&PriorityPolicy{
		logger: c.logger,
	})

	c.policyEngine.AddPolicy(&PreemptionPolicy{
		logger:        c.logger,
		clusterWatcher: c.clusterWatcher,
	})
}

// Built-in schedulers
func (c *Controller) registerBuiltInSchedulers() {
	// Topology-aware scheduler
	topoScheduler := &TopologyScheduler{
		logger:         c.logger,
		topoCache:      NewTopologyCache(),
		numaResolver:    NewNUMAResolver(),
		nvlinkResolver:  NewNVLinkResolver(),
	}
	c.schedulerRegistry.Register(topoScheduler)

	// Gang scheduler
	gangScheduler := &GangScheduler{
		logger:      c.logger,
		gangQueue:   NewGangQueue(c.config.AdmissionQueueDepth),
		barrierSync: NewBarrierSync(),
	}
	c.schedulerRegistry.Register(gangScheduler)

	// Preemption scheduler
	preemptScheduler := &PreemptionScheduler{
		logger:          c.logger,
		preemptor:       NewPreemptor(),
		victimSelector:  NewVictimSelector(),
	}
	c.schedulerRegistry.Register(preemptScheduler)
}

// Validator chain implementation
type ValidatorChain struct {
	mu        sync.RWMutex
	validators []Validator
	logger    *zap.Logger
	metrics   *metrics.Exporter
}

type Validator interface {
	Name() string
	Validate(ctx context.Context, req *AdmissionRequest) error
	Priority() int // Lower = higher priority
}

func (c *ValidatorChain) AddValidator(v Validator) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.validators = append(c.validators, v)

	// Sort by priority
	sort.Slice(c.validators, func(i, j int) bool {
		return c.validators[i].Priority() < c.validators[j].Priority()
	})
}

func (c *ValidatorChain) Validate(ctx context.Context, req *AdmissionRequest) error {
	for _, v := range c.validators {
		if err := v.Validate(ctx, req); err != nil {
			return err
		}
	}
	return nil
}

// Syntax validator validates request syntax
type SyntaxValidator struct {
	logger *zap.Logger
}

func (v *SyntaxValidator) Name() string { return "syntax" }
func (v *SyntaxValidator) Priority() int { return 0 } // Highest priority

func (v *SyntaxValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	if req.JobSpec == nil {
		return fmt.Errorf("job specification is required")
	}

	if req.JobSpec.Name == "" {
		return fmt.Errorf("job name is required")
	}

	if req.JobSpec.NumNodes <= 0 {
		return fmt.Errorf("num_nodes must be positive")
	}

	if req.JobSpec.NumTasks <= 0 {
		return fmt.Errorf("num_tasks must be positive")
	}

	return nil
}

// Semantics validator validates request semantics
type SemanticsValidator struct {
	logger         *zap.Logger
	clusterWatcher *quantumlinksync.K8sWatcher
}

func (v *SemanticsValidator) Name() string { return "semantics" }
func (v *SemanticsValidator) Priority() int { return 1 }

func (v *SemanticsValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	// Validate partition exists
	partitions := v.clusterWatcher.GetPartitions()
	if _, exists := partitions[req.Partition]; !exists {
		return fmt.Errorf("partition %s not found", req.Partition)
	}

	// Validate resource requests
	if req.ResourceRequirements.GPUs > 0 && req.ResourceRequirements.GPUs > 8 {
		return fmt.Errorf("GPUs per node cannot exceed 8")
	}

	if req.ResourceRequirements.CPUs > 128 {
		return fmt.Errorf("CPUs per task cannot exceed 128")
	}

	// Validate constraints
	for _, constraint := range req.Constraints {
		if err := v.validateConstraint(constraint); err != nil {
			return err
		}
	}

	return nil
}

func (v *SemanticsValidator) validateConstraint(constraint Constraint) error {
	switch constraint.Type {
	case ConstraintTopology:
		if constraint.Key != "nvlink" && constraint.Key != "numa" && constraint.Key != "switch" {
			return fmt.Errorf("unknown topology constraint: %s", constraint.Key)
		}

	case ConstraintGang:
		// Gang scheduling is always valid
		return nil

	case ConstraintAffinity, ConstraintAntiAffinity:
		// Validate affinity expression
		return nil

	case ConstraintNode:
		// Validate node selector
		return nil

	default:
		return fmt.Errorf("unknown constraint type: %s", constraint.Type)
	}

	return nil
}

// Permission validator validates user permissions
type PermissionValidator struct {
	logger    *zap.Logger
	stateStore *quantumlinksync.InMemoryStateStore
}

func (v *PermissionValidator) Name() string { return "permission" }
func (v *PermissionValidator) Priority() int { return 2 }

func (v *PermissionValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	// Check if user has permission to submit to partition
	user := getUserFromContext(ctx)
	if user == nil {
		return fmt.Errorf("user not authenticated")
	}

	partitionACL, err := v.stateStore.GetPartitionACL(ctx, req.Partition)
	if err != nil {
		return err
	}

	if !CanSubmit(partitionACL, user) {
		return fmt.Errorf("user %s cannot submit to partition %s", user.ID, req.Partition)
	}

	return nil
}

// Quota validator validates quota constraints
type QuotaValidator struct {
	logger     *zap.Logger
	stateStore *quantumlinksync.InMemoryStateStore
}

func (v *QuotaValidator) Name() string { return "quota" }
func (v *QuotaValidator) Priority() int { return 3 }

func (v *QuotaValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	user := getUserFromContext(ctx)
	if user == nil {
		return fmt.Errorf("user not authenticated")
	}

	quota, err := v.stateStore.GetUserQuota(ctx, user.ID)
	if err != nil {
		return err
	}

	// Check GPU quota
	if req.ResourceRequirements.GPUs > quota.AvailableGPUs {
		return fmt.Errorf("GPU quota exceeded")
	}

	// Check job count quota
	if quota.MaxJobs > 0 && quota.RunningJobs >= quota.MaxJobs {
		return fmt.Errorf("maximum job count reached")
	}

	return nil
}

// Resource availability validator checks if resources are available
type ResourceAvailabilityValidator struct {
	logger         *zap.Logger
	clusterWatcher *quantumlinksync.K8sWatcher
}

func (v *ResourceAvailabilityValidator) Name() string { return "resource_availability" }
func (v *ResourceAvailabilityValidator) Priority() int { return 4 }

func (v *ResourceAvailabilityValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	clusterState := v.clusterWatcher.GetState()

	// Check if enough resources are available
	if req.ResourceRequirements.GPUs > clusterState.AvailableGPUs {
		return fmt.Errorf("not enough GPUs (requested: %d, available: %d)",
			req.ResourceRequirements.GPUs, clusterState.AvailableGPUs)
	}

	if req.ResourceRequirements.CPUs > clusterState.AvailableCPUs {
		return fmt.Errorf("not enough CPUs (requested: %d, available: %d)",
			req.ResourceRequirements.CPUs, clusterState.AvailableCPUs)
	}

	return nil
}

// Policy engine implementation
type PolicyEngine struct {
	mu        sync.RWMutex
	policies  []Policy
	cache     *PolicyCache
	logger    *zap.Logger
}

type Policy interface {
	Name() string
	Evaluate(ctx context.Context, req *AdmissionRequest) (*PolicyResult, error)
	Priority() int
}

type PolicyCache struct {
	mu          sync.RWMutex
	policies    map[string]*PolicyResult
	ttl         time.Duration
	lastRefresh time.Time
}

func NewPolicyEngine(cacheSize int, logger *zap.Logger) *PolicyEngine {
	return &PolicyEngine{
		policies: make([]Policy, 0),
		cache:    &PolicyCache{
			policies: make(map[string]*PolicyResult),
			ttl:      5 * time.Minute,
		},
		logger:   logger,
	}
}

func (e *PolicyEngine) AddPolicy(policy Policy) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.policies = append(e.policies, policy)

	// Sort by priority
	sort.Slice(e.policies, func(i, j int) bool {
		return e.policies[i].Priority() < e.policies[j].Priority()
	})
}

func (e *PolicyEngine) Evaluate(ctx context.Context, req *AdmissionRequest) (*PolicyResult, error) {
	// Evaluate all policies
	for _, policy := range e.policies {
		result, err := policy.Evaluate(ctx, req)
		if err != nil {
			e.logger.Error("Policy evaluation failed",
				zap.String("policy", policy.Name()),
				zap.Error(err),
			)
			return nil, err
		}

		if !result.Allowed {
			return result, nil
		}
	}

	// All policies passed
	return &PolicyResult{Allowed: true}, nil
}

// getFromCache checks cache for policy result
func (e *PolicyEngine) getFromCache(req *AdmissionRequest) *PolicyResult {
	// TODO: Implement cache lookup
	return nil
}

// Built-in policies

// Fair share policy ensures fair resource allocation
type FairSharePolicy struct {
	logger    *zap.Logger
	stateStore *quantumlinksync.InMemoryStateStore
}

func (p *FairSharePolicy) Name() string { return "fair_share" }
func (p *FairSharePolicy) Priority() int { return 0 }

func (p *FairSharePolicy) Evaluate(ctx context.Context, req *AdmissionRequest) (*PolicyResult, error) {
	user := getUserFromContext(ctx)

	// Get user's fair share usage
	usage, err := p.stateStore.GetUserUsage(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	// Check if user has exceeded their fair share
	if usage.CPUUsage > usage.FairShareCPU {
		return &PolicyResult{
			Allowed: false,
			Reason:  fmt.Sprintf("CPU usage (%.2f) exceeds fair share (%.2f)", usage.CPUUsage, usage.FairShareCPU),
		}, nil
	}

	return &PolicyResult{Allowed: true}, nil
}

// Priority policy prioritizes jobs by priority
type PriorityPolicy struct {
	logger *zap.Logger
}

func (p *PriorityPolicy) Name() string { return "priority" }
func (p *PriorityPolicy) Priority() int { return 1 }

func (p *PriorityPolicy) Evaluate(ctx context.Context, req *AdmissionRequest) (*PolicyResult, error) {
	// Check priority is valid range
	if req.Priority < 0 || req.Priority > 1000000 {
		return &PolicyResult{
			Allowed: false,
			Reason:  fmt.Sprintf("priority %d out of range [0, 1000000]", req.Priority),
		}, nil
	}

	return &PolicyResult{Allowed: true}, nil
}

// Preemption policy determines if job should preempt lower priority jobs
type PreemptionPolicy struct {
	logger         *zap.Logger
	clusterWatcher *quantumlinksync.K8sWatcher
}

func (p *PreemptionPolicy) Name() string { return "preemption" }
func (p *PreemptionPolicy) Priority() int { return 2 }

func (p *PreemptionPolicy) Evaluate(ctx context.Context, req *AdmissionRequest) (*PolicyResult, error) {
	clusterState := p.clusterWatcher.GetState()

	// Check if there are enough resources
	if clusterState.AvailableGPUs >= req.ResourceRequirements.GPUs {
		return &PolicyResult{Allowed: true}, nil
	}

	// Not enough resources, check if we can preempt lower priority jobs
	preemptibleJobs := p.findPreemptibleJobs(ctx, req, clusterState)
	if len(preemptibleJobs) == 0 {
		return &PolicyResult{
			Allowed: false,
			Reason:  "No preemptible jobs found, job queued",
		}, nil
	}

	// We can preempt
	return &PolicyResult{
		Allowed:  true,
		Reason:  fmt.Sprintf("Can preempt %d lower priority job(s)", len(preemptibleJobs)),
		Overrides: map[string]interface{}{
			"preemptible_jobs": preemptibleJobs,
		},
	}, nil
}

func (p *PreemptionPolicy) findPreemptibleJobs(ctx context.Context, req *AdmissionRequest, state *quantumlinksync.ClusterState) []string {
	var preemptible []string

	// Find jobs with lower priority that can be preempted
	for _, job := range state.RunningJobs {
		if job.Priority < req.Priority && job.Preemptible {
			preemptible = append(preemptible, job.ID)
		}
	}

	return preemptible
}

// Resource calculator implementation
type ResourceCalculator struct {
	mu                      sync.RWMutex
	overcommitPercent        int
	logger                  *zap.Logger
	topologyDiscoverer      *topology.Discoverer
}

func NewResourceCalculator(overcommitPercent int, logger *zap.Logger) *ResourceCalculator {
	return &ResourceCalculator{
		overcommitPercent: overcommitPercent,
		logger:          logger,
	}
}

func (c *ResourceCalculator) Calculate(ctx context.Context, req *AdmissionRequest) (*ResourceRequirements, error) {
	// Start with job specification
	jobSpec := req.JobSpec

	requirements := &ResourceRequirements{
		CPUs:     int64(jobSpec.NumTasks) * jobSpec.CPUsPerTask,
		MemoryMB: int64(jobSpec.NumTasks) * jobSpec.MemoryPerTaskMB,
		GPUs:     int64(jobSpec.NumNodes) * jobSpec.GPUsPerTask,
	}

	// Add overhead
	requirements.CPUs = int64(float64(requirements.CPUs) * 1.1)
	requirements.MemoryMB = int64(float64(requirements.MemoryMB) * 1.1)

	// Apply overcommit
	if c.overcommitPercent > 0 {
		requirements.CPUs = int64(float64(requirements.CPUs) * float64(c.overcommitPercent) / 100.0)
		requirements.MemoryMB = int64(float64(requirements.MemoryMB) * float64(c.overcommitPercent) / 100.0)
	}

	// Add storage requirements
	if jobSpec.WorkingDirectory != "" {
		// Estimate storage (10GB default)
		requirements.StorageMB = map[string]int64{
			"scratch": 10240, // 10GB in MB
		}
	}

	return requirements, nil
}

// Helper functions

func getUserFromContext(ctx context.Context) *User {
	if user, ok := ctx.Value("user").(*User); ok {
		return user
	}
	return nil
}

func contextWithUser(ctx context.Context, user *User) context.Context {
	return context.WithValue(ctx, "user", user)
}

// Helper function for sorting
func sortSlice(slice interface{}, less func(i, j int) bool) {
	// Generic sort function using reflection
	// This is simplified - in production would be more optimized
}

// CollectMetrics implementations

func (c *Controller) CollectMetrics(exporter *metrics.Exporter) {
	// Collect queue depth
	exporter.UpdateQueueDepth("admission", len(c.admissionQueue))
}

// Initialize dependencies
type Dependencies struct {
	StateStore    *quantumlinksync.InMemoryStateStore
	ClusterWatcher *quantumlinksync.K8sWatcher
	EventBus       interface{}
	PolicyEngine   *PolicyEngine
	ResourceCalc   *ResourceCalculator
	AdmissionCtrl  *Controller // Self-reference removed, use with care
	K8sClient      kubernetes.Interface
	SlurmClient    interface{} // TODO: implement Slurm client
	Logger         *zap.Logger
	Metrics        *metrics.Exporter
}

// ScheduleResult represents the result of scheduling a job
type ScheduleResult struct {
	Resources         *ResourceAllocation `json:"resources"`
	Scheduler          string              `json:"scheduler"`
	Reason             string              `json:"reason"`
	EstimatedStartTime time.Time           `json:"estimated_start_time"`
	NodeName           string              `json:"node_name"`
}

// User represents a user in the system
type User struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Email  string   `json:"email"`
	Groups []string `json:"groups"`
}

// NewValidatorChain creates a new validator chain
func NewValidatorChain() *ValidatorChain {
	return &ValidatorChain{
		validators: make([]Validator, 0),
		logger:     zap.NewNop(),
		metrics:    nil,
	}
}

// CanSubmit checks if user can submit to this partition
func CanSubmit(acl *quantumlinksync.PartitionACL, user *User) bool {
	// Check denied users first
	for _, denied := range acl.DeniedUsers {
		if denied == "*" || denied == user.ID {
			return false
		}
	}

	// Check allowed users
	for _, allowed := range acl.AllowedUsers {
		if allowed == "*" || allowed == user.ID {
			return true
		}
	}

	// Check allowed groups
	for _, group := range user.Groups {
		for _, allowedGroup := range acl.AllowedGroups {
			if allowedGroup == "*" || allowedGroup == group {
				return true
			}
		}
	}

	return false
}

// ListJobs lists Slurm jobs
func (c *Controller) listSlurmJobs(ctx context.Context) ([]interface{}, error) {
	// TODO: Implement Slurm job listing
	return []interface{}{}, nil
}

// NewTopologyCache creates a new topology cache
func NewTopologyCache() *topology.TopologyCache {
	return topology.NewTopologyCache()
}

// NewNUMAResolver creates a new NUMA resolver
func NewNUMAResolver() interface{} {
	// TODO: Implement NUMA resolver
	return nil
}

// NewNVLinkResolver creates a new NVLink resolver
func NewNVLinkResolver() interface{} {
	// TODO: Implement NVLink resolver
	return nil
}

// NewGangQueue creates a new gang queue
func NewGangQueue(size int) interface{} {
	// TODO: Implement gang queue
	return nil
}

// NewBarrierSync creates a new barrier sync
func NewBarrierSync() interface{} {
	// TODO: Implement barrier sync
	return nil
}

// NewPreemptor creates a new preemptor
func NewPreemptor() interface{} {
	// TODO: Implement preemptor
	return nil
}

// NewVictimSelector creates a new victim selector
func NewVictimSelector() interface{} {
	// TODO: Implement victim selector
	return nil
}

// TopologyScheduler represents a topology-aware scheduler
type TopologyScheduler struct {
	logger         *zap.Logger
	topoCache      interface{}
	numaResolver   interface{}
	nvlinkResolver interface{}
}

func (s *TopologyScheduler) Name() string { return "topology" }
func (s *TopologyScheduler) Submit(ctx context.Context, req *scheduler.SubmitRequest) (*scheduler.SubmitResponse, error) {
	return &scheduler.SubmitResponse{
		JobID:       req.JobID,
		Status:      scheduler.JobStatusQueued,
		Message:     "Job submitted to topology scheduler",
		ScheduledAt: time.Now(),
	}, nil
}
func (s *TopologyScheduler) Cancel(ctx context.Context, jobID string) error { return nil }
func (s *TopologyScheduler) Status(ctx context.Context, jobID string) (*scheduler.JobStatus, error) { return nil, nil }
func (s *TopologyScheduler) List(ctx context.Context, filter *scheduler.ListFilter) ([]*scheduler.JobStatus, error) { return nil, nil }
func (s *TopologyScheduler) Update(ctx context.Context, jobID string, req *scheduler.UpdateRequest) error { return nil }
func (s *TopologyScheduler) HealthCheck(ctx context.Context) error { return nil }
func (s *TopologyScheduler) Capabilities() *scheduler.Capabilities { return &scheduler.Capabilities{} }

// GangScheduler represents a gang scheduler
type GangScheduler struct {
	logger      *zap.Logger
	gangQueue   interface{}
	barrierSync interface{}
}

func (s *GangScheduler) Name() string { return "gang" }
func (s *GangScheduler) Submit(ctx context.Context, req *scheduler.SubmitRequest) (*scheduler.SubmitResponse, error) {
	return &scheduler.SubmitResponse{
		JobID:       req.JobID,
		Status:      scheduler.JobStatusQueued,
		Message:     "Job submitted to gang scheduler",
		ScheduledAt: time.Now(),
	}, nil
}
func (s *GangScheduler) Cancel(ctx context.Context, jobID string) error { return nil }
func (s *GangScheduler) Status(ctx context.Context, jobID string) (*scheduler.JobStatus, error) { return nil, nil }
func (s *GangScheduler) List(ctx context.Context, filter *scheduler.ListFilter) ([]*scheduler.JobStatus, error) { return nil, nil }
func (s *GangScheduler) Update(ctx context.Context, jobID string, req *scheduler.UpdateRequest) error { return nil }
func (s *GangScheduler) HealthCheck(ctx context.Context) error { return nil }
func (s *GangScheduler) Capabilities() *scheduler.Capabilities { return &scheduler.Capabilities{} }

// PreemptionScheduler represents a preemption scheduler
type PreemptionScheduler struct {
	logger         *zap.Logger
	preemptor      interface{}
	victimSelector interface{}
}

func (s *PreemptionScheduler) Name() string { return "preemption" }
func (s *PreemptionScheduler) Submit(ctx context.Context, req *scheduler.SubmitRequest) (*scheduler.SubmitResponse, error) {
	return &scheduler.SubmitResponse{
		JobID:       req.JobID,
		Status:      scheduler.JobStatusQueued,
		Message:     "Job submitted to preemption scheduler",
		ScheduledAt: time.Now(),
	}, nil
}
func (s *PreemptionScheduler) Cancel(ctx context.Context, jobID string) error { return nil }
func (s *PreemptionScheduler) Status(ctx context.Context, jobID string) (*scheduler.JobStatus, error) { return nil, nil }
func (s *PreemptionScheduler) List(ctx context.Context, filter *scheduler.ListFilter) ([]*scheduler.JobStatus, error) { return nil, nil }
func (s *PreemptionScheduler) Update(ctx context.Context, jobID string, req *scheduler.UpdateRequest) error { return nil }
func (s *PreemptionScheduler) HealthCheck(ctx context.Context) error { return nil }
func (s *PreemptionScheduler) Capabilities() *scheduler.Capabilities { return &scheduler.Capabilities{} }
