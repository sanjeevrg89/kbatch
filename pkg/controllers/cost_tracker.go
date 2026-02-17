// QuantumHPC - Cost Tracking Controller
// Automatically tracks costs for ALL jobs across all frameworks
package controllers

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/lifeiscrazy/quantumhpc/pkg/billing"
)

// CostTrackerController watches jobs and auto-tracks costs
type CostTrackerController struct {
	client.Client
	Scheme      *runtime.Scheme
	CostTracker *billing.CostTracker
}

// Reconcile watches job lifecycle and tracks costs
func (r *CostTrackerController) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Get the Pod (all framework operators create pods eventually)
	var pod corev1.Pod
	if err := r.Get(ctx, req.NamespacedName, &pod); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Only track ML/HPC workload pods (detect by labels)
	jobType, isWorkload := r.detectWorkloadType(&pod)
	if !isWorkload {
		return ctrl.Result{}, nil
	}

	jobID := r.extractJobID(&pod)
	customerID := r.extractCustomerID(&pod)

	logger.Info("Tracking workload pod",
		"pod", pod.Name,
		"jobType", jobType,
		"jobID", jobID,
		"phase", pod.Status.Phase)

	switch pod.Status.Phase {
	case corev1.PodPending:
		// Wait for pod to start
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil

	case corev1.PodRunning:
		return r.handleRunningPod(ctx, &pod, jobID, customerID, jobType)

	case corev1.PodSucceeded, corev1.PodFailed:
		return r.handleCompletedPod(ctx, &pod, jobID)

	default:
		return ctrl.Result{}, nil
	}
}

// handleRunningPod tracks cost for running jobs
func (r *CostTrackerController) handleRunningPod(ctx context.Context, pod *corev1.Pod, jobID, customerID string, jobType billing.Framework) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Check if tracking has started
	existingCost, err := r.CostTracker.GetJobCost(ctx, jobID)
	if err != nil || existingCost == nil {
		// First time seeing this pod running - start tracking
		logger.Info("Starting cost tracking", "jobID", jobID)

		resources := r.extractResources(pod)
		cloud := r.detectCloud(pod)

		err := r.CostTracker.StartTracking(ctx, &billing.JobCost{
			JobID:      jobID,
			CustomerID: customerID,
			Cloud:      cloud,
			Framework:  jobType,
			Resources:  resources,
			StartTime:  pod.Status.StartTime.Time,
			Margin:     1.5, // 50% margin
		})
		if err != nil {
			logger.Error(err, "Failed to start tracking")
			return ctrl.Result{RequeueAfter: 30 * time.Second}, err
		}
	}

	// Update cost (happens every reconcile)
	if err := r.CostTracker.UpdateCost(ctx, jobID); err != nil {
		logger.Error(err, "Failed to update cost")
	}

	// Log current cost
	cost, _ := r.CostTracker.GetJobCost(ctx, jobID)
	if cost != nil {
		logger.Info("Job cost updated",
			"jobID", jobID,
			"duration", time.Since(cost.StartTime).Round(time.Minute),
			"actual", fmt.Sprintf("$%.2f", cost.TotalCostActual),
			"billed", fmt.Sprintf("$%.2f", cost.TotalCostBilled))
	}

	// Requeue to update cost periodically
	return ctrl.Result{RequeueAfter: 5 * time.Minute}, nil
}

// handleCompletedPod finalizes cost tracking
func (r *CostTrackerController) handleCompletedPod(ctx context.Context, pod *corev1.Pod, jobID string) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Check if already stopped
	cost, err := r.CostTracker.GetJobCost(ctx, jobID)
	if err != nil || cost == nil {
		return ctrl.Result{}, nil
	}

	if cost.EndTime != nil {
		// Already finalized
		return ctrl.Result{}, nil
	}

	// Stop tracking
	logger.Info("Stopping cost tracking", "jobID", jobID)

	completionTime := time.Now()
	if pod.Status.ContainerStatuses != nil && len(pod.Status.ContainerStatuses) > 0 {
		if terminated := pod.Status.ContainerStatuses[0].State.Terminated; terminated != nil {
			completionTime = terminated.FinishedAt.Time
		}
	}

	if err := r.CostTracker.StopTracking(ctx, jobID, completionTime); err != nil {
		logger.Error(err, "Failed to stop tracking")
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}

	// Log final cost
	finalCost, _ := r.CostTracker.GetJobCost(ctx, jobID)
	if finalCost != nil {
		duration := finalCost.EndTime.Sub(finalCost.StartTime)
		logger.Info("Job cost finalized",
			"jobID", jobID,
			"duration", duration.Round(time.Minute),
			"actual", fmt.Sprintf("$%.2f", finalCost.TotalCostActual),
			"billed", fmt.Sprintf("$%.2f", finalCost.TotalCostBilled),
			"margin", fmt.Sprintf("$%.2f", finalCost.TotalCostBilled-finalCost.TotalCostActual))
	}

	return ctrl.Result{}, nil
}

// detectWorkloadType determines if this is an ML/HPC workload
func (r *CostTrackerController) detectWorkloadType(pod *corev1.Pod) (billing.Framework, bool) {
	labels := pod.Labels

	// PyTorch Training Operator
	if labels["training.kubeflow.org/job-name"] != "" && labels["training.kubeflow.org/operator-name"] == "pytorchjob-controller" {
		return billing.FrameworkPyTorch, true
	}

	// TensorFlow Training Operator
	if labels["training.kubeflow.org/job-name"] != "" && labels["training.kubeflow.org/operator-name"] == "tfjob-controller" {
		return billing.FrameworkTensorFlow, true
	}

	// Ray (KubeRay)
	if labels["ray.io/cluster"] != "" {
		return billing.FrameworkRay, true
	}

	// MPI Operator
	if labels["mpi-job-name"] != "" {
		return billing.FrameworkMPI, true
	}

	// Spark Operator
	if labels["spark-app-selector"] != "" {
		return billing.FrameworkSpark, true
	}

	// Dask
	if labels["dask.org/cluster-name"] != "" {
		return billing.FrameworkDask, true
	}

	// JAX (via PyTorch operator with annotation)
	if labels["training.kubeflow.org/job-name"] != "" && pod.Annotations["quantum.io/framework"] == "jax" {
		return billing.FrameworkJAX, true
	}

	// vLLM inference
	if labels["app"] == "vllm" || pod.Annotations["quantum.io/inference-engine"] == "vllm" {
		return billing.FrameworkVLLM, true
	}

	// Generic Kubernetes Job (for Slurm translations)
	if labels["job-name"] != "" && pod.Annotations["quantum.io/original-scheduler"] != "" {
		return billing.FrameworkGeneric, true
	}

	return billing.FrameworkGeneric, false
}

// extractJobID gets unique job identifier
func (r *CostTrackerController) extractJobID(pod *corev1.Pod) string {
	labels := pod.Labels

	// Try various job ID sources
	if jobID := labels["training.kubeflow.org/job-name"]; jobID != "" {
		return fmt.Sprintf("%s-%s", pod.Namespace, jobID)
	}
	if jobID := labels["ray.io/cluster"]; jobID != "" {
		return fmt.Sprintf("%s-%s", pod.Namespace, jobID)
	}
	if jobID := labels["mpi-job-name"]; jobID != "" {
		return fmt.Sprintf("%s-%s", pod.Namespace, jobID)
	}
	if jobID := labels["spark-app-selector"]; jobID != "" {
		return fmt.Sprintf("%s-%s", pod.Namespace, jobID)
	}
	if jobID := labels["dask.org/cluster-name"]; jobID != "" {
		return fmt.Sprintf("%s-%s", pod.Namespace, jobID)
	}
	if jobID := labels["job-name"]; jobID != "" {
		return fmt.Sprintf("%s-%s", pod.Namespace, jobID)
	}

	// Fallback to pod name
	return fmt.Sprintf("%s-%s", pod.Namespace, pod.Name)
}

// extractCustomerID gets customer from namespace or labels
func (r *CostTrackerController) extractCustomerID(pod *corev1.Pod) string {
	// Check annotation first
	if customerID := pod.Annotations["quantum.io/customer-id"]; customerID != "" {
		return customerID
	}

	// Check label
	if customerID := pod.Labels["quantum.io/customer-id"]; customerID != "" {
		return customerID
	}

	// Fallback to namespace (assuming namespace = customer)
	return pod.Namespace
}

// extractResources gets resource requirements
func (r *CostTrackerController) extractResources(pod *corev1.Pod) billing.JobResources {
	resources := billing.JobResources{
		Replicas: 1, // Pod-level tracking
	}

	// Aggregate across all containers
	for _, container := range pod.Spec.Containers {
		if container.Resources.Requests != nil {
			// CPU
			if cpu := container.Resources.Requests.Cpu(); cpu != nil {
				resources.CPUCores += int(cpu.Value())
			}
			// Memory
			if memory := container.Resources.Requests.Memory(); memory != nil {
				resources.MemoryGB += int(memory.Value() / (1024 * 1024 * 1024))
			}
			// GPUs
			if gpu := container.Resources.Requests["nvidia.com/gpu"]; !gpu.IsZero() {
				resources.GPUCount += int(gpu.Value())
			}
			// Inferentia
			if inf := container.Resources.Requests["aws.amazon.com/neuron"]; !inf.IsZero() {
				resources.InferentiaCount += int(inf.Value())
			}
			// TPU
			if tpu := container.Resources.Requests["google.com/tpu"]; !tpu.IsZero() {
				resources.TPUCount += int(tpu.Value())
			}
		}
	}

	// Extract GPU type from node selector
	if pod.Spec.NodeSelector != nil {
		if gpuType, ok := pod.Spec.NodeSelector["gpu-type"]; ok {
			resources.GPUType = gpuType
		}
		if accelType, ok := pod.Spec.NodeSelector["accelerator-type"]; ok {
			resources.AcceleratorType = accelType
		}
	}

	// Try to infer from instance type annotation
	if instanceType := pod.Annotations["quantum.io/instance-type"]; instanceType != "" {
		resources.InstanceType = instanceType
	}

	return resources
}

// detectCloud determines which cloud this pod is running on
func (r *CostTrackerController) detectCloud(pod *corev1.Pod) billing.CloudProvider {
	// Check annotation first
	if cloud := pod.Annotations["quantum.io/cloud"]; cloud != "" {
		switch cloud {
		case "aws":
			return billing.ProviderAWS
		case "gcp":
			return billing.ProviderGCP
		case "azure":
			return billing.ProviderAzure
		}
	}

	// Detect from node name patterns
	if pod.Spec.NodeName != "" {
		nodeName := pod.Spec.NodeName
		// AWS node names: ip-10-0-1-23.ec2.internal
		if len(nodeName) > 3 && nodeName[:3] == "ip-" {
			return billing.ProviderAWS
		}
		// GCP node names: gke-cluster-default-pool-abc123-def
		if len(nodeName) > 4 && nodeName[:4] == "gke-" {
			return billing.ProviderGCP
		}
		// Azure node names: aks-nodepool-abc123-vmss000000
		if len(nodeName) > 4 && nodeName[:4] == "aks-" {
			return billing.ProviderAzure
		}
	}

	// Check cluster context from labels
	if cluster := pod.Labels["quantum.io/cluster"]; cluster != "" {
		if len(cluster) > 3 {
			switch cluster[:3] {
			case "aws":
				return billing.ProviderAWS
			case "gcp":
				return billing.ProviderGCP
			case "azu":
				return billing.ProviderAzure
			}
		}
	}

	// Default to AWS (most common)
	return billing.ProviderAWS
}

// SetupWithManager sets up the controller with the Manager
func (r *CostTrackerController) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&corev1.Pod{}).
		Complete(r)
}
