package skypilot

import (
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeMemory(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"gigabytes shorthand", "4G", "4GB", false},
		{"megabytes shorthand", "4096M", "4096MB", false},
		{"gigabytes full", "4GB", "4GB", false},
		{"megabytes full", "4096MB", "4096MB", false},
		{"lowercase gigabytes", "4gb", "4GB", false},
		{"lowercase megabytes", "4096mb", "4096MB", false},
		{"terabytes shorthand", "4T", "4TB", false},
		{"terabytes full", "2TB", "2TB", false},
		{"kilobytes shorthand", "512K", "512KB", false},
		{"kilobytes full", "512KB", "512KB", false},
		{"pure numeric assumes MB", "4096", "4096MB", false},
		{"empty string", "", "", false},
		{"invalid unit", "4X", "", true},
		{"no numeric prefix", "GB", "", true},
		{"whitespace trimmed", "  4G  ", "4GB", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeMemory(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMapGPU(t *testing.T) {
	tests := []struct {
		name     string
		gpuCount int
		gpuType  string
		want     string
	}{
		{"zero GPUs", 0, "", ""},
		{"negative GPUs", -1, "", ""},
		{"two GPUs no type", 2, "", "GPU:2"},
		{"four GPUs no type", 4, "", "GPU:4"},
		{"one GPU no type", 1, "", "GPU:1"},
		{"a100 two GPUs", 2, "a100", "A100:2"},
		{"h100 four GPUs", 4, "h100", "H100:4"},
		{"v100 one GPU", 1, "v100", "V100:1"},
		{"t4 one GPU", 1, "t4", "T4:1"},
		{"unknown type falls back", 2, "custom_gpu", "GPU:2"},
		{"a100-80gb", 2, "a100-80gb", "A100-80GB:2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mapGPU(tt.gpuCount, tt.gpuType))
		})
	}
}

func TestNormalizeGPUType(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
	}{
		{"empty", "", ""},
		{"a100", "a100", "A100"},
		{"A100 uppercase", "A100", "A100"},
		{"h100", "h100", "H100"},
		{"v100", "v100", "V100"},
		{"t4", "t4", "T4"},
		{"l4", "l4", "L4"},
		{"l40s", "l40s", "L40S"},
		{"a100-80gb", "a100-80gb", "A100-80GB"},
		{"a100-80g", "a100-80g", "A100-80GB"},
		{"rtx4090", "rtx4090", "RTX4090"},
		{"unknown", "custom_gpu", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, NormalizeGPUType(tt.input))
		})
	}
}

func TestWalltimeToAutostop(t *testing.T) {
	tests := []struct {
		name     string
		walltime time.Duration
		want     *SkyAutostop
	}{
		{"zero duration", 0, nil},
		{"negative duration", -1 * time.Minute, nil},
		{"two hours", 2 * time.Hour, &SkyAutostop{IdleMinutes: 120, Down: true}},
		{"thirty seconds minimum 1", 30 * time.Second, &SkyAutostop{IdleMinutes: 1, Down: true}},
		{"ninety minutes", 90 * time.Minute, &SkyAutostop{IdleMinutes: 90, Down: true}},
		{"one day", 24 * time.Hour, &SkyAutostop{IdleMinutes: 1440, Down: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := walltimeToAutostop(tt.walltime)
			if tt.want == nil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.want.IdleMinutes, got.IdleMinutes)
			assert.Equal(t, tt.want.Down, got.Down)
		})
	}
}

func TestMapCpus(t *testing.T) {
	tests := []struct {
		name     string
		cpuCount int
		want     string
	}{
		{"zero CPUs", 0, ""},
		{"negative CPUs", -1, ""},
		{"four CPUs", 4, "4+"},
		{"one CPU", 1, "1+"},
		{"sixteen CPUs", 16, "16+"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mapCpus(tt.cpuCount))
		})
	}
}

func TestMapResources(t *testing.T) {
	t.Run("full JobSpec with all fields", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				NodeCount: 4,
				CpuCount:  8,
				GpuCount:  2,
				Memory:    "32G",
				Walltime:  2 * time.Hour,
			},
		}

		result := MapResources(spec)

		assert.Equal(t, "8+", result.Resources.Cpus)
		assert.Equal(t, "32GB", result.Resources.Memory)
		assert.Equal(t, "GPU:2", result.Resources.Accelerators)
		assert.Equal(t, 4, result.NumNodes)
		require.NotNil(t, result.Autostop)
		assert.Equal(t, 120, result.Autostop.IdleMinutes)
		assert.True(t, result.Autostop.Down)
		assert.Empty(t, result.Warnings)
	})

	t.Run("minimal JobSpec", func(t *testing.T) {
		spec := &ir.JobSpec{}

		result := MapResources(spec)

		assert.Equal(t, "", result.Resources.Cpus)
		assert.Equal(t, "", result.Resources.Memory)
		assert.Equal(t, "", result.Resources.Accelerators)
		assert.Equal(t, 0, result.NumNodes)
		assert.Nil(t, result.Autostop)
		assert.Empty(t, result.Warnings)
	})

	t.Run("JobSpec with constraints emits warning", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				CpuCount: 4,
			},
		}
		spec.Constraints = "gpu_mem>=16G"

		result := MapResources(spec)

		assert.Equal(t, "4+", result.Resources.Cpus)
		require.Len(t, result.Warnings, 1)
		assert.Equal(t, "constraints", result.Warnings[0].Field)
		assert.Contains(t, result.Warnings[0].Message, "cannot be mapped")
	})

	t.Run("JobSpec with extensions emits warning", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				CpuCount: 2,
			},
		}
		spec.Extensions = map[string]interface{}{
			"universe": "vanilla",
		}

		result := MapResources(spec)

		assert.Equal(t, "2+", result.Resources.Cpus)
		require.Len(t, result.Warnings, 1)
		assert.Equal(t, "extensions", result.Warnings[0].Field)
	})

	t.Run("single node not set in NumNodes", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				NodeCount: 1,
				CpuCount:  4,
			},
		}

		result := MapResources(spec)
		assert.Equal(t, 0, result.NumNodes)
	})

	t.Run("invalid memory produces warning", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				Memory: "4X",
			},
		}

		result := MapResources(spec)

		assert.Equal(t, "", result.Resources.Memory)
		require.Len(t, result.Warnings, 1)
		assert.Equal(t, "memory", result.Warnings[0].Field)
	})
}
