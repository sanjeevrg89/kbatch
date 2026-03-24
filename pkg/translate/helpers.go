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
// Formats: 64G, 128000M, 256GB, etc.
func parseMemory(memStr string) resource.Quantity {
	if memStr == "" {
		// Default to 4Gi if not specified
		return resource.MustParse("4Gi")
	}

	// Normalize: Remove spaces and convert to uppercase
	memStr = strings.ToUpper(strings.TrimSpace(memStr))

	// Regex to parse memory string
	re := regexp.MustCompile(`^(\d+)([KMGT]?B?)$`)
	matches := re.FindStringSubmatch(memStr)
	if matches == nil {
		// Fallback to default if parsing fails
		return resource.MustParse("4Gi")
	}

	value, _ := strconv.ParseInt(matches[1], 10, 64)
	unit := matches[2]

	// Convert to Kubernetes format (K8s uses Ki, Mi, Gi, Ti for binary units)
	switch unit {
	case "K", "KB":
		return *resource.NewQuantity(value*1024, resource.BinarySI)
	case "M", "MB":
		return *resource.NewQuantity(value*1024*1024, resource.BinarySI)
	case "G", "GB":
		return *resource.NewQuantity(value*1024*1024*1024, resource.BinarySI)
	case "T", "TB":
		return *resource.NewQuantity(value*1024*1024*1024*1024, resource.BinarySI)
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

// getContainerImage returns the container image for a job.
// If the user specified --container or --image, that takes precedence.
// Otherwise falls back to the framework default.
func getContainerImage(spec *slurm.JobSpec, framework string, gpu bool) string {
	if spec.Image != "" {
		return spec.Image
	}
	return getDefaultImage(framework, gpu)
}

// getModuleEnvVars maps module load names to container environment variables.
// Containers ship with CUDA/cuDNN/NCCL baked into the image, so we translate
// known module names into their env var equivalents (e.g., LD_LIBRARY_PATH).
func getModuleEnvVars(modules []string) []corev1.EnvVar {
	var envVars []corev1.EnvVar
	for _, mod := range modules {
		lower := strings.ToLower(mod)
		switch {
		case strings.HasPrefix(lower, "cuda"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "QUANTUM_MODULE_CUDA", Value: mod,
			})
		case strings.HasPrefix(lower, "cudnn"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "QUANTUM_MODULE_CUDNN", Value: mod,
			})
		case strings.HasPrefix(lower, "nccl"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "QUANTUM_MODULE_NCCL", Value: mod,
			})
		case strings.HasPrefix(lower, "openmpi") || strings.HasPrefix(lower, "mpi"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "QUANTUM_MODULE_MPI", Value: mod,
			})
		case strings.HasPrefix(lower, "gcc") || strings.HasPrefix(lower, "intel"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "QUANTUM_MODULE_COMPILER", Value: mod,
			})
		case strings.HasPrefix(lower, "hdf5"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "QUANTUM_MODULE_HDF5", Value: mod,
			})
		default:
			envVars = append(envVars, corev1.EnvVar{
				Name:  fmt.Sprintf("QUANTUM_MODULE_%s", strings.ToUpper(strings.ReplaceAll(strings.Split(mod, "/")[0], "-", "_"))),
				Value: mod,
			})
		}
	}
	if len(modules) > 0 {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "QUANTUM_MODULES_LOADED",
			Value: strings.Join(modules, ","),
		})
	}
	return envVars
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
		"mpi": {
			true:  "mpioperator/mpi-pi:latest-gpu",
			false: "mpioperator/mpi-pi:latest",
		},
		"xgboost": {
			true:  "dmlc/xgboost:latest-gpu",
			false: "dmlc/xgboost:latest",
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
