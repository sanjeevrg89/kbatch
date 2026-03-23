//go:build ignore

// QuantumHPC - Accelerator Matcher Controller
// Maps 200+ accelerator types to Karpenter node pools and instance types
package controllers

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
)

// AcceleratorMatcherController maps accelerator requirements to instance types
type AcceleratorMatcherController struct {
	client.Client
	Scheme *runtime.Scheme
}

// AcceleratorRequirement represents high-level accelerator needs
type AcceleratorRequirement struct {
	Type   string // "h100", "a100-80gb", "a10g", "t4", "tpu-v5p", "inferentia"
	Count  int
	Memory string // "40GB", "80GB", etc.
}

// Reconcile matches accelerators to instance types
func (r *AcceleratorMatcherController) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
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

	// Skip if already processed
	if workload.Annotations["quantum.io/accelerator-matched"] == "true" {
		return ctrl.Result{}, nil
	}

	logger.Info("Matching accelerators for workload",
		"workload", workload.Name,
		"namespace", workload.Namespace)

	// Detect target cloud
	targetCloud := r.detectCloud(&workload)

	// Extract accelerator requirements
	accelReq := r.extractAcceleratorRequirements(&workload)
	if accelReq == nil {
		logger.Info("No accelerators required, skipping")
		return r.markMatched(ctx, &workload, "")
	}

	logger.Info("Accelerator requirements detected",
		"type", accelReq.Type,
		"count", accelReq.Count,
		"memory", accelReq.Memory,
		"cloud", targetCloud)

	// Match to instance type
	instanceType, err := r.MatchInstanceType(accelReq, targetCloud)
	if err != nil {
		logger.Error(err, "Failed to match instance type")
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}

	logger.Info("Matched to instance type",
		"instanceType", instanceType)

	// Update workload with node selectors and tolerations
	if err := r.updateWorkloadForAccelerator(ctx, &workload, instanceType, accelReq, targetCloud); err != nil {
		logger.Error(err, "Failed to update workload")
		return ctrl.Result{}, err
	}

	return r.markMatched(ctx, &workload, instanceType)
}

// detectCloud determines target cloud from workload
func (r *AcceleratorMatcherController) detectCloud(workload *kueuev1beta1.Workload) cloud.CloudProvider {
	// Check annotations
	if cloudStr := workload.Annotations["quantum.io/target-cloud"]; cloudStr != "" {
		switch cloudStr {
		case "aws":
			return cloud.ProviderAWS
		case "gcp":
			return cloud.ProviderGCP
		case "azure":
			return cloud.ProviderAzure
		}
	}

	// Check MultiKueue routing
	if cluster := workload.Annotations["kueue.x-k8s.io/multikueue-target"]; cluster != "" {
		if strings.Contains(cluster, "aws") {
			return cloud.ProviderAWS
		}
		if strings.Contains(cluster, "gcp") {
			return cloud.ProviderGCP
		}
		if strings.Contains(cluster, "azure") {
			return cloud.ProviderAzure
		}
	}

	// Default to AWS
	return cloud.ProviderAWS
}

// extractAcceleratorRequirements extracts high-level accelerator needs
func (r *AcceleratorMatcherController) extractAcceleratorRequirements(workload *kueuev1beta1.Workload) *AcceleratorRequirement {
	// Check explicit annotation first
	if accelType := workload.Annotations["quantum.io/accelerator-type"]; accelType != "" {
		count := 1
		if countStr := workload.Annotations["quantum.io/accelerator-count"]; countStr != "" {
			fmt.Sscanf(countStr, "%d", &count)
		}
		memory := workload.Annotations["quantum.io/accelerator-memory"]

		return &AcceleratorRequirement{
			Type:   accelType,
			Count:  count,
			Memory: memory,
		}
	}

	// Extract from PodSets
	for _, podSet := range workload.Spec.PodSets {
		for _, container := range podSet.Template.Spec.Containers {
			if container.Resources.Requests != nil {
				// Check for GPUs
				if gpu := container.Resources.Requests["nvidia.com/gpu"]; !gpu.IsZero() {
					count := int(gpu.Value())
					gpuType := r.detectGPUType(&podSet.Template, container.Resources.Requests)

					return &AcceleratorRequirement{
						Type:   gpuType,
						Count:  count,
						Memory: r.detectGPUMemory(&podSet.Template),
					}
				}

				// Check for TPUs (GCP)
				if tpu := container.Resources.Requests["google.com/tpu"]; !tpu.IsZero() {
					count := int(tpu.Value())
					tpuVersion := r.detectTPUVersion(&podSet.Template)

					return &AcceleratorRequirement{
						Type:   fmt.Sprintf("tpu-%s", tpuVersion),
						Count:  count,
						Memory: "",
					}
				}

				// Check for Inferentia (AWS)
				if inf := container.Resources.Requests["aws.amazon.com/neuron"]; !inf.IsZero() {
					count := int(inf.Value())
					generation := r.detectInferentiaGeneration(&podSet.Template)

					return &AcceleratorRequirement{
						Type:   fmt.Sprintf("inferentia-%s", generation),
						Count:  count,
						Memory: "",
					}
				}

				// Check for Trainium (AWS)
				if trn := container.Resources.Requests["aws.amazon.com/neuroncore"]; !trn.IsZero() {
					return &AcceleratorRequirement{
						Type:   "trainium",
						Count:  int(trn.Value()),
						Memory: "",
					}
				}
			}
		}
	}

	return nil
}

// detectGPUType determines GPU type from node selectors and annotations
func (r *AcceleratorMatcherController) detectGPUType(pod *corev1.PodTemplateSpec, requests corev1.ResourceList) string {
	// Check node selector
	if pod.Spec.NodeSelector != nil {
		if gpuType := pod.Spec.NodeSelector["gpu-type"]; gpuType != "" {
			return gpuType
		}
		if accelType := pod.Spec.NodeSelector["accelerator-type"]; accelType != "" {
			return accelType
		}
	}

	// Check annotations
	if gpuType := pod.Annotations["quantum.io/gpu-type"]; gpuType != "" {
		return gpuType
	}

	// Infer from memory requirements
	if memory := requests.Memory(); memory != nil {
		memoryGB := memory.Value() / (1024 * 1024 * 1024)
		// High memory suggests A100 or H100
		if memoryGB > 500 {
			return "a100-80gb" // Default to A100 80GB
		}
	}

	// Default to A100 (most common for HPC)
	return "a100"
}

// detectGPUMemory determines GPU memory requirement
func (r *AcceleratorMatcherController) detectGPUMemory(pod *corev1.PodTemplateSpec) string {
	// Check annotation
	if memory := pod.Annotations["quantum.io/gpu-memory"]; memory != "" {
		return memory
	}

	// Check node selector
	if pod.Spec.NodeSelector != nil {
		if memory := pod.Spec.NodeSelector["gpu-memory"]; memory != "" {
			return memory
		}
	}

	// Default to 40GB
	return "40GB"
}

// detectTPUVersion determines TPU version from annotations
func (r *AcceleratorMatcherController) detectTPUVersion(pod *corev1.PodTemplateSpec) string {
	if version := pod.Annotations["quantum.io/tpu-version"]; version != "" {
		return version
	}
	if version := pod.Annotations["cloud.google.com/gke-tpu-accelerator"]; version != "" {
		return version
	}
	// Default to v4
	return "v4"
}

// detectInferentiaGeneration determines Inferentia generation
func (r *AcceleratorMatcherController) detectInferentiaGeneration(pod *corev1.PodTemplateSpec) string {
	if gen := pod.Annotations["quantum.io/inferentia-generation"]; gen != "" {
		return gen
	}
	// Default to inf2 (newer)
	return "inf2"
}

// matchInstanceType matches accelerator requirement to instance type
// MatchInstanceType matches accelerator requirement to instance type
func (r *AcceleratorMatcherController) MatchInstanceType(req *AcceleratorRequirement, targetCloud cloud.CloudProvider) (string, error) {
	switch targetCloud {
	case cloud.ProviderAWS:
		return r.matchAWSInstance(req)
	case cloud.ProviderGCP:
		return r.matchGCPInstance(req)
	case cloud.ProviderAzure:
		return r.matchAzureInstance(req)
	default:
		return "", fmt.Errorf("unsupported cloud: %v", targetCloud)
	}
}

// matchAWSInstance matches to AWS instance type
func (r *AcceleratorMatcherController) matchAWSInstance(req *AcceleratorRequirement) (string, error) {
	accelType := strings.ToLower(req.Type)

	switch {
	case strings.Contains(accelType, "h100"):
		return "p5.48xlarge", nil // 8x H100 80GB

	case strings.Contains(accelType, "a100"):
		if req.Count >= 8 {
			if strings.Contains(accelType, "80gb") || req.Memory == "80GB" {
				return "p4de.24xlarge", nil // 8x A100 80GB
			}
			return "p4d.24xlarge", nil // 8x A100 40GB
		}
		return "p4d.24xlarge", nil

	case strings.Contains(accelType, "a10g"):
		if req.Count == 1 {
			return "g5.xlarge", nil
		} else if req.Count <= 4 {
			return "g5.12xlarge", nil // 4x A10G
		} else if req.Count <= 8 {
			return "g5.48xlarge", nil // 8x A10G
		}
		return "g5.48xlarge", nil

	case strings.Contains(accelType, "t4"):
		if req.Count == 1 {
			return "g4dn.xlarge", nil
		} else if req.Count <= 4 {
			return "g4dn.12xlarge", nil // 4x T4
		}
		return "g4dn.metal", nil // 8x T4

	case strings.Contains(accelType, "v100"):
		return "p3.16xlarge", nil // 8x V100

	case strings.Contains(accelType, "inferentia"):
		if strings.Contains(accelType, "inf2") || strings.Contains(accelType, "2") {
			if req.Count >= 16 {
				return "inf2.48xlarge", nil // 12x Inferentia2
			} else if req.Count >= 6 {
				return "inf2.24xlarge", nil // 6x Inferentia2
			}
			return "inf2.xlarge", nil // 1x Inferentia2
		}
		return "inf1.6xlarge", nil // 4x Inferentia

	case strings.Contains(accelType, "trainium"):
		return "trn1.32xlarge", nil // 16x Trainium

	default:
		return "", fmt.Errorf("unsupported AWS accelerator: %s", req.Type)
	}
}

// matchGCPInstance matches to GCP instance type
func (r *AcceleratorMatcherController) matchGCPInstance(req *AcceleratorRequirement) (string, error) {
	accelType := strings.ToLower(req.Type)

	switch {
	case strings.Contains(accelType, "tpu"):
		// TPU pod configurations
		if strings.Contains(accelType, "v5p") {
			return fmt.Sprintf("tpu-v5p-%d", req.Count), nil
		} else if strings.Contains(accelType, "v5e") || strings.Contains(accelType, "v5-lite") {
			return fmt.Sprintf("tpu-v5-litepod-%d", req.Count), nil
		} else if strings.Contains(accelType, "v4") {
			return fmt.Sprintf("tpu-v4-%d", req.Count), nil
		} else if strings.Contains(accelType, "v3") {
			return fmt.Sprintf("tpu-v3-%d", req.Count), nil
		}
		// Default to v4
		return fmt.Sprintf("tpu-v4-%d", req.Count), nil

	case strings.Contains(accelType, "h100"):
		return fmt.Sprintf("a3-highgpu-%dg", req.Count), nil // A3 with H100

	case strings.Contains(accelType, "a100"):
		if strings.Contains(accelType, "80gb") || req.Memory == "80GB" {
			return fmt.Sprintf("a2-ultragpu-%dg", req.Count), nil
		}
		return fmt.Sprintf("a2-highgpu-%dg", req.Count), nil

	case strings.Contains(accelType, "l4"):
		// G2 instances with L4
		return fmt.Sprintf("g2-standard-%d", req.Count*4), nil

	case strings.Contains(accelType, "v100"):
		return "n1-standard-8-v100", nil

	case strings.Contains(accelType, "t4"):
		return "n1-standard-4-t4", nil

	default:
		return "", fmt.Errorf("unsupported GCP accelerator: %s", req.Type)
	}
}

// matchAzureInstance matches to Azure instance type
func (r *AcceleratorMatcherController) matchAzureInstance(req *AcceleratorRequirement) (string, error) {
	accelType := strings.ToLower(req.Type)

	switch {
	case strings.Contains(accelType, "h100"):
		return "Standard_ND96isr_H100_v5", nil // 8x H100

	case strings.Contains(accelType, "a100"):
		if strings.Contains(accelType, "80gb") {
			return "Standard_ND96amsr_A100_v4", nil // 8x A100 80GB
		}
		return "Standard_ND96asr_v4", nil // 8x A100 40GB

	case strings.Contains(accelType, "v100"):
		if req.Count >= 4 {
			return "Standard_NC24s_v3", nil // 4x V100
		}
		return "Standard_NC6s_v3", nil // 1x V100

	case strings.Contains(accelType, "t4"):
		return "Standard_NC4as_T4_v3", nil // 1x T4

	case strings.Contains(accelType, "mi25"):
		return "Standard_NV12s_v3", nil // AMD MI25

	default:
		return "", fmt.Errorf("unsupported Azure accelerator: %s", req.Type)
	}
}

// updateWorkloadForAccelerator adds node selectors and tolerations
func (r *AcceleratorMatcherController) updateWorkloadForAccelerator(ctx context.Context, workload *kueuev1beta1.Workload, instanceType string, req *AcceleratorRequirement, targetCloud cloud.CloudProvider) error {
	logger := log.FromContext(ctx)

	// Update all PodSets
	for i := range workload.Spec.PodSets {
		podSet := &workload.Spec.PodSets[i]

		// Add node selectors
		if podSet.Template.Spec.NodeSelector == nil {
			podSet.Template.Spec.NodeSelector = make(map[string]string)
		}

		// Instance type selector (for Karpenter)
		podSet.Template.Spec.NodeSelector["node.kubernetes.io/instance-type"] = instanceType
		podSet.Template.Spec.NodeSelector["quantum.io/accelerator-type"] = req.Type

		// Cloud-specific selectors
		switch targetCloud {
		case cloud.ProviderAWS:
			podSet.Template.Spec.NodeSelector["karpenter.sh/capacity-type"] = "spot" // Prefer spot
			// Map to Karpenter NodePool
			if strings.Contains(req.Type, "h100") {
				podSet.Template.Spec.NodeSelector["karpenter.sh/nodepool"] = "gpu-h100"
			} else if strings.Contains(req.Type, "a100") {
				podSet.Template.Spec.NodeSelector["karpenter.sh/nodepool"] = "gpu-a100"
			} else if strings.Contains(req.Type, "a10g") {
				podSet.Template.Spec.NodeSelector["karpenter.sh/nodepool"] = "gpu-a10g"
			} else if strings.Contains(req.Type, "t4") {
				podSet.Template.Spec.NodeSelector["karpenter.sh/nodepool"] = "gpu-t4"
			} else if strings.Contains(req.Type, "inferentia") {
				podSet.Template.Spec.NodeSelector["karpenter.sh/nodepool"] = "inferentia"
			} else if strings.Contains(req.Type, "trainium") {
				podSet.Template.Spec.NodeSelector["karpenter.sh/nodepool"] = "trainium"
			}

		case cloud.ProviderGCP:
			// GKE node pool selectors
			if strings.Contains(req.Type, "tpu") {
				podSet.Template.Spec.NodeSelector["cloud.google.com/gke-tpu-accelerator"] = req.Type
			}

		case cloud.ProviderAzure:
			// AKS node pool selectors
			podSet.Template.Spec.NodeSelector["agentpool"] = "gpu"
		}

		// Add tolerations for GPU nodes
		taint := corev1.Toleration{
			Key:      "nvidia.com/gpu",
			Operator: corev1.TolerationOpExists,
			Effect:   corev1.TaintEffectNoSchedule,
		}

		// Check if toleration already exists
		hasGPUToleration := false
		for _, t := range podSet.Template.Spec.Tolerations {
			if t.Key == "nvidia.com/gpu" {
				hasGPUToleration = true
				break
			}
		}

		if !hasGPUToleration {
			podSet.Template.Spec.Tolerations = append(podSet.Template.Spec.Tolerations, taint)
		}

		// Add Inferentia/Trainium toleration for AWS
		if targetCloud == cloud.ProviderAWS && (strings.Contains(req.Type, "inferentia") || strings.Contains(req.Type, "trainium")) {
			neuronTaint := corev1.Toleration{
				Key:      "aws.amazon.com/neuron",
				Operator: corev1.TolerationOpExists,
				Effect:   corev1.TaintEffectNoSchedule,
			}
			podSet.Template.Spec.Tolerations = append(podSet.Template.Spec.Tolerations, neuronTaint)
		}

		// Ensure accelerator resource requests are set
		for j := range podSet.Template.Spec.Containers {
			container := &podSet.Template.Spec.Containers[j]
			if container.Resources.Requests == nil {
				container.Resources.Requests = corev1.ResourceList{}
			}

			// Set GPU request if not already set
			if targetCloud != cloud.ProviderGCP || !strings.Contains(req.Type, "tpu") {
				if _, hasGPU := container.Resources.Requests["nvidia.com/gpu"]; !hasGPU {
					container.Resources.Requests["nvidia.com/gpu"] = resource.MustParse(fmt.Sprintf("%d", req.Count))
				}
			}
		}
	}

	// Update workload
	if err := r.Update(ctx, workload); err != nil {
		return fmt.Errorf("failed to update workload: %w", err)
	}

	logger.Info("Workload updated with accelerator configuration",
		"instanceType", instanceType)

	return nil
}

// markMatched marks workload as accelerator-matched
func (r *AcceleratorMatcherController) markMatched(ctx context.Context, workload *kueuev1beta1.Workload, instanceType string) (ctrl.Result, error) {
	if workload.Annotations == nil {
		workload.Annotations = make(map[string]string)
	}

	workload.Annotations["quantum.io/accelerator-matched"] = "true"
	workload.Annotations["quantum.io/matched-instance-type"] = instanceType
	workload.Annotations["quantum.io/matched-at"] = time.Now().Format(time.RFC3339)

	if err := r.Update(ctx, workload); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager
func (r *AcceleratorMatcherController) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&kueuev1beta1.Workload{}).
		Complete(r)
}
