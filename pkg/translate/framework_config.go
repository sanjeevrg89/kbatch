package translate

import (
	"fmt"
	"os"
	"strconv"

	"github.com/lifeiscrazy/quantumhpc/pkg/config"
)

// FrameworkConfig holds configuration for framework-specific settings
type FrameworkConfig struct {
	// Namespace is the Kubernetes namespace to submit jobs to
	Namespace string

	// Images holds container image configurations for different frameworks
	Images map[string]FrameworkImages

	// SharedMemorySize is the size of /dev/shm for distributed training
	SharedMemorySize string

	// FSxLustrePVCName is the name of the FSx Lustre PVC
	FSxLustrePVCName string

	// DefaultRayVersion is the default Ray version to use
	DefaultRayVersion string

	// RayJobShutdownAfterJobFinishes controls whether Ray clusters are deleted after job completion
	RayJobShutdownAfterJobFinishes bool

	// RayJobTTLSecondsAfterFinished is the TTL before deleting completed Ray jobs
	RayJobTTLSecondsAfterFinished int32
}

// FrameworkImages holds GPU and CPU variants of framework images
type FrameworkImages struct {
	GPU  string
	CPU  string
}

// DefaultFrameworkConfig returns sensible defaults for framework configuration
func DefaultFrameworkConfig() *FrameworkConfig {
	return &FrameworkConfig{
		Namespace:       "default",
		SharedMemorySize: "64Gi",
		FSxLustrePVCName: "fsx-lustre-claim",
		DefaultRayVersion: "2.9.0",
		RayJobShutdownAfterJobFinishes: true,
		RayJobTTLSecondsAfterFinished: 86400, // 24 hours
		Images: map[string]FrameworkImages{
			"pytorch": {
				GPU:  "pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime",
				CPU:  "pytorch/pytorch:2.5.0-runtime",
			},
			"tensorflow": {
				GPU:  "tensorflow/tensorflow:2.15.0-gpu",
				CPU:  "tensorflow/tensorflow:2.15.0",
			},
			"jax": {
				GPU:  "ghcr.io/google/jax:latest-gpu",
				CPU:  "ghcr.io/google/jax:latest",
			},
			"xgboost": {
				GPU:  "dmlc/xgboost:latest-gpu",
				CPU:  "dmlc/xgboost:latest",
			},
			"mpi": {
				GPU:  "mpioperator/mpi-pi:latest-gpu",
				CPU:  "mpioperator/mpi-pi:latest",
			},
			"ray": {
				GPU:  "rayproject/ray:2.9.0-gpu",
				CPU:  "rayproject/ray:2.9.0",
			},
			"dask": {
				GPU:  "rapidsai/rapidsai:23.10-cuda12.0-runtime-ubuntu22.04-py3.10",
				CPU:  "daskdev/dask:2024.1.0",
			},
			"spark": {
				GPU:  "nvcr.io/nvidia/spark:3.5.0-rapids-23.10-cuda12.0",
				CPU:  "apache/spark:3.5.0-python3",
			},
		},
	}
}

// LoadFrameworkConfig loads framework configuration from environment variables
// and merges with the provided quantum config. Environment variables take precedence.
func LoadFrameworkConfig(qc *config.QuantumConfig) *FrameworkConfig {
	fc := DefaultFrameworkConfig()

	// Apply namespace from quantum config if available
	if qc != nil && qc.Defaults.Namespace != "" {
		fc.Namespace = qc.Defaults.Namespace
	}

	// Override with environment variables
	if ns := os.Getenv("QUANTUM_NAMESPACE"); ns != "" {
		fc.Namespace = ns
	}

	if shm := os.Getenv("QUANTUM_SHARED_MEMORY_SIZE"); shm != "" {
		fc.SharedMemorySize = shm
	}

	if pvc := os.Getenv("QUANTUM_FSX_LUSTRE_PVC"); pvc != "" {
		fc.FSxLustrePVCName = pvc
	}

	if rayVer := os.Getenv("QUANTUM_RAY_VERSION"); rayVer != "" {
		fc.DefaultRayVersion = rayVer
	}

	if rayShutdown := os.Getenv("QUANTUM_RAY_SHUTDOWN_AFTER_JOB"); rayShutdown != "" {
		if val, err := strconv.ParseBool(rayShutdown); err == nil {
			fc.RayJobShutdownAfterJobFinishes = val
		}
	}

	if rayTTL := os.Getenv("QUANTUM_RAY_TTL_SECONDS"); rayTTL != "" {
		if val, err := strconv.ParseInt(rayTTL, 10, 32); err == nil {
			fc.RayJobTTLSecondsAfterFinished = int32(val)
		}
	}

	// Load custom framework images from environment
	// Format: QUANTUM_IMAGE_PYTORCH_GPU=pytorch/pytorch:custom-version
	loadFrameworkImagesFromEnv(fc)

	return fc
}

// loadFrameworkImagesFromEnv loads custom framework images from environment variables
func loadFrameworkImagesFromEnv(fc *FrameworkConfig) {
	// Map of framework names to their environment variable prefixes
	frameworks := []string{"pytorch", "tensorflow", "jax", "xgboost", "mpi", "ray", "dask", "spark"}

	for _, fw := range frameworks {
		gpuEnv := fmt.Sprintf("QUANTUM_IMAGE_%s_GPU", strtoupper(fw))
		cpuEnv := fmt.Sprintf("QUANTUM_IMAGE_%s_CPU", strtoupper(fw))

		// Get current images or initialize if not present
		images := fc.Images[fw]

		if gpuImg := os.Getenv(gpuEnv); gpuImg != "" {
			images.GPU = gpuImg
		}

		if cpuImg := os.Getenv(cpuEnv); cpuImg != "" {
			images.CPU = cpuImg
		}

		// Only update if at least one image was set
		if images.GPU != "" || images.CPU != "" {
			fc.Images[fw] = images
		}
	}
}

// Validate checks if the framework configuration is valid
func (fc *FrameworkConfig) Validate() error {
	if fc.Namespace == "" {
		return fmt.Errorf("namespace cannot be empty")
	}

	if fc.FSxLustrePVCName == "" {
		return fmt.Errorf("FSx Lustre PVC name cannot be empty")
	}

	if fc.SharedMemorySize == "" {
		return fmt.Errorf("shared memory size cannot be empty")
	}

	// Validate that at least the common frameworks have images defined
	requiredFrameworks := []string{"pytorch", "tensorflow", "ray"}
	for _, fw := range requiredFrameworks {
		images, ok := fc.Images[fw]
		if !ok {
			return fmt.Errorf("missing images for framework: %s", fw)
		}
		if images.GPU == "" && images.CPU == "" {
			return fmt.Errorf("no images defined for framework: %s", fw)
		}
	}

	return nil
}

// GetFrameworkImage returns the appropriate image for a framework based on GPU requirement
func (fc *FrameworkConfig) GetFrameworkImage(framework string, gpu bool) string {
	images, ok := fc.Images[framework]
	if !ok {
		// Fall back to generic images
		if gpu {
			return "nvidia/cuda:12.2.0-runtime-ubuntu22.04"
		}
		return "ubuntu:22.04"
	}

	if gpu {
		if images.GPU != "" {
			return images.GPU
		}
		// Fall back to CPU image if GPU image not defined
		return images.CPU
	}

	if images.CPU != "" {
		return images.CPU
	}
	// Fall back to GPU image if CPU image not defined
	return images.GPU
}

// GetRayImage returns the appropriate Ray image based on GPU requirement and configured version
func (fc *FrameworkConfig) GetRayImage(gpu bool) string {
	suffix := ""
	if gpu {
		suffix = "-gpu"
	}
	return fmt.Sprintf("rayproject/ray:%s%s", fc.DefaultRayVersion, suffix)
}

// GetNamespace returns the configured namespace
func (fc *FrameworkConfig) GetNamespace() string {
	return fc.Namespace
}

// Helper function to convert string to uppercase
func strtoupper(s string) string {
	// Simple implementation - could use strings.ToUpper but keeping it minimal
	result := ""
	for _, c := range s {
		if c >= 'a' && c <= 'z' {
			result += string(c - 32)
		} else {
			result += string(c)
		}
	}
	return result
}

// Global framework configuration instance
var globalFrameworkConfig *FrameworkConfig

// InitFrameworkConfig initializes the global framework configuration
func InitFrameworkConfig(qc *config.QuantumConfig) error {
	fc := LoadFrameworkConfig(qc)
	if err := fc.Validate(); err != nil {
		return fmt.Errorf("invalid framework configuration: %w", err)
	}
	globalFrameworkConfig = fc
	return nil
}

// GetFrameworkConfig returns the global framework configuration
// It will initialize with defaults if not already initialized
func GetFrameworkConfig() *FrameworkConfig {
	if globalFrameworkConfig == nil {
		globalFrameworkConfig = DefaultFrameworkConfig()
	}
	return globalFrameworkConfig
}

// SetFrameworkConfig sets the global framework configuration
// This is primarily used for testing
func SetFrameworkConfig(fc *FrameworkConfig) {
	globalFrameworkConfig = fc
}
