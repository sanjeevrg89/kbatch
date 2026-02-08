package translate

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	k8sresource "k8s.io/apimachinery/pkg/api/resource"
)

// TestInt32Ptr tests the Int32Ptr helper function
func TestInt32Ptr(t *testing.T) {
	t.Run("convert positive int", func(t *testing.T) {
		result := Int32Ptr(42)
		assert.NotNil(t, result)
		assert.Equal(t, int32(42), *result)
	})

	t.Run("convert zero", func(t *testing.T) {
		result := Int32Ptr(0)
		assert.NotNil(t, result)
		assert.Equal(t, int32(0), *result)
	})

	t.Run("convert negative int", func(t *testing.T) {
		result := Int32Ptr(-5)
		assert.NotNil(t, result)
		assert.Equal(t, int32(-5), *result)
	})
}

// TestGetDefaultImage tests the getDefaultImage helper function
func TestGetDefaultImage(t *testing.T) {
	tests := []struct {
		name            string
		framework       string
		gpu             bool
		expectedContains string
	}{
		{
			name:            "PyTorch with GPU",
			framework:       "pytorch",
			gpu:             true,
			expectedContains: "pytorch",
		},
		{
			name:            "PyTorch without GPU",
			framework:       "pytorch",
			gpu:             false,
			expectedContains: "runtime",
		},
		{
			name:            "TensorFlow with GPU",
			framework:       "tensorflow",
			gpu:             true,
			expectedContains: "gpu",
		},
		{
			name:            "unknown framework",
			framework:       "unknown-framework",
			gpu:             false,
			expectedContains: "ubuntu",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getDefaultImage(tt.framework, tt.gpu)
			assert.NotEmpty(t, result)
			assert.Contains(t, result, tt.expectedContains)
		})
	}
}

// TestGetCurrentUser tests the getCurrentUser helper function
func TestGetCurrentUser(t *testing.T) {
	t.Run("get current user", func(t *testing.T) {
		user := getCurrentUser()
		assert.NotEmpty(t, user)
		// Current user should not be empty on most systems
	})

	t.Run("get current user is consistent", func(t *testing.T) {
		user1 := getCurrentUser()
		user2 := getCurrentUser()
		assert.Equal(t, user1, user2)
	})
}

// TestBuildNodeSelector tests the buildNodeSelector helper function
func TestBuildNodeSelector(t *testing.T) {
	t.Run("spec with GPUs", func(t *testing.T) {
		spec := &slurm.JobSpec{
			GPUsPerNode: 8,
		}
		selector := buildNodeSelector(spec)
		assert.NotNil(t, selector)
		assert.NotEmpty(t, selector)
		// Should have instance type
		assert.Contains(t, selector["node.kubernetes.io/instance-type"], "p4d.24xlarge")
	})

	t.Run("spec with 4 GPUs", func(t *testing.T) {
		spec := &slurm.JobSpec{
			GPUsPerNode: 4,
		}
		selector := buildNodeSelector(spec)
		assert.NotNil(t, selector)
		assert.Contains(t, selector["node.kubernetes.io/instance-type"], "p4d.24xlarge")
	})

	t.Run("spec without GPUs", func(t *testing.T) {
		spec := &slurm.JobSpec{
			GPUsPerNode: 0,
			CPUsPerTask: 4,
		}
		selector := buildNodeSelector(spec)
		assert.NotNil(t, selector)
		assert.Contains(t, selector["node.kubernetes.io/instance-type"], "m5.2xlarge")
	})

	t.Run("spec with constraint", func(t *testing.T) {
		spec := &slurm.JobSpec{
			GPUsPerNode: 4,
			Constraint: "gpu_a100",
		}
		selector := buildNodeSelector(spec)
		assert.NotNil(t, selector)
		assert.Contains(t, selector["quantum.io/constraint"], "gpu_a100")
	})
}

// TestParseMemory tests the parseMemory helper function
func TestParseMemory(t *testing.T) {
	tests := []struct {
		input            string
		expectedContains string
		expectError      bool
	}{
		{"100M", "100M", false},
		{"1G", "1Gi", false},
		{"4G", "4Gi", false},
		{"512Gi", "512Gi", false},
		{"1T", "1Ti", false},
		{"invalid", "4Gi", true}, // Falls back to default on error
		{"", "4Gi", false}, // Default to 4Gi
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseMemory(tt.input)
			if tt.expectError {
				// parseMemory returns default on error, so we just check it's valid
				assert.NotEmpty(t, result)
			} else {
				assert.NotEmpty(t, result)
				assert.Contains(t, result.String(), tt.expectedContains)
			}
		})
	}
}

// TestParseMemory_Validation tests edge cases for parseMemory
func TestParseMemory_Validation(t *testing.T) {
	t.Run("parse memory with spaces", func(t *testing.T) {
		result := parseMemory("  4G  ")
		assert.NotEmpty(t, result)
		assert.Contains(t, result.String(), "4Gi")
	})

	t.Run("parse memory lowercase", func(t *testing.T) {
		result := parseMemory("4gi")
		assert.NotEmpty(t, result)
		assert.Contains(t, result.String(), "4Gi")
	})

	t.Run("parse memory returns Quantity", func(t *testing.T) {
		result := parseMemory("8G")
		assert.IsType(t, k8sresource.Quantity{}, result)
		assert.Equal(t, "8Gi", result.String())
	})

	t.Run("parse memory with Gi suffix (binary)", func(t *testing.T) {
		result := parseMemory("16Gi")
		assert.NotEmpty(t, result)
		assert.Equal(t, "16Gi", result.String())
	})

	t.Run("parse memory with Mi suffix (binary)", func(t *testing.T) {
		result := parseMemory("512Mi")
		assert.NotEmpty(t, result)
		assert.Equal(t, "512Mi", result.String())
	})

	t.Run("parse memory with KB suffix", func(t *testing.T) {
		result := parseMemory("64KB")
		assert.NotEmpty(t, result)
		assert.Contains(t, result.String(), "Ki")
	})

	t.Run("parse memory decimal terabytes", func(t *testing.T) {
		result := parseMemory("2TB")
		assert.NotEmpty(t, result)
		assert.Contains(t, result.String(), "Ti")
	})
}

// TestFormatEnvVars tests the formatEnvVars helper function
func TestFormatEnvVars(t *testing.T) {
	t.Run("empty map returns empty slice", func(t *testing.T) {
		result := formatEnvVars(map[string]string{})
		assert.NotNil(t, result)
		assert.Empty(t, result)
	})

	t.Run("single environment variable", func(t *testing.T) {
		envMap := map[string]string{
			"API_KEY": "secret123",
		}
		result := formatEnvVars(envMap)
		assert.Len(t, result, 1)
		assert.Equal(t, "API_KEY", result[0].Name)
		assert.Equal(t, "secret123", result[0].Value)
	})

	t.Run("multiple environment variables", func(t *testing.T) {
		envMap := map[string]string{
			"DATABASE_URL": "postgres://localhost/db",
			"API_KEY":      "secret123",
			"LOG_LEVEL":    "debug",
		}
		result := formatEnvVars(envMap)
		assert.Len(t, result, 3)

		resultMap := make(map[string]string)
		for _, env := range result {
			resultMap[env.Name] = env.Value
		}

		assert.Equal(t, "postgres://localhost/db", resultMap["DATABASE_URL"])
		assert.Equal(t, "secret123", resultMap["API_KEY"])
		assert.Equal(t, "debug", resultMap["LOG_LEVEL"])
	})

	t.Run("environment variables with special characters", func(t *testing.T) {
		envMap := map[string]string{
			"PATH":      "/usr/bin:/bin",
			"LD_LIBRARY_PATH": "/usr/local/lib",
		}
		result := formatEnvVars(envMap)
		assert.Len(t, result, 2)
	})
}

// TestGetSlurmCompatibilityEnvVars tests the getSlurmCompatibilityEnvVars helper function
func TestGetSlurmCompatibilityEnvVars(t *testing.T) {
	t.Run("basic slurm compatibility variables", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:       "job-123",
			JobName:    "test-job",
			Nodes:      4,
			CPUsPerTask: 8,
		}
		result := getSlurmCompatibilityEnvVars(spec)
		assert.NotNil(t, result)
		assert.Len(t, result, 5)

		resultMap := make(map[string]string)
		for _, env := range result {
			resultMap[env.Name] = env.Value
		}

		assert.Equal(t, "job-123", resultMap["SLURM_JOB_ID"])
		assert.Equal(t, "test-job", resultMap["SLURM_JOB_NAME"])
		assert.Equal(t, "4", resultMap["SLURM_NNODES"])
		assert.Equal(t, "4", resultMap["SLURM_NTASKS"])
		assert.Equal(t, "8", resultMap["SLURM_CPUS_PER_TASK"])
	})

	t.Run("slurm variables with single node", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:       "single-job",
			JobName:    "single",
			Nodes:      1,
			CPUsPerTask: 2,
		}
		result := getSlurmCompatibilityEnvVars(spec)
		assert.Len(t, result, 5)

		resultMap := make(map[string]string)
		for _, env := range result {
			resultMap[env.Name] = env.Value
		}

		assert.Equal(t, "1", resultMap["SLURM_NNODES"])
		assert.Equal(t, "2", resultMap["SLURM_CPUS_PER_TASK"])
	})

	t.Run("slurm variables with large cluster", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:       "large-job",
			JobName:    "large",
			Nodes:      100,
			CPUsPerTask: 32,
		}
		result := getSlurmCompatibilityEnvVars(spec)
		assert.Len(t, result, 5)

		resultMap := make(map[string]string)
		for _, env := range result {
			resultMap[env.Name] = env.Value
		}

		assert.Equal(t, "100", resultMap["SLURM_NNODES"])
		assert.Equal(t, "100", resultMap["SLURM_NTASKS"])
		assert.Equal(t, "32", resultMap["SLURM_CPUS_PER_TASK"])
	})
}

// TestGetNCCLEnvVars tests the getNCCLEnvVars helper function
func TestGetNCCLEnvVars(t *testing.T) {
	t.Run("NCCL environment variables for distributed training", func(t *testing.T) {
		result := getNCCLEnvVars()
		assert.NotNil(t, result)
		assert.NotEmpty(t, result)

		resultMap := make(map[string]string)
		for _, env := range result {
			resultMap[env.Name] = env.Value
		}

		// Verify NCCL-specific environment variables
		assert.Equal(t, "INFO", resultMap["NCCL_DEBUG"])
		assert.Equal(t, "eth0", resultMap["NCCL_SOCKET_IFNAME"])
		assert.Equal(t, "efa0,efa1,efa2,efa3", resultMap["NCCL_IB_HCA"])
		assert.Equal(t, "efa", resultMap["FI_PROVIDER"])
		assert.Equal(t, "1", resultMap["FI_EFA_USE_DEVICE_RDMA"])
		assert.Equal(t, "1", resultMap["FI_EFA_FORK_SAFE"])
	})

	t.Run("NCCL variables are consistent across calls", func(t *testing.T) {
		result1 := getNCCLEnvVars()
		result2 := getNCCLEnvVars()
		assert.Equal(t, len(result1), len(result2))

		// Create maps for comparison
		map1 := make(map[string]string)
		map2 := make(map[string]string)
		for _, env := range result1 {
			map1[env.Name] = env.Value
		}
		for _, env := range result2 {
			map2[env.Name] = env.Value
		}

		for k, v := range map1 {
			assert.Equal(t, v, map2[k])
		}
	})
}

