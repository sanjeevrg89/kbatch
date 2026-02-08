package meta

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// Scheduler is the meta-scheduler that orchestrates multiple schedulers.
type Scheduler struct {
	// config is the scheduler configuration
	config *MetaSchedulerConfig
	// schedulers are managed schedulers
	schedulers map[SchedulerName]*schedulerInstance
	// k8sClient is the Kubernetes client
	k8sClient *kubernetes.Clientset
	// restConfig is the Kubernetes REST config
	restConfig *rest.Config
	// logger for logging
	logger *zap.Logger
	// mu protects scheduler state
	mu sync.RWMutex
	// workloadIndex tracks workload to scheduler mapping
	workloadIndex map[string]SchedulerName
	// selector for scheduler selection
	selector *SchedulerSelector
	// monitor for health checking
	monitor *healthMonitor
}

// schedulerInstance represents an active scheduler instance.
type schedulerInstance struct {
	// config is the scheduler configuration
	config SchedulerConfig
	// status is the current status
	status SchedulerStatus
	// lastHealthCheck timestamp
	lastHealthCheck time.Time
	// consecutiveFailures count
	consecutiveFailures int32
}

// NewScheduler creates a new meta-scheduler.
func NewScheduler(config *MetaSchedulerConfig, opts ...SchedulerOption) (*Scheduler, error) {
	if config == nil {
		config = DefaultConfig()
	}

	s := &Scheduler{
		config:         config,
		schedulers:     make(map[SchedulerName]*schedulerInstance),
		workloadIndex:  make(map[string]SchedulerName),
		logger:         zap.NewNop(),
	}

	// Apply options
	for _, opt := range opts {
		opt(s)
	}

	// Initialize scheduler instances
	for _, sc := range config.Schedulers {
		if sc.Enabled {
			s.schedulers[sc.Name] = &schedulerInstance{
				config: sc,
				status: SchedulerStatus{
					Name:           sc.Name,
					Healthy:        true,
					LastHealthCheck: time.Now(),
				},
			}
		}
	}

	// Create scheduler selector
	s.selector = NewSchedulerSelector(config.SelectionPolicy)

	// Create health monitor
	if config.HealthCheckInterval > 0 {
		s.monitor = newHealthMonitor(s, config.HealthCheckInterval, s.logger)
	}

	return s, nil
}

// SchedulerOption configures the scheduler.
type SchedulerOption func(*Scheduler)

// WithKubernetesClient sets the Kubernetes client.
func WithKubernetesClient(client *kubernetes.Clientset) SchedulerOption {
	return func(s *Scheduler) {
		s.k8sClient = client
	}
}

// WithRESTConfig sets the REST config.
func WithRESTConfig(config *rest.Config) SchedulerOption {
	return func(s *Scheduler) {
		s.restConfig = config
	}
}

// WithLogger sets the logger.
func WithLogger(logger *zap.Logger) SchedulerOption {
	return func(s *Scheduler) {
		s.logger = logger
	}
}

// DefaultConfig creates a default meta-scheduler configuration.
func DefaultConfig() *MetaSchedulerConfig {
	return &MetaSchedulerConfig{
		Schedulers: []SchedulerConfig{
			{
				Name:              SchedulerVolcano,
				Enabled:           true,
				Weight:            100,
				SupportedWorkloadTypes: []WorkloadType{
					WorkloadTypeMPI,
					WorkloadTypeTensorFlow,
					WorkloadTypePyTorch,
				},
				Features: map[string]bool{
					"gang-scheduling":   true,
					"fair-sharing":      true,
					"task-scheduling":   true,
					"queue-management":  true,
				},
			},
			{
				Name:              SchedulerKueue,
				Enabled:           true,
				Weight:            75,
				SupportedWorkloadTypes: []WorkloadType{
					WorkloadTypeBatch,
					WorkloadTypeService,
				},
				Features: map[string]bool{
					"cluster-admission": true,
					"quota-management":  true,
					"fair-sharing":      true,
				},
			},
			{
				Name:              SchedulerYuniKorn,
				Enabled:           true,
				Weight:            75,
				SupportedWorkloadTypes: []WorkloadType{
					WorkloadTypeSpark,
				},
				Features: map[string]bool{
					"multi-tenant":   true,
					"resource-fairness": true,
					"gang-scheduling": true,
				},
			},
		},
		DefaultScheduler:    SchedulerVolcano,
		FailoverEnabled:     true,
		HealthCheckInterval: 30 * time.Second,
		SelectionPolicy: SelectionPolicy{
			Mode: SelectionModeScore,
			Weights: SelectionWeights{
				WorkloadTypeMatch:     40.0,
				ResourceAvailability:  30.0,
				SchedulerHealth:       20.0,
				UserPreference:        10.0,
			},
			Thresholds: SelectionThresholds{
				MinHealthScore:          50.0,
				MinResourceAvailability: 10.0,
			},
		},
		MetricsEnabled: true,
	}
}

// Start starts the meta-scheduler.
func (s *Scheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.logger.Info("Starting meta-scheduler",
		zap.Int("schedulers", len(s.schedulers)),
		zap.String("default", string(s.config.DefaultScheduler)))

	// Start health monitor
	if s.monitor != nil {
		go s.monitor.Start(ctx)
	}

	return nil
}

// Stop stops the meta-scheduler.
func (s *Scheduler) Stop(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.logger.Info("Stopping meta-scheduler")

	// Stop health monitor
	if s.monitor != nil {
		s.monitor.Stop()
	}

	return nil
}

// Submit submits a workload to the meta-scheduler.
func (s *Scheduler) Submit(ctx context.Context, workload *Workload) (*SubmitResult, error) {
	s.logger.Info("Submitting workload",
		zap.String("name", workload.Name),
		zap.String("type", string(workload.Type)),
		zap.Int32("priority", workload.Priority))

	// Select scheduler
	result, err := s.selectScheduler(ctx, workload)
	if err != nil {
		return nil, fmt.Errorf("failed to select scheduler: %w", err)
	}

	s.logger.Info("Selected scheduler",
		zap.String("scheduler", string(result.Selected)),
		zap.String("reason", result.Reason),
		zap.Float64("score", result.Score))

	// Submit to selected scheduler
	submitResult, err := s.submitToScheduler(ctx, workload, result.Selected)
	if err != nil {
		// Attempt failover if enabled
		if s.config.FailoverEnabled {
			failoverResult := s.attemptFailover(ctx, workload, result.Selected, err)
			return &SubmitResult{
				WorkloadID: workload.ID,
				Scheduler:  failoverResult.NewScheduler,
				Status:     WorkloadPhaseFailingOver,
				Message:    fmt.Sprintf("Failover to %s: %s", failoverResult.NewScheduler, failoverResult.Reason),
			}, nil
		}
		return nil, fmt.Errorf("failed to submit workload to %s: %w", result.Selected, err)
	}

	// Index workload
	s.mu.Lock()
	s.workloadIndex[workload.ID] = result.Selected
	s.mu.Unlock()

	return submitResult, nil
}

// selectScheduler selects the best scheduler for a workload.
func (s *Scheduler) selectScheduler(ctx context.Context, workload *Workload) (*SchedulerSelectionResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// If workload specifies a scheduler, use it
	if workload.SchedulingPolicy.Scheduler != "" {
		if _, ok := s.schedulers[workload.SchedulingPolicy.Scheduler]; !ok {
			return nil, fmt.Errorf("specified scheduler %s not available", workload.SchedulingPolicy.Scheduler)
		}
		return &SchedulerSelectionResult{
			Selected: workload.SchedulingPolicy.Scheduler,
			Reason:   "User-specified scheduler",
			Score:    100.0,
		}, nil
	}

	// Use selector to choose scheduler
	candidates := s.getCandidateSchedulers()
	return s.selector.Select(ctx, workload, candidates, s.schedulers)
}

// getCandidateSchedulers returns healthy schedulers as candidates.
func (s *Scheduler) getCandidateSchedulers() []SchedulerName {
	var candidates []SchedulerName
	for name, instance := range s.schedulers {
		if instance.status.Healthy {
			candidates = append(candidates, name)
		}
	}
	return candidates
}

// submitToScheduler submits workload to a specific scheduler.
func (s *Scheduler) submitToScheduler(ctx context.Context, workload *Workload, scheduler SchedulerName) (*SubmitResult, error) {
	_, ok := s.schedulers[scheduler]
	if !ok {
		return nil, fmt.Errorf("scheduler %s not found", scheduler)
	}

	s.logger.Debug("Submitting to scheduler",
		zap.String("scheduler", string(scheduler)),
		zap.String("workload", workload.Name))

	// Create workload manifest based on scheduler type
	_, err := s.createWorkloadManifest(workload, scheduler)
	if err != nil {
		return nil, fmt.Errorf("failed to create workload manifest: %w", err)
	}

	// Submit to Kubernetes
	// TODO: Implement actual submission based on scheduler type
	// For Volcano: create vcjob
	// For Kueue: create job with queue
	// For YuniKorn: create pod with scheduler annotation
	// For Symphony: create SymphonyJob CRD

	return &SubmitResult{
		WorkloadID: workload.ID,
		Scheduler:  scheduler,
		Status:     WorkloadPhaseScheduled,
		Message:    fmt.Sprintf("Submitted to %s scheduler", scheduler),
	}, nil
}

// createWorkloadManifest creates a workload manifest for the given scheduler.
func (s *Scheduler) createWorkloadManifest(workload *Workload, scheduler SchedulerName) (interface{}, error) {
	switch scheduler {
	case SchedulerVolcano:
		return s.createVolcanoJob(workload)
	case SchedulerKueue:
		return s.createKueueJob(workload)
	case SchedulerYuniKorn:
		return s.createYuniKornPod(workload)
	case SchedulerNative:
		return s.createNativeJob(workload)
	default:
		return nil, fmt.Errorf("unsupported scheduler: %s", scheduler)
	}
}

// Status returns the status of a workload.
func (s *Scheduler) Status(ctx context.Context, workloadID string) (*WorkloadStatus, error) {
	s.mu.RLock()
	scheduler, ok := s.workloadIndex[workloadID]
	s.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("workload %s not found", workloadID)
	}

	// Query the scheduler for workload status
	return s.getWorkloadStatusFromScheduler(ctx, workloadID, scheduler)
}

// getWorkloadStatusFromScheduler queries a specific scheduler for workload status.
func (s *Scheduler) getWorkloadStatusFromScheduler(ctx context.Context, workloadID string, scheduler SchedulerName) (*WorkloadStatus, error) {
	// TODO: Implement status query based on scheduler type
	return &WorkloadStatus{
		ID:       workloadID,
		Scheduler: scheduler,
		Phase:    WorkloadPhaseRunning,
		Message:  "Workload is running",
	}, nil
}

// attemptFailover attempts to failover workload to another scheduler.
func (s *Scheduler) attemptFailover(ctx context.Context, workload *Workload, failedScheduler SchedulerName, originalErr error) *FailoverResult {
	s.logger.Warn("Attempting failover",
		zap.String("workload", workload.ID),
		zap.String("from", string(failedScheduler)),
		zap.Error(originalErr))

	// Get backup schedulers
	instance := s.schedulers[failedScheduler]
	backupSchedulers := instance.config.FailoverPolicy.BackupSchedulers

	if len(backupSchedulers) == 0 {
		// Use all other schedulers as backups
		for name := range s.schedulers {
			if name != failedScheduler {
				backupSchedulers = append(backupSchedulers, name)
			}
		}
	}

	// Try each backup scheduler
	for _, backup := range backupSchedulers {
		backupInstance, ok := s.schedulers[backup]
		if !ok || !backupInstance.status.Healthy {
			continue
		}

		s.logger.Info("Attempting failover to backup scheduler",
			zap.String("backup", string(backup)))

		// Try submitting to backup
		_, err := s.submitToScheduler(ctx, workload, backup)
		if err == nil {
			// Update index
			s.mu.Lock()
			s.workloadIndex[workload.ID] = backup
			s.mu.Unlock()

			return &FailoverResult{
				OriginalScheduler: failedScheduler,
				NewScheduler:      backup,
				Reason:           fmt.Sprintf("Failed over from %s to %s", failedScheduler, backup),
				Success:          true,
				Message:          fmt.Sprintf("Successfully failed over to %s", backup),
			}
		}

		s.logger.Warn("Failover to backup failed",
			zap.String("backup", string(backup)),
			zap.Error(err))
	}

	return &FailoverResult{
		OriginalScheduler: failedScheduler,
		NewScheduler:      "",
		Reason:           "All backup schedulers failed",
		Success:          false,
		Message:          "No healthy backup schedulers available",
	}
}

// SchedulerStatus returns the status of all schedulers.
func (s *Scheduler) SchedulerStatus() map[SchedulerName]SchedulerStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	status := make(map[SchedulerName]SchedulerStatus)
	for name, instance := range s.schedulers {
		status[name] = instance.status
	}
	return status
}

// UpdateSchedulerHealth updates the health status of a scheduler.
func (s *Scheduler) UpdateSchedulerHealth(name SchedulerName, healthy bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	instance, ok := s.schedulers[name]
	if !ok {
		return
	}

	instance.status.Healthy = healthy
	instance.status.LastHealthCheck = time.Now()

	if !healthy {
		instance.consecutiveFailures++
	} else {
		instance.consecutiveFailures = 0
	}

	s.logger.Debug("Updated scheduler health",
		zap.String("scheduler", string(name)),
		zap.Bool("healthy", healthy),
		zap.Int32("consecutive_failures", instance.consecutiveFailures))
}

// IsHealthy returns whether the meta-scheduler is healthy.
func (s *Scheduler) IsHealthy() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.schedulers) == 0 {
		return false
	}

	// Consider healthy if at least one scheduler is healthy
	for _, instance := range s.schedulers {
		if instance.status.Healthy {
			return true
		}
	}

	return false
}

// GetScheduler returns a scheduler instance by name.
func (s *Scheduler) GetScheduler(name SchedulerName) (*SchedulerConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	instance, ok := s.schedulers[name]
	if !ok {
		return nil, false
	}
	return &instance.config, true
}

// AddScheduler adds a new scheduler to the meta-scheduler.
func (s *Scheduler) AddScheduler(config SchedulerConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.schedulers[config.Name]; ok {
		return fmt.Errorf("scheduler %s already exists", config.Name)
	}

	s.schedulers[config.Name] = &schedulerInstance{
		config: config,
		status: SchedulerStatus{
			Name:           config.Name,
			Healthy:        true,
			LastHealthCheck: time.Now(),
		},
	}

	s.logger.Info("Added scheduler",
		zap.String("scheduler", string(config.Name)))

	return nil
}

// RemoveScheduler removes a scheduler from the meta-scheduler.
func (s *Scheduler) RemoveScheduler(name SchedulerName) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.schedulers[name]; !ok {
		return fmt.Errorf("scheduler %s not found", name)
	}

	delete(s.schedulers, name)

	s.logger.Info("Removed scheduler",
		zap.String("scheduler", string(name)))

	return nil
}

// createVolcanoJob creates a Volcano Job manifest.
func (s *Scheduler) createVolcanoJob(workload *Workload) (interface{}, error) {
	// TODO: Implement Volcano Job creation
	return nil, fmt.Errorf("Volcano job creation not implemented")
}

// createKueueJob creates a Kueue-compatible Job manifest.
func (s *Scheduler) createKueueJob(workload *Workload) (interface{}, error) {
	// TODO: Implement Kueue Job creation
	return nil, fmt.Errorf("Kueue job creation not implemented")
}

// createYuniKornPod creates a YuniKorn-compatible Pod manifest.
func (s *Scheduler) createYuniKornPod(workload *Workload) (interface{}, error) {
	// TODO: Implement YuniKorn Pod creation
	return nil, fmt.Errorf("YuniKorn pod creation not implemented")
}

// createNativeJob creates a native Kubernetes Job manifest.
func (s *Scheduler) createNativeJob(workload *Workload) (interface{}, error) {
	// TODO: Implement native K8s Job creation
	return nil, fmt.Errorf("native job creation not implemented")
}

// healthMonitor monitors scheduler health.
type healthMonitor struct {
	scheduler *Scheduler
	interval  time.Duration
	logger   *zap.Logger
	stopCh   chan struct{}
}

func newHealthMonitor(scheduler *Scheduler, interval time.Duration, logger *zap.Logger) *healthMonitor {
	return &healthMonitor{
		scheduler: scheduler,
		interval:  interval,
		logger:    logger,
		stopCh:    make(chan struct{}),
	}
}

func (m *healthMonitor) Start(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()

	m.logger.Info("Starting health monitor",
		zap.Duration("interval", m.interval))

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.checkHealth(ctx)
		}
	}
}

func (m *healthMonitor) Stop() {
	close(m.stopCh)
}

func (m *healthMonitor) checkHealth(ctx context.Context) {
	// TODO: Implement actual health checks for each scheduler
	// This would involve checking:
	// - Scheduler pod status
	// - Scheduler API responsiveness
	// - Resource availability
}
