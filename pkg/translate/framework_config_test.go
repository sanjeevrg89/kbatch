package translate

import (
	"os"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultFrameworkConfig(t *testing.T) {
	fc := DefaultFrameworkConfig()

	assert.Equal(t, "default", fc.Namespace)
	assert.Equal(t, "64Gi", fc.SharedMemorySize)
	assert.Equal(t, "fsx-lustre-claim", fc.FSxLustrePVCName)
	assert.Equal(t, "2.9.0", fc.DefaultRayVersion)
	assert.True(t, fc.RayJobShutdownAfterJobFinishes)
	assert.Equal(t, int32(86400), fc.RayJobTTLSecondsAfterFinished)

	// Check that all required frameworks have images
	requiredFrameworks := []string{"pytorch", "tensorflow", "jax", "xgboost", "mpi", "ray", "dask", "spark"}
	for _, fw := range requiredFrameworks {
		images, ok := fc.Images[fw]
		assert.True(t, ok, "Framework %s should have images defined", fw)
		assert.NotEmpty(t, images.GPU, "Framework %s should have GPU image", fw)
		assert.NotEmpty(t, images.CPU, "Framework %s should have CPU image", fw)
	}
}

func TestLoadFrameworkConfig(t *testing.T) {
	// Test loading with nil quantum config (should use defaults)
	fc := LoadFrameworkConfig(nil)
	assert.NotNil(t, fc)
	assert.Equal(t, "default", fc.Namespace)
}

func TestLoadFrameworkConfigWithQuantumConfig(t *testing.T) {
	qc := &config.QuantumConfig{
		Defaults: config.DefaultsConfig{
			Namespace: "test-namespace",
		},
	}

	fc := LoadFrameworkConfig(qc)
	assert.Equal(t, "test-namespace", fc.Namespace)
}

func TestLoadFrameworkConfigWithEnvOverrides(t *testing.T) {
	// Save original env values
	origNS := os.Getenv("QUANTUM_NAMESPACE")
	origSHM := os.Getenv("QUANTUM_SHARED_MEMORY_SIZE")
	origPVC := os.Getenv("QUANTUM_FSX_LUSTRE_PVC")
	origRayVer := os.Getenv("QUANTUM_RAY_VERSION")
	origRayShutdown := os.Getenv("QUANTUM_RAY_SHUTDOWN_AFTER_JOB")
	origRayTTL := os.Getenv("QUANTUM_RAY_TTL_SECONDS")

	// Set test env values
	os.Setenv("QUANTUM_NAMESPACE", "env-namespace")
	os.Setenv("QUANTUM_SHARED_MEMORY_SIZE", "128Gi")
	os.Setenv("QUANTUM_FSX_LUSTRE_PVC", "custom-fsx-claim")
	os.Setenv("QUANTUM_RAY_VERSION", "2.10.0")
	os.Setenv("QUANTUM_RAY_SHUTDOWN_AFTER_JOB", "false")
	os.Setenv("QUANTUM_RAY_TTL_SECONDS", "3600")

	defer func() {
		// Restore original env values
		if origNS != "" {
			os.Setenv("QUANTUM_NAMESPACE", origNS)
		} else {
			os.Unsetenv("QUANTUM_NAMESPACE")
		}
		if origSHM != "" {
			os.Setenv("QUANTUM_SHARED_MEMORY_SIZE", origSHM)
		} else {
			os.Unsetenv("QUANTUM_SHARED_MEMORY_SIZE")
		}
		if origPVC != "" {
			os.Setenv("QUANTUM_FSX_LUSTRE_PVC", origPVC)
		} else {
			os.Unsetenv("QUANTUM_FSX_LUSTRE_PVC")
		}
		if origRayVer != "" {
			os.Setenv("QUANTUM_RAY_VERSION", origRayVer)
		} else {
			os.Unsetenv("QUANTUM_RAY_VERSION")
		}
		if origRayShutdown != "" {
			os.Setenv("QUANTUM_RAY_SHUTDOWN_AFTER_JOB", origRayShutdown)
		} else {
			os.Unsetenv("QUANTUM_RAY_SHUTDOWN_AFTER_JOB")
		}
		if origRayTTL != "" {
			os.Setenv("QUANTUM_RAY_TTL_SECONDS", origRayTTL)
		} else {
			os.Unsetenv("QUANTUM_RAY_TTL_SECONDS")
		}
	}()

	fc := LoadFrameworkConfig(nil)

	assert.Equal(t, "env-namespace", fc.Namespace)
	assert.Equal(t, "128Gi", fc.SharedMemorySize)
	assert.Equal(t, "custom-fsx-claim", fc.FSxLustrePVCName)
	assert.Equal(t, "2.10.0", fc.DefaultRayVersion)
	assert.False(t, fc.RayJobShutdownAfterJobFinishes)
	assert.Equal(t, int32(3600), fc.RayJobTTLSecondsAfterFinished)
}

func TestLoadFrameworkImagesFromEnv(t *testing.T) {
	// Save original env values
	origPyTorchGPU := os.Getenv("QUANTUM_IMAGE_PYTORCH_GPU")
	origTensorFlowCPU := os.Getenv("QUANTUM_IMAGE_TENSORFLOW_CPU")

	// Set test env values
	os.Setenv("QUANTUM_IMAGE_PYTORCH_GPU", "custom/pytorch:gpu-custom")
	os.Setenv("QUANTUM_IMAGE_TENSORFLOW_CPU", "custom/tensorflow:cpu-custom")

	defer func() {
		// Restore original env values
		if origPyTorchGPU != "" {
			os.Setenv("QUANTUM_IMAGE_PYTORCH_GPU", origPyTorchGPU)
		} else {
			os.Unsetenv("QUANTUM_IMAGE_PYTORCH_GPU")
		}
		if origTensorFlowCPU != "" {
			os.Setenv("QUANTUM_IMAGE_TENSORFLOW_CPU", origTensorFlowCPU)
		} else {
			os.Unsetenv("QUANTUM_IMAGE_TENSORFLOW_CPU")
		}
	}()

	fc := LoadFrameworkConfig(nil)

	assert.Equal(t, "custom/pytorch:gpu-custom", fc.Images["pytorch"].GPU)
	assert.Equal(t, "custom/tensorflow:cpu-custom", fc.Images["tensorflow"].CPU)
}

func TestFrameworkConfigValidate(t *testing.T) {
	tests := []struct {
		name        string
		setupFunc   func(*FrameworkConfig)
		expectError bool
		errorMsg    string
	}{
		{
			name:        "valid config",
			setupFunc:   func(fc *FrameworkConfig) {},
			expectError: false,
		},
		{
			name: "empty namespace",
			setupFunc: func(fc *FrameworkConfig) {
				fc.Namespace = ""
			},
			expectError: true,
			errorMsg:    "namespace cannot be empty",
		},
		{
			name: "empty FSx PVC name",
			setupFunc: func(fc *FrameworkConfig) {
				fc.FSxLustrePVCName = ""
			},
			expectError: true,
			errorMsg:    "FSx Lustre PVC name cannot be empty",
		},
		{
			name: "empty shared memory size",
			setupFunc: func(fc *FrameworkConfig) {
				fc.SharedMemorySize = ""
			},
			expectError: true,
			errorMsg:    "shared memory size cannot be empty",
		},
		{
			name: "missing framework images",
			setupFunc: func(fc *FrameworkConfig) {
				delete(fc.Images, "pytorch")
			},
			expectError: true,
			errorMsg:    "missing images for framework: pytorch",
		},
		{
			name: "framework with no images defined",
			setupFunc: func(fc *FrameworkConfig) {
				fc.Images["pytorch"] = FrameworkImages{GPU: "", CPU: ""}
			},
			expectError: true,
			errorMsg:    "no images defined for framework: pytorch",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := DefaultFrameworkConfig()
			tt.setupFunc(fc)

			err := fc.Validate()

			if tt.expectError {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errorMsg)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestGetFrameworkImage(t *testing.T) {
	fc := DefaultFrameworkConfig()

	tests := []struct {
		name      string
		framework string
		gpu       bool
		expected  string
	}{
		{
			name:      "PyTorch GPU",
			framework: "pytorch",
			gpu:       true,
			expected:  "pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime",
		},
		{
			name:      "PyTorch CPU",
			framework: "pytorch",
			gpu:       false,
			expected:  "pytorch/pytorch:2.5.0-runtime",
		},
		{
			name:      "TensorFlow GPU",
			framework: "tensorflow",
			gpu:       true,
			expected:  "tensorflow/tensorflow:2.15.0-gpu",
		},
		{
			name:      "TensorFlow CPU",
			framework: "tensorflow",
			gpu:       false,
			expected:  "tensorflow/tensorflow:2.15.0",
		},
		{
			name:      "Ray GPU",
			framework: "ray",
			gpu:       true,
			expected:  "rayproject/ray:2.9.0-gpu",
		},
		{
			name:      "Ray CPU",
			framework: "ray",
			gpu:       false,
			expected:  "rayproject/ray:2.9.0",
		},
		{
			name:      "Unknown framework GPU",
			framework: "unknown",
			gpu:       true,
			expected:  "nvidia/cuda:12.2.0-runtime-ubuntu22.04",
		},
		{
			name:      "Unknown framework CPU",
			framework: "unknown",
			gpu:       false,
			expected:  "ubuntu:22.04",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := fc.GetFrameworkImage(tt.framework, tt.gpu)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetRayImage(t *testing.T) {
	fc := DefaultFrameworkConfig()

	assert.Equal(t, "rayproject/ray:2.9.0-gpu", fc.GetRayImage(true))
	assert.Equal(t, "rayproject/ray:2.9.0", fc.GetRayImage(false))

	// Test with custom version
	fc.DefaultRayVersion = "2.10.0"
	assert.Equal(t, "rayproject/ray:2.10.0-gpu", fc.GetRayImage(true))
	assert.Equal(t, "rayproject/ray:2.10.0", fc.GetRayImage(false))
}

func TestGetNamespace(t *testing.T) {
	fc := DefaultFrameworkConfig()
	assert.Equal(t, "default", fc.GetNamespace())

	fc.Namespace = "custom-namespace"
	assert.Equal(t, "custom-namespace", fc.GetNamespace())
}

func TestGlobalFrameworkConfig(t *testing.T) {
	// Reset global config
	globalFrameworkConfig = nil

	// GetFrameworkConfig should initialize with defaults
	fc := GetFrameworkConfig()
	assert.NotNil(t, fc)
	assert.Equal(t, "default", fc.Namespace)

	// SetFrameworkConfig should update the global config
	customFC := &FrameworkConfig{
		Namespace:        "test-global",
		SharedMemorySize: "128Gi",
		FSxLustrePVCName: "test-pvc",
		Images:           DefaultFrameworkConfig().Images,
	}
	SetFrameworkConfig(customFC)

	// GetFrameworkConfig should return the custom config
	fc = GetFrameworkConfig()
	assert.Equal(t, "test-global", fc.Namespace)

	// Reset for other tests
	globalFrameworkConfig = nil
}

func TestInitFrameworkConfig(t *testing.T) {
	// Reset global config
	globalFrameworkConfig = nil

	qc := &config.QuantumConfig{
		Defaults: config.DefaultsConfig{
			Namespace: "init-namespace",
		},
	}

	err := InitFrameworkConfig(qc)
	require.NoError(t, err)

	fc := GetFrameworkConfig()
	assert.Equal(t, "init-namespace", fc.Namespace)

	// Reset for other tests
	globalFrameworkConfig = nil
}

func TestInitFrameworkConfigWithInvalidConfig(t *testing.T) {
	// Reset global config
	globalFrameworkConfig = nil

	// Create a config that will fail validation
	// We need to use LoadFrameworkConfig which creates a config,
	// then manually set it to invalid state
	fc := LoadFrameworkConfig(nil)
	fc.Namespace = "" // Make it invalid

	// Since LoadFrameworkConfig always returns a valid config,
	// we need to test the validation directly
	err := fc.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "namespace cannot be empty")

	// Reset for other tests
	globalFrameworkConfig = nil
}
