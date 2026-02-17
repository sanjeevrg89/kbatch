// Package sync provides bi-directional state synchronization between Slurm and Kubernetes
// This is the core of QuantumLink - ensuring state consistency across both systems
package sync

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
)

// Reconciler maintains bi-directional state synchronization between Slurm and K8s
type Reconciler struct {
	mu                 sync.RWMutex
	logger             *zap.Logger
	config             *Config
	k8sClient          kubernetes.Interface
	slurmClient        SlurmClient
	eventBus           EventBus
	stateStore         StateStore

	// Watchers
	slurmWatcher       *SlurmWatcher
	k8sWatcher         *K8sWatcher

	// Reconciliation queues
	slurmEventQueue    chan *SlurmEvent
	k8sEventQueue      chan *K8sEvent

	// Lifecycle
	ctx                context.Context
	cancel             context.CancelFunc
	wg                 sync.WaitGroup

	// Metrics
	metrics            *Metrics
}

// Config holds reconciler configuration
type Config struct {
	// Reconciliation settings
	ResyncPeriod         time.Duration `json:"resync_period" env:"QUANTUMLINK_RESYNC_PERIOD" default:"5m"`
	ReconcileTimeout     time.Duration `json:"reconcile_timeout" env:"QUANTUMLINK_RECONCILE_TIMEOUT" default:"30s"`
	MaxConcurrentReconciles int        `json:"max_concurrent_reconciles" env:"QUANTUMLINK_MAX_CONCURRENT_RECONCILES" default:"1000"`

	// Conflict resolution
	ConflictStrategy     ConflictStrategy `json:"conflict_strategy" env:"QUANTUMLINK_CONFLICT_STRATEGY" default:"k8s_wins"`
	EnableEventReplay    bool             `json:"enable_event_replay" env:"QUANTUMLINK_ENABLE_EVENT_REPLAY" default:"true"`

	// Slurm settings
	SlurmRESTEndpoint    string        `json:"slurm_rest_endpoint" env:"QUANTUMLINK_SLURM_REST_ENDPOINT" default:"http://localhost:6820"`
	SlurmRefreshToken    string        `json:"slurm_refresh_token" env:"QUANTUMLINK_SLURM_REFRESH_TOKEN"`

	// Event settings
	EventQueueSize       int           `json:"event_queue_size" env:"QUANTUMLINK_EVENT_QUEUE_SIZE" default:"10000"`
	EventBufferSize      int           `json:"event_buffer_size" env:"QUANTUMLINK_EVENT_BUFFER_SIZE" default:"1000"`
}

// ConflictStrategy defines how to resolve state conflicts
type ConflictStrategy string

const (
	ConflictStrategyK8sWins    ConflictStrategy = "k8s_wins"     // K8s state is source of truth
	ConflictStrategySlurmWins  ConflictStrategy = "slurm_wins"   // Slurm state is source of truth
	ConflictStrategyTimestamp  ConflictStrategy = "timestamp"    // Use timestamps
	ConflictStrategyManual     ConflictStrategy = "manual"       // Require manual intervention
)

// SlurmClient defines the interface for interacting with Slurm
type SlurmClient interface {
	WatchJobs(ctx context.Context) (<-chan *SlurmJobEvent, error)
	WatchNodes(ctx context.Context) (<-chan *SlurmNodeEvent, error)
	GetJob(ctx context.Context, jobID uint32) (*SlurmJob, error)
	GetNode(ctx context.Context, nodeName string) (*SlurmNode, error)
	UpdateJobStatus(ctx context.Context, jobID uint32, status string) error
	UpdateNodeStatus(ctx context.Context, nodeName string, status string) error
}

// EventBus defines the interface for publishing events
type EventBus interface {
	Publish(topic string, event interface{}) error
	Subscribe(topic string, handler func(event interface{})) error
}

// StateStore defines the interface for storing state
type StateStore interface {
	GetJobMapping(ctx context.Context, jobID uint32) (*JobMapping, error)
	SetJobMapping(ctx context.Context, mapping *JobMapping) error
	DeleteJobMapping(ctx context.Context, jobID uint32) error
	GetNodeMapping(ctx context.Context, nodeName string) (*NodeMapping, error)
	SetNodeMapping(ctx context.Context, mapping *NodeMapping) error
	ListJobs(ctx context.Context) ([]*JobMapping, error)
}

// JobMapping maps Slurm job ID to K8s pod
type JobMapping struct {
	SlurmJobID        uint32    `json:"slurm_job_id"`
	K8sPodName        string    `json:"k8s_pod_name"`
	K8sNamespace      string    `json:"k8s_namespace"`
	K8sUID            types.UID `json:"k8s_uid"`
	LastSync          time.Time `json:"last_sync"`
	SlurmStatus       string    `json:"slurm_status"`
	K8sStatus         string    `json:"k8s_status"`
	SlurmUpdateTime   time.Time `json:"slurm_update_time"`
	K8sUpdateTime     time.Time `json:"k8s_update_time"`
}

// NodeMapping maps Slurm node to K8s node
type NodeMapping struct {
	SlurmNodeName     string    `json:"slurm_node_name"`
	K8sNodeName       string    `json:"k8s_node_name"`
	LastSync          time.Time `json:"last_sync"`
	SlurmStatus       string    `json:"slurm_status"`
	K8sStatus         string    `json:"k8s_status"`
}

// SlurmEvent represents a state change event from Slurm
type SlurmEvent struct {
	EventType    SlurmEventType `json:"event_type"`
	Timestamp    time.Time      `json:"timestamp"`
	Job          *SlurmJob      `json:"job,omitempty"`
	Node         *SlurmNode     `json:"node,omitempty"`
}

type SlurmEventType string

const (
	SlurmEventJobSubmitted    SlurmEventType = "job_submitted"
	SlurmEventJobStarted      SlurmEventType = "job_started"
	SlurmEventJobCompleted    SlurmEventType = "job_completed"
	SlurmEventJobFailed       SlurmEventType = "job_failed"
	SlurmEventJobCancelled    SlurmEventType = "job_cancelled"
	SlurmEventNodeAdded       SlurmEventType = "node_added"
	SlurmEventNodeUpdated     SlurmEventType = "node_updated"
	SlurmEventNodeDeleted     SlurmEventType = "node_deleted"
)

// JobStateEvent represents a job state change event for the event bus
type JobStateEvent struct {
	JobId     uint32 `json:"job_id"`
	OldState  string `json:"old_state"`
	NewState  string `json:"new_state"`
	Source    string `json:"source"` // "slurm" or "k8s"
	Timestamp int64  `json:"timestamp"`
}

type SlurmJob struct {
	JobID             uint32             `json:"job_id"`
	User              string             `json:"user"`
	Name              string             `json:"name"`
	State             string             `json:"state"`
	Partition         string             `json:"partition"`
	NumCPUs           int                `json:"num_cpus"`
	NumNodes          int                `json:"num_nodes"`
	NumTasks          int                `json:"num_tasks"`
	NumGPUs           int                `json:"num_gpus"`
	RealMemory        int                `json:"real_memory"`
	StartTime         time.Time          `json:"start_time"`
	EndTime           time.Time          `json:"end_time"`
	SubmitTime        time.Time          `json:"submit_time"`
	CPUs              []string           `json:"cpus"`
	Nodes             []string           `json:"nodes"`
	GPUs              *GPUResource       `json:"gpus,omitempty"`
	WorkingDir        string             `json:"working_dir"`
	Script            string             `json:"script"`
	ExitCode          int32              `json:"exit_code"`
	ExitStatus        string             `json:"exit_status"`
}

// GPUResource represents GPU allocation
type GPUResource struct {
	Count   int      `json:"count"`
	Devices []string `json:"devices,omitempty"`
}

type SlurmNode struct {
	NodeName          string    `json:"node_name"`
	CPUs              int       `json:"cpus"`
	RealMemory        int       `json:"real_memory"`
	Sockets           int       `json:"sockets"`
	CoresPerSocket    int       `json:"cores_per_socket"`
	ThreadsPerCore    int       `json:"threads_per_core"`
	State             string    `json:"state"`
	Partitions        []string  `json:"partitions"`
	AvailableCPUs     int       `json:"available_cpus"`
	AvailableMemory   int       `json:"available_memory"`
	GPUs              *SlurmGPUsInfo `json:"gpus,omitempty"`
}

type SlurmGPUsInfo struct {
	Count             int       `json:"count"`
	Name              string    `json:"name"`
	DeviceNames       []string  `json:"device_names"`
}

// K8sEvent represents a state change event from Kubernetes
type K8sEvent struct {
	EventType    K8sEventType `json:"event_type"`
	Timestamp    time.Time    `json:"timestamp"`
	Pod          *K8sPod      `json:"pod,omitempty"`
	Node         *K8sNode     `json:"node,omitempty"`
}

type K8sEventType string

const (
	K8sEventPodAdded      K8sEventType = "pod_added"
	K8sEventPodUpdated    K8sEventType = "pod_updated"
	K8sEventPodDeleted    K8sEventType = "pod_deleted"
	K8sEventNodeAdded     K8sEventType = "node_added"
	K8sEventNodeUpdated   K8sEventType = "node_updated"
	K8sEventNodeDeleted   K8sEventType = "node_deleted"
)

type K8sPod struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	UID               types.UID         `json:"uid"`
	Status            string            `json:"status"`
	Phase             string            `json:"phase"`
	NodeName          string            `json:"node_name"`
	Labels            map[string]string `json:"labels"`
	Annotations       map[string]string `json:"annotations"`
	StartTime         *time.Time        `json:"start_time,omitempty"`
	ContainerStatuses []ContainerStatus `json:"container_statuses"`
}

type ContainerStatus struct {
	Name              string    `json:"name"`
	State             string    `json:"state"`
	Ready             bool      `json:"ready"`
	RestartCount      int32     `json:"restart_count"`
	Image             string    `json:"image"`
}

type K8sNode struct {
	Name              string            `json:"name"`
	Status            string            `json:"status"`
	Ready             bool              `json:"ready"`
	Unschedulable     bool              `json:"unschedulable"`
	Labels            map[string]string `json:"labels"`
	Annotations       map[string]string `json:"annotations"`
	Allocatable       map[string]string `json:"allocatable"`
	Capacity          map[string]string `json:"capacity"`
	Conditions        []NodeCondition   `json:"conditions"`
}

type NodeCondition struct {
	Type               string    `json:"type"`
	Status             string    `json:"status"`
	Reason             string    `json:"reason"`
	Message            string    `json:"message"`
	LastTransitionTime time.Time `json:"last_transition_time"`
}

// NewReconciler creates a new state reconciler
func NewReconciler(config *Config, k8sClient kubernetes.Interface, slurmClient SlurmClient, eventBus EventBus, stateStore StateStore, logger *zap.Logger) (*Reconciler, error) {
	if config == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	r := &Reconciler{
		config:          config,
		k8sClient:       k8sClient,
		slurmClient:     slurmClient,
		eventBus:        eventBus,
		stateStore:      stateStore,
		logger:          logger.Named("reconciler"),
		slurmEventQueue: make(chan *SlurmEvent, config.EventQueueSize),
		k8sEventQueue:   make(chan *K8sEvent, config.EventQueueSize),
		metrics:         NewMetrics(),
	}

	// Create watchers
	var err error
	r.slurmWatcher, err = NewSlurmWatcher(slurmClient, logger.Named("slurm_watcher"))
	if err != nil {
		return nil, fmt.Errorf("failed to create Slurm watcher: %w", err)
	}

	r.k8sWatcher, err = NewK8sWatcher(k8sClient, logger.Named("k8s_watcher"))
	if err != nil {
		return nil, fmt.Errorf("failed to create K8s watcher: %w", err)
	}

	return r, nil
}

// Start starts the reconciler
func (r *Reconciler) Start(ctx context.Context) error {
	r.logger.Info("Starting state reconciler")

	r.ctx, r.cancel = context.WithCancel(ctx)

	// Start event processing workers
	for i := 0; i < r.config.MaxConcurrentReconciles; i++ {
		r.wg.Add(2)
		go r.slurmEventWorker()
		go r.k8sEventWorker()
	}

	// Start watchers
	if err := r.slurmWatcher.Start(r.ctx, r.slurmEventQueue); err != nil {
		return fmt.Errorf("failed to start Slurm watcher: %w", err)
	}

	if err := r.k8sWatcher.Start(r.ctx, r.k8sEventQueue); err != nil {
		return fmt.Errorf("failed to start K8s watcher: %w", err)
	}

	// Start periodic resync
	r.wg.Add(1)
	go r.periodicResync()

	r.logger.Info("State reconciler started",
		zap.Int("max_concurrent_reconciles", r.config.MaxConcurrentReconciles),
		zap.Duration("resync_period", r.config.ResyncPeriod),
	)

	return nil
}

// Shutdown gracefully shuts down the reconciler
func (r *Reconciler) Shutdown(ctx context.Context) error {
	r.logger.Info("Shutting down state reconciler")

	// Stop accepting new events
	r.cancel()

	// Drain queues
	close(r.slurmEventQueue)
	close(r.k8sEventQueue)

	// Stop watchers
	if err := r.slurmWatcher.Stop(); err != nil {
		r.logger.Error("Failed to stop Slurm watcher", zap.Error(err))
	}
	if err := r.k8sWatcher.Stop(); err != nil {
		r.logger.Error("Failed to stop K8s watcher", zap.Error(err))
	}

	// Wait for workers to finish
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		r.logger.Info("State reconciler shutdown complete")
		return nil
	case <-ctx.Done():
		return fmt.Errorf("timeout waiting for reconciler shutdown")
	}
}

// slurmEventWorker processes Slurm events
func (r *Reconciler) slurmEventWorker() {
	defer r.wg.Done()

	for {
		select {
		case event, ok := <-r.slurmEventQueue:
			if !ok {
				return
			}
			r.processSlurmEvent(event)
		case <-r.ctx.Done():
			return
		}
	}
}

// k8sEventWorker processes K8s events
func (r *Reconciler) k8sEventWorker() {
	defer r.wg.Done()

	for {
		select {
		case event, ok := <-r.k8sEventQueue:
			if !ok {
				return
			}
			r.processK8sEvent(event)
		case <-r.ctx.Done():
			return
		}
	}
}

// processSlurmEvent handles a Slurm state change event
func (r *Reconciler) processSlurmEvent(event *SlurmEvent) {
	start := time.Now()
	logger := r.logger.With(
		zap.String("event_type", string(event.EventType)),
		zap.Time("timestamp", event.Timestamp),
	)

	// Record metric
	r.metrics.RecordSlurmEvent(string(event.EventType))

	switch event.EventType {
	case SlurmEventJobSubmitted, SlurmEventJobStarted, SlurmEventJobCompleted, SlurmEventJobFailed, SlurmEventJobCancelled:
		if event.Job != nil {
			r.reconcileJobFromSlurm(event.Job, logger)
		}

	case SlurmEventNodeAdded, SlurmEventNodeUpdated, SlurmEventNodeDeleted:
		if event.Node != nil {
			r.reconcileNodeFromSlurm(event.Node, logger)
		}
	}

	duration := time.Since(start)
	logger.Debug("Processed Slurm event", zap.Duration("duration", duration))
	r.metrics.RecordReconcileDuration("slurm", duration)
}

// processK8sEvent handles a K8s state change event
func (r *Reconciler) processK8sEvent(event *K8sEvent) {
	start := time.Now()
	logger := r.logger.With(
		zap.String("event_type", string(event.EventType)),
		zap.Time("timestamp", event.Timestamp),
	)

	// Record metric
	r.metrics.RecordK8sEvent(string(event.EventType))

	switch event.EventType {
	case K8sEventPodAdded, K8sEventPodUpdated, K8sEventPodDeleted:
		if event.Pod != nil {
			r.reconcileJobFromK8s(event.Pod, logger)
		}

	case K8sEventNodeAdded, K8sEventNodeUpdated, K8sEventNodeDeleted:
		if event.Node != nil {
			r.reconcileNodeFromK8s(event.Node, logger)
		}
	}

	duration := time.Since(start)
	logger.Debug("Processed K8s event", zap.Duration("duration", duration))
	r.metrics.RecordReconcileDuration("k8s", duration)
}

// reconcileJobFromSlurm syncs job state from Slurm to K8s
func (r *Reconciler) reconcileJobFromSlurm(job *SlurmJob, logger *zap.Logger) {
	ctx, cancel := context.WithTimeout(r.ctx, r.config.ReconcileTimeout)
	defer cancel()

	// Get existing mapping
	mapping, err := r.stateStore.GetJobMapping(ctx, job.JobID)
	if err != nil && err != ErrNotFound {
		logger.Error("Failed to get job mapping", zap.Uint32("job_id", job.JobID), zap.Error(err))
		return
	}

	// New job - create K8s Pod
	if mapping == nil {
		if job.State == "pending" || job.State == "running" {
			r.createPodForSlurmJob(ctx, job, logger)
		}
		return
	}

	// Check for conflict
	conflict := r.detectConflict(mapping, job, nil)
	if conflict != nil {
		if err := r.resolveConflict(ctx, conflict, logger); err != nil {
			logger.Error("Failed to resolve conflict", zap.Error(err))
			return
		}
	}

	// Update mapping
	mapping.SlurmStatus = job.State
	mapping.SlurmUpdateTime = time.Now()
	mapping.LastSync = time.Now()

	if err := r.stateStore.SetJobMapping(ctx, mapping); err != nil {
		logger.Error("Failed to update job mapping", zap.Error(err))
		return
	}

	// Sync state to K8s if needed
	r.syncJobStateToK8s(ctx, mapping, job, logger)

	// Publish event
	r.eventBus.Publish("job.state.changed", &JobStateEvent{
		JobId:       job.JobID,
		OldState:    mapping.K8sStatus,
		NewState:    job.State,
		Source:      "slurm",
		Timestamp:   time.Now().Unix(),
	})
}

// reconcileJobFromK8s syncs job state from K8s to Slurm
func (r *Reconciler) reconcileJobFromK8s(pod *K8sPod, logger *zap.Logger) {
	ctx, cancel := context.WithTimeout(r.ctx, r.config.ReconcileTimeout)
	defer cancel()

	// Extract Slurm job ID from pod annotations
	jobIDStr, ok := pod.Annotations["slurm.schedmd.com/job-id"]
	if !ok {
		// Not a Slurm job, ignore
		return
	}

	var jobID uint32
	if _, err := fmt.Sscanf(jobIDStr, "%d", &jobID); err != nil {
		logger.Error("Failed to parse job ID from annotation", zap.String("job_id_str", jobIDStr), zap.Error(err))
		return
	}

	// Get existing mapping
	mapping, err := r.stateStore.GetJobMapping(ctx, jobID)
	if err != nil && err != ErrNotFound {
		logger.Error("Failed to get job mapping", zap.Uint32("job_id", jobID), zap.Error(err))
		return
	}

	// New pod - might be orphaned
	if mapping == nil {
		logger.Warn("Orphaned K8s pod detected", zap.String("pod", pod.Name), zap.Uint32("job_id", jobID))
		r.handleOrphanedPod(ctx, pod, jobID, logger)
		return
	}

	// Check for conflict
	conflict := r.detectConflict(mapping, nil, pod)
	if conflict != nil {
		if err := r.resolveConflict(ctx, conflict, logger); err != nil {
			logger.Error("Failed to resolve conflict", zap.Error(err))
			return
		}
	}

	// Update mapping
	mapping.K8sStatus = pod.Status
	mapping.K8sUpdateTime = time.Now()
	mapping.LastSync = time.Now()

	if err := r.stateStore.SetJobMapping(ctx, mapping); err != nil {
		logger.Error("Failed to update job mapping", zap.Error(err))
		return
	}

	// Sync state to Slurm if needed
	r.syncJobStateToSlurm(ctx, mapping, pod, logger)

	// Publish event
	r.eventBus.Publish("job.state.changed", &JobStateEvent{
		JobId:     jobID,
		OldState:  mapping.SlurmStatus,
		NewState:  pod.Status,
		Source:    "k8s",
		Timestamp: time.Now().Unix(),
	})
}

// Conflict represents a state inconsistency between Slurm and K8s
type Conflict struct {
	Type          ConflictType `json:"type"`
	JobID         uint32       `json:"job_id,omitempty"`
	NodeName      string       `json:"node_name,omitempty"`
	SlurmState    string       `json:"slurm_state"`
	K8sState      string       `json:"k8s_state"`
	SlurmTime     time.Time    `json:"slurm_time"`
	K8sTime       time.Time    `json:"k8s_time"`
	Resolution    string       `json:"resolution"`
}

type ConflictType string

const (
	ConflictTypeJobState   ConflictType = "job_state"
	ConflictTypeNodeState  ConflictType = "node_state"
	ConflictTypeOrphaned   ConflictType = "orphaned"
)

// detectConflict detects state inconsistencies
func (r *Reconciler) detectConflict(mapping *JobMapping, slurmJob *SlurmJob, k8sPod *K8sPod) *Conflict {
	if slurmJob != nil && mapping != nil {
		if slurmJob.State != mapping.K8sStatus {
			return &Conflict{
				Type:       ConflictTypeJobState,
				JobID:      slurmJob.JobID,
				SlurmState: slurmJob.State,
				K8sState:   mapping.K8sStatus,
				SlurmTime:  time.Now(),
				K8sTime:    mapping.K8sUpdateTime,
			}
		}
	}

	if k8sPod != nil && mapping != nil {
		if k8sPod.Status != mapping.SlurmStatus {
			return &Conflict{
				Type:       ConflictTypeJobState,
				JobID:      mapping.SlurmJobID,
				SlurmState: mapping.SlurmStatus,
				K8sState:   k8sPod.Status,
				SlurmTime:  mapping.SlurmUpdateTime,
				K8sTime:    time.Now(),
			}
		}
	}

	return nil
}

// resolveConflict resolves state conflicts based on configured strategy
func (r *Reconciler) resolveConflict(ctx context.Context, conflict *Conflict, logger *zap.Logger) error {
	logger.Warn("Resolving conflict",
		zap.String("type", string(conflict.Type)),
		zap.String("strategy", string(r.config.ConflictStrategy)),
	)

	switch r.config.ConflictStrategy {
	case ConflictStrategyK8sWins:
		return r.resolveK8sWins(ctx, conflict, logger)

	case ConflictStrategySlurmWins:
		return r.resolveSlurmWins(ctx, conflict, logger)

	case ConflictStrategyTimestamp:
		return r.resolveTimestamp(ctx, conflict, logger)

	case ConflictStrategyManual:
		return r.resolveManual(ctx, conflict, logger)

	default:
		return fmt.Errorf("unknown conflict strategy: %s", r.config.ConflictStrategy)
	}
}

func (r *Reconciler) resolveK8sWins(ctx context.Context, conflict *Conflict, logger *zap.Logger) error {
	conflict.Resolution = "k8s_wins"
	logger.Info("Resolving conflict: K8s state wins",
		zap.Uint32("job_id", conflict.JobID),
		zap.String("k8s_state", conflict.K8sState),
	)
	// Implementation: Update Slurm to match K8s
	return nil
}

func (r *Reconciler) resolveSlurmWins(ctx context.Context, conflict *Conflict, logger *zap.Logger) error {
	conflict.Resolution = "slurm_wins"
	logger.Info("Resolving conflict: Slurm state wins",
		zap.Uint32("job_id", conflict.JobID),
		zap.String("slurm_state", conflict.SlurmState),
	)
	// Implementation: Update K8s to match Slurm
	return nil
}

func (r *Reconciler) resolveTimestamp(ctx context.Context, conflict *Conflict, logger *zap.Logger) error {
	if conflict.K8sTime.After(conflict.SlurmTime) {
		conflict.Resolution = "timestamp_k8s"
		return r.resolveK8sWins(ctx, conflict, logger)
	}
	conflict.Resolution = "timestamp_slurm"
	return r.resolveSlurmWins(ctx, conflict, logger)
}

func (r *Reconciler) resolveManual(ctx context.Context, conflict *Conflict, logger *zap.Logger) error {
	conflict.Resolution = "manual_pending"
	logger.Warn("Conflict requires manual resolution",
		zap.Uint32("job_id", conflict.JobID),
		zap.String("slurm_state", conflict.SlurmState),
		zap.String("k8s_state", conflict.K8sState),
	)
	// Publish to manual intervention queue
	return r.eventBus.Publish("conflict.manual", conflict)
}

// createPodForSlurmJob creates a K8s Pod for a Slurm job
func (r *Reconciler) createPodForSlurmJob(ctx context.Context, job *SlurmJob, logger *zap.Logger) {
	podName := fmt.Sprintf("slurm-job-%d", job.JobID)
	namespace := "slurm"

	// Calculate GPU count (default to 0 if not specified)
	numGPUs := 0
	if job.GPUs != nil {
		numGPUs = job.GPUs.Count
	}

	// Build resource requirements
	resources := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse(strconv.Itoa(job.NumCPUs)),
			corev1.ResourceMemory:           resource.MustParse(strconv.Itoa(job.RealMemory) + "Mi"),
		},
	}

	if numGPUs > 0 {
		resources.Requests["nvidia.com/gpu"] = resource.MustParse(strconv.Itoa(numGPUs))
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: namespace,
			Annotations: map[string]string{
				"slurm.schedmd.com/job-id":     fmt.Sprintf("%d", job.JobID),
				"slurm.schedmd.com/user":       job.User,
				"slurm.schedmd.com/partition":  job.Partition,
			},
			Labels: map[string]string{
				"slurm.schedmd.com/job-id": fmt.Sprintf("%d", job.JobID),
				"app":                      "slurm-job",
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:      "slurm-job",
					Image:     "slurm-job:latest",
					Resources: resources,
					Command:   []string{"/bin/sh", "-c", job.Script},
					WorkingDir: job.WorkingDir,
				},
			},
			RestartPolicy: corev1.RestartPolicyNever,
		},
	}

	created, err := r.k8sClient.CoreV1().Pods(namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil {
		logger.Error("Failed to create pod for Slurm job",
			zap.Uint32("job_id", job.JobID),
			zap.Error(err),
		)
		return
	}

	// Store mapping
	mapping := &JobMapping{
		SlurmJobID:      job.JobID,
		K8sPodName:      created.Name,
		K8sNamespace:    created.Namespace,
		K8sUID:          created.UID,
		LastSync:        time.Now(),
		SlurmStatus:     job.State,
		K8sStatus:       string(created.Status.Phase),
		SlurmUpdateTime: time.Now(),
		K8sUpdateTime:   time.Now(),
	}

	if err := r.stateStore.SetJobMapping(ctx, mapping); err != nil {
		logger.Error("Failed to store job mapping", zap.Error(err))
	}

	logger.Info("Created pod for Slurm job",
		zap.Uint32("job_id", job.JobID),
		zap.String("pod", created.Name),
	)
}

// syncJobStateToK8s syncs job state from Slurm to K8s
func (r *Reconciler) syncJobStateToK8s(ctx context.Context, mapping *JobMapping, job *SlurmJob, logger *zap.Logger) {
	// Update pod status/annotations based on Slurm job state
	// Implementation depends on how we represent Slurm state in K8s
}

// syncJobStateToSlurm syncs job state from K8s to Slurm
func (r *Reconciler) syncJobStateToSlurm(ctx context.Context, mapping *JobMapping, pod *K8sPod, logger *zap.Logger) {
	// Update Slurm job state based on pod state
	// This may involve calling slurmrestd
}

// handleOrphanedPod handles a K8s pod without corresponding Slurm job
func (r *Reconciler) handleOrphanedPod(ctx context.Context, pod *K8sPod, jobID uint32, logger *zap.Logger) {
	logger.Warn("Handling orphaned pod",
		zap.String("pod", pod.Name),
		zap.Uint32("job_id", jobID),
	)
	// Options: delete pod, recreate Slurm job, or mark for review
}

// reconcileNodeFromSlurm syncs node state from Slurm to K8s
func (r *Reconciler) reconcileNodeFromSlurm(node *SlurmNode, logger *zap.Logger) {
	// Implementation for node state sync
}

// reconcileNodeFromK8s syncs node state from K8s to Slurm
func (r *Reconciler) reconcileNodeFromK8s(node *K8sNode, logger *zap.Logger) {
	// Implementation for node state sync
}

// periodicResync performs periodic full reconciliation
func (r *Reconciler) periodicResync() {
	defer r.wg.Done()

	ticker := time.NewTicker(r.config.ResyncPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			r.fullResync()
		case <-r.ctx.Done():
			return
		}
	}
}

// fullResync performs a full reconciliation of all state
func (r *Reconciler) fullResync() {
	ctx, cancel := context.WithTimeout(r.ctx, 10*time.Minute)
	defer cancel()

	r.logger.Info("Starting periodic full resync")

	jobs, err := r.stateStore.ListJobs(ctx)
	if err != nil {
		r.logger.Error("Failed to list jobs for resync", zap.Error(err))
		return
	}

	for _, job := range jobs {
		// Reconcile each job
		slurmJob, err := r.slurmClient.GetJob(ctx, job.SlurmJobID)
		if err != nil {
			r.logger.Error("Failed to get Slurm job during resync",
				zap.Uint32("job_id", job.SlurmJobID),
				zap.Error(err),
			)
			continue
		}

		r.reconcileJobFromSlurm(slurmJob, r.logger)
	}

	r.logger.Info("Periodic full resync complete",
		zap.Int("jobs_reconciled", len(jobs)),
	)
}

// Metrics holds reconciliation metrics
type Metrics struct {
	mu                sync.Mutex
	slurmEvents       uint64
	k8sEvents         uint64
	conflicts         uint64
	reconcileDurations map[string][]time.Duration
}

func NewMetrics() *Metrics {
	return &Metrics{
		reconcileDurations: make(map[string][]time.Duration),
	}
}

func (m *Metrics) RecordSlurmEvent(eventType string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.slurmEvents++
}

func (m *Metrics) RecordK8sEvent(eventType string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.k8sEvents++
}

func (m *Metrics) RecordReconcileDuration(source string, duration time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reconcileDurations[source] = append(m.reconcileDurations[source], duration)
	// Keep only last 1000 durations
	if len(m.reconcileDurations[source]) > 1000 {
		m.reconcileDurations[source] = m.reconcileDurations[source][1:]
	}
}

func (m *Metrics) RecordConflict(conflictType string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.conflicts++
}

func (m *Metrics) GetStats() map[string]interface{} {
	m.mu.Lock()
	defer m.mu.Unlock()

	return map[string]interface{}{
		"slurm_events_total":    m.slurmEvents,
		"k8s_events_total":      m.k8sEvents,
		"conflicts_total":       m.conflicts,
		"reconcile_durations":   m.reconcileDurations,
	}
}
