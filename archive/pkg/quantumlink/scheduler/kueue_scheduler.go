// Package scheduler provides Kueue scheduler implementation
package scheduler

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	kueue "sigs.k8s.io/kueue/apis/kueue/v1beta1"
	kueueclient "sigs.k8s.io/kueue/client-go/clientset/versioned"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// KueueScheduler implements Scheduler interface using Kueue
type KueueScheduler struct {
	mu          sync.RWMutex
	logger      *zap.Logger
	k8sClient   kubernetes.Interface
	kueueClient kueueclient.Interface
	config      *KueueConfig
}

// KueueConfig holds Kueue-specific configuration
type KueueConfig struct {
	// Queue management
	DefaultQueue            string `json:"default_queue" default:"default"`
	DefaultClusterQueue     string `json:"default_cluster_queue" default:"cluster-queue"`

	// Resource flavors
	EnableResourceFlavors    bool     `json:"enable_resource_flavors" default:"true"`

	// Admission check
	WaitForAdmission         bool          `json:"wait_for_admission" default:"true"`
	AdmissionTimeout         time.Duration `json:"admission_timeout" default:"5m"`

	// Preemption
	EnablePreemption         bool   `json:"enable_preemption" default:"true"`
	PreemptionPolicy         string `json:"preemption_policy" default:"lowerPriority"`

	// Fair share
	EnableFairShare          bool `json:"enable_fair_share" default:"true"`
}

// NewKueueScheduler creates a new Kueue scheduler
func NewKueueScheduler(config *KueueConfig, k8sClient kubernetes.Interface, kueueClient kueueclient.Interface, logger *zap.Logger) (*KueueScheduler, error) {
	if config == nil {
		config = &KueueConfig{}
	}

	return &KueueScheduler{
		config:      config,
		k8sClient:   k8sClient,
		kueueClient: kueueClient,
		logger:      logger.Named("kueue_scheduler"),
	}, nil
}

// Name returns the scheduler name
func (s *KueueScheduler) Name() string {
	return "kueue"
}

// Submit submits a job to Kueue
func (s *KueueScheduler) Submit(ctx context.Context, req *SubmitRequest) (*SubmitResponse, error) {
	s.logger.Info("Submitting job to Kueue",
		zap.String("job_id", req.JobID),
		zap.String("name", req.Name),
		zap.Int32("priority", req.Priority),
	)

	// Create Workload for Kueue
	workload, err := s.createWorkload(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create workload: %w", err)
	}

	createdWorkload, err := s.kueueClient.KueueV1beta1().Workloads(req.Namespace).Create(ctx, workload, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create workload: %w", err)
	}

	s.logger.Info("Created Kueue workload",
		zap.String("workload", createdWorkload.Name),
		zap.String("job_id", req.JobID),
	)

	// If wait for admission is enabled, wait for the workload to be admitted
	var admissionTime *time.Time
	if s.config.WaitForAdmission {
		admitted, err := s.waitForAdmission(ctx, createdWorkload.Name, req.Namespace)
		if err != nil {
			return nil, fmt.Errorf("failed to wait for admission: %w", err)
		}
		if admitted {
			now := time.Now()
			admissionTime = &now
		}
	}

	// Create the actual Pod (or Job/Deployment based on workload type)
	_, err = s.createPod(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create pod: %w", err)
	}

	return &SubmitResponse{
		JobID:        req.JobID,
		SubmissionID: createdWorkload.Name,
		Status:       JobStatusQueued,
		Message:      "Job submitted to Kueue",
		ScheduledAt:  time.Now(),
		EstimatedStart: admissionTime,
	}, nil
}

// Cancel cancels a job
func (s *KueueScheduler) Cancel(ctx context.Context, jobID string) error {
	s.logger.Info("Cancelling job", zap.String("job_id", jobID))

	// Delete the workload
	err := s.kueueClient.KueueV1beta1().Workloads("").Delete(ctx, jobID, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete workload: %w", err)
	}

	// Also delete the associated pod
	err = s.k8sClient.CoreV1().Pods("").Delete(ctx, jobID, metav1.DeleteOptions{})
	if err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete pod: %w", err)
	}

	return nil
}

// Status gets the status of a job
func (s *KueueScheduler) Status(ctx context.Context, jobID string) (*JobStatus, error) {
	// Get workload status
	workload, err := s.kueueClient.KueueV1beta1().Workloads("").Get(ctx, jobID, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get workload: %w", err)
	}

	priority := int32(0)
	if workload.Spec.Priority != nil {
		priority = *workload.Spec.Priority
	}

	status := &JobStatus{
		JobID:     jobID,
		Name:      workload.Name,
		Namespace: workload.Namespace,
		Priority:  priority,
	}

	// Map Kueue conditions to job status
	for _, condition := range workload.Status.Conditions {
		if condition.Type == kueue.WorkloadAdmitted {
			if condition.Status == metav1.ConditionTrue {
				status.Status = JobStatusRunning
			} else {
				status.Status = JobStatusQueued
			}
		}
		if condition.Type == kueue.WorkloadFinished {
			if condition.Status == metav1.ConditionTrue {
				status.Status = JobStatusSucceeded
			}
		}
	}

	return status, nil
}

// List lists all jobs
func (s *KueueScheduler) List(ctx context.Context, filter *ListFilter) ([]*JobStatus, error) {
	// List workloads with optional filters
	listOpts := metav1.ListOptions{}
	if filter != nil {
		if filter.LabelSelector != nil {
			listOpts.LabelSelector = strings.Join(filter.LabelSelector, ",")
		}
	}

	workloads, err := s.kueueClient.KueueV1beta1().Workloads("").List(ctx, listOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to list workloads: %w", err)
	}

	jobs := make([]*JobStatus, 0, len(workloads.Items))
	for _, workload := range workloads.Items {
		status, err := s.Status(ctx, workload.Name)
		if err != nil {
			s.logger.Warn("Failed to get status for workload", zap.String("workload", workload.Name), zap.Error(err))
			continue
		}
		jobs = append(jobs, status)
	}

	return jobs, nil
}

// Update updates a job
func (s *KueueScheduler) Update(ctx context.Context, jobID string, req *UpdateRequest) error {
	// Get existing workload
	workload, err := s.kueueClient.KueueV1beta1().Workloads("").Get(ctx, jobID, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get workload: %w", err)
	}

	// Update priority if specified
	if req.Priority != nil {
		workload.Spec.Priority = req.Priority
	}

	// Update labels if specified
	if req.Labels != nil {
		if workload.Labels == nil {
			workload.Labels = make(map[string]string)
		}
		for k, v := range req.Labels {
			workload.Labels[k] = v
		}
	}

	// Update annotations if specified
	if req.Annotations != nil {
		if workload.Annotations == nil {
			workload.Annotations = make(map[string]string)
		}
		for k, v := range req.Annotations {
			workload.Annotations[k] = v
		}
	}

	// Update the workload
	_, err = s.kueueClient.KueueV1beta1().Workloads(workload.Namespace).Update(ctx, workload, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update workload: %w", err)
	}

	return nil
}

// HealthCheck checks if Kueue is healthy
func (s *KueueScheduler) HealthCheck(ctx context.Context) error {
	// Check if we can reach Kueue API
	_, err := s.kueueClient.KueueV1beta1().ClusterQueues().List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return fmt.Errorf("kueue health check failed: %w", err)
	}

	return nil
}

// Capabilities returns Kueue's capabilities
// Note: Kueue does NOT provide gang scheduling. Use Volcano or K8s 1.35+ native for gang scheduling.
// Kueue provides: MultiKueue (multi-cluster), Fair Sharing, Priority/Preemption, Quota Management
func (s *KueueScheduler) Capabilities() *Capabilities {
	return &Capabilities{
		GangScheduling:       false, // Use Volcano or K8s 1.35+ native for gang scheduling
		MinGangSize:         0,
		SupportsPreemption:   s.config.EnablePreemption,
		PreemptionPolicy:     s.config.PreemptionPolicy,
		SupportsFairShare:    s.config.EnableFairShare,
		SupportsPriority:     true,
		SupportsQuota:        true,
		SupportsTopology:     false, // Kueue doesn't have advanced topology support
		SupportsBackfill:     true,
		SupportsJobArrays:    false, // Kueue doesn't natively support job arrays
	}
}

// createWorkload creates a Kueue Workload
func (s *KueueScheduler) createWorkload(ctx context.Context, req *SubmitRequest) (*kueue.Workload, error) {
	// Build pod sets from resource requirements
	podSets := []kueue.PodSet{
		{
			Name: "main",
			Count: 1,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      req.Labels,
					Annotations: req.Annotations,
				},
				Spec: *s.buildPodSpec(req),
			},
		},
	}

	workload := &kueue.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      req.JobID,
			Namespace: req.Namespace,
			Labels:    req.Labels,
		},
		Spec: kueue.WorkloadSpec{
			PodSets: podSets,
			Priority: &req.Priority,
		},
	}

	// Set queue name if specified
	if req.Annotations != nil {
		if queue, ok := req.Annotations["kueue.sigs.k8s.io/queue-name"]; ok {
			workload.Spec.QueueName = kueue.LocalQueueName(queue)
		} else {
			workload.Spec.QueueName = kueue.LocalQueueName(s.config.DefaultQueue)
		}
	} else {
		workload.Spec.QueueName = kueue.LocalQueueName(s.config.DefaultQueue)
	}

	return workload, nil
}

// buildPodSpec builds a PodSpec from the request
func (s *KueueScheduler) buildPodSpec(req *SubmitRequest) *corev1.PodSpec {
	if req.PodTemplate == nil {
		return &corev1.PodSpec{}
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
				// Convert value source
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

	if req.PodTemplate.NodeSelector != nil {
		podSpec.NodeSelector = req.PodTemplate.NodeSelector
	}

	return podSpec
}

// convertResources converts resource requirements
func convertResources(rr *ResourceRequirements) corev1.ResourceList {
	rl := corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse(rr.CPU),
		corev1.ResourceMemory: resource.MustParse(rr.Memory),
	}

	if rr.GPU != "" {
		rl["nvidia.com/gpu"] = resource.MustParse(rr.GPU)
	}

	for k, v := range rr.Resources {
		rl[corev1.ResourceName(k)] = resource.MustParse(v)
	}

	return rl
}

// convertVolumeMounts converts volume mounts
func convertVolumeMounts(mounts []VolumeMount) []corev1.VolumeMount {
	vm := make([]corev1.VolumeMount, len(mounts))
	for i, m := range mounts {
		vm[i] = corev1.VolumeMount{
			Name:      m.Name,
			MountPath: m.MountPath,
			ReadOnly:  m.ReadOnly,
		}
	}
	return vm
}

// waitForAdmission waits for a workload to be admitted
func (s *KueueScheduler) waitForAdmission(ctx context.Context, name, namespace string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, s.config.AdmissionTimeout)
	defer cancel()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-ticker.C:
			workload, err := s.kueueClient.KueueV1beta1().Workloads(namespace).Get(ctx, name, metav1.GetOptions{})
			if err != nil {
				return false, fmt.Errorf("failed to get workload: %w", err)
			}

			for _, condition := range workload.Status.Conditions {
				if condition.Type == kueue.WorkloadAdmitted && condition.Status == metav1.ConditionTrue {
					return true, nil
				}
			}
		}
	}
}

// createPod creates the actual pod
func (s *KueueScheduler) createPod(ctx context.Context, req *SubmitRequest) (*corev1.Pod, error) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:        req.JobID,
			Namespace:   req.Namespace,
			Labels:      req.Labels,
			Annotations: req.Annotations,
		},
		Spec: *s.buildPodSpec(req),
	}

	return s.k8sClient.CoreV1().Pods(req.Namespace).Create(ctx, pod, metav1.CreateOptions{})
}
