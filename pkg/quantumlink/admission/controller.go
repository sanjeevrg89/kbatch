// Package admission provides the core admission controller for QuantumLink
// This is the heart of the system - validates requests, enforces policies, makes admission decisions
package admission

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/quantum/quantum/pkg/quantumlink/api"
	"github.com/quantum/quantum/pkg/quantumlink/metrics"
	"github.com/quantum/quantum/pkg/quantumlink/scheduler"
	"github.com/quantum/quantum/pkg/quantumlink/state"
	"github.com/quantum/quantum/pkg/quantumlink/sync"
)

// Controller is the main admission controller
type Controller struct {
	mu               sync.RWMutex
	config           *Config
	validatorChain   *ValidatorChain
	policyEngine     *PolicyEngine
	resourceCalc     *ResourceCalculator
	schedulerRegistry *scheduler.Registry
	stateStore       *state.Store
	clusterWatcher    *sync.ClusterWatcher
	metrics          *metrics.Collector
	eventBus          *events.Bus
	logger           *zap.Logger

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
		validatorChain:    NewValidatorChain(logger),
		policyEngine:      NewPolicyEngine(config.PolicyCacheSize, logger),
		resourceCalc:      NewResourceCalculator(config.ResourceOvercommitPercent, logger),
		schedulerRegistry: scheduler.NewRegistry(logger),
		stateStore:        deps.StateStore,
		clusterWatcher:    deps.ClusterWatcher,
		metrics:           deps.Metrics,
		eventBus:          deps.EventBus,
		logger:            logger,
	}

	// Register built-in validators
	c.registerBuiltInValidators()

	// Register built-in policies
	c.registerBuiltInPolicies()

	// Register built-in schedulers
	c.registerBuiltInSchedulers()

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
				c.metrics.AdmissionFailed(req.RequestID, err)
			} else {
				c.metrics.AdmissionSucceeded(req.RequestID)
			}
		}
	}
}

// processAdmission processes a single admission request
func (c *Controller) processAdmission(ctx context.Context, req *AdmissionRequest) error {
	start := time.Now()

	// Update queue depth metric
	c.metrics.IncrementQueueDepth("admission")
	defer c.metrics.DecrementQueueDepth("admission")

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
	resourceReq, err := c.resourceCalc.Calculate(ctx, req)
	if err != nil {
		return c.rejectRequest(req, fmt.Sprintf("Resource calculation failed: %v", err))
	}

	// Step 4: Select scheduler and make scheduling decision
	scheduler, err := c.schedulerRegistry.Select(ctx, req)
	if err != nil {
		return c.rejectRequest(req, fmt.Sprintf("Scheduler selection failed: %v", err))
	}

	scheduleResult, err := scheduler.Schedule(ctx, &scheduler.ScheduleRequest{
		JobSpec:       req.JobSpec,
		ResourceReq:   resourceReq,
		Constraints:   req.Constraints,
		Priority:      req.Priority,
		ClusterState: c.clusterWatcher.GetState(),
	})

	if err != nil {
		return c.rejectRequest(req, fmt.Sprintf("Scheduling failed: %v", err))
	}

	// Step 5: Make admission decision
	decision := c.makeAdmissionDecision(ctx, req, policyResult, resourceReq, scheduleResult)

	duration := time.Since(start)
	c.metrics.RecordAdmissionLatency(duration)

	// Send response
	if req.ResponseChan != nil {
		select {
		case req.ResponseChan <- decision:
			c.logger.Debug("Admission decision sent",
				zap.String("request_id", req.RequestID),
				zap.String("decision", string(decision.Decision)),
				zap.Duration("duration", duration),
			)
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return nil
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
	scheduleResult *scheduler.ScheduleResult,
) *AdmissionDecision {
	decision := &AdmissionDecision{
		RequestID:     req.RequestID,
		Decision:     DecisionAdmit,
		Timestamp:    time.Now(),
		PolicyResult:  policyResult,
		Resources:    scheduleResult.Resources,
		Scheduler:     scheduleResult.Scheduler,
		Reason:        scheduleResult.Reason,
		EstimatedStartTime: scheduleResult.EstimatedStartTime,
	}

	// Double-check resource availability
	if !c.checkResourceAvailability(ctx, resourceReq) {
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
	clusterState := c.clusterWatcher.GetState()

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
	Decision           AdmissionDecision `json:"decision"`
	Timestamp          time.Time        `json:"timestamp"`
	PolicyResult       *PolicyResult    `json:"policy_result,omitempty"`
	Resources          *ResourceAllocation `json:"resources,omitempty"`
	Scheduler          string           `json:"scheduler,omitempty"`
	Reason              string           `json:"reason"`
	EstimatedStartTime  time.Time        `json:"estimated_start_time"`
	QueuePosition       int              `json:"queue_position"`
}

type AdmissionDecision int

const (
	DecisionAdmit    AdmissionDecision = iota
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
	c.queueDepth = promauto.NewGauge(prometheus.GaugeOpts{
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
			if err := c.policyEngine.Refresh(c.ctx); err != nil {
				c.logger.Error("Failed to refresh policies", zap.Error(err))
			}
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
	c.validatorChain.CollectMetrics(c.metrics)

	// Collect policy engine stats
	c.policyEngine.CollectMetrics(c.metrics)

	// Collect scheduler stats
	c.schedulerRegistry.CollectMetrics(c.metrics)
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
	jobs, err := c.slurmClient.ListJobs(ctx)
	if err != nil {
		return err
	}

	// Update internal state
	for _, job := range jobs {
		c.stateStore.UpdateSlurmJob(ctx, job)
	}

	return nil
}

// syncWithK8s synchronizes state with Kubernetes
func (c *Controller) syncWithK8s(ctx context.Context) error {
	// Query K8s for pod state
	pods, err := c.k8sClient.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	// Update internal state
	for _, pod := range pods.Items {
		c.stateStore.UpdateK8SPod(ctx, &pod)
	}

	return nil
}

// Built-in validators
func (c *Controller) registerBuiltInValidators() {
	c.validatorChain.AddValidator(&SyntaxValidator{
		logger: c.logger,
	})

	c.validatorChain.AddValidator(&SemanticsValidator{
		logger: c.logger,
	})

	c.validatorChain.AddValidator(&PermissionValidator{
		logger:    c.logger,
		stateStore: c.stateStore,
	})

	c.validatorChain.AddValidator(&QuotaValidator{
		logger:    c.logger,
		stateStore: c.stateStore,
	})

	c.validatorChain.AddValidator(&ResourceAvailabilityValidator{
		logger:        c.logger,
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
func (c) registerBuiltInSchedulers() {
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
	metrics   *metrics.Collector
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
		return errors.NewInvalid("job specification is required")
	}

	if req.JobSpec.Name == "" {
		return errors.NewInvalid("job name is required")
	}

	if req.JobSpec.NumNodes <= 0 {
		return errors.NewInvalid("num_nodes must be positive")
	}

	if req.JobSpec.NumTasks <= 0 {
		return errors.NewInvalid("num_tasks must be positive")
	}

	return nil
}

// Semantics validator validates request semantics
type SemanticsValidator struct {
	logger *zap.Logger
}

func (v *SemanticsValidator) Name() string { return "semantics" }
func (v *SemanticsValidator) Priority() int { return 1 }

func (v *SemanticsValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	// Validate partition exists
	partitions := c.clusterWatcher.GetPartitions()
	if _, exists := partitions[req.Partition]; !exists {
		return errors.NewNotFound(fmt.Sprintf("partition %s not found", req.Partition))
	}

	// Validate resource requests
	if req.ResourceRequirements.GPUs > 0 && req.ResourceRequirements.GPUs > 8 {
		return errors.NewInvalid("GPUs per node cannot exceed 8")
	}

	if req.ResourceRequirements.CPUs > 128 {
		return errors.NewInvalid("CPUs per task cannot exceed 128")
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
			return errors.NewInvalid(fmt.Sprintf("unknown topology constraint: %s", constraint.Key))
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
		return errors.NewInvalid(fmt.Sprintf("unknown constraint type: %s", constraint.Type))
	}

	return nil
}

// Permission validator validates user permissions
type PermissionValidator struct {
	logger    *zap.Logger
	stateStore *state.Store
}

func (v *PermissionValidator) Name() string { return "permission" }
func (v *PermissionValidator) Priority() int { return 2 }

func (v *PermissionValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	// Check if user has permission to submit to partition
	user := getUserFromContext(ctx)
	if user == nil {
		return errors.NewUnauthenticated("user not authenticated")
	}

	partitionACL, err := v.stateStore.GetPartitionACL(ctx, req.Partition)
	if err != nil {
		return err
	}

	if !partitionACL.CanSubmit(user) {
		return errors.NewPermissionDenied(fmt.Sprintf("user %s cannot submit to partition %s", user.ID, req.Partition))
	}

	return nil
}

// Quota validator validates quota constraints
type QuotaValidator struct {
	logger    *zap.Logger
	stateStore *state.Store
}

func (v *QuotaValidator) Name() string { return "quota" }
func (v *QuotaValidator) Priority() int { return 3 }

func (v *QuotaValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	user := getUserFromContext(ctx)
	if user == nil {
		return errors.NewUnauthenticated("user not authenticated")
	}

	quota, err := v.stateStore.GetUserQuota(ctx, user.ID)
	if err != nil {
		return err
	}

	// Check GPU quota
	if req.ResourceRequirements.GPUs > quota.AvailableGPUs {
		return errors.NewResourceExhausted("GPU quota exceeded")
	}

	// Check job count quota
	if quota.MaxJobs > 0 && quota.RunningJobs >= quota.MaxJobs {
		return errors.NewResourceExhausted("maximum job count reached")
	}

	return nil
}

// Resource availability validator checks if resources are available
type ResourceAvailabilityValidator struct {
	logger         *zap.Logger
	clusterWatcher *sync.ClusterWatcher
}

func (v *ResourceAvailabilityValidator) Name() string { return "resource_availability" }
func (v *ResourceAvailabilityValidator) Priority() int { return 4 }

func (v *ResourceAvailabilityValidator) Validate(ctx context.Context, req *AdmissionRequest) error {
	clusterState := v.clusterWatcher.GetState()

	// Check if enough resources are available
	if req.ResourceRequirements.GPUs > clusterState.AvailableGPUs {
		return errors.NewResourceExhausted(fmt.Sprintf("not enough GPUs (requested: %d, available: %d)",
			req.ResourceRequirements.GPUs, clusterState.AvailableGPUs))
	}

	if req.ResourceRequirements.CPUs > clusterState.AvailableCPUs {
		return errors.NewResourceExhausted(fmt.Sprintf("not enough CPUs (requested: %d, available: %d)",
			req.ResourceRequirements.CPUs, clusterState.AvailableCPUs))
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
	// Check cache first
	if result := e.getFromCache(req); result != nil {
		return result, nil
	}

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

// Built-in policies

// Fair share policy ensures fair resource allocation
type FairSharePolicy struct {
	logger    *zap.Logger
	stateStore *state.Store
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
		}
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
		}
	}

	return &PolicyResult{Allowed: true}, nil
}

// Preemption policy determines if job should preempt lower priority jobs
type PreemptionPolicy struct {
	logger         *zap.Logger
	clusterWatcher *sync.ClusterWatcher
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
		}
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

func (p *PreemptionPolicy) findPreemptibleJobs(ctx context.Context, req *AdmissionRequest, state *ClusterState) []string {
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
	req := req.JobSpec

	requirements := &ResourceRequirements{
		CPUs:     int64(req.NumTasks * req.CPUsPerTask),
		MemoryMB: int64(req.NumTasks * req.MemoryPerTaskMB),
		GPUs:     int64(req.NumNodes * req.GPUsPerTask),
	}

	// Add overhead
	requirements.CPUs = int64(float64(requirements.CPUs) * 1.1)
	requirements.MemoryMB = int64(float64(requirements.MemoryMB) * 1.1)

	// Apply overcommit
	if c.overcommitPercent > 0 {
		requirements.CPUs = int64(float64(requirements.CPUs) * float64(c.overcommitPercent) / 100.0
		requirements.MemoryMB = int64(float64(requirements.MemoryMB) * float64(c.overcommitPercent) / 100.0
	}

	// Add storage requirements
	if req.WorkingDirectory != "" {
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

func (c *Controller) CollectMetrics(metrics *metrics.Collector) {
	// Collect queue depth
	metrics.SetGauge("admission_queue_depth", float64(len(c.admissionQueue)))
}

// Initialize dependencies
type Dependencies struct {
	StateStore       *state.Store
	ClusterWatcher  *sync.ClusterWatcher
	EventBus         *events.Bus
	PolicyEngine     *PolicyEngine
	ResourceCalc     *ResourceCalculator
	AdmissionCtrl    *admission.Controller
	SlurmClient     *slurm.Client
	K8sClient       kubernetes.Interface
	Logger           *zap.Logger
	Metrics          *metrics.Collector
}
