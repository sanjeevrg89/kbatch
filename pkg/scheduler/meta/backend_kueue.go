// Kueue backend driver for meta-scheduler
package meta

import (
	"context"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"
)

// KueueDriver implements BackendDriver for Kueue
type KueueDriver struct {
	client    client.Client
	namespace string
}

// NewKueueDriver creates a new Kueue backend driver
func NewKueueDriver(k8sClient client.Client, namespace string) *KueueDriver {
	return &KueueDriver{
		client:    k8sClient,
		namespace: namespace,
	}
}

// Name returns the backend name
func (d *KueueDriver) Name() SchedulerBackend {
	return BackendKueue
}

// Capabilities returns Kueue's capabilities
func (d *KueueDriver) Capabilities() *BackendCapabilities {
	return &BackendCapabilities{
		Backend:                  BackendKueue,
		SupportsGangScheduling:   true,
		SupportsTopologyAware:    false, // Limited without additional plugins
		SupportsPreemption:       true,
		SupportsCheckpointing:    false,
		SupportsFairShare:        true,
		SupportsBackfill:         false,
		SupportsMultiCluster:     true, // Multi-Kueue
		SupportsDRA:              true,
		MaxNodesPerJob:           256,
		MaxGPUsPerJob:            2048,
		SchedulingLatencyP99:     500 * time.Millisecond,
		OptimalWorkloadClasses: []WorkloadClass{
			ClassSmallTraining,
			ClassMediumTraining,
			ClassRealtimeInference,
			ClassBatchInference,
		},
	}
}

// Health checks Kueue's health
func (d *KueueDriver) Health(ctx context.Context) (*BackendHealth, error) {
	// List ClusterQueues to check health
	var queues kueuev1beta1.ClusterQueueList
	if err := d.client.List(ctx, &queues); err != nil {
		return &BackendHealth{
			Backend: BackendKueue,
			Healthy: false,
		}, err
	}

	// Count pending workloads
	var workloads kueuev1beta1.WorkloadList
	if err := d.client.List(ctx, &workloads); err != nil {
		return &BackendHealth{
			Backend: BackendKueue,
			Healthy: false,
		}, err
	}

	pendingCount := 0
	for _, w := range workloads.Items {
		if w.Status.Admission == nil {
			pendingCount++
		}
	}

	// Calculate available GPUs from ClusterQueues
	// Simplified: count queues * estimated capacity
	// A more complete implementation would parse ResourceGroups
	availableGPUs := len(queues.Items) * 100 // Placeholder

	return &BackendHealth{
		Backend:       BackendKueue,
		Healthy:       true,
		QueueDepth:    len(workloads.Items),
		PendingJobs:   pendingCount,
		AvailableGPUs: availableGPUs,
		LastHeartbeat: time.Now(),
	}, nil
}

// Submit submits a workload to Kueue
func (d *KueueDriver) Submit(ctx context.Context, workload interface{}, config map[string]interface{}) (string, error) {
	// The workload should already be a Kueue Workload or a K8s Job/PyTorchJob etc.
	// This is called after translation, so we just apply it

	// Type assertion to get the actual object
	obj, ok := workload.(client.Object)
	if !ok {
		return "", fmt.Errorf("workload is not a client.Object")
	}

	// Apply queue name if specified
	if queueName, ok := config["queue"].(string); ok {
		annotations := obj.GetAnnotations()
		if annotations == nil {
			annotations = make(map[string]string)
		}
		annotations["kueue.x-k8s.io/queue-name"] = queueName
		obj.SetAnnotations(annotations)
	}

	// Apply priority if specified
	if priority, ok := config["priority"].(string); ok {
		annotations := obj.GetAnnotations()
		if annotations == nil {
			annotations = make(map[string]string)
		}
		annotations["kueue.x-k8s.io/priority-class"] = priority
		obj.SetAnnotations(annotations)
	}

	// Create the object
	if err := d.client.Create(ctx, obj); err != nil {
		return "", fmt.Errorf("failed to create workload: %w", err)
	}

	return fmt.Sprintf("%s/%s", obj.GetNamespace(), obj.GetName()), nil
}

// GetStatus gets workload status from Kueue
func (d *KueueDriver) GetStatus(ctx context.Context, jobID string) (*JobStatus, error) {
	// Parse namespace/name from jobID
	namespace, name, err := parseJobID(jobID)
	if err != nil {
		return nil, err
	}

	// Try to get the Workload directly
	var workload kueuev1beta1.Workload
	err = d.client.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, &workload)
	if err != nil {
		return nil, err
	}

	status := &JobStatus{
		JobID:   jobID,
		Name:    workload.Name,
		Backend: BackendKueue,
		Cluster: "", // Would need to be tracked separately
	}

	// Determine status
	if workload.Status.Admission != nil {
		status.Status = "running"
		if workload.Status.Admission.PodSetAssignments != nil {
			for _, ps := range workload.Status.Admission.PodSetAssignments {
				if ps.Count != nil {
					status.NodesAllocated += int(*ps.Count)
				}
			}
		}
	} else {
		status.Status = "pending"
	}

	// Check conditions for completion
	for _, cond := range workload.Status.Conditions {
		if cond.Type == "Finished" && cond.Status == "True" {
			status.Status = "completed"
		}
		if cond.Type == "Failed" && cond.Status == "True" {
			status.Status = "failed"
			status.Message = cond.Message
		}
	}

	return status, nil
}

// Cancel cancels a Kueue workload
func (d *KueueDriver) Cancel(ctx context.Context, jobID string) error {
	namespace, name, err := parseJobID(jobID)
	if err != nil {
		return err
	}

	var workload kueuev1beta1.Workload
	err = d.client.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, &workload)
	if err != nil {
		return err
	}

	return d.client.Delete(ctx, &workload)
}

// ListJobs lists Kueue workloads
func (d *KueueDriver) ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	var workloads kueuev1beta1.WorkloadList

	listOpts := []client.ListOption{}
	if filter.Cluster != nil {
		// Filter by namespace (cluster isolation)
		listOpts = append(listOpts, client.InNamespace(*filter.Cluster))
	}

	if err := d.client.List(ctx, &workloads, listOpts...); err != nil {
		return nil, err
	}

	var jobs []*JobStatus
	for _, w := range workloads.Items {
		status := &JobStatus{
			JobID:   fmt.Sprintf("%s/%s", w.Namespace, w.Name),
			Name:    w.Name,
			Backend: BackendKueue,
		}

		// Determine status
		if w.Status.Admission != nil {
			status.Status = "running"
		} else {
			status.Status = "pending"
		}

		// Apply filters
		if filter.Status != nil && status.Status != *filter.Status {
			continue
		}

		jobs = append(jobs, status)
	}

	return jobs, nil
}

// parseJobID splits namespace/name
func parseJobID(jobID string) (string, string, error) {
	// Simple split on /
	for i, c := range jobID {
		if c == '/' {
			return jobID[:i], jobID[i+1:], nil
		}
	}
	return "", "", fmt.Errorf("invalid job ID format: %s", jobID)
}
