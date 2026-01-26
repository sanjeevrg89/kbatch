// Package scheduler provides elastic training capabilities.
// Enables dynamic scaling of training workers mid-job for better spot utilization.
package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ElasticPolicy defines the elastic scaling policy
type ElasticPolicy string

const (
	// ElasticManual - manual scaling only
	ElasticManual ElasticPolicy = "manual"

	// ElasticAuto - automatic scaling based on resource availability
	ElasticAuto ElasticPolicy = "auto"

	// ElasticSpotAware - scale based on spot instance availability
	ElasticSpotAware ElasticPolicy = "spot-aware"

	// ElasticCostAware - scale to minimize cost while meeting SLO
	ElasticCostAware ElasticPolicy = "cost-aware"
)

// ElasticTrainingConfig configures elastic training
type ElasticTrainingConfig struct {
	Enabled           bool          `json:"enabled"`
	Policy            ElasticPolicy `json:"policy"`
	MinWorkers        int           `json:"min_workers"`
	MaxWorkers        int           `json:"max_workers"`
	TargetWorkers     int           `json:"target_workers"`
	ScaleUpCooldown   time.Duration `json:"scale_up_cooldown"`
	ScaleDownCooldown time.Duration `json:"scale_down_cooldown"`

	// Spot instance settings
	SpotTolerance     float64       `json:"spot_tolerance"`      // 0-1, how much spot interruption to tolerate
	FallbackToOnDemand bool         `json:"fallback_to_on_demand"`

	// Checkpointing
	CheckpointOnScale bool          `json:"checkpoint_on_scale"` // Checkpoint before scaling
	CheckpointInterval time.Duration `json:"checkpoint_interval"`

	// Framework-specific
	Framework         string        `json:"framework"`           // pytorch, horovod, tensorflow
	RendezvousBackend string        `json:"rendezvous_backend"`  // etcd, c10d
}

// ElasticJob represents an elastic training job
type ElasticJob struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	Namespace        string                 `json:"namespace"`
	Config           ElasticTrainingConfig  `json:"config"`

	// Current state
	CurrentWorkers   int                    `json:"current_workers"`
	TargetWorkers    int                    `json:"target_workers"`
	Status           ElasticJobStatus       `json:"status"`

	// Worker tracking
	Workers          map[string]*ElasticWorker `json:"workers"`

	// Scaling history
	ScaleEvents      []ScaleEvent           `json:"scale_events"`
	LastScaleTime    time.Time              `json:"last_scale_time"`

	// Checkpoint info
	LastCheckpoint   *CheckpointInfo        `json:"last_checkpoint,omitempty"`

	// Metrics
	Metrics          *ElasticJobMetrics     `json:"metrics"`

	// Timestamps
	CreatedAt        time.Time              `json:"created_at"`
	StartedAt        time.Time              `json:"started_at,omitempty"`
}

// ElasticJobStatus represents job status
type ElasticJobStatus string

const (
	ElasticJobPending   ElasticJobStatus = "pending"
	ElasticJobScaling   ElasticJobStatus = "scaling"
	ElasticJobRunning   ElasticJobStatus = "running"
	ElasticJobCompleted ElasticJobStatus = "completed"
	ElasticJobFailed    ElasticJobStatus = "failed"
)

// ElasticWorker represents a worker in an elastic job
type ElasticWorker struct {
	ID          string            `json:"id"`
	Rank        int               `json:"rank"`
	NodeName    string            `json:"node_name"`
	PodName     string            `json:"pod_name"`
	GPUs        int               `json:"gpus"`
	Status      string            `json:"status"` // pending, running, terminated
	IsSpot      bool              `json:"is_spot"`
	StartedAt   time.Time         `json:"started_at"`
	TerminatedAt time.Time        `json:"terminated_at,omitempty"`
}

// ScaleEvent records a scaling event
type ScaleEvent struct {
	Timestamp    time.Time `json:"timestamp"`
	FromWorkers  int       `json:"from_workers"`
	ToWorkers    int       `json:"to_workers"`
	Reason       string    `json:"reason"`
	Success      bool      `json:"success"`
	Duration     string    `json:"duration,omitempty"`
}

// CheckpointInfo contains checkpoint information
type CheckpointInfo struct {
	Path        string    `json:"path"`
	Step        int64     `json:"step"`
	Epoch       int       `json:"epoch"`
	Workers     int       `json:"workers"`
	Timestamp   time.Time `json:"timestamp"`
	SizeBytes   int64     `json:"size_bytes"`
}

// ElasticJobMetrics contains job metrics
type ElasticJobMetrics struct {
	TotalScaleUps     int     `json:"total_scale_ups"`
	TotalScaleDowns   int     `json:"total_scale_downs"`
	SpotInterruptions int     `json:"spot_interruptions"`
	AvgWorkerCount    float64 `json:"avg_worker_count"`
	GPUHoursUsed      float64 `json:"gpu_hours_used"`
	CostSaved         float64 `json:"cost_saved"`      // From using spot
	TimeToCompletion  string  `json:"time_to_completion,omitempty"`
}

// ElasticTrainingManager manages elastic training jobs
type ElasticTrainingManager struct {
	mu sync.RWMutex

	jobs map[string]*ElasticJob

	// Rendezvous service endpoint
	rendezvousEndpoint string

	// Configuration
	config *ElasticManagerConfig
}

// ElasticManagerConfig configures the elastic training manager
type ElasticManagerConfig struct {
	DefaultMinWorkers     int           `json:"default_min_workers"`
	DefaultMaxWorkers     int           `json:"default_max_workers"`
	DefaultScaleUpCooldown time.Duration `json:"default_scale_up_cooldown"`
	DefaultScaleDownCooldown time.Duration `json:"default_scale_down_cooldown"`
	RendezvousEndpoint    string        `json:"rendezvous_endpoint"`
	EnableSpotAwareness   bool          `json:"enable_spot_awareness"`
}

// NewElasticTrainingManager creates a new elastic training manager
func NewElasticTrainingManager(config *ElasticManagerConfig) *ElasticTrainingManager {
	if config == nil {
		config = &ElasticManagerConfig{
			DefaultMinWorkers:      1,
			DefaultMaxWorkers:      64,
			DefaultScaleUpCooldown: 2 * time.Minute,
			DefaultScaleDownCooldown: 5 * time.Minute,
			RendezvousEndpoint:     "etcd://quantum-etcd:2379",
			EnableSpotAwareness:    true,
		}
	}

	return &ElasticTrainingManager{
		jobs:               make(map[string]*ElasticJob),
		rendezvousEndpoint: config.RendezvousEndpoint,
		config:             config,
	}
}

// CreateElasticJob creates a new elastic training job
func (m *ElasticTrainingManager) CreateElasticJob(ctx context.Context, job *ElasticJob) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if job.ID == "" {
		job.ID = fmt.Sprintf("elastic-%d", time.Now().UnixNano())
	}

	// Apply defaults
	if job.Config.MinWorkers == 0 {
		job.Config.MinWorkers = m.config.DefaultMinWorkers
	}
	if job.Config.MaxWorkers == 0 {
		job.Config.MaxWorkers = m.config.DefaultMaxWorkers
	}
	if job.Config.TargetWorkers == 0 {
		job.Config.TargetWorkers = job.Config.MinWorkers
	}
	if job.Config.ScaleUpCooldown == 0 {
		job.Config.ScaleUpCooldown = m.config.DefaultScaleUpCooldown
	}
	if job.Config.ScaleDownCooldown == 0 {
		job.Config.ScaleDownCooldown = m.config.DefaultScaleDownCooldown
	}

	job.Status = ElasticJobPending
	job.Workers = make(map[string]*ElasticWorker)
	job.ScaleEvents = make([]ScaleEvent, 0)
	job.Metrics = &ElasticJobMetrics{}
	job.CreatedAt = time.Now()
	job.TargetWorkers = job.Config.TargetWorkers

	m.jobs[job.ID] = job

	return nil
}

// GetElasticJob retrieves an elastic job
func (m *ElasticTrainingManager) GetElasticJob(jobID string) (*ElasticJob, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return nil, fmt.Errorf("elastic job not found: %s", jobID)
	}

	return job, nil
}

// ScaleJob scales an elastic job to a target number of workers
func (m *ElasticTrainingManager) ScaleJob(ctx context.Context, jobID string, targetWorkers int, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return fmt.Errorf("elastic job not found: %s", jobID)
	}

	// Validate bounds
	if targetWorkers < job.Config.MinWorkers {
		targetWorkers = job.Config.MinWorkers
	}
	if targetWorkers > job.Config.MaxWorkers {
		targetWorkers = job.Config.MaxWorkers
	}

	// Check cooldown
	if job.CurrentWorkers < targetWorkers {
		// Scale up
		if time.Since(job.LastScaleTime) < job.Config.ScaleUpCooldown {
			return fmt.Errorf("scale up cooldown not met")
		}
	} else if job.CurrentWorkers > targetWorkers {
		// Scale down
		if time.Since(job.LastScaleTime) < job.Config.ScaleDownCooldown {
			return fmt.Errorf("scale down cooldown not met")
		}
	} else {
		return nil // No change needed
	}

	// Record event
	event := ScaleEvent{
		Timestamp:   time.Now(),
		FromWorkers: job.CurrentWorkers,
		ToWorkers:   targetWorkers,
		Reason:      reason,
		Success:     true,
	}

	// Update job
	job.TargetWorkers = targetWorkers
	job.Status = ElasticJobScaling
	job.ScaleEvents = append(job.ScaleEvents, event)
	job.LastScaleTime = time.Now()

	// Update metrics
	if targetWorkers > job.CurrentWorkers {
		job.Metrics.TotalScaleUps++
	} else {
		job.Metrics.TotalScaleDowns++
	}

	return nil
}

// HandleSpotInterruption handles a spot instance interruption
func (m *ElasticTrainingManager) HandleSpotInterruption(ctx context.Context, jobID, workerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return fmt.Errorf("elastic job not found: %s", jobID)
	}

	worker, exists := job.Workers[workerID]
	if !exists {
		return fmt.Errorf("worker not found: %s", workerID)
	}

	// Mark worker as terminated
	worker.Status = "terminated"
	worker.TerminatedAt = time.Now()

	// Update metrics
	job.Metrics.SpotInterruptions++

	// Record scale event
	event := ScaleEvent{
		Timestamp:   time.Now(),
		FromWorkers: job.CurrentWorkers,
		ToWorkers:   job.CurrentWorkers - 1,
		Reason:      fmt.Sprintf("spot interruption: worker %s", workerID),
		Success:     true,
	}
	job.ScaleEvents = append(job.ScaleEvents, event)

	// Update worker count
	job.CurrentWorkers--

	// Check if we need to scale up to compensate
	if job.CurrentWorkers < job.Config.MinWorkers {
		if job.Config.FallbackToOnDemand {
			// Trigger scale up with on-demand
			job.TargetWorkers = job.Config.MinWorkers
			job.Status = ElasticJobScaling
		}
	}

	return nil
}

// AddWorker adds a worker to an elastic job
func (m *ElasticTrainingManager) AddWorker(ctx context.Context, jobID string, worker *ElasticWorker) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return fmt.Errorf("elastic job not found: %s", jobID)
	}

	if worker.ID == "" {
		worker.ID = fmt.Sprintf("worker-%d", len(job.Workers))
	}

	worker.Rank = len(job.Workers)
	worker.Status = "running"
	worker.StartedAt = time.Now()

	job.Workers[worker.ID] = worker
	job.CurrentWorkers = len(job.Workers)

	// Check if scaling is complete
	if job.CurrentWorkers == job.TargetWorkers && job.Status == ElasticJobScaling {
		job.Status = ElasticJobRunning
	}

	return nil
}

// RemoveWorker removes a worker from an elastic job
func (m *ElasticTrainingManager) RemoveWorker(ctx context.Context, jobID, workerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return fmt.Errorf("elastic job not found: %s", jobID)
	}

	worker, exists := job.Workers[workerID]
	if !exists {
		return fmt.Errorf("worker not found: %s", workerID)
	}

	worker.Status = "terminated"
	worker.TerminatedAt = time.Now()

	delete(job.Workers, workerID)
	job.CurrentWorkers = len(job.Workers)

	// Re-rank remaining workers
	rank := 0
	for _, w := range job.Workers {
		w.Rank = rank
		rank++
	}

	return nil
}

// RecordCheckpoint records a checkpoint for an elastic job
func (m *ElasticTrainingManager) RecordCheckpoint(ctx context.Context, jobID string, checkpoint *CheckpointInfo) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return fmt.Errorf("elastic job not found: %s", jobID)
	}

	checkpoint.Timestamp = time.Now()
	checkpoint.Workers = job.CurrentWorkers
	job.LastCheckpoint = checkpoint

	return nil
}

// GetRendezvousInfo returns rendezvous information for workers
func (m *ElasticTrainingManager) GetRendezvousInfo(ctx context.Context, jobID string) (*RendezvousInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return nil, fmt.Errorf("elastic job not found: %s", jobID)
	}

	info := &RendezvousInfo{
		JobID:         jobID,
		Backend:       job.Config.RendezvousBackend,
		Endpoint:      m.rendezvousEndpoint,
		WorldSize:     job.CurrentWorkers,
		MaxWorldSize:  job.Config.MaxWorkers,
		MinWorldSize:  job.Config.MinWorkers,
		RunID:         fmt.Sprintf("%s-%d", jobID, time.Now().Unix()),
	}

	if job.Config.RendezvousBackend == "" {
		info.Backend = "c10d"
	}

	return info, nil
}

// RendezvousInfo contains rendezvous information for elastic training
type RendezvousInfo struct {
	JobID        string `json:"job_id"`
	Backend      string `json:"backend"`       // etcd, c10d
	Endpoint     string `json:"endpoint"`
	WorldSize    int    `json:"world_size"`
	MaxWorldSize int    `json:"max_world_size"`
	MinWorldSize int    `json:"min_world_size"`
	RunID        string `json:"run_id"`
}

// CalculateOptimalWorkers calculates optimal worker count based on resources
func (m *ElasticTrainingManager) CalculateOptimalWorkers(ctx context.Context, jobID string, availableGPUs int, spotGPUs int) int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return 0
	}

	totalGPUs := availableGPUs

	// If spot-aware, include spot GPUs with tolerance
	if job.Config.Policy == ElasticSpotAware && spotGPUs > 0 {
		// Use spot GPUs up to tolerance threshold
		spotToUse := int(float64(spotGPUs) * job.Config.SpotTolerance)
		totalGPUs += spotToUse
	}

	// Calculate workers (assuming 1 GPU per worker for simplicity)
	workers := totalGPUs
	if workers < job.Config.MinWorkers {
		workers = job.Config.MinWorkers
	}
	if workers > job.Config.MaxWorkers {
		workers = job.Config.MaxWorkers
	}

	return workers
}

// GeneratePyTorchElasticConfig generates PyTorch elastic configuration
func GeneratePyTorchElasticConfig(job *ElasticJob, rendezvous *RendezvousInfo) map[string]interface{} {
	return map[string]interface{}{
		"rdzv_backend":    rendezvous.Backend,
		"rdzv_endpoint":   rendezvous.Endpoint,
		"rdzv_id":         rendezvous.RunID,
		"min_nodes":       job.Config.MinWorkers,
		"max_nodes":       job.Config.MaxWorkers,
		"nproc_per_node":  1, // GPUs per worker
		"max_restarts":    3,
		"start_method":    "spawn",
	}
}

// GenerateHorovodElasticConfig generates Horovod elastic configuration
func GenerateHorovodElasticConfig(job *ElasticJob) map[string]interface{} {
	return map[string]interface{}{
		"min_np":          job.Config.MinWorkers,
		"max_np":          job.Config.MaxWorkers,
		"discovery_script": "/opt/quantum/discover_hosts.sh",
		"host_discovery_interval": 30,
		"cooldown_range": []int{
			int(job.Config.ScaleUpCooldown.Seconds()),
			int(job.Config.ScaleDownCooldown.Seconds()),
		},
	}
}

// ListElasticJobs lists all elastic jobs
func (m *ElasticTrainingManager) ListElasticJobs(ctx context.Context) []*ElasticJob {
	m.mu.RLock()
	defer m.mu.RUnlock()

	jobs := make([]*ElasticJob, 0, len(m.jobs))
	for _, job := range m.jobs {
		jobs = append(jobs, job)
	}

	return jobs
}

// CompleteJob marks an elastic job as completed
func (m *ElasticTrainingManager) CompleteJob(ctx context.Context, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return fmt.Errorf("elastic job not found: %s", jobID)
	}

	job.Status = ElasticJobCompleted

	// Calculate final metrics
	if !job.StartedAt.IsZero() {
		duration := time.Since(job.StartedAt)
		job.Metrics.TimeToCompletion = duration.String()
	}

	return nil
}
