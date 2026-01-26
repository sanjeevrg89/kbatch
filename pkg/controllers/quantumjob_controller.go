// Package controllers provides Kubernetes controllers for Quantum CRDs.
// The QuantumJobController watches QuantumJob resources and orchestrates
// job submission, routing, and lifecycle management.
package controllers

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// =============================================================================
// QuantumJob CRD Types
// =============================================================================

// QuantumJob represents a user-submitted HPC/ML job
// This is the main CRD that users interact with
type QuantumJob struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   QuantumJobSpec   `json:"spec,omitempty"`
	Status QuantumJobStatus `json:"status,omitempty"`
}

// QuantumJobSpec defines the desired state of a QuantumJob
type QuantumJobSpec struct {
	// Job source - one of Script, ConfigMap, or Inline
	Script    string `json:"script,omitempty"`    // Path to HPC script (Slurm/LSF/PBS)
	ConfigMap string `json:"configMap,omitempty"` // ConfigMap containing script
	Inline    string `json:"inline,omitempty"`    // Inline script content

	// Resource requirements (can be overridden or auto-detected from script)
	Nodes       int    `json:"nodes,omitempty"`
	GPUsPerNode int    `json:"gpusPerNode,omitempty"`
	CPUsPerTask int    `json:"cpusPerTask,omitempty"`
	Memory      string `json:"memory,omitempty"`
	TimeLimit   string `json:"timeLimit,omitempty"`

	// Scheduling preferences
	Partition   string   `json:"partition,omitempty"`   // Queue/partition name
	Priority    int32    `json:"priority,omitempty"`    // Job priority
	PreferCloud []string `json:"preferCloud,omitempty"` // Preferred clouds
	ExcludeCloud []string `json:"excludeCloud,omitempty"` // Excluded clouds

	// Accelerator preferences
	AcceleratorType string `json:"acceleratorType,omitempty"` // e.g., "nvidia-h100-80gb"
	RequireNVLink   bool   `json:"requireNvlink,omitempty"`
	RequireRDMA     bool   `json:"requireRdma,omitempty"`

	// Cost optimization
	SpotEnabled      bool    `json:"spotEnabled,omitempty"`
	MaxBudget        float64 `json:"maxBudget,omitempty"`        // Max $/hour
	CostOptimization bool    `json:"costOptimization,omitempty"` // Enable cost-optimized routing

	// Workload hints
	WorkloadType    string `json:"workloadType,omitempty"`    // pytorch, tensorflow, mpi, vllm, etc.
	Framework       string `json:"framework,omitempty"`       // Detected or specified framework
	IsInference     bool   `json:"isInference,omitempty"`     // Inference workload
	ElasticEnabled  bool   `json:"elasticEnabled,omitempty"`  // Enable elastic training

	// Checkpointing
	CheckpointEnabled  bool   `json:"checkpointEnabled,omitempty"`
	CheckpointPath     string `json:"checkpointPath,omitempty"`
	CheckpointInterval string `json:"checkpointInterval,omitempty"`

	// Environment
	Image    string            `json:"image,omitempty"`    // Container image
	ImagePullSecrets []string  `json:"imagePullSecrets,omitempty"`
	Env      map[string]string `json:"env,omitempty"`      // Environment variables
	Volumes  []VolumeMount     `json:"volumes,omitempty"`  // Volume mounts

	// Notifications
	NotifyOnComplete bool     `json:"notifyOnComplete,omitempty"`
	NotifyOnFailure  bool     `json:"notifyOnFailure,omitempty"`
	NotifyChannels   []string `json:"notifyChannels,omitempty"` // slack, email, webhook
}

// VolumeMount defines a volume to mount into the job
type VolumeMount struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	SubPath   string `json:"subPath,omitempty"`
	ReadOnly  bool   `json:"readOnly,omitempty"`
	// Volume source (one of)
	PVC        string `json:"pvc,omitempty"`
	ConfigMap  string `json:"configMap,omitempty"`
	Secret     string `json:"secret,omitempty"`
	HostPath   string `json:"hostPath,omitempty"`
	EmptyDir   bool   `json:"emptyDir,omitempty"`
	NFS        *NFSVolumeSource `json:"nfs,omitempty"`
}

// NFSVolumeSource defines an NFS volume
type NFSVolumeSource struct {
	Server   string `json:"server"`
	Path     string `json:"path"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// QuantumJobStatus defines the observed state of a QuantumJob
type QuantumJobStatus struct {
	// Current state
	Phase      JobPhase   `json:"phase"`
	Conditions []JobCondition `json:"conditions,omitempty"`

	// Timing
	SubmitTime    *metav1.Time `json:"submitTime,omitempty"`
	StartTime     *metav1.Time `json:"startTime,omitempty"`
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`

	// Orchestration decision
	Backend         string `json:"backend,omitempty"`         // kueue, volcano, slurm, native-k8s
	TargetCluster   string `json:"targetCluster,omitempty"`   // For multi-cluster
	RoutingReason   string `json:"routingReason,omitempty"`

	// Resource allocation
	AllocatedCloud     string `json:"allocatedCloud,omitempty"`
	AllocatedRegion    string `json:"allocatedRegion,omitempty"`
	AllocatedNodes     int    `json:"allocatedNodes,omitempty"`
	AllocatedGPUs      int    `json:"allocatedGpus,omitempty"`
	AcceleratorType    string `json:"acceleratorType,omitempty"`
	EstimatedCostPerHour float64 `json:"estimatedCostPerHour,omitempty"`
	ActualCost         float64 `json:"actualCost,omitempty"`

	// Child resources
	ChildResources []ChildResource `json:"childResources,omitempty"`

	// Progress
	Progress      int    `json:"progress,omitempty"`      // 0-100
	ProgressMessage string `json:"progressMessage,omitempty"`

	// Checkpointing
	LastCheckpoint     string       `json:"lastCheckpoint,omitempty"`
	LastCheckpointTime *metav1.Time `json:"lastCheckpointTime,omitempty"`

	// Exit info
	ExitCode int    `json:"exitCode,omitempty"`
	Message  string `json:"message,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// JobPhase represents the current phase of a QuantumJob
type JobPhase string

const (
	JobPhasePending    JobPhase = "Pending"
	JobPhaseQueued     JobPhase = "Queued"
	JobPhaseScheduled  JobPhase = "Scheduled"
	JobPhaseRunning    JobPhase = "Running"
	JobPhaseSucceeded  JobPhase = "Succeeded"
	JobPhaseFailed     JobPhase = "Failed"
	JobPhaseCancelled  JobPhase = "Cancelled"
	JobPhasePreempted  JobPhase = "Preempted"
	JobPhaseSuspended  JobPhase = "Suspended"
)

// JobCondition describes the state of a job at a certain point
type JobCondition struct {
	Type               string             `json:"type"`
	Status             corev1.ConditionStatus `json:"status"`
	LastTransitionTime metav1.Time        `json:"lastTransitionTime,omitempty"`
	Reason             string             `json:"reason,omitempty"`
	Message            string             `json:"message,omitempty"`
}

// ChildResource tracks resources created by the controller
type ChildResource struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Namespace  string `json:"namespace,omitempty"`
	UID        string `json:"uid,omitempty"`
}

// QuantumJobList contains a list of QuantumJob
type QuantumJobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []QuantumJob `json:"items"`
}

// =============================================================================
// QuantumJob Controller
// =============================================================================

const (
	quantumJobFinalizer = "quantum.io/job-finalizer"
	reconcileInterval   = 30 * time.Second
)

// QuantumJobReconciler reconciles a QuantumJob object
type QuantumJobReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

// +kubebuilder:rbac:groups=quantum.io,resources=quantumjobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=quantum.io,resources=quantumjobs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=quantum.io,resources=quantumjobs/finalizers,verbs=update
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=kubeflow.org,resources=pytorchjobs;tfjobs;mpijobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ray.io,resources=rayjobs;rayclusters,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=kueue.x-k8s.io,resources=workloads,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=configmaps;secrets;services;pods,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// Reconcile handles QuantumJob reconciliation
func (r *QuantumJobReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Reconciling QuantumJob", "name", req.Name, "namespace", req.Namespace)

	// Fetch the QuantumJob instance
	var job QuantumJob
	if err := r.Get(ctx, req.NamespacedName, &job); err != nil {
		if errors.IsNotFound(err) {
			// Job was deleted
			return ctrl.Result{}, nil
		}
		logger.Error(err, "unable to fetch QuantumJob")
		return ctrl.Result{}, err
	}

	// Handle deletion
	if !job.ObjectMeta.DeletionTimestamp.IsZero() {
		return r.handleDeletion(ctx, &job)
	}

	// Add finalizer if not present
	if !controllerutil.ContainsFinalizer(&job, quantumJobFinalizer) {
		controllerutil.AddFinalizer(&job, quantumJobFinalizer)
		if err := r.Update(ctx, &job); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Handle based on current phase
	switch job.Status.Phase {
	case "", JobPhasePending:
		return r.handlePending(ctx, &job)
	case JobPhaseQueued:
		return r.handleQueued(ctx, &job)
	case JobPhaseScheduled:
		return r.handleScheduled(ctx, &job)
	case JobPhaseRunning:
		return r.handleRunning(ctx, &job)
	case JobPhaseSucceeded, JobPhaseFailed, JobPhaseCancelled:
		return r.handleCompleted(ctx, &job)
	case JobPhaseSuspended:
		return r.handleSuspended(ctx, &job)
	default:
		logger.Info("Unknown phase, treating as pending", "phase", job.Status.Phase)
		return r.handlePending(ctx, &job)
	}
}

// handlePending processes a job in Pending phase
func (r *QuantumJobReconciler) handlePending(ctx context.Context, job *QuantumJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Processing pending job", "name", job.Name)

	// 1. Parse the job script if provided
	// 2. Run unified orchestration to determine backend, cluster, accelerator, etc.
	// 3. Create child resources (PyTorchJob, Kueue Workload, etc.)

	// Update status to Queued
	job.Status.Phase = JobPhaseQueued
	job.Status.SubmitTime = &metav1.Time{Time: time.Now()}

	if err := r.Status().Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}

	r.Recorder.Event(job, corev1.EventTypeNormal, "Queued", "Job submitted and queued for scheduling")

	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

// handleQueued processes a job in Queued phase
func (r *QuantumJobReconciler) handleQueued(ctx context.Context, job *QuantumJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Processing queued job", "name", job.Name)

	// Check if child resources are admitted/scheduled
	// This depends on the backend (Kueue, Volcano, etc.)

	// For now, transition to Scheduled after brief wait
	job.Status.Phase = JobPhaseScheduled
	job.Status.Backend = "kueue" // Would be set by orchestrator

	if err := r.Status().Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}

	r.Recorder.Event(job, corev1.EventTypeNormal, "Scheduled", "Job scheduled for execution")

	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

// handleScheduled processes a job in Scheduled phase
func (r *QuantumJobReconciler) handleScheduled(ctx context.Context, job *QuantumJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Processing scheduled job", "name", job.Name)

	// Check if pods are running
	// Transition to Running when execution begins

	job.Status.Phase = JobPhaseRunning
	job.Status.StartTime = &metav1.Time{Time: time.Now()}

	if err := r.Status().Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}

	r.Recorder.Event(job, corev1.EventTypeNormal, "Running", "Job execution started")

	return ctrl.Result{RequeueAfter: reconcileInterval}, nil
}

// handleRunning processes a job in Running phase
func (r *QuantumJobReconciler) handleRunning(ctx context.Context, job *QuantumJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Monitoring running job", "name", job.Name)

	// Check child resource status
	// Update progress
	// Handle checkpointing
	// Detect completion or failure

	// For now, just requeue to check status periodically
	return ctrl.Result{RequeueAfter: reconcileInterval}, nil
}

// handleCompleted processes a completed job (Succeeded, Failed, or Cancelled)
func (r *QuantumJobReconciler) handleCompleted(ctx context.Context, job *QuantumJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Job completed", "name", job.Name, "phase", job.Status.Phase)

	// Record final metrics
	// Clean up temporary resources
	// Send notifications if configured

	return ctrl.Result{}, nil
}

// handleSuspended processes a suspended job
func (r *QuantumJobReconciler) handleSuspended(ctx context.Context, job *QuantumJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Job suspended", "name", job.Name)

	// Check if suspension should be lifted
	return ctrl.Result{RequeueAfter: reconcileInterval}, nil
}

// handleDeletion handles cleanup when a QuantumJob is deleted
func (r *QuantumJobReconciler) handleDeletion(ctx context.Context, job *QuantumJob) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Handling deletion", "name", job.Name)

	// Clean up child resources
	for _, child := range job.Status.ChildResources {
		// Delete child resource
		logger.Info("Cleaning up child resource", "kind", child.Kind, "name", child.Name)
	}

	// Remove finalizer
	controllerutil.RemoveFinalizer(job, quantumJobFinalizer)
	if err := r.Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager
func (r *QuantumJobReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&QuantumJob{}).
		// Watch child resources
		// Owns(&batchv1.Job{}).
		// Owns(&kubeflowv1.PyTorchJob{}).
		Complete(r)
}

// =============================================================================
// Helper Functions
// =============================================================================

// setCondition updates or adds a condition to the job status
func setCondition(job *QuantumJob, condType string, status corev1.ConditionStatus, reason, message string) {
	now := metav1.Now()
	for i := range job.Status.Conditions {
		if job.Status.Conditions[i].Type == condType {
			job.Status.Conditions[i].Status = status
			job.Status.Conditions[i].Reason = reason
			job.Status.Conditions[i].Message = message
			job.Status.Conditions[i].LastTransitionTime = now
			return
		}
	}
	job.Status.Conditions = append(job.Status.Conditions, JobCondition{
		Type:               condType,
		Status:             status,
		LastTransitionTime: now,
		Reason:             reason,
		Message:            message,
	})
}

// getCondition returns the condition with the given type
func getCondition(job *QuantumJob, condType string) *JobCondition {
	for i := range job.Status.Conditions {
		if job.Status.Conditions[i].Type == condType {
			return &job.Status.Conditions[i]
		}
	}
	return nil
}

// DeepCopyInto copies all properties of this object into another object of the
// same type that is provided as a pointer.
func (in *QuantumJob) DeepCopyInto(out *QuantumJob) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy creates a deep copy of QuantumJob
func (in *QuantumJob) DeepCopy() *QuantumJob {
	if in == nil {
		return nil
	}
	out := new(QuantumJob)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as runtime.Object
func (in *QuantumJob) DeepCopyObject() runtime.Object {
	return in.DeepCopy()
}

// DeepCopyInto copies QuantumJobSpec
func (in *QuantumJobSpec) DeepCopyInto(out *QuantumJobSpec) {
	*out = *in
	if in.PreferCloud != nil {
		out.PreferCloud = make([]string, len(in.PreferCloud))
		copy(out.PreferCloud, in.PreferCloud)
	}
	if in.ExcludeCloud != nil {
		out.ExcludeCloud = make([]string, len(in.ExcludeCloud))
		copy(out.ExcludeCloud, in.ExcludeCloud)
	}
	if in.Env != nil {
		out.Env = make(map[string]string, len(in.Env))
		for k, v := range in.Env {
			out.Env[k] = v
		}
	}
	if in.Volumes != nil {
		out.Volumes = make([]VolumeMount, len(in.Volumes))
		copy(out.Volumes, in.Volumes)
	}
	if in.ImagePullSecrets != nil {
		out.ImagePullSecrets = make([]string, len(in.ImagePullSecrets))
		copy(out.ImagePullSecrets, in.ImagePullSecrets)
	}
	if in.NotifyChannels != nil {
		out.NotifyChannels = make([]string, len(in.NotifyChannels))
		copy(out.NotifyChannels, in.NotifyChannels)
	}
}

// DeepCopyInto copies QuantumJobStatus
func (in *QuantumJobStatus) DeepCopyInto(out *QuantumJobStatus) {
	*out = *in
	if in.Conditions != nil {
		out.Conditions = make([]JobCondition, len(in.Conditions))
		copy(out.Conditions, in.Conditions)
	}
	if in.ChildResources != nil {
		out.ChildResources = make([]ChildResource, len(in.ChildResources))
		copy(out.ChildResources, in.ChildResources)
	}
	if in.SubmitTime != nil {
		out.SubmitTime = in.SubmitTime.DeepCopy()
	}
	if in.StartTime != nil {
		out.StartTime = in.StartTime.DeepCopy()
	}
	if in.CompletionTime != nil {
		out.CompletionTime = in.CompletionTime.DeepCopy()
	}
	if in.LastCheckpointTime != nil {
		out.LastCheckpointTime = in.LastCheckpointTime.DeepCopy()
	}
}

// DeepCopyInto copies QuantumJobList
func (in *QuantumJobList) DeepCopyInto(out *QuantumJobList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]QuantumJob, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

// DeepCopy creates a deep copy of QuantumJobList
func (in *QuantumJobList) DeepCopy() *QuantumJobList {
	if in == nil {
		return nil
	}
	out := new(QuantumJobList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as runtime.Object
func (in *QuantumJobList) DeepCopyObject() runtime.Object {
	return in.DeepCopy()
}

// Ensure types implement runtime.Object
var _ runtime.Object = &QuantumJob{}
var _ runtime.Object = &QuantumJobList{}
