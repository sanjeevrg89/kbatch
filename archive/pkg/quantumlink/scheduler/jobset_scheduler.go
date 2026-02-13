// Package scheduler provides JobSet scheduler implementation
// JobSet is a Kubernetes API for managing distributed ML/AI workloads
package scheduler

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	jobset "sigs.k8s.io/jobset/api/jobset/v1alpha2"
	jobsetclient "sigs.k8s.io/jobset/client-go/clientset/versioned"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	quantumlinktranslator "github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/translator"
)

// JobSetScheduler implements Scheduler interface using Kubernetes JobSet API
// JobSet is designed for distributed ML training (e.g., parameter servers, workers)
type JobSetScheduler struct {
	mu           sync.RWMutex
	logger       *zap.Logger
	k8sClient    kubernetes.Interface
	jobsetClient jobsetclient.Interface
	config       *JobSetConfig
	translator   *quantumlinktranslator.K8sToSlurmTranslator
}

// JobSetConfig holds JobSet-specific configuration
type JobSetConfig struct {
	// JobSet settings
	DefaultNamespace         string `json:"default_namespace" default:"default"`
	EnableIndexedJob         bool   `json:"enable_indexed_job" default:"true"`

	// ReplicatedJobs settings
	EnableReplicatedJobs     bool   `json:"enable_replicated_jobs" default:"true"`
	MaxReplicas             int    `json:"max_replicas" default:"1000"`

	// Gang scheduling
	EnableGangScheduling     bool   `json:"enable_gang_scheduling" default:"true"`
	SuspendOnCreation        bool   `json:"suspend_on_creation" default:"false"`

	// Success policy
	SuccessPolicy           string `json:"success_policy" default:"all"` // all, any

	// DNS
	EnableSubdomain         bool   `json:"enable_subdomain" default:"true"`
	NetworkDNSPolicy        string `json:"network_dns_policy" default:"ClusterFirstWithHostNet"`

	// TLS/Security
	EnableTLS               bool   `json:"enable_tls" default:"false"`
}

// NewJobSetScheduler creates a new JobSet scheduler
func NewJobSetScheduler(config *JobSetConfig, k8sClient kubernetes.Interface, jobsetClient jobsetclient.Interface, translator *quantumlinktranslator.K8sToSlurmTranslator, logger *zap.Logger) (*JobSetScheduler, error) {
	if config == nil {
		config = &JobSetConfig{}
	}

	return &JobSetScheduler{
		config:       config,
		k8sClient:    k8sClient,
		jobsetClient: jobsetClient,
		translator:   translator,
		logger:       logger.Named("jobset_scheduler"),
	}, nil
}

// Name returns the scheduler name
func (s *JobSetScheduler) Name() string {
	return "jobset"
}

// Submit submits a job using JobSet API
func (s *JobSetScheduler) Submit(ctx context.Context, req *SubmitRequest) (*SubmitResponse, error) {
	s.logger.Info("Submitting JobSet",
		zap.String("job_id", req.JobID),
		zap.String("name", req.Name),
	)

	namespace := req.Namespace
	if namespace == "" {
		namespace = s.config.DefaultNamespace
	}

	// Convert request to JobSet
	jobSet, err := s.buildJobSet(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to build JobSet: %w", err)
	}

	// Create JobSet
	createdJobSet, err := s.jobsetClient.JobsetV1alpha2().JobSets(namespace).Create(ctx, jobSet, metav1.CreateOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to create JobSet: %w", err)
	}

	s.logger.Info("Created JobSet",
		zap.String("name", createdJobSet.Name),
		zap.String("job_id", req.JobID),
	)

	return &SubmitResponse{
		JobID:        req.JobID,
		SubmissionID: string(createdJobSet.UID),
		Status:       JobStatusPending,
		Message:      "JobSet created successfully",
		ScheduledAt:  time.Now(),
	}, nil
}

// Cancel cancels a JobSet
func (s *JobSetScheduler) Cancel(ctx context.Context, jobID string) error {
	s.logger.Info("Cancelling JobSet", zap.String("job_id", jobID))

	// Delete the JobSet
	err := s.jobsetClient.JobsetV1alpha2().JobSets("").Delete(ctx, jobID, metav1.DeleteOptions{})
	if err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete JobSet: %w", err)
	}

	return nil
}

// Status gets the status of a JobSet
func (s *JobSetScheduler) Status(ctx context.Context, jobID string) (*JobStatus, error) {
	// Get JobSet
	jobSet, err := s.jobsetClient.JobsetV1alpha2().JobSets("").Get(ctx, jobID, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get JobSet: %w", err)
	}

	status := &JobStatus{
		JobID:      jobID,
		Name:       jobSet.Name,
		Namespace:  jobSet.Namespace,
		Status:     mapJobSetStatus(jobSet.Status),
		Priority:   0,
	}

	// Set timing info from CreationTimestamp
	status.SubmittedAt = jobSet.CreationTimestamp.Time

	// Extract start/completion times from Conditions
	for _, cond := range jobSet.Status.Conditions {
		switch cond.Type {
		case "Started":
			if cond.Status == "True" && !cond.LastTransitionTime.IsZero() {
				t := cond.LastTransitionTime.Time
				status.StartedAt = &t
			}
		case "Completed", "Failed":
			if cond.Status == "True" && !cond.LastTransitionTime.IsZero() {
				t := cond.LastTransitionTime.Time
				status.CompletedAt = &t
			}
		}
	}

	// Count replicas - ReplicatedJobStatus no longer has Replicas field
	// Use Active + Succeeded + Failed as total
	var totalReplicas, readyReplicas, completedReplicas int32
	for _, rjs := range jobSet.Status.ReplicatedJobsStatus {
		totalReplicas += rjs.Active + rjs.Succeeded + rjs.Failed
		readyReplicas += rjs.Ready
		completedReplicas += rjs.Succeeded + rjs.Failed
	}

	status.AssignedNodes = []string{fmt.Sprintf("replicas: %d/%d", readyReplicas, totalReplicas)}

	return status, nil
}

// List lists all JobSets
func (s *JobSetScheduler) List(ctx context.Context, filter *ListFilter) ([]*JobStatus, error) {
	namespace := ""
	if filter != nil && filter.Namespace != "" {
		namespace = filter.Namespace
	}

	listOpts := metav1.ListOptions{}
	if filter != nil && filter.LabelSelector != nil {
		listOpts.LabelSelector = strings.Join(filter.LabelSelector, ",")
	}

	jobSets, err := s.jobsetClient.JobsetV1alpha2().JobSets(namespace).List(ctx, listOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to list JobSets: %w", err)
	}

	jobs := make([]*JobStatus, 0, len(jobSets.Items))
	for _, jobSet := range jobSets.Items {
		status, err := s.Status(ctx, jobSet.Name)
		if err != nil {
			s.logger.Warn("Failed to get status for JobSet", zap.String("jobset", jobSet.Name), zap.Error(err))
			continue
		}
		jobs = append(jobs, status)
	}

	return jobs, nil
}

// Update updates a JobSet
func (s *JobSetScheduler) Update(ctx context.Context, jobID string, req *UpdateRequest) error {
	// Get existing JobSet
	jobSet, err := s.jobsetClient.JobsetV1alpha2().JobSets("").Get(ctx, jobID, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get JobSet: %w", err)
	}

	// Update labels if specified
	if req.Labels != nil {
		if jobSet.Labels == nil {
			jobSet.Labels = make(map[string]string)
		}
		for k, v := range req.Labels {
			jobSet.Labels[k] = v
		}
	}

	// Update annotations if specified
	if req.Annotations != nil {
		if jobSet.Annotations == nil {
			jobSet.Annotations = make(map[string]string)
		}
		for k, v := range req.Annotations {
			jobSet.Annotations[k] = v
		}
	}

	// Update the JobSet
	_, err = s.jobsetClient.JobsetV1alpha2().JobSets(jobSet.Namespace).Update(ctx, jobSet, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update JobSet: %w", err)
	}

	return nil
}

// HealthCheck checks if JobSet API is available
func (s *JobSetScheduler) HealthCheck(ctx context.Context) error {
	// Check if we can reach JobSet API
	_, err := s.jobsetClient.JobsetV1alpha2().JobSets(metav1.NamespaceAll).List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return fmt.Errorf("jobset health check failed: %w", err)
	}

	return nil
}

// Capabilities returns JobSet's capabilities
func (s *JobSetScheduler) Capabilities() *Capabilities {
	return &Capabilities{
		GangScheduling:    s.config.EnableGangScheduling,
		MinGangSize:      1,
		SupportsPreemption: false, // JobSet doesn't natively support preemption
		PreemptionPolicy:  "",
		SupportsFairShare: false,
		SupportsPriority:  false, // Can use K8s priority classes but not job priority
		SupportsQuota:     true,  // Uses K8s resource quota
		SupportsTopology:  true,  // Can use topology spread constraints
		TopologyLevels:    []string{"zone", "host"},
		SupportsBackfill:  false,
		SupportsJobArrays: true,  // This is the main use case for JobSet
		MaxJobArraySize:   s.config.MaxReplicas,
	}
}

// buildJobSet builds a JobSet from a SubmitRequest
func (s *JobSetScheduler) buildJobSet(ctx context.Context, req *SubmitRequest) (*jobset.JobSet, error) {
	jobSet := &jobset.JobSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:        req.JobID,
			Namespace:   req.Namespace,
			Labels:      req.Labels,
			Annotations: req.Annotations,
		},
		Spec: jobset.JobSetSpec{
			Suspend: &s.config.SuspendOnCreation,
		},
	}

	// Set success policy
	switch s.config.SuccessPolicy {
	case "all":
		jobSet.Spec.SuccessPolicy = &jobset.SuccessPolicy{
			Operator: jobset.OperatorAll,
		}
	case "any":
		jobSet.Spec.SuccessPolicy = &jobset.SuccessPolicy{
			Operator: jobset.OperatorAny,
		}
	}

	// Enable DNS subdomain if configured
	if s.config.EnableSubdomain {
		jobSet.Spec.Network = &jobset.Network{
			Subdomain: fmt.Sprintf("%s-%s", req.JobID, req.Namespace),
		}
	}

	// Build replicated jobs from pod template
	if req.PodTemplate != nil {
		replicatedJob := s.buildReplicatedJob(req)
		jobSet.Spec.ReplicatedJobs = []jobset.ReplicatedJob{replicatedJob}
	}

	return jobSet, nil
}

// buildReplicatedJob builds a ReplicatedJob from the request
func (s *JobSetScheduler) buildReplicatedJob(req *SubmitRequest) jobset.ReplicatedJob {
	// Determine number of replicas
	// For GPU jobs, we typically use 1 replica per pod
	replicas := 1
	if req.ResourceRequirements != nil && req.ResourceRequirements.GPU != "" {
		// Parse GPU count to determine replicas
		// This is a simplified version - real implementation would be more sophisticated
		if count := parseGPUCount(req.ResourceRequirements.GPU); count > 8 {
			// For large GPU jobs, use multiple replicas
			replicas = (count + 7) / 8  // Ceiling division by 8
		}
	}

	// Build pod spec
	podSpec := s.buildPodSpec(req)

	replica := jobset.ReplicatedJob{
		Name:     "worker",
		Replicas: int32(replicas),
		Template: batchv1.JobTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{
				Labels:      req.Labels,
				Annotations: req.Annotations,
			},
			Spec: batchv1.JobSpec{
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{
						Labels:      req.Labels,
						Annotations: req.Annotations,
					},
					Spec: *podSpec,
				},
			},
		},
	}

	// Configure indexed job if enabled - HostNetwork is on PodSpec, not JobSpec
	if s.config.EnableIndexedJob {
		replica.Template.Spec.Template.Spec.HostNetwork = false
	}

	return replica
}

// buildPodSpec builds a PodSpec from the request
func (s *JobSetScheduler) buildPodSpec(req *SubmitRequest) *corev1.PodSpec {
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

	// Add topology spread constraints for gang scheduling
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

	return podSpec
}

// mapJobSetStatus maps JobSet status to JobStatusCode
func mapJobSetStatus(status jobset.JobSetStatus) JobStatusCode {
	// Check terminal state from Conditions
	for _, cond := range status.Conditions {
		if cond.Type == "Completed" || cond.Type == "Failed" {
			if cond.Status == "True" {
				if cond.Type == "Completed" {
					return JobStatusSucceeded
				}
				return JobStatusFailed
			}
		}
		if cond.Type == "Started" && cond.Status == "True" {
			return JobStatusRunning
		}
	}

	// Check if suspended based on ReplicatedJobsStatus
	for _, rjs := range status.ReplicatedJobsStatus {
		if rjs.Suspended > 0 {
			return JobStatusPending
		}
	}

	// Check if there are active jobs
	for _, rjs := range status.ReplicatedJobsStatus {
		if rjs.Active > 0 || rjs.Ready > 0 {
			return JobStatusRunning
		}
	}

	return JobStatusPending
}
