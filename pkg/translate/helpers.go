package translate

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// Helper functions used across all translators

// getCurrentUser returns the current username for labeling
func getCurrentUser() string {
	user := os.Getenv("USER")
	if user == "" {
		user = "unknown"
	}
	return user
}

// getCurrentTime returns the current time in RFC3339 format
func getCurrentTime() string {
	return time.Now().Format(time.RFC3339)
}

// parseMemory converts Slurm memory format to Kubernetes Quantity
// Formats: 64G, 128000M, 256GB, 4Gi, 512Mi, etc.
func parseMemory(memStr string) resource.Quantity {
	if memStr == "" {
		// Default to 4Gi if not specified
		return resource.MustParse("4Gi")
	}

	// Normalize: Remove spaces and convert to uppercase
	memStr = strings.ToUpper(strings.TrimSpace(memStr))

	// Regex to parse memory string - matches:
	// - Decimal: 4G, 4GB, 512M, 512MB, 1T, 1TB
	// - Binary: 4Gi, 512Mi, 1Ti (already in K8s format)
	re := regexp.MustCompile(`^(\d+)([KMGT])(I?B?)$`)
	matches := re.FindStringSubmatch(memStr)
	if matches == nil {
		// Try to parse directly as Kubernetes Quantity (handles Gi, Mi, Ki, etc.)
		if qty, err := resource.ParseQuantity(memStr); err == nil {
			return qty
		}
		// Fallback to default if parsing fails
		return resource.MustParse("4Gi")
	}

	value, _ := strconv.ParseInt(matches[1], 10, 64)
	unit := matches[2]     // K, M, G, T
	suffix := matches[3]   // i, ib, b, or empty

	// If already in binary format (Gi, Mi, Ki, Ti), use directly
	if suffix == "I" || suffix == "IB" {
		return resource.MustParse(fmt.Sprintf("%d%si", value, unit))
	}

	// Convert decimal units to Kubernetes binary format (K8s uses Ki, Mi, Gi, Ti for binary units)
	switch unit {
	case "K":
		return resource.MustParse(fmt.Sprintf("%dKi", value))
	case "M":
		return resource.MustParse(fmt.Sprintf("%dMi", value))
	case "G":
		return resource.MustParse(fmt.Sprintf("%dGi", value))
	case "T":
		return resource.MustParse(fmt.Sprintf("%dTi", value))
	default:
		// Assume bytes if no unit
		return *resource.NewQuantity(value, resource.BinarySI)
	}
}

// buildNodeSelector creates node selector for instance type based on resource requirements
func buildNodeSelector(spec *slurm.JobSpec) map[string]string {
	selector := make(map[string]string)

	// Default instance type based on GPU count
	instanceType := "m5.2xlarge" // CPU-only default
	if spec.GPUsPerNode > 0 {
		if spec.GPUsPerNode <= 4 {
			instanceType = "p4d.24xlarge" // Can use partial via MIG
		} else {
			instanceType = "p4d.24xlarge" // 8 GPUs (A100)
		}
	}

	selector["node.kubernetes.io/instance-type"] = instanceType
	selector["karpenter.sh/capacity-type"] = "on-demand" // MVP: no Spot

	// Add constraint-based selectors
	if spec.Constraint != "" {
		// Parse constraint (e.g., "gpu_a100", "nvlink")
		selector["quantum.io/constraint"] = spec.Constraint
	}

	return selector
}

// buildTolerations creates tolerations for GPU nodes
func buildTolerations() []corev1.Toleration {
	return []corev1.Toleration{
		{
			Key:      "nvidia.com/gpu",
			Operator: corev1.TolerationOpExists,
			Effect:   corev1.TaintEffectNoSchedule,
		},
		{
			Key:      "karpenter.sh/capacity-type",
			Operator: corev1.TolerationOpEqual,
			Value:    "on-demand",
			Effect:   corev1.TaintEffectNoSchedule,
		},
	}
}

// Int32Ptr returns a pointer to an int32
func Int32Ptr(i int32) *int32 {
	return &i
}

// getDefaultImage returns a default container image based on framework
func getDefaultImage(framework string, gpu bool) string {
	images := map[string]map[bool]string{
		"pytorch": {
			true:  "pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime",
			false: "pytorch/pytorch:2.5.0-runtime",
		},
		"tensorflow": {
			true:  "tensorflow/tensorflow:2.15.0-gpu",
			false: "tensorflow/tensorflow:2.15.0",
		},
		"jax": {
			true:  "ghcr.io/google/jax:latest-gpu",
			false: "ghcr.io/google/jax:latest",
		},
		"ray": {
			true:  "rayproject/ray:2.9.0-gpu",
			false: "rayproject/ray:2.9.0",
		},
		"dask": {
			true:  "rapidsai/rapidsai:23.10-cuda12.0-runtime-ubuntu22.04-py3.10",
			false: "daskdev/dask:2024.1.0",
		},
		"spark": {
			true:  "nvcr.io/nvidia/spark:3.5.0-rapids-23.10-cuda12.0",
			false: "apache/spark:3.5.0-python3",
		},
	}

	if fwImages, ok := images[framework]; ok {
		return fwImages[gpu]
	}

	// Fallback
	if gpu {
		return "nvidia/cuda:12.2.0-runtime-ubuntu22.04"
	}
	return "ubuntu:22.04"
}

// formatEnvVars converts a map to an array of EnvVar
func formatEnvVars(envMap map[string]string) []corev1.EnvVar {
	envVars := make([]corev1.EnvVar, 0, len(envMap))
	for k, v := range envMap {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}
	return envVars
}

// getSlurmCompatibilityEnvVars returns standard Slurm environment variables for compatibility
func getSlurmCompatibilityEnvVars(spec *slurm.JobSpec) []corev1.EnvVar {
	return []corev1.EnvVar{
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
		{Name: "SLURM_NTASKS", Value: fmt.Sprintf("%d", spec.Nodes)},
		{Name: "SLURM_CPUS_PER_TASK", Value: fmt.Sprintf("%d", spec.CPUsPerTask)},
	}
}

// getNCCLEnvVars returns NCCL configuration for distributed GPU training
func getNCCLEnvVars() []corev1.EnvVar {
	return []corev1.EnvVar{
		{Name: "NCCL_DEBUG", Value: "INFO"},
		{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
		{Name: "NCCL_IB_HCA", Value: "efa0,efa1,efa2,efa3"},
		{Name: "FI_PROVIDER", Value: "efa"},
		{Name: "FI_EFA_USE_DEVICE_RDMA", Value: "1"},
		{Name: "FI_EFA_FORK_SAFE", Value: "1"},
	}
}
