package translate

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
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

// buildNodeSelector creates a portable node selector based on the configured
// CloudProfile ("generic", "aws", "gcp", "azure", "coreweave") and spec constraints.
func buildNodeSelector(spec *slurm.JobSpec) map[string]string {
	selector := make(map[string]string)
	profile := strings.ToLower(DefaultFrameworkConfig().CloudProfile)

	switch profile {
	case "aws":
		instanceType := "m5.2xlarge"
		if spec.GPUsPerNode > 0 {
			if strings.Contains(strings.ToLower(spec.GRES), "h100") {
				instanceType = "p5.48xlarge"
			} else {
				instanceType = "p4d.24xlarge"
			}
		}
		selector["node.kubernetes.io/instance-type"] = instanceType
		selector["karpenter.sh/capacity-type"] = "on-demand"
	case "gcp":
		if spec.GPUsPerNode > 0 {
			gpu := strings.ToLower(spec.GRES)
			switch {
			case strings.Contains(gpu, "h100"):
				selector["cloud.google.com/gke-accelerator"] = "nvidia-h100-80gb"
			case strings.Contains(gpu, "a100"):
				selector["cloud.google.com/gke-accelerator"] = "nvidia-tesla-a100"
			case strings.Contains(gpu, "l4"):
				selector["cloud.google.com/gke-accelerator"] = "nvidia-l4"
			}
		}
	case "azure":
		if spec.GPUsPerNode > 0 {
			if strings.Contains(strings.ToLower(spec.GRES), "h100") {
				selector["node.kubernetes.io/instance-type"] = "Standard_ND96isr_H100_v5"
			} else {
				selector["node.kubernetes.io/instance-type"] = "Standard_NC96ads_A100_v4"
			}
		}
	case "coreweave":
		if spec.GPUsPerNode > 0 {
			if strings.Contains(strings.ToLower(spec.GRES), "h100") {
				selector["gpu.nvidia.com/class"] = "H100"
			} else if strings.Contains(strings.ToLower(spec.GRES), "a100") {
				selector["gpu.nvidia.com/class"] = "A100"
			}
		}
	default:
		// "generic" portable Kubernetes: do not lock pods to AWS instance types
		// or Karpenter labels. Only emit standard GPU product label if explicitly requested.
	}

	// Add constraint-based selectors
	if spec.Constraint != "" {
		selector["kbatch.io/constraint"] = spec.Constraint
	}

	if len(selector) == 0 {
		return nil
	}
	return selector
}

// buildTolerations creates tolerations appropriate for the active CloudProfile.
func buildTolerations() []corev1.Toleration {
	tols := []corev1.Toleration{
		{
			Key:      "nvidia.com/gpu",
			Operator: corev1.TolerationOpExists,
			Effect:   corev1.TaintEffectNoSchedule,
		},
	}
	if strings.EqualFold(DefaultFrameworkConfig().CloudProfile, "aws") {
		tols = append(tols, corev1.Toleration{
			Key:      "karpenter.sh/capacity-type",
			Operator: corev1.TolerationOpEqual,
			Value:    "on-demand",
			Effect:   corev1.TaintEffectNoSchedule,
		})
	}
	return tols
}

// sanitizeScriptForContainer adapts an HPC shell script for container execution:
//   - Comments out host-only environment-module and conda-init commands that do
//     not exist inside standard container images.
//   - Rewrites $SLURM_SUBMIT_HOST / ${SLURM_SUBMIT_HOST} to ${MASTER_ADDR:-localhost}
//     so distributed launchers (torchrun) connect to the K8s master pod.
func sanitizeScriptForContainer(script string) string {
	if script == "" {
		return ""
	}
	lines := strings.Split(script, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "module load "),
			trimmed == "module purge",
			strings.HasPrefix(trimmed, "module unload "),
			strings.HasPrefix(trimmed, "conda activate "),
			(strings.HasPrefix(trimmed, "source ") && strings.Contains(trimmed, "conda.sh")):
			out = append(out, "# [kbatch] skipped HPC host command: "+trimmed)
		default:
			rewritten := strings.ReplaceAll(line, "${SLURM_SUBMIT_HOST}", "${MASTER_ADDR:-localhost}")
			rewritten = strings.ReplaceAll(rewritten, "$SLURM_SUBMIT_HOST", "${MASTER_ADDR:-localhost}")
			out = append(out, rewritten)
		}
	}
	return strings.Join(out, "\n")
}

// Int32Ptr returns a pointer to an int32
func Int32Ptr(i int32) *int32 {
	return &i
}

// getContainerImage returns the container image for a job.
// Precedence: FrameworkConfig.Image -> spec.Image -> framework default.
func getContainerImage(spec *slurm.JobSpec, framework string, gpu bool) string {
	if cfgImg := DefaultFrameworkConfig().Image; cfgImg != "" {
		return cfgImg
	}
	if spec != nil && spec.Image != "" {
		return spec.Image
	}
	return getDefaultImage(framework, gpu)
}

// getModuleEnvVars maps module load names to container environment variables.
// Containers ship with CUDA/cuDNN/NCCL baked into the image, so we translate
// known module names into their env var equivalents.
func getModuleEnvVars(modules []string) []corev1.EnvVar {
	var envVars []corev1.EnvVar
	for _, mod := range modules {
		lower := strings.ToLower(mod)
		switch {
		case strings.HasPrefix(lower, "cuda"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "KBATCH_MODULE_CUDA", Value: mod,
			})
		case strings.HasPrefix(lower, "cudnn"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "KBATCH_MODULE_CUDNN", Value: mod,
			})
		case strings.HasPrefix(lower, "nccl"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "KBATCH_MODULE_NCCL", Value: mod,
			})
		case strings.HasPrefix(lower, "openmpi") || strings.HasPrefix(lower, "mpi"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "KBATCH_MODULE_MPI", Value: mod,
			})
		case strings.HasPrefix(lower, "gcc") || strings.HasPrefix(lower, "intel"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "KBATCH_MODULE_COMPILER", Value: mod,
			})
		case strings.HasPrefix(lower, "hdf5"):
			envVars = append(envVars, corev1.EnvVar{
				Name: "KBATCH_MODULE_HDF5", Value: mod,
			})
		default:
			envVars = append(envVars, corev1.EnvVar{
				Name:  fmt.Sprintf("KBATCH_MODULE_%s", strings.ToUpper(strings.ReplaceAll(strings.Split(mod, "/")[0], "-", "_"))),
				Value: mod,
			})
		}
	}
	if len(modules) > 0 {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "KBATCH_MODULES_LOADED",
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
		"vllm": {
			true:  "vllm/vllm-openai:v0.6.4",
			false: "vllm/vllm-openai:v0.6.4",
		},
		"batch": {
			true:  "nvidia/cuda:12.4.1-runtime-ubuntu22.04",
			false: "ubuntu:22.04",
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

// getNCCLEnvVars returns NCCL configuration for distributed GPU training.
// AWS EFA env vars are only emitted when CloudProfile == "aws".
func getNCCLEnvVars() []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		{Name: "NCCL_DEBUG", Value: "INFO"},
	}
	switch strings.ToLower(DefaultFrameworkConfig().CloudProfile) {
	case "aws":
		envVars = append(envVars,
			corev1.EnvVar{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
			corev1.EnvVar{Name: "NCCL_IB_HCA", Value: "efa0,efa1,efa2,efa3"},
			corev1.EnvVar{Name: "FI_PROVIDER", Value: "efa"},
			corev1.EnvVar{Name: "FI_EFA_USE_DEVICE_RDMA", Value: "1"},
			corev1.EnvVar{Name: "FI_EFA_FORK_SAFE", Value: "1"},
		)
	case "gcp":
		envVars = append(envVars,
			corev1.EnvVar{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
			corev1.EnvVar{Name: "NCCL_CROSS_NIC", Value: "0"},
		)
	}
	return envVars
}
