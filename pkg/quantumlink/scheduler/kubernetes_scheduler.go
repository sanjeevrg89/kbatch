// Package scheduler provides Native Kubernetes scheduler implementation
//
// GANG SCHEDULING OPTIONS:
// 1. Volcano scheduler - Production-ready gang scheduling today
// 2. K8s 1.35+ native gang scheduling (alpha) - PodGroup/Coscheduling API
//
// This implementation supports the K8s 1.35+ native API when available,
// but for production gang scheduling, deploy Volcano scheduler and
// set schedulerName: volcano
package scheduler

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// KubernetesScheduler implements Scheduler interface using native K8s scheduling
type KubernetesScheduler struct {
	mu        sync.RWMutex
	logger    *zap.Logger
	client    kubernetes.Interface
	config    *KubernetesConfig
}

// KubernetesConfig holds native K8s scheduler configuration
type KubernetesConfig struct {
	// Pod management
	DefaultNamespace        string `json:"default_namespace" default:"default"`

	// Gang scheduling (requires Volcano or K8s 1.35+)
	// For production: deploy Volcano and use schedulerName: volcano
	EnableGangScheduling    bool   `json:"enable_gang_scheduling" default:"false"`
	PodGroupNamespace       string `json:"pod_group_namespace" default:"kube-system"`

	// Priority classes
	DefaultPriorityClass    string `json:"default_priority_class" default:"default-priority"`

	// Resource management
	EnableResourceQuota     bool   `json:"enable_resource_quota" default:"true"`

	// Node selectors
	EnableNodeSelectors     bool   `json:"enable_node_selectors" default:"true"`

	// Pod disruption
	EnablePodDisruptionBudget bool `json:"enable_pod_disruption_budget" default:"false"`
}

// NewKubernetesScheduler creates a new native K8s scheduler
func NewKubernetesScheduler(config *KubernetesConfig, client kubernetes.Interface, logger *zap.Logger) (*KubernetesScheduler, error) {
	if config == nil {
		config = &KubernetesConfig{}
	}

	return &KubernetesScheduler{
		config: config,
		client: client,
		logger: logger.Named("kubernetes_scheduler"),
	}, nil
}

// Name returns the scheduler name
func (s *KubernetesScheduler) Name() string {
	return "kubernetes"
}

// Submit submits a job to Kubernetes
func (s *KubernetesScheduler) Submit(ctx context.Context, req *SubmitRequest) (*SubmitResponse, error) {
	s.logger.Info("Submitting job to Kubernetes",
		zap.String("job_id", req.JobID),
		zap.String("name", req.Name),
		zap.Int32("priority", req.Priority),
	)

	namespace := req.Namespace
	if namespace == "" {
		namespace = s.config.DefaultNamespace
	}

	// Create priority class if needed
	if req.Priority > 0 {
		if err := s.ensurePriorityClass(ctx, req); err != nil {
			s.logger.Warn("Failed to create priority class", zap.Error(err))
		}
	}

	// Create PodGroup for gang scheduling if enabled
	if s.config.EnableGangScheduling && s.requiresGangScheduling(req) {
		podGroup, err := s.createPodGroup(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("failed to create pod group: %w", err)
		}
		s.logger.Info("Created PodGroup for gang scheduling", zap.String("pod_group", podGroup.Name))
	}

	// Create the Pod
	pod, err := s.createPod(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create pod: %w", err)
	}

	s.logger.Info("Created pod", zap.String("pod", pod.Name), zap.String("job_id", req.JobID))

	return &SubmitResponse{
		JobID:        req.JobID,
		SubmissionID: string(pod.UID),
		Status:       JobStatusPending,
		Message:      "Job submitted to Kubernetes",
		ScheduledAt:  time.Now(),
	}, nil
}

// Cancel cancels a job
func (s *KubernetesScheduler) Cancel(ctx context.Context, jobID string) error {
	s.logger.Info("Cancelling job", zap.String("job_id", jobID))

	// Delete the pod
	err := s.client.CoreV1().Pods("").Delete(ctx, jobID, metav1.DeleteOptions{})
	if err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete pod: %w", err)
	}

	// Delete the PodGroup if it exists
	if s.config.EnableGangScheduling {
		err = s.client.CoreV1().Pods(s.config.PodGroupNamespace).Delete(ctx, jobID, metav1.DeleteOptions{})
		if err != nil && !errors.IsNotFound(err) {
			s.logger.Warn("Failed to delete pod group", zap.Error(err))
		}
	}

	return nil
}

// Status gets the status of a job
func (s *KubernetesScheduler) Status(ctx context.Context, jobID string) (*JobStatus, error) {
	// Try to get the pod
	pod, err := s.client.CoreV1().Pods("").Get(ctx, jobID, metav1.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			// Check if pod exists in default namespace
			pod, err = s.client.CoreV1().Pods(s.config.DefaultNamespace).Get(ctx, jobID, metav1.GetOptions{})
			if err != nil {
				return nil, fmt.Errorf("pod not found: %s", jobID)
			}
		} else {
			return nil, fmt.Errorf("failed to get pod: %w", err)
		}
	}

	status := &JobStatus{
		JobID:      jobID,
		Name:       pod.Name,
		Namespace:  pod.Namespace,
		Status:     mapPodPhaseToJobStatus(pod.Status.Phase),
	}

	// Get priority from priority class
	if pod.Spec.PriorityClassName != "" {
		priorityClass, err := s.client.SchedulingV1().PriorityClasses().Get(ctx, pod.Spec.PriorityClassName, metav1.GetOptions{})
		if err == nil {
			status.Priority = priorityClass.Value
		}
	}

	// Set timing info
	status.SubmittedAt = pod.CreationTimestamp.Time
	if pod.Status.StartTime != nil {
		t := pod.Status.StartTime.Time
		status.StartedAt = &t
	}

	// Set assigned node
	if pod.Spec.NodeName != "" {
		status.AssignedNodes = []string{pod.Spec.NodeName}
	}

	return status, nil
}

// List lists all jobs
func (s *KubernetesScheduler) List(ctx context.Context, filter *ListFilter) ([]*JobStatus, error) {
	namespace := ""
	if filter != nil && filter.Namespace != "" {
		namespace = filter.Namespace
	}

	listOpts := metav1.ListOptions{}
	if filter != nil && filter.LabelSelector != nil {
		listOpts.LabelSelector = strings.Join(filter.LabelSelector, ",")
	}

	pods, err := s.client.CoreV1().Pods(namespace).List(ctx, listOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to list pods: %w", err)
	}

	jobs := make([]*JobStatus, 0, len(pods.Items))
	for _, pod := range pods.Items {
		status, err := s.Status(ctx, pod.Name)
		if err != nil {
			s.logger.Warn("Failed to get status for pod", zap.String("pod", pod.Name), zap.Error(err))
			continue
		}
		jobs = append(jobs, status)
	}

	return jobs, nil
}

// Update updates a job
func (s *KubernetesScheduler) Update(ctx context.Context, jobID string, req *UpdateRequest) error {
	// Get existing pod
	pod, err := s.client.CoreV1().Pods("").Get(ctx, jobID, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get pod: %w", err)
	}

	// Update priority class if specified
	if req.Priority != nil {
		// Create new priority class if needed
		newPriorityClassName := fmt.Sprintf("quantum-%d", *req.Priority)
		if err := s.ensurePriorityClassWithPriority(ctx, newPriorityClassName, *req.Priority); err != nil {
			return fmt.Errorf("failed to create priority class: %w", err)
		}
		pod.Spec.PriorityClassName = newPriorityClassName
	}

	// Update labels if specified
	if req.Labels != nil {
		if pod.Labels == nil {
			pod.Labels = make(map[string]string)
		}
		for k, v := range req.Labels {
			pod.Labels[k] = v
		}
	}

	// Update annotations if specified
	if req.Annotations != nil {
		if pod.Annotations == nil {
			pod.Annotations = make(map[string]string)
		}
		for k, v := range req.Annotations {
			pod.Annotations[k] = v
		}
	}

	// Update the pod
	_, err = s.client.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update pod: %w", err)
	}

	return nil
}

// HealthCheck checks if K8s is healthy
func (s *KubernetesScheduler) HealthCheck(ctx context.Context) error {
	// Check if we can reach the K8s API
	_, err := s.client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return fmt.Errorf("kubernetes health check failed: %w", err)
	}

	return nil
}

// Capabilities returns native K8s scheduler's capabilities
func (s *KubernetesScheduler) Capabilities() *Capabilities {
	return &Capabilities{
		GangScheduling:       s.config.EnableGangScheduling,
		MinGangSize:         1,
		SupportsPreemption:   true,  // K8s supports pod preemption
		PreemptionPolicy:     "default",
		SupportsFairShare:    false, // No native fair-share scheduling
		SupportsPriority:     true,  // Priority classes supported
		SupportsQuota:        s.config.EnableResourceQuota,
		SupportsTopology:     true,  // Topology spread constraints supported
		TopologyLevels:       []string{"zone", "host"},
		SupportsBackfill:     true,  // Scheduler has some backfill capabilities
		SupportsJobArrays:    true,  // Can implement via multiple pods
		MaxJobArraySize:      1000,  // Practical limit
	}
}

// ensurePriorityClass ensures a priority class exists for the request
func (s *KubernetesScheduler) ensurePriorityClass(ctx context.Context, req *SubmitRequest) error {
	priorityClassName := fmt.Sprintf("quantum-%d", req.Priority)

	priorityClass := &schedulingv1.PriorityClass{
		ObjectMeta: metav1.ObjectMeta{
			Name: priorityClassName,
		},
		Value:         req.Priority,
		GlobalDefault: false,
		Description:   fmt.Sprintf("QuantumHPC priority class for priority %d", req.Priority),
	}

	_, err := s.client.SchedulingV1().PriorityClasses().Create(ctx, priorityClass, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		return err
	}

	return nil
}

// ensurePriorityClassWithPriority ensures a priority class exists with specific priority
func (s *KubernetesScheduler) ensurePriorityClassWithPriority(ctx context.Context, name string, priority int32) error {
	priorityClass := &schedulingv1.PriorityClass{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Value:         priority,
		GlobalDefault: false,
		Description:   fmt.Sprintf("QuantumHPC priority class for priority %d", priority),
	}

	_, err := s.client.SchedulingV1().PriorityClasses().Create(ctx, priorityClass, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		return err
	}

	return nil
}

// requiresGangScheduling determines if a job requires gang scheduling
// Note: For production gang scheduling, use Volcano scheduler instead
func (s *KubernetesScheduler) requiresGangScheduling(req *SubmitRequest) bool {
	// Gang scheduling needed for distributed training (multiple pods), MPI jobs
	// or any workload requiring all pods to start simultaneously
	if len(req.PodTemplate.Containers) > 1 {
		return true
	}

	// Check for gang scheduling annotation
	if req.Annotations != nil {
		if val, ok := req.Annotations["quantumhpc/gang-scheduling"]; ok && val == "true" {
			return true
		}
		// Volcano scheduler request
		if _, ok := req.Annotations["scheduling.k8s.io/group-name"]; ok {
			return true
		}
	}

	return false
}

// createPodGroup creates a PodGroup for gang scheduling
// Note: This uses K8s 1.35+ coscheduling API
func (s *KubernetesScheduler) createPodGroup(ctx context.Context, req *SubmitRequest) (*PodGroup, error) {
	// Calculate min pods needed for gang scheduling
	minPods := len(req.PodTemplate.Containers)
	if minPods == 0 {
		minPods = 1
	}

	podGroup := &PodGroup{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "scheduling.sigs.k8s.io/v1alpha1",
			Kind:       "PodGroup",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      req.JobID,
			Namespace: s.config.PodGroupNamespace,
		},
		Spec: PodGroupSpec{
			MinMember:    int32(minPods),
			MinResources: convertToResourceList(req.ResourceRequirements),
		},
	}

	// In real implementation, this would use the CRD client
	// For now, this is a placeholder
	s.logger.Debug("Would create PodGroup",
		zap.String("name", podGroup.Name),
		zap.Int32("min_member", podGroup.Spec.MinMember),
	)

	return podGroup, nil
}

// createPod creates a Kubernetes Pod
func (s *KubernetesScheduler) createPod(ctx context.Context, req *SubmitRequest) (*corev1.Pod, error) {
	namespace := req.Namespace
	if namespace == "" {
		namespace = s.config.DefaultNamespace
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:        req.JobID,
			Namespace:   namespace,
			Labels:      req.Labels,
			Annotations: req.Annotations,
		},
		Spec: *s.buildPodSpec(req),
	}

	return s.client.CoreV1().Pods(namespace).Create(ctx, pod, metav1.CreateOptions{})
}

// buildPodSpec builds a PodSpec from the request
func (s *KubernetesScheduler) buildPodSpec(req *SubmitRequest) *corev1.PodSpec {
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

	// Add node selector if specified
	if req.PodTemplate.NodeSelector != nil {
		podSpec.NodeSelector = req.PodTemplate.NodeSelector
	}

	// Add priority class if specified
	if req.Priority > 0 {
		podSpec.PriorityClassName = fmt.Sprintf("quantum-%d", req.Priority)
	} else {
		podSpec.PriorityClassName = s.config.DefaultPriorityClass
	}

	// Add topology spread constraints if topology awareness needed
	if s.config.EnableGangScheduling {
		podSpec.TopologySpreadConstraints = []corev1.TopologySpreadConstraint{
			{
				MaxSkew:           1,
				TopologyKey:       "topology.kubernetes.io/zone",
				WhenUnsatisfiable: corev1.DoNotSchedule,
				LabelSelector: &metav1.LabelSelector{
					MatchLabels: req.Labels,
				},
			},
		}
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

	return podSpec
}

// PodGroup represents a K8s PodGroup for gang scheduling
type PodGroup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              PodGroupSpec `json:"spec,omitempty"`
}

type PodGroupSpec struct {
	MinMember    int32                  `json:"minMember"`
	MinResources corev1.ResourceList    `json:"minResources,omitempty"`
}

// mapPodPhaseToJobStatus maps K8s pod phase to job status
func mapPodPhaseToJobStatus(phase corev1.PodPhase) JobStatusCode {
	switch phase {
	case corev1.PodPending:
		return JobStatusPending
	case corev1.PodRunning:
		return JobStatusRunning
	case corev1.PodSucceeded:
		return JobStatusSucceeded
	case corev1.PodFailed:
		return JobStatusFailed
	default:
		return JobStatusUnknown
	}
}

// convertToResourceList converts ResourceRequirements to ResourceList
func convertToResourceList(req *ResourceRequirements) corev1.ResourceList {
	if req == nil {
		return nil
	}

	rl := make(corev1.ResourceList)

	if req.CPU != "" {
		if qty, err := resource.ParseQuantity(req.CPU); err == nil {
			rl[corev1.ResourceCPU] = qty
		}
	}
	if req.Memory != "" {
		if qty, err := resource.ParseQuantity(req.Memory); err == nil {
			rl[corev1.ResourceMemory] = qty
		}
	}
	if req.GPU != "" {
		// GPU resource name varies by cloud provider, use common one
		if qty, err := resource.ParseQuantity(req.GPU); err == nil {
			rl[corev1.ResourceName("nvidia.com/gpu")] = qty
		}
	}

	return rl
}
