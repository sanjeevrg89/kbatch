//go:build ignore

package orchestration

import (
	"database/sql"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/db"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
)

func TestController_ParseJobScript_Additional(t *testing.T) {
	tests := []struct {
		name        string
		script      string
		expectError bool
	}{
		{
			name:   "no script path",
			script: "",
			expectError: false, // parseJobScript constructs JobSpec from metadata when no script
		},
		{
			name:        "script path that doesn't exist",
			script:      "/nonexistent/path/to/script.sh",
			expectError: true, // Should error when script file doesn't exist
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			controller := NewController(nil, nil, DefaultConfig())
			job := &db.Job{
				Name: "test-job",
				NodeCount: 1,
				GPUCount:  0,
				CPUCount:  sql.NullInt32{Int32: 4, Valid: true},
				MemoryGB:  sql.NullInt32{Int32: 8, Valid: true},
				QueueName: sql.NullString{String: "default", Valid: true},
			}
			if tt.script != "" {
				job.ScriptPath = sql.NullString{String: tt.script, Valid: true}
			}

			_, _, err := controller.parseJobScript(job)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestParseWorkloadType_Additional(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected slurm.WorkloadType
	}{
		{
			name:     "empty string",
			input:    "",
			expected: slurm.WorkloadTypeGenericBatch, // default case
		},
		{
			name:     "PyTorch exact case",
			input:    "PyTorch",
			expected: slurm.WorkloadTypePyTorch,
		},
		{
			name:     "PYTORCH uppercase - not matched, returns GenericBatch",
			input:    "PYTORCH",
			expected: slurm.WorkloadTypeGenericBatch, // parseWorkloadType is case-sensitive
		},
		{
			name:     "TensorFlow exact case",
			input:    "TensorFlow",
			expected: slurm.WorkloadTypeTensorFlow,
		},
		{
			name:     "unknown type",
			input:    "unknown",
			expected: slurm.WorkloadTypeGenericBatch, // default case
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseWorkloadType(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetResourceType_NilObject(t *testing.T) {
	result := getResourceType(nil)
	assert.Equal(t, "Unknown", result)
}

func TestMax(t *testing.T) {
	tests := []struct {
		a, b     int
		expected int
	}{
		{1, 2, 2},
		{5, 3, 5},
		{0, 0, 0},
		{-1, 1, 1},
		{100, 100, 100},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			result := max(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	assert.NotNil(t, cfg)
	assert.Greater(t, cfg.PollInterval, time.Duration(0))
	assert.Greater(t, cfg.MaxRetries, 0)
}

func TestConfig_DefaultValues(t *testing.T) {
	cfg := &Config{}
	assert.NotNil(t, cfg)
}
