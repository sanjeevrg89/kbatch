//go:build ignore

// QuantumHPC - MultiKueue Intelligent Routing Controller
// Watches job submissions and routes to optimal cloud based on cost, availability, quotas
package controllers

import (
	"context"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
)

// MultiKueueRouterController routes jobs to optimal cloud
type MultiKueueRouterController struct {
	client.Client
	Scheme *runtime.Scheme

	// Cloud providers for operations (interfaces for flexibility)
	CloudProviders map[cloud.CloudProvider]cloud.ClusterProvider

	// Cluster kubeconfigs
	Clusters map[string]*kubernetes.Clientset
}

// RoutingDecision represents where to send a job
type RoutingDecision struct {
	Cluster      string  // "aws-worker-1", "gcp-worker-1", "azure-worker-1"
	InstanceType string  // "p4d.24xlarge", "a2-ultragpu-8g", etc.
	Cloud        string  // "aws", "gcp", "azure"
	Score        float64 // 0-100, higher is better
	Reason       string  // Why this was chosen

	// Cost estimates
	ComputeCostPerHour float64
	StorageCostPerHour float64
	NetworkCostPerHour float64
	TotalCostPerHour   float64
}

// Reconcile implements the reconciliation loop
func (r *MultiKueueRouterController) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Get the Workload
	var workload kueuev1beta1.Workload
	if err := r.Get(ctx, req.NamespacedName, &workload); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Skip if already admitted
	if workload.Status.Admission != nil {
		return ctrl.Result{}, nil
	}

	// Skip if not in our MultiKueue cluster queue
	if workload.Spec.QueueName != "multi-cloud-queue" {
		return ctrl.Result{}, nil
	}

	logger.Info("Routing workload to optimal cluster",
		"workload", workload.Name,
		"namespace", workload.Namespace)

	// Extract resource requirements
	requirements := r.extractRequirements(&workload)

	// Make routing decision
	decision, err := r.MakeRoutingDecision(ctx, requirements)
	if err != nil {
		logger.Error(err, "Failed to make routing decision")
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}

	logger.Info("Routing decision made",
		"cluster", decision.Cluster,
		"instance", decision.InstanceType,
		"cost", decision.TotalCostPerHour,
		"reason", decision.Reason)

	// Update workload with cluster assignment
	if err := r.assignToCluster(ctx, &workload, decision); err != nil {
		logger.Error(err, "Failed to assign to cluster")
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// extractRequirements extracts resource requirements from workload
func (r *MultiKueueRouterController) extractRequirements(workload *kueuev1beta1.Workload) *ResourceRequirements {
	requirements := &ResourceRequirements{
		Namespace:   workload.Namespace,
		Name:        workload.Name,
		Annotations: workload.Annotations,
		Labels:      workload.Labels,
		Replicas:    1, // Default to 1 if no PodSets
	}

	// Skip if no PodSets (can happen during validation)
	if len(workload.Spec.PodSets) == 0 {
		return requirements
	}

	// Extract from PodSets
	for _, podSet := range workload.Spec.PodSets {
		// Extract resource requests
		for _, container := range podSet.Template.Spec.Containers {
			if container.Resources.Requests != nil {
				// CPU
				if cpu := container.Resources.Requests.Cpu(); cpu != nil {
					requirements.CPUCores += int(cpu.Value())
				}
				// Memory
				if memory := container.Resources.Requests.Memory(); memory != nil {
					requirements.MemoryGB += int(memory.Value() / (1024 * 1024 * 1024))
				}
				// GPUs
				if gpu := container.Resources.Requests["nvidia.com/gpu"]; !gpu.IsZero() {
					requirements.GPUCount += int(gpu.Value())
				}
				// Inferentia
				if inf := container.Resources.Requests["aws.amazon.com/neuron"]; !inf.IsZero() {
					requirements.InferentiaCount += int(inf.Value())
				}
				// TPU
				if tpu := container.Resources.Requests["google.com/tpu"]; !tpu.IsZero() {
					requirements.TPUCount += int(tpu.Value())
				}
			}
		}

		// Extract node selectors
		if podSet.Template.Spec.NodeSelector != nil {
			if gpuType, ok := podSet.Template.Spec.NodeSelector["gpu-type"]; ok {
				requirements.GPUType = gpuType
			}
			if accelType, ok := podSet.Template.Spec.NodeSelector["accelerator-type"]; ok {
				requirements.AcceleratorType = accelType
			}
		}
	}

	// Replicas from first PodSet (already checked length > 0)
	requirements.Replicas = int(workload.Spec.PodSets[0].Count)

	return requirements
}

// MakeRoutingDecision decides which cluster to use
func (r *MultiKueueRouterController) MakeRoutingDecision(ctx context.Context, req *ResourceRequirements) (*RoutingDecision, error) {
	decisions := []*RoutingDecision{}

	// Evaluate AWS
	if awsDecision := r.evaluateAWS(ctx, req); awsDecision != nil {
		decisions = append(decisions, awsDecision)
	}

	// Evaluate GCP
	if gcpDecision := r.evaluateGCP(ctx, req); gcpDecision != nil {
		decisions = append(decisions, gcpDecision)
	}

	// Evaluate Azure
	if azureDecision := r.evaluateAzure(ctx, req); azureDecision != nil {
		decisions = append(decisions, azureDecision)
	}

	// No options available
	if len(decisions) == 0 {
		return nil, fmt.Errorf("no suitable clusters available for requirements: %+v", req)
	}

	// Select best option (highest score)
	best := decisions[0]
	for _, d := range decisions[1:] {
		if d.Score > best.Score {
			best = d
		}
	}

	return best, nil
}

// evaluateAWS scores AWS cluster
func (r *MultiKueueRouterController) evaluateAWS(ctx context.Context, req *ResourceRequirements) *RoutingDecision {
	// Find suitable instance type
	instanceType := r.findAWSInstanceType(req)
	if instanceType == "" {
		return nil
	}

	// Get current queue depth
	queueDepth, err := r.getQueueDepth("aws-worker-1")
	if err != nil {
		return nil
	}

	// Get GPU availability
	gpuAvailable, err := r.getGPUAvailability("aws-worker-1", req.GPUType, req.GPUCount)
	if err != nil || !gpuAvailable {
		return nil
	}

	// Get pricing
	pricing := cloud.AWSInstanceTypes[instanceType]
	computeCost := 0.0
	for _, gpu := range pricing.GPUs {
		computeCost += gpu.Price
	}

	// Calculate score (0-100)
	score := 0.0

	// GPU availability (40 points)
	if gpuAvailable {
		score += 40.0
	}

	// Cost (30 points) - lower is better
	// Normalize against $100/hr as max
	costScore := 30.0 * (1.0 - (computeCost / 100.0))
	if costScore < 0 {
		costScore = 0
	}
	score += costScore

	// Queue depth (20 points) - lower is better
	// Normalize against 50 jobs as max queue
	queueScore := 20.0 * (1.0 - (float64(queueDepth) / 50.0))
	if queueScore < 0 {
		queueScore = 0
	}
	score += queueScore

	// Region preference (10 points)
	if req.PreferredCloud == "aws" {
		score += 10.0
	}

	return &RoutingDecision{
		Cluster:            "aws-worker-1",
		InstanceType:       instanceType,
		Cloud:              "aws",
		Score:              score,
		ComputeCostPerHour: computeCost,
		TotalCostPerHour:   computeCost * 1.1, // Add 10% for storage/network estimate
		Reason:             fmt.Sprintf("AWS: score=%.1f, cost=$%.2f/hr, queue=%d", score, computeCost, queueDepth),
	}
}

// evaluateGCP scores GCP cluster
func (r *MultiKueueRouterController) evaluateGCP(ctx context.Context, req *ResourceRequirements) *RoutingDecision {
	// Find suitable instance type (including TPUs!)
	instanceType := r.findGCPInstanceType(req)
	if instanceType == "" {
		return nil
	}

	// Similar scoring logic as AWS
	queueDepth, _ := r.getQueueDepth("gcp-worker-1")
	gpuAvailable, _ := r.getGPUAvailability("gcp-worker-1", req.GPUType, req.GPUCount)

	if !gpuAvailable {
		return nil
	}

	pricing := cloud.GCPInstanceTypes[instanceType]
	computeCost := 0.0
	for _, gpu := range pricing.GPUs {
		computeCost += gpu.Price
	}

	score := 0.0
	if gpuAvailable {
		score += 40.0
	}
	score += 30.0 * (1.0 - (computeCost / 100.0))
	score += 20.0 * (1.0 - (float64(queueDepth) / 50.0))
	if req.PreferredCloud == "gcp" {
		score += 10.0
	}

	return &RoutingDecision{
		Cluster:            "gcp-worker-1",
		InstanceType:       instanceType,
		Cloud:              "gcp",
		Score:              score,
		ComputeCostPerHour: computeCost,
		TotalCostPerHour:   computeCost * 1.1,
		Reason:             fmt.Sprintf("GCP: score=%.1f, cost=$%.2f/hr, queue=%d", score, computeCost, queueDepth),
	}
}

// evaluateAzure scores Azure cluster
func (r *MultiKueueRouterController) evaluateAzure(ctx context.Context, req *ResourceRequirements) *RoutingDecision {
	instanceType := r.findAzureInstanceType(req)
	if instanceType == "" {
		return nil
	}

	queueDepth, _ := r.getQueueDepth("azure-worker-1")
	gpuAvailable, _ := r.getGPUAvailability("azure-worker-1", req.GPUType, req.GPUCount)

	if !gpuAvailable {
		return nil
	}

	pricing := cloud.AzureInstanceTypes[instanceType]
	computeCost := 0.0
	for _, gpu := range pricing.GPUs {
		computeCost += gpu.Price
	}

	score := 0.0
	if gpuAvailable {
		score += 40.0
	}
	score += 30.0 * (1.0 - (computeCost / 100.0))
	score += 20.0 * (1.0 - (float64(queueDepth) / 50.0))
	if req.PreferredCloud == "azure" {
		score += 10.0
	}

	return &RoutingDecision{
		Cluster:            "azure-worker-1",
		InstanceType:       instanceType,
		Cloud:              "azure",
		Score:              score,
		ComputeCostPerHour: computeCost,
		TotalCostPerHour:   computeCost * 1.1,
		Reason:             fmt.Sprintf("Azure: score=%.1f, cost=$%.2f/hr, queue=%d", score, computeCost, queueDepth),
	}
}

// findAWSInstanceType finds best AWS instance for requirements
func (r *MultiKueueRouterController) findAWSInstanceType(req *ResourceRequirements) string {
	// GPU workloads
	if req.GPUCount > 0 {
		switch req.GPUType {
		case "h100":
			if req.GPUCount == 8 {
				return "p5.48xlarge"
			}
		case "a100":
			if req.GPUCount == 8 {
				if req.MemoryGB > 640 {
					return "p4de.24xlarge" // 80GB A100s
				}
				return "p4d.24xlarge" // 40GB A100s
			}
		case "a10g":
			if req.GPUCount <= 8 {
				return fmt.Sprintf("g5.%dxlarge", req.GPUCount*6) // Rough mapping
			}
		case "t4":
			if req.GPUCount <= 8 {
				return fmt.Sprintf("g4dn.%dxlarge", req.GPUCount*3)
			}
		}
	}

	// Inferentia workloads
	if req.InferentiaCount > 0 {
		if req.InferentiaCount >= 16 {
			return "inf2.48xlarge"
		} else if req.InferentiaCount >= 6 {
			return "inf2.24xlarge"
		}
		return "inf2.xlarge"
	}

	// Trainium workloads
	if req.AcceleratorType == "trainium" {
		return "trn1.32xlarge"
	}

	return ""
}

// findGCPInstanceType finds best GCP instance (including TPUs!)
func (r *MultiKueueRouterController) findGCPInstanceType(req *ResourceRequirements) string {
	// TPU workloads
	if req.TPUCount > 0 {
		// Select TPU generation based on requirements
		if req.Annotations["quantum.io/tpu-version"] == "v5p" {
			return fmt.Sprintf("tpu-v5p-%d", req.TPUCount)
		} else if req.Annotations["quantum.io/tpu-version"] == "v5e" {
			return fmt.Sprintf("tpu-v5-litepod-%d", req.TPUCount)
		} else {
			return fmt.Sprintf("tpu-v4-%d", req.TPUCount)
		}
	}

	// GPU workloads
	if req.GPUCount > 0 {
		switch req.GPUType {
		case "h100":
			return fmt.Sprintf("a3-highgpu-%dg", req.GPUCount)
		case "a100":
			if req.MemoryGB > 640 {
				return fmt.Sprintf("a2-ultragpu-%dg", req.GPUCount)
			}
			return fmt.Sprintf("a2-highgpu-%dg", req.GPUCount)
		case "l4":
			return fmt.Sprintf("g2-standard-%d", req.CPUCores)
		}
	}

	return ""
}

// findAzureInstanceType finds best Azure instance
func (r *MultiKueueRouterController) findAzureInstanceType(req *ResourceRequirements) string {
	if req.GPUCount > 0 {
		switch req.GPUType {
		case "h100":
			return "Standard_ND96isr_H100_v5"
		case "a100":
			return "Standard_ND96asr_v4"
		case "v100":
			if req.GPUCount == 4 {
				return "Standard_NC24s_v3"
			}
			return "Standard_NC6s_v3"
		case "t4":
			return "Standard_NC4as_T4_v3"
		}
	}

	return ""
}

// Helper functions (stubs - implement with actual API calls)
func (r *MultiKueueRouterController) getQueueDepth(cluster string) (int, error) {
	// TODO: Query Kueue API on target cluster
	return 5, nil
}

func (r *MultiKueueRouterController) getGPUAvailability(cluster string, gpuType string, count int) (bool, error) {
	// TODO: Query cluster for available nodes with GPU type
	return true, nil
}

func (r *MultiKueueRouterController) assignToCluster(ctx context.Context, workload *kueuev1beta1.Workload, decision *RoutingDecision) error {
	// Get latest workload to avoid conflicts
	latestWorkload := &kueuev1beta1.Workload{}
	if err := r.Get(ctx, client.ObjectKeyFromObject(workload), latestWorkload); err != nil {
		return fmt.Errorf("failed to get latest workload: %w", err)
	}

	// Initialize annotations map if nil
	if latestWorkload.Annotations == nil {
		latestWorkload.Annotations = make(map[string]string)
	}

	// Set MultiKueue target cluster annotation
	latestWorkload.Annotations["kueue.x-k8s.io/multikueue-target"] = decision.Cluster

	// Add routing metadata for observability
	latestWorkload.Annotations["quantum.io/routing-decision"] = decision.Reason
	latestWorkload.Annotations["quantum.io/instance-type"] = decision.InstanceType
	latestWorkload.Annotations["quantum.io/estimated-cost"] = fmt.Sprintf("%.2f", decision.TotalCostPerHour)

	// Update the workload
	if err := r.Update(ctx, latestWorkload); err != nil {
		return fmt.Errorf("failed to update workload with cluster assignment: %w", err)
	}

	return nil
}

// ResourceRequirements extracted from workload
type ResourceRequirements struct {
	Namespace   string
	Name        string
	Annotations map[string]string
	Labels      map[string]string

	CPUCores    int
	MemoryGB    int
	GPUCount    int
	GPUType     string
	TPUCount    int

	InferentiaCount int
	AcceleratorType string

	StorageGB   int
	Replicas    int

	PreferredCloud string
}

// SetupWithManager sets up the controller with the Manager
func (r *MultiKueueRouterController) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&kueuev1beta1.Workload{}).
		Complete(r)
}
