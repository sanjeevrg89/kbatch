// Package scheduler provides Volcano scheduler implementation for gang scheduling
// Volcano is production-ready and the recommended choice for gang scheduling on Kubernetes
// See: https://volcano.sh/en/docs/
package scheduler

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	batchv1alpha1 "volcano.sh/apis/pkg/apis/batch/v1alpha1"
	busv1alpha1 "volcano.sh/apis/pkg/apis/bus/v1alpha1"
	volcanoclient "volcano.sh/apis/pkg/client/clientset/versioned"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// VolcanoScheduler implements Scheduler interface using Volcano for gang scheduling
// Volcano is the production-ready solution for gang scheduling on Kubernetes today
type VolcanoScheduler struct {
	mu            sync.RWMutex
	logger        *zap.Logger
	k8sClient     kubernetes.Interface
	volcanoClient volcanoclient.Interface
	config        *VolcanoConfig
}

// VolcanoConfig holds Volcano-specific configuration
type VolcanoConfig struct {
	// Queue management
	DefaultQueue     string `json:"default_queue" default:"default"`

	// Gang scheduling
	EnableGangSched   bool `json:"enable_gang_scheduling" default:"true"`
	MinAvailable     int  `json:"min_available" default:"1"`

	// Task topology
	// tasks can have different roles: master, worker, ps, worker
	TaskRoles        []TaskRoleConfig `json:"task_roles"`

	// Preemption
	EnablePreemption  bool   `json:"enable_preemption" default:"true"`
	PreemptionPolicy  string `json:"preemption_policy" default:""`

	// Fair share
	EnableFairShare   bool `json:"enable_fair_share" default:"true"`

	// Priority classes
	DefaultPriorityClass string `json:"default_priority_class" default:""`
}

// TaskRoleConfig defines a task role configuration
type TaskRoleConfig struct {
	Name          string `json:"name"`
	Replicas      int    `json:"replicas"`
	TemplateName  string `json:"template_name"`
}

// NewVolcanoScheduler creates a new Volcano scheduler
func NewVolcanoScheduler(config *VolcanoConfig, k8sClient kubernetes.Interface, volcanoClient volcanoclient.Interface, logger *zap.Logger) (*VolcanoScheduler, error) {
	if config == nil {
		config = &VolcanoConfig{}
	}

	return &VolcanoScheduler{
		config:        config,
		k8sClient:     k8sClient,
		volcanoClient: volcanoClient,
		logger:        logger.Named("volcano_scheduler"),
	}, nil
}

// Name returns the scheduler name
func (s *VolcanoScheduler) Name() string {
	return "volcano"
}

// Submit submits a job to Volcano
func (s *VolcanoScheduler) Submit(ctx context.Context, req *SubmitRequest) (*SubmitResponse, error) {
	s.logger.Info("Submitting job to Volcano",
		zap.String("job_id", req.JobID),
		zap.String("name", req.Name),
		zap.Int32("priority", req.Priority),
	)

	// Create Volcano Job
	job, err := s.createVolcanoJob(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create volcano job: %w", err)
	}

	createdJob, err := s.volcanoClient.BatchV1alpha1().Jobs(req.Namespace).Create(ctx, job, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create job: %w", err)
	}

	s.logger.Info("Created Volcano job",
		zap.String("job", createdJob.Name),
		zap.String("job_id", req.JobID),
	)

	return &SubmitResponse{
		JobID:        req.JobID,
		SubmissionID: createdJob.Name,
		Status:       JobStatusPending,
		Message:      "Job submitted to Volcano with gang scheduling",
		ScheduledAt:  time.Now(),
	}, nil
}

// Cancel cancels a job
func (s *VolcanoScheduler) Cancel(ctx context.Context, jobID string) error {
	s.logger.Info("Cancelling job", zap.String("job_id", jobID))

	// Delete the Volcano job
	err := s.volcanoClient.BatchV1alpha1().Jobs("").Delete(ctx, jobID, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete job: %w", err)
	}

	return nil
}

// Status gets the status of a job
func (s *VolcanoScheduler) Status(ctx context.Context, jobID string) (*JobStatus, error) {
	// Get Volcano job
	job, err := s.volcanoClient.BatchV1alpha1().Jobs("").Get(ctx, jobID, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	priority := int32(0)
	if job.Spec.PriorityClassName != "" {
		priority = parsePriorityFromClassName(job.Spec.PriorityClassName)
	}

	status := &JobStatus{
		JobID:      jobID,
		Name:       job.Name,
		Namespace:  job.Namespace,
		Priority:   priority,
		Status:     mapVolcanoPhaseToJobStatus(job.Status.State.Phase),
	}

	// Set timing info
	status.SubmittedAt = job.CreationTimestamp.Time
	if !job.Status.State.LastTransitionTime.IsZero() {
		t := job.Status.State.LastTransitionTime.Time
		status.StartedAt = &t
	}

	if job.Status.Succeeded > 0 {
		status.Status = JobStatusSucceeded
	}

	// Set assigned nodes from task status (API changed to TaskStatusCount)
	for taskName, taskState := range job.Status.TaskStatusCount {
		s.logger.Debug("Task status", zap.String("task", taskName))
		// TaskStatusCount now provides count per PodPhase
		for phase, count := range taskState.Phase {
			s.logger.Debug("Task phase", zap.String("phase", string(phase)), zap.Int32("count", count))
		}
	}

	return status, nil
}

// List lists all jobs
func (s *VolcanoScheduler) List(ctx context.Context, filter *ListFilter) ([]*JobStatus, error) {
	namespace := ""
	if filter != nil && filter.Namespace != "" {
		namespace = filter.Namespace
	}

	listOpts := metav1.ListOptions{}
	if filter != nil && filter.LabelSelector != nil {
		listOpts.LabelSelector = strings.Join(filter.LabelSelector, ",")
	}

	jobs, err := s.volcanoClient.BatchV1alpha1().Jobs(namespace).List(ctx, listOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}

	result := make([]*JobStatus, 0, len(jobs.Items))
	for _, job := range jobs.Items {
		status, err := s.Status(ctx, job.Name)
		if err != nil {
			s.logger.Warn("Failed to get status for job", zap.String("job", job.Name), zap.Error(err))
			continue
		}
		result = append(result, status)
	}

	return result, nil
}

// Update updates a job
func (s *VolcanoScheduler) Update(ctx context.Context, jobID string, req *UpdateRequest) error {
	// Get existing job
	job, err := s.volcanoClient.BatchV1alpha1().Jobs("").Get(ctx, jobID, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get job: %w", err)
	}

	// Update priority class if specified
	if req.Priority != nil {
		job.Spec.PriorityClassName = fmt.Sprintf("volcano-%d", *req.Priority)
	}

	// Update labels if specified
	if req.Labels != nil {
		if job.Labels == nil {
			job.Labels = make(map[string]string)
		}
		for k, v := range req.Labels {
			job.Labels[k] = v
		}
	}

	// Update annotations if specified
	if req.Annotations != nil {
		if job.Annotations == nil {
			job.Annotations = make(map[string]string)
		}
		for k, v := range req.Annotations {
			job.Annotations[k] = v
		}
	}

	// Update the job
	_, err = s.volcanoClient.BatchV1alpha1().Jobs(job.Namespace).Update(ctx, job, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update job: %w", err)
	}

	return nil
}

// HealthCheck checks if Volcano is healthy
func (s *VolcanoScheduler) HealthCheck(ctx context.Context) error {
	// Check if we can reach Volcano API
	_, err := s.volcanoClient.BatchV1alpha1().Jobs("").List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return fmt.Errorf("volcano health check failed: %w", err)
	}

	return nil
}

// Capabilities returns Volcano's capabilities
// Volcano is the production-ready gang scheduling solution for Kubernetes
func (s *VolcanoScheduler) Capabilities() *Capabilities {
	return &Capabilities{
		GangScheduling:       true, // Volcano's primary feature
		MinGangSize:         1,    // Supports any gang size
		SupportsPreemption:   s.config.EnablePreemption,
		PreemptionPolicy:     s.config.PreemptionPolicy,
		SupportsFairShare:    s.config.EnableFairShare,
		SupportsPriority:     true,
		SupportsQuota:        true,
		SupportsTopology:     true, // Volcano supports topology awareness
		TopologyLevels:       []string{"node", "rack", "zone"},
		SupportsBackfill:     true,
		SupportsJobArrays:    true, // Volcano supports job arrays via mpi-job and spark-operator
		MaxJobArraySize:      10000, // Can handle large job arrays
	}
}

// createVolcanoJob creates a Volcano Job from the request
func (s *VolcanoScheduler) createVolcanoJob(ctx context.Context, req *SubmitRequest) (*batchv1alpha1.Job, error) {
	// Build task spec from pod template
	taskSpec := s.buildTaskSpec(req)

	// Calculate min available for gang scheduling
	minAvailable := s.config.MinAvailable
	if minAvailable == 0 {
		minAvailable = 1
	}

	job := &batchv1alpha1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:        req.JobID,
			Namespace:   req.Namespace,
			Labels:      req.Labels,
			Annotations: req.Annotations,
		},
		Spec: batchv1alpha1.JobSpec{
			// Scheduler name - use volcano scheduler
			SchedulerName: "volcano",

			// Queue for fair sharing
			Queue: s.config.DefaultQueue,

			// Minimum available pods for gang scheduling
			MinAvailable: int32(minAvailable),

			// Priority class name
			PriorityClassName: fmt.Sprintf("volcano-%d", req.Priority),

			// Tasks
			Tasks: []batchv1alpha1.TaskSpec{
				{
					Name:     "main",
					Replicas: 1,
					Template: *taskSpec,
				},
			},

			// Task policies - gang scheduling (API changed to LifecyclePolicy)
			Policies: []batchv1alpha1.LifecyclePolicy{
				{
					Event:  busv1alpha1.PodEvictedEvent,
					Action: busv1alpha1.RestartJobAction,
				},
			},

			// Plugins - enable gang scheduling (API changed to []string)
			Plugins: map[string][]string{
				"svc":      {},
				"env":      {},
				"ssh":      {},
				"gang":     {}, // Enable gang scheduling plugin
				"fair":     {}, // Enable fair sharing
				"task":     {},
				"priority": {},
			},
		},
	}

	// Add queue name annotation
	if req.Annotations != nil {
		if queue, ok := req.Annotations["volcano.sh/queue-name"]; ok {
			job.Spec.Queue = queue
		}
	}

	return job, nil
}

// buildTaskSpec builds a Pod template spec from the request
func (s *VolcanoScheduler) buildTaskSpec(req *SubmitRequest) *corev1.PodTemplateSpec {
	if req.PodTemplate == nil {
		return &corev1.PodTemplateSpec{
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{
					{
						Name:  "default",
						Image: "busybox",
					},
				},
			},
		}
	}

	containers := make([]corev1.Container, len(req.PodTemplate.Containers))
	for i, c := range req.PodTemplate.Containers {
		containers[i] = corev1.Container{
			Name:         c.Name,
			Image:        c.Image,
			Command:      c.Command,
			Args:         c.Args,
			WorkingDir:   c.WorkingDir,
			VolumeMounts: convertVolumeMounts(c.VolumeMounts),
		}

		// Add resources if specified
		if c.Resources != nil {
			containers[i].Resources = corev1.ResourceRequirements{
				Requests: convertResources(c.Resources),
				Limits:   convertResources(c.Resources),
			}
		}

		// Add env vars
		for _, e := range c.Env {
			envVar := corev1.EnvVar{
				Name:  e.Name,
				Value: e.Value,
			}
			if e.ValueFrom != nil {
				if e.ValueFrom.ConfigMapRef != "" {
					envVar.ValueFrom = &corev1.EnvVarSource{
						ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
							LocalObjectReference: corev1.LocalObjectReference{Name: e.ValueFrom.ConfigMapRef},
						},
					}
				}
				if e.ValueFrom.SecretRef != "" {
					envVar.ValueFrom = &corev1.EnvVarSource{
						SecretKeyRef: &corev1.SecretKeySelector{
							LocalObjectReference: corev1.LocalObjectReference{Name: e.ValueFrom.SecretRef},
						},
					}
				}
			}
			containers[i].Env = append(containers[i].Env, envVar)
		}
	}

	podSpec := &corev1.PodSpec{
		Containers:    containers,
		RestartPolicy: corev1.RestartPolicyNever,
	}

	// Add node selector if specified
	if req.PodTemplate.NodeSelector != nil {
		podSpec.NodeSelector = req.PodTemplate.NodeSelector
	}

	// Add tolerations if specified
	for _, t := range req.Tolerations {
		podSpec.Tolerations = append(podSpec.Tolerations, corev1.Toleration{
			Key:               t.Key,
			Operator:         corev1.TolerationOperator(t.Operator),
			Value:            t.Value,
			Effect:           corev1.TaintEffect(t.Effect),
			TolerationSeconds: t.TolerationSeconds,
		})
	}

	return &corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Labels:      req.Labels,
			Annotations: req.Annotations,
		},
		Spec: *podSpec,
	}
}

// mapVolcanoPhaseToJobStatus maps Volcano job phase to job status
func mapVolcanoPhaseToJobStatus(phase batchv1alpha1.JobPhase) JobStatusCode {
	switch phase {
	case batchv1alpha1.Pending:
		return JobStatusPending
	case batchv1alpha1.Running:
		return JobStatusRunning
	case batchv1alpha1.Completed:
		return JobStatusSucceeded
	case batchv1alpha1.Failed:
		return JobStatusFailed
	case batchv1alpha1.Aborted:
		return JobStatusCancelled
	case batchv1alpha1.Terminated:
		return JobStatusCancelled
	default:
		return JobStatusUnknown
	}
}

// parsePriorityFromClassName extracts priority from priority class name
func parsePriorityFromClassName(className string) int32 {
	var priority int32
	if _, err := fmt.Sscanf(className, "volcano-%d", &priority); err == nil {
		return priority
	}
	return 0
}
