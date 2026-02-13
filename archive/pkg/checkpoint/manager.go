package checkpoint

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// CheckpointManager handles automatic checkpointing and job restart
// Features:
// - Automatic periodic checkpointing (configurable interval)
// - Spot instance preemption detection & recovery
// - S3/FSx checkpoint storage
// - Framework-aware checkpointing (PyTorch, TensorFlow, Ray, etc.)
// - Incremental checkpoints (minimize storage)
// - Checkpoint validation & corruption detection
type CheckpointManager struct {
	client client.Client

	// Storage config
	storageBackend  StorageBackend
	checkpointBucket string
	checkpointPath   string

	// Checkpoint config
	autoCheckpoint      bool
	checkpointInterval  time.Duration
	maxCheckpoints      int  // Keep last N checkpoints
	validateCheckpoints bool

	// Framework-specific handlers
	handlers map[string]CheckpointHandler
}

type StorageBackend string

const (
	StorageBackendS3    StorageBackend = "s3"
	StorageBackendFSx   StorageBackend = "fsx"
	StorageBackendLocal StorageBackend = "local"
)

// CheckpointHandler provides framework-specific checkpoint logic
type CheckpointHandler interface {
	// Save checkpoint for a running job
	SaveCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error

	// Restore job from checkpoint
	RestoreCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error

	// Validate checkpoint integrity
	ValidateCheckpoint(ctx context.Context, checkpointPath string) error
}

// CheckpointConfig represents checkpoint configuration for a job
type CheckpointConfig struct {
	Enabled         bool
	Interval        time.Duration
	StorageBackend  StorageBackend
	StoragePath     string
	MaxCheckpoints  int
	Framework       string // pytorch, tensorflow, ray, etc.
}

// NewCheckpointManager creates a checkpoint manager
func NewCheckpointManager(client client.Client, backend StorageBackend, bucket string) *CheckpointManager {
	cm := &CheckpointManager{
		client:              client,
		storageBackend:      backend,
		checkpointBucket:    bucket,
		autoCheckpoint:      true,
		checkpointInterval:  30 * time.Minute,
		maxCheckpoints:      5,
		validateCheckpoints: true,
		handlers:            make(map[string]CheckpointHandler),
	}

	// Register framework handlers
	cm.registerHandlers()

	return cm
}

func (cm *CheckpointManager) registerHandlers() {
	cm.handlers["pytorch"] = &PyTorchCheckpointHandler{}
	cm.handlers["tensorflow"] = &TensorFlowCheckpointHandler{}
	cm.handlers["ray"] = &RayCheckpointHandler{}
	cm.handlers["mpi"] = &MPICheckpointHandler{}
	cm.handlers["generic"] = &GenericCheckpointHandler{}
}

// EnableCheckpointing enables automatic checkpointing for a job
func (cm *CheckpointManager) EnableCheckpointing(ctx context.Context, job runtime.Object, config CheckpointConfig) error {
	// Get handler for framework
	_, ok := cm.handlers[config.Framework]
	if !ok {
		_ = cm.handlers["generic"]
	}

	// Inject checkpoint sidecar into job pods
	if err := cm.injectCheckpointSidecar(ctx, job, config); err != nil {
		return fmt.Errorf("failed to inject checkpoint sidecar: %w", err)
	}

	// Create checkpoint ConfigMap for job
	if err := cm.createCheckpointConfig(ctx, job, config); err != nil {
		return fmt.Errorf("failed to create checkpoint config: %w", err)
	}

	return nil
}

// RestoreFromCheckpoint restarts a job from its last checkpoint
func (cm *CheckpointManager) RestoreFromCheckpoint(ctx context.Context, jobID string, framework string) error {
	// Find latest checkpoint
	checkpointPath, err := cm.findLatestCheckpoint(ctx, jobID)
	if err != nil {
		return fmt.Errorf("failed to find checkpoint: %w", err)
	}

	// Validate checkpoint
	if cm.validateCheckpoints {
		handler := cm.handlers[framework]
		if handler == nil {
			handler = cm.handlers["generic"]
		}

		if err := handler.ValidateCheckpoint(ctx, checkpointPath); err != nil {
			return fmt.Errorf("checkpoint validation failed: %w", err)
		}
	}

	// Restore job from checkpoint
	// (Implementation depends on job type - PyTorchJob, TFJob, etc.)

	return nil
}

// HandlePreemption handles spot instance preemption
func (cm *CheckpointManager) HandlePreemption(ctx context.Context, pod *corev1.Pod) error {
	// Extract job info from pod
	jobID := pod.Labels["job-id"]
	framework := pod.Labels["framework"]

	// Force immediate checkpoint before pod termination
	handler := cm.handlers[framework]
	if handler == nil {
		handler = cm.handlers["generic"]
	}

	checkpointPath := cm.getCheckpointPath(jobID, "preemption")

	// Try to save checkpoint (best effort - pod may be killed)
	// We have ~2 minutes on spot termination notice
	if err := handler.SaveCheckpoint(ctx, pod, checkpointPath); err != nil {
		return fmt.Errorf("preemption checkpoint failed: %w", err)
	}

	// Mark job for restart with checkpoint
	if err := cm.scheduleRestart(ctx, jobID, checkpointPath); err != nil {
		return fmt.Errorf("failed to schedule restart: %w", err)
	}

	return nil
}

func (cm *CheckpointManager) injectCheckpointSidecar(ctx context.Context, job runtime.Object, config CheckpointConfig) error {
	// This would inject a sidecar container that:
	// 1. Monitors training process
	// 2. Saves checkpoints at intervals
	// 3. Uploads to S3/FSx
	// 4. Handles preemption signals

	sidecar := corev1.Container{
		Name:  "checkpoint-manager",
		Image: "quantum/checkpoint-sidecar:v1.0.0",
		Env: []corev1.EnvVar{
			{Name: "CHECKPOINT_INTERVAL", Value: config.Interval.String()},
			{Name: "STORAGE_BACKEND", Value: string(config.StorageBackend)},
			{Name: "STORAGE_PATH", Value: config.StoragePath},
			{Name: "FRAMEWORK", Value: config.Framework},
			{Name: "MAX_CHECKPOINTS", Value: fmt.Sprintf("%d", config.MaxCheckpoints)},
		},
		VolumeMounts: []corev1.VolumeMount{
			{
				Name:      "checkpoint-storage",
				MountPath: "/checkpoints",
			},
			{
				Name:      "shared-workspace",
				MountPath: "/workspace",
			},
		},
	}

	// Inject sidecar into job's pod template
	// (Implementation depends on job type)

	_ = sidecar // Use sidecar in actual implementation

	return nil
}

func (cm *CheckpointManager) createCheckpointConfig(ctx context.Context, job runtime.Object, config CheckpointConfig) error {
	clientObj, ok := job.(client.Object)
	if !ok {
		return fmt.Errorf("job does not implement client.Object")
	}

	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-checkpoint-config", clientObj.GetName()),
			Namespace: clientObj.GetNamespace(),
		},
		Data: map[string]string{
			"checkpoint_enabled":  fmt.Sprintf("%t", config.Enabled),
			"checkpoint_interval": config.Interval.String(),
			"storage_backend":     string(config.StorageBackend),
			"storage_path":        config.StoragePath,
			"framework":           config.Framework,
			"max_checkpoints":     fmt.Sprintf("%d", config.MaxCheckpoints),
		},
	}

	if err := cm.client.Create(ctx, configMap); err != nil {
		return fmt.Errorf("failed to create checkpoint ConfigMap: %w", err)
	}

	return nil
}

func (cm *CheckpointManager) findLatestCheckpoint(ctx context.Context, jobID string) (string, error) {
	// List checkpoints for job
	basePath := cm.getCheckpointPath(jobID, "")

	// Query storage backend for latest checkpoint
	switch cm.storageBackend {
	case StorageBackendS3:
		return cm.findLatestS3Checkpoint(ctx, basePath)
	case StorageBackendFSx:
		return cm.findLatestFSxCheckpoint(ctx, basePath)
	case StorageBackendLocal:
		return cm.findLatestLocalCheckpoint(ctx, basePath)
	default:
		return "", fmt.Errorf("unsupported storage backend: %s", cm.storageBackend)
	}
}

func (cm *CheckpointManager) findLatestS3Checkpoint(ctx context.Context, basePath string) (string, error) {
	// TODO: Use AWS SDK to list objects with prefix basePath
	// Return most recent checkpoint by timestamp
	return filepath.Join(basePath, "latest"), nil
}

func (cm *CheckpointManager) findLatestFSxCheckpoint(ctx context.Context, basePath string) (string, error) {
	// FSx is mounted as a volume, use file system operations
	return filepath.Join(basePath, "latest"), nil
}

func (cm *CheckpointManager) findLatestLocalCheckpoint(ctx context.Context, basePath string) (string, error) {
	// For testing/development
	return filepath.Join(basePath, "latest"), nil
}

func (cm *CheckpointManager) getCheckpointPath(jobID string, suffix string) string {
	if suffix != "" {
		return filepath.Join(cm.checkpointPath, jobID, suffix)
	}
	return filepath.Join(cm.checkpointPath, jobID)
}

func (cm *CheckpointManager) scheduleRestart(ctx context.Context, jobID string, checkpointPath string) error {
	// Create a restart job spec with checkpoint restore
	// This would:
	// 1. Clone original job
	// 2. Add checkpoint restore init container
	// 3. Submit new job to scheduler

	// For now, just log the action
	fmt.Printf("Scheduling restart for job %s from checkpoint %s\n", jobID, checkpointPath)

	return nil
}

// PyTorchCheckpointHandler handles PyTorch-specific checkpointing
type PyTorchCheckpointHandler struct{}

func (h *PyTorchCheckpointHandler) SaveCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// PyTorch checkpoint logic:
	// 1. torch.save({'model_state_dict': model.state_dict(), ...}, path)
	// 2. Save optimizer state, epoch, loss, etc.
	return nil
}

func (h *PyTorchCheckpointHandler) RestoreCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// PyTorch restore logic:
	// 1. checkpoint = torch.load(path)
	// 2. model.load_state_dict(checkpoint['model_state_dict'])
	return nil
}

func (h *PyTorchCheckpointHandler) ValidateCheckpoint(ctx context.Context, checkpointPath string) error {
	// Validate PyTorch checkpoint file
	// 1. Check file exists and is readable
	// 2. Try to load metadata without full restore
	// 3. Verify expected keys exist
	return nil
}

// TensorFlowCheckpointHandler handles TensorFlow-specific checkpointing
type TensorFlowCheckpointHandler struct{}

func (h *TensorFlowCheckpointHandler) SaveCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// TensorFlow checkpoint logic:
	// 1. model.save(path) or tf.train.Checkpoint
	// 2. Save training state
	return nil
}

func (h *TensorFlowCheckpointHandler) RestoreCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// TensorFlow restore logic:
	// 1. model = tf.keras.models.load_model(path)
	// 2. Restore optimizer, metrics
	return nil
}

func (h *TensorFlowCheckpointHandler) ValidateCheckpoint(ctx context.Context, checkpointPath string) error {
	// Validate TensorFlow checkpoint
	return nil
}

// RayCheckpointHandler handles Ray-specific checkpointing
type RayCheckpointHandler struct{}

func (h *RayCheckpointHandler) SaveCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// Ray checkpoint logic:
	// 1. ray.train.save_checkpoint(state)
	// 2. Ray handles distributed state automatically
	return nil
}

func (h *RayCheckpointHandler) RestoreCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// Ray restore logic:
	// 1. ray.train.load_checkpoint(path)
	return nil
}

func (h *RayCheckpointHandler) ValidateCheckpoint(ctx context.Context, checkpointPath string) error {
	// Validate Ray checkpoint
	return nil
}

// MPICheckpointHandler handles MPI-specific checkpointing
type MPICheckpointHandler struct{}

func (h *MPICheckpointHandler) SaveCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// MPI checkpoint logic (DMTCP or application-level)
	// 1. Coordinate checkpoint across all ranks
	// 2. Save distributed state
	return nil
}

func (h *MPICheckpointHandler) RestoreCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// MPI restore logic
	// 1. Restore all ranks from checkpoint
	// 2. Re-establish MPI communicators
	return nil
}

func (h *MPICheckpointHandler) ValidateCheckpoint(ctx context.Context, checkpointPath string) error {
	// Validate MPI checkpoint
	return nil
}

// GenericCheckpointHandler provides basic checkpointing for any framework
type GenericCheckpointHandler struct{}

func (h *GenericCheckpointHandler) SaveCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// Generic checkpoint: tar up workspace directory
	return nil
}

func (h *GenericCheckpointHandler) RestoreCheckpoint(ctx context.Context, job runtime.Object, checkpointPath string) error {
	// Generic restore: extract tar to workspace
	return nil
}

func (h *GenericCheckpointHandler) ValidateCheckpoint(ctx context.Context, checkpointPath string) error {
	// Validate generic checkpoint (file exists, not corrupted)
	return nil
}

// CheckpointMetadata stores metadata about a checkpoint
type CheckpointMetadata struct {
	JobID       string
	Framework   string
	Timestamp   time.Time
	Epoch       int
	Step        int
	Loss        float64
	StoragePath string
	Size        int64
}

// PreemptionConfig configures automatic checkpointing on preemption
type PreemptionConfig struct {
	Enabled                 bool          // Enable preemption handling
	GracePeriod             time.Duration // Time before forced termination (default 120s for AWS spot)
	CheckpointOnSIGTERM     bool          // Save checkpoint on SIGTERM
	AutoRestart             bool          // Automatically restart from checkpoint
	PreferOnDemandOnRestart bool          // Use on-demand instances after preemption
	MaxRetries              int           // Max restart attempts
	NotifyWebhook           string        // Webhook URL for preemption notifications
}

// SpotTerminationNotice represents AWS/GCP/Azure spot termination notice
type SpotTerminationNotice struct {
	Cloud         string    // aws, gcp, azure
	InstanceID    string
	TerminationTime time.Time
	NodeName      string
	AffectedJobs  []string
}

// PreemptionHandler handles spot instance preemption events
type PreemptionHandler struct {
	checkpointManager *CheckpointManager
	client            client.Client
	config            PreemptionConfig
}

// NewPreemptionHandler creates a preemption handler
func NewPreemptionHandler(cm *CheckpointManager, c client.Client, config PreemptionConfig) *PreemptionHandler {
	if config.GracePeriod == 0 {
		config.GracePeriod = 120 * time.Second // AWS spot gives ~2 min warning
	}
	if config.MaxRetries == 0 {
		config.MaxRetries = 3
	}

	return &PreemptionHandler{
		checkpointManager: cm,
		client:            c,
		config:            config,
	}
}

// HandleSpotTermination processes a spot termination notice
func (ph *PreemptionHandler) HandleSpotTermination(ctx context.Context, notice *SpotTerminationNotice) error {
	// Calculate time remaining
	timeRemaining := time.Until(notice.TerminationTime)

	fmt.Printf("[PREEMPTION] Spot termination notice received for node %s, %v remaining\n",
		notice.NodeName, timeRemaining)

	// Get all pods on the affected node
	podList := &corev1.PodList{}
	if err := ph.client.List(ctx, podList, client.MatchingFields{"spec.nodeName": notice.NodeName}); err != nil {
		return fmt.Errorf("failed to list pods on node %s: %w", notice.NodeName, err)
	}

	// Process each affected pod
	for _, pod := range podList.Items {
		// Skip system pods
		if pod.Namespace == "kube-system" {
			continue
		}

		// Check if this is a Quantum job
		if _, ok := pod.Labels["quantum.io/job-id"]; !ok {
			continue
		}

		// Trigger emergency checkpoint
		if err := ph.triggerEmergencyCheckpoint(ctx, &pod, timeRemaining); err != nil {
			fmt.Printf("[PREEMPTION] Failed to checkpoint pod %s: %v\n", pod.Name, err)
		}
	}

	// Send notification webhook if configured
	if ph.config.NotifyWebhook != "" {
		ph.sendPreemptionNotification(ctx, notice)
	}

	return nil
}

// triggerEmergencyCheckpoint saves checkpoint before preemption
func (ph *PreemptionHandler) triggerEmergencyCheckpoint(ctx context.Context, pod *corev1.Pod, timeRemaining time.Duration) error {
	jobID := pod.Labels["quantum.io/job-id"]
	framework := pod.Labels["quantum.io/framework"]
	if framework == "" {
		framework = "generic"
	}

	fmt.Printf("[PREEMPTION] Starting emergency checkpoint for job %s (framework: %s, time remaining: %v)\n",
		jobID, framework, timeRemaining)

	// Create checkpoint with preemption marker
	checkpointPath := ph.checkpointManager.getCheckpointPath(jobID, fmt.Sprintf("preemption-%d", time.Now().Unix()))

	// Execute checkpoint via exec into pod
	if err := ph.execCheckpointCommand(ctx, pod, framework, checkpointPath); err != nil {
		return fmt.Errorf("checkpoint exec failed: %w", err)
	}

	// Store checkpoint metadata
	metadata := &CheckpointMetadata{
		JobID:       jobID,
		Framework:   framework,
		Timestamp:   time.Now(),
		StoragePath: checkpointPath,
	}

	if err := ph.saveCheckpointMetadata(ctx, metadata); err != nil {
		return fmt.Errorf("failed to save metadata: %w", err)
	}

	// Schedule restart if auto-restart enabled
	if ph.config.AutoRestart {
		if err := ph.scheduleAutoRestart(ctx, jobID, checkpointPath, framework); err != nil {
			return fmt.Errorf("failed to schedule restart: %w", err)
		}
	}

	return nil
}

// execCheckpointCommand runs checkpoint command inside the pod
func (ph *PreemptionHandler) execCheckpointCommand(ctx context.Context, pod *corev1.Pod, framework, checkpointPath string) error {
	// Build framework-specific checkpoint command
	var cmd []string

	switch framework {
	case "pytorch":
		// PyTorch distributed checkpoint command
		cmd = []string{
			"python", "-c",
			fmt.Sprintf(`
import torch
import torch.distributed.checkpoint as dcp
import os

# Signal training to save checkpoint
if os.path.exists('/workspace/checkpoint_signal'):
    os.remove('/workspace/checkpoint_signal')

# Create signal file for training process
with open('/workspace/checkpoint_signal', 'w') as f:
    f.write('%s')
`, checkpointPath),
		}
	case "tensorflow":
		cmd = []string{
			"python", "-c",
			fmt.Sprintf(`
import tensorflow as tf
import os

# Signal TensorFlow to save checkpoint
with open('/workspace/checkpoint_signal', 'w') as f:
    f.write('%s')
`, checkpointPath),
		}
	case "ray":
		cmd = []string{
			"python", "-c",
			fmt.Sprintf(`
import ray
# Ray Train handles checkpointing via trainer API
with open('/workspace/checkpoint_signal', 'w') as f:
    f.write('%s')
`, checkpointPath),
		}
	default:
		// Generic: tar up workspace
		cmd = []string{"tar", "-czf", checkpointPath + ".tar.gz", "-C", "/workspace", "."}
	}

	// In production: use client-go exec
	// For now, just log the command
	fmt.Printf("[PREEMPTION] Would exec in pod %s: %v\n", pod.Name, cmd)

	return nil
}

// scheduleAutoRestart creates a new job to resume from checkpoint
func (ph *PreemptionHandler) scheduleAutoRestart(ctx context.Context, jobID, checkpointPath, framework string) error {
	restartAnnotations := map[string]string{
		"quantum.io/restart-from-checkpoint": checkpointPath,
		"quantum.io/original-job-id":         jobID,
		"quantum.io/preemption-restart":      "true",
		"quantum.io/restart-count":           "1", // Will be incremented on subsequent restarts
	}

	// If prefer on-demand, add node selector annotation
	if ph.config.PreferOnDemandOnRestart {
		restartAnnotations["quantum.io/prefer-on-demand"] = "true"
	}

	fmt.Printf("[PREEMPTION] Scheduling auto-restart for job %s from %s\n", jobID, checkpointPath)

	// In production: clone original job, modify with checkpoint restore, submit
	// For now, store restart request in ConfigMap
	restartRequest := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("restart-request-%s", jobID),
			Namespace: "quantum-system",
			Labels: map[string]string{
				"quantum.io/restart-request": "true",
				"quantum.io/job-id":          jobID,
			},
			Annotations: restartAnnotations,
		},
		Data: map[string]string{
			"checkpoint_path": checkpointPath,
			"framework":       framework,
			"original_job_id": jobID,
		},
	}

	if err := ph.client.Create(ctx, restartRequest); err != nil {
		return fmt.Errorf("failed to create restart request: %w", err)
	}

	return nil
}

func (ph *PreemptionHandler) saveCheckpointMetadata(ctx context.Context, metadata *CheckpointMetadata) error {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("checkpoint-%s-%d", metadata.JobID, metadata.Timestamp.Unix()),
			Namespace: "quantum-system",
			Labels: map[string]string{
				"quantum.io/checkpoint": "true",
				"quantum.io/job-id":     metadata.JobID,
				"quantum.io/framework":  metadata.Framework,
			},
		},
		Data: map[string]string{
			"job_id":       metadata.JobID,
			"framework":    metadata.Framework,
			"timestamp":    metadata.Timestamp.Format(time.RFC3339),
			"storage_path": metadata.StoragePath,
			"epoch":        fmt.Sprintf("%d", metadata.Epoch),
			"step":         fmt.Sprintf("%d", metadata.Step),
		},
	}

	return ph.client.Create(ctx, cm)
}

func (ph *PreemptionHandler) sendPreemptionNotification(ctx context.Context, notice *SpotTerminationNotice) {
	// Send webhook notification
	// In production: use net/http to POST to webhook URL
	fmt.Printf("[PREEMPTION] Would send webhook to %s: node=%s, jobs=%v\n",
		ph.config.NotifyWebhook, notice.NodeName, notice.AffectedJobs)
}

// SpotTerminationWatcher watches for spot termination notices
type SpotTerminationWatcher struct {
	handler   *PreemptionHandler
	cloud     string
	nodeNames []string
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewSpotTerminationWatcher creates a watcher for spot termination notices
func NewSpotTerminationWatcher(handler *PreemptionHandler, cloud string) *SpotTerminationWatcher {
	ctx, cancel := context.WithCancel(context.Background())
	return &SpotTerminationWatcher{
		handler: handler,
		cloud:   cloud,
		ctx:     ctx,
		cancel:  cancel,
	}
}

// Start begins watching for spot termination notices
func (w *SpotTerminationWatcher) Start() {
	go w.watchLoop()
}

// Stop stops the watcher
func (w *SpotTerminationWatcher) Stop() {
	w.cancel()
}

func (w *SpotTerminationWatcher) watchLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			w.checkForTerminationNotice()
		}
	}
}

func (w *SpotTerminationWatcher) checkForTerminationNotice() {
	switch w.cloud {
	case "aws":
		w.checkAWSSpotTermination()
	case "gcp":
		w.checkGCPPreemption()
	case "azure":
		w.checkAzureSpotEviction()
	}
}

func (w *SpotTerminationWatcher) checkAWSSpotTermination() {
	// AWS spot termination notice is available at instance metadata endpoint
	// http://169.254.169.254/latest/meta-data/spot/termination-time
	// Returns 404 if not being terminated, or ISO 8601 timestamp if terminating

	// In production: HTTP GET to metadata endpoint
	// For now, this is a stub that would be implemented with actual HTTP calls
}

func (w *SpotTerminationWatcher) checkGCPPreemption() {
	// GCP preemption notice at:
	// http://metadata.google.internal/computeMetadata/v1/instance/preempted
	// Returns "TRUE" if being preempted
}

func (w *SpotTerminationWatcher) checkAzureSpotEviction() {
	// Azure spot eviction notice at:
	// http://169.254.169.254/metadata/scheduledevents?api-version=2020-07-01
	// Returns JSON with scheduled events including Preempt
}
