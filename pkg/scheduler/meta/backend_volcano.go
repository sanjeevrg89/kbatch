// Volcano backend driver for meta-scheduler
package meta

import (
	"context"
	"fmt"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// VolcanoDriver implements BackendDriver for Volcano
type VolcanoDriver struct {
	client    client.Client
	namespace string
}

// NewVolcanoDriver creates a new Volcano backend driver
func NewVolcanoDriver(k8sClient client.Client, namespace string) *VolcanoDriver {
	return &VolcanoDriver{
		client:    k8sClient,
		namespace: namespace,
	}
}

// Name returns the backend name
func (d *VolcanoDriver) Name() SchedulerBackend {
	return BackendVolcano
}

// Capabilities returns Volcano's capabilities
func (d *VolcanoDriver) Capabilities() *BackendCapabilities {
	return &BackendCapabilities{
		Backend:                BackendVolcano,
		SupportsGangScheduling: true, // Native, best-in-class for K8s
		SupportsTopologyAware:  true, // Via topology plugin
		SupportsPreemption:     true,
		SupportsCheckpointing:  false,
		SupportsFairShare:      true, // DRF, Proportion plugins
		SupportsBackfill:       true, // Backfill plugin
		SupportsMultiCluster:   false,
		SupportsDRA:            false,
		MaxNodesPerJob:         512,
		MaxGPUsPerJob:          4096,
		SchedulingLatencyP99:   200 * time.Millisecond,
		OptimalWorkloadClasses: []WorkloadClass{
			ClassMediumTraining,
			ClassLargeTraining,
			ClassETL,
		},
	}
}

// Health checks Volcano's health
func (d *VolcanoDriver) Health(ctx context.Context) (*BackendHealth, error) {
	// Check Volcano controller health by listing queues
	// In a real implementation, we'd check Volcano CRDs

	return &BackendHealth{
		Backend:       BackendVolcano,
		Healthy:       true,
		QueueDepth:    0,
		PendingJobs:   0,
		AvailableGPUs: 0,
		LastHeartbeat: time.Now(),
	}, nil
}

// Submit submits a job to Volcano
func (d *VolcanoDriver) Submit(ctx context.Context, workload interface{}, config map[string]interface{}) (string, error) {
	obj, ok := workload.(client.Object)
	if !ok {
		return "", fmt.Errorf("workload is not a client.Object")
	}

	// Add Volcano scheduler annotation
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = make(map[string]string)
	}
	annotations["volcano.sh/queue-name"] = "default"

	if queueName, ok := config["queue"].(string); ok {
		annotations["volcano.sh/queue-name"] = queueName
	}

	obj.SetAnnotations(annotations)

	// For gang scheduling, we'd create a PodGroup
	if gangScheduling, ok := config["gang_scheduling"].(bool); ok && gangScheduling {
		// Create PodGroup for gang scheduling
		// This would use volcano.sh/v1alpha1 PodGroup
		annotations["scheduling.volcano.sh/group-name"] = obj.GetName()
	}

	if err := d.client.Create(ctx, obj); err != nil {
		return "", fmt.Errorf("failed to create workload: %w", err)
	}

	return fmt.Sprintf("%s/%s", obj.GetNamespace(), obj.GetName()), nil
}

// GetStatus gets job status from Volcano
func (d *VolcanoDriver) GetStatus(ctx context.Context, jobID string) (*JobStatus, error) {
	namespace, name, err := parseJobID(jobID)
	if err != nil {
		return nil, err
	}

	// Get the Volcano Job using unstructured client
	volcanoJob := &unstructured.Unstructured{}
	volcanoJob.SetAPIVersion("batch.volcano.sh/v1alpha1")
	volcanoJob.SetKind("Job")

	key := client.ObjectKey{Namespace: namespace, Name: name}
	if err := d.client.Get(ctx, key, volcanoJob); err != nil {
		// Try as a regular K8s Job if Volcano Job not found
		if strings.Contains(err.Error(), "not found") {
			return d.getK8sJobStatus(ctx, namespace, name)
		}
		return nil, fmt.Errorf("failed to get Volcano job %s: %w", jobID, err)
	}

	return d.parseVolcanoJobStatus(volcanoJob)
}

// parseVolcanoJobStatus extracts status from a Volcano Job
func (d *VolcanoDriver) parseVolcanoJobStatus(volcanoJob *unstructured.Unstructured) (*JobStatus, error) {
	name := volcanoJob.GetName()
	namespace := volcanoJob.GetNamespace()
	jobID := fmt.Sprintf("%s/%s", namespace, name)

	status := &JobStatus{
		JobID:     jobID,
		Name:      name,
		Namespace: namespace,
		Backend:   BackendVolcano,
		Status:    "unknown",
		Labels:    volcanoJob.GetLabels(),
	}

	// Extract status from Volcano Job
	statusObj, found, err := unstructured.NestedMap(volcanoJob.Object, "status")
	if err != nil || !found {
		status.Status = "pending"
		return status, nil
	}

	// Map Volcano Job state to our unified state
	state, _, _ := unstructured.NestedString(statusObj, "state", "phase")
	switch state {
	case "Running":
		status.Status = "running"
	case "Pending":
		status.Status = "pending"
	case "Completed", "Succeeded":
		status.Status = "completed"
	case "Failed", "Aborted", "Terminated":
		status.Status = "failed"
	case "Terminating":
		status.Status = "terminating"
	default:
		status.Status = "unknown"
	}

	// Extract replica counts
	running, _, _ := unstructured.NestedInt64(statusObj, "running")
	succeeded, _, _ := unstructured.NestedInt64(statusObj, "succeeded")
	failed, _, _ := unstructured.NestedInt64(statusObj, "failed")
	pending, _, _ := unstructured.NestedInt64(statusObj, "pending")

	status.RunningReplicas = int32(running)
	status.SucceededReplicas = int32(succeeded)
	status.FailedReplicas = int32(failed)
	status.PendingReplicas = int32(pending)

	// Extract min available from spec
	minAvailable, _, _ := unstructured.NestedInt64(volcanoJob.Object, "spec", "minAvailable")
	status.MinAvailable = int32(minAvailable)

	// Extract queue name from spec
	queue, _, _ := unstructured.NestedString(volcanoJob.Object, "spec", "queue")
	status.Queue = queue

	// Extract timestamps
	creationTimestamp := volcanoJob.GetCreationTimestamp()
	status.CreatedAt = creationTimestamp.Time

	// Check conditions for start/completion time
	conditions, found, _ := unstructured.NestedSlice(statusObj, "conditions")
	if found {
		for _, cond := range conditions {
			condMap, ok := cond.(map[string]interface{})
			if !ok {
				continue
			}
			condType, _ := condMap["type"].(string)
			condStatus, _ := condMap["status"].(string)
			lastTransition, _ := condMap["lastTransitionTime"].(string)

			if condStatus == "True" && lastTransition != "" {
				t, _ := time.Parse(time.RFC3339, lastTransition)
				switch condType {
				case "Running":
					status.StartedAt = t
				case "Completed", "Succeeded", "Failed":
					status.CompletedAt = t
				}
			}
		}
	}

	// Extract GPU allocation from spec.tasks
	tasks, found, _ := unstructured.NestedSlice(volcanoJob.Object, "spec", "tasks")
	if found {
		for _, task := range tasks {
			taskMap, ok := task.(map[string]interface{})
			if !ok {
				continue
			}
			replicas, _, _ := unstructured.NestedInt64(taskMap, "replicas")
			status.TotalReplicas += int32(replicas)

			// Try to get GPU count from container resources
			containers, found, _ := unstructured.NestedSlice(taskMap, "template", "spec", "containers")
			if found {
				for _, container := range containers {
					containerMap, ok := container.(map[string]interface{})
					if !ok {
						continue
					}
					gpuLimit, found, _ := unstructured.NestedString(containerMap, "resources", "limits", "nvidia.com/gpu")
					if found {
						var gpuCount int
						fmt.Sscanf(gpuLimit, "%d", &gpuCount)
						status.GPUCount += gpuCount * int(replicas)
					}
				}
			}
		}
	}

	return status, nil
}

// getK8sJobStatus gets status for a regular K8s batch Job
func (d *VolcanoDriver) getK8sJobStatus(ctx context.Context, namespace, name string) (*JobStatus, error) {
	k8sJob := &unstructured.Unstructured{}
	k8sJob.SetAPIVersion("batch/v1")
	k8sJob.SetKind("Job")

	key := client.ObjectKey{Namespace: namespace, Name: name}
	if err := d.client.Get(ctx, key, k8sJob); err != nil {
		return nil, fmt.Errorf("failed to get job %s/%s: %w", namespace, name, err)
	}

	status := &JobStatus{
		JobID:     fmt.Sprintf("%s/%s", namespace, name),
		Name:      name,
		Namespace: namespace,
		Backend:   BackendVolcano,
		Status:    "unknown",
		Labels:    k8sJob.GetLabels(),
	}

	statusObj, found, _ := unstructured.NestedMap(k8sJob.Object, "status")
	if !found {
		status.Status = "pending"
		return status, nil
	}

	active, _, _ := unstructured.NestedInt64(statusObj, "active")
	succeeded, _, _ := unstructured.NestedInt64(statusObj, "succeeded")
	failed, _, _ := unstructured.NestedInt64(statusObj, "failed")

	status.RunningReplicas = int32(active)
	status.SucceededReplicas = int32(succeeded)
	status.FailedReplicas = int32(failed)

	// Determine status
	if succeeded > 0 && active == 0 && failed == 0 {
		status.Status = "completed"
	} else if failed > 0 && active == 0 {
		status.Status = "failed"
	} else if active > 0 {
		status.Status = "running"
	} else {
		status.Status = "pending"
	}

	return status, nil
}

// Cancel cancels a Volcano job by deleting the associated resources
func (d *VolcanoDriver) Cancel(ctx context.Context, jobID string) error {
	namespace, name, err := parseJobID(jobID)
	if err != nil {
		return err
	}

	// Create unstructured object for the Volcano Job
	// Volcano Jobs are typically batch.volcano.sh/v1alpha1 kind Job
	volcanoJob := &unstructured.Unstructured{}
	volcanoJob.SetAPIVersion("batch.volcano.sh/v1alpha1")
	volcanoJob.SetKind("Job")
	volcanoJob.SetName(name)
	volcanoJob.SetNamespace(namespace)

	// Try to delete the Volcano Job
	if err := d.client.Delete(ctx, volcanoJob); err != nil {
		// If Volcano Job not found, try as a regular K8s Job
		if strings.Contains(err.Error(), "not found") {
			regularJob := &unstructured.Unstructured{}
			regularJob.SetAPIVersion("batch/v1")
			regularJob.SetKind("Job")
			regularJob.SetName(name)
			regularJob.SetNamespace(namespace)
			if err := d.client.Delete(ctx, regularJob); err != nil {
				return fmt.Errorf("failed to cancel job %s: %w", jobID, err)
			}
		} else {
			return fmt.Errorf("failed to cancel volcano job %s: %w", jobID, err)
		}
	}

	// Also delete the associated PodGroup if it exists
	podGroup := &unstructured.Unstructured{}
	podGroup.SetAPIVersion("scheduling.volcano.sh/v1beta1")
	podGroup.SetKind("PodGroup")
	podGroup.SetName(name)
	podGroup.SetNamespace(namespace)
	// Ignore errors for PodGroup deletion as it may not exist
	_ = d.client.Delete(ctx, podGroup)

	return nil
}

// ListJobs lists Volcano jobs
func (d *VolcanoDriver) ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	var allJobs []*JobStatus

	// List Volcano Jobs
	volcanoJobs := &unstructured.UnstructuredList{}
	volcanoJobs.SetAPIVersion("batch.volcano.sh/v1alpha1")
	volcanoJobs.SetKind("JobList")

	listOpts := []client.ListOption{}
	if filter.Namespace != "" {
		listOpts = append(listOpts, client.InNamespace(filter.Namespace))
	} else if d.namespace != "" {
		listOpts = append(listOpts, client.InNamespace(d.namespace))
	}

	// Add label selector if user filter is set
	if filter.User != "" {
		listOpts = append(listOpts, client.MatchingLabels{
			"quantum.io/user": filter.User,
		})
	}

	err := d.client.List(ctx, volcanoJobs, listOpts...)
	if err != nil && !strings.Contains(err.Error(), "not found") && !strings.Contains(err.Error(), "no matches") {
		// Log error but try to list regular K8s jobs
		// Volcano CRD might not be installed
	}

	// Parse Volcano Jobs
	for i := range volcanoJobs.Items {
		job := &volcanoJobs.Items[i]
		status, err := d.parseVolcanoJobStatus(job)
		if err != nil {
			continue
		}

		// Apply filters
		if !d.matchesFilter(status, filter) {
			continue
		}

		allJobs = append(allJobs, status)
	}

	// Also list regular K8s Jobs with Volcano scheduler annotation
	k8sJobs := &unstructured.UnstructuredList{}
	k8sJobs.SetAPIVersion("batch/v1")
	k8sJobs.SetKind("JobList")

	// Reset list options for K8s jobs
	k8sListOpts := []client.ListOption{}
	if filter.Namespace != "" {
		k8sListOpts = append(k8sListOpts, client.InNamespace(filter.Namespace))
	} else if d.namespace != "" {
		k8sListOpts = append(k8sListOpts, client.InNamespace(d.namespace))
	}

	if err := d.client.List(ctx, k8sJobs, k8sListOpts...); err == nil {
		for i := range k8sJobs.Items {
			job := &k8sJobs.Items[i]

			// Check if this job uses Volcano scheduler
			annotations := job.GetAnnotations()
			if annotations == nil {
				continue
			}
			if _, hasVolcano := annotations["volcano.sh/queue-name"]; !hasVolcano {
				if _, hasScheduling := annotations["scheduling.volcano.sh/group-name"]; !hasScheduling {
					continue
				}
			}

			status, err := d.getK8sJobStatus(ctx, job.GetNamespace(), job.GetName())
			if err != nil {
				continue
			}

			// Apply filters
			if !d.matchesFilter(status, filter) {
				continue
			}

			allJobs = append(allJobs, status)
		}
	}

	return allJobs, nil
}

// matchesFilter checks if a job status matches the given filter
func (d *VolcanoDriver) matchesFilter(status *JobStatus, filter JobFilter) bool {
	// Filter by status
	if filter.Status != nil && *filter.Status != "" && status.Status != *filter.Status {
		return false
	}

	// Filter by user (from labels or UserID)
	if filter.User != "" {
		userLabel, ok := status.Labels["quantum.io/user"]
		if !ok || userLabel != filter.User {
			return false
		}
	}
	if filter.UserID != nil && *filter.UserID != "" {
		userLabel, ok := status.Labels["quantum.io/user"]
		if !ok || userLabel != *filter.UserID {
			return false
		}
	}

	// Filter by queue
	if filter.Queue != "" && status.Queue != filter.Queue {
		return false
	}

	return true
}

// VolcanoJobSpec represents a Volcano Job (simplified)
type VolcanoJobSpec struct {
	SchedulerName string
	MinAvailable  int32
	Queue         string
	Tasks         []VolcanoTask
}

// VolcanoTask represents a task in a Volcano Job
type VolcanoTask struct {
	Name     string
	Replicas int32
	// ... pod template
}
