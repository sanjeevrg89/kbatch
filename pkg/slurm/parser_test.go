package slurm

import (
	"testing"
	"time"
)

func TestParseSbatch(t *testing.T) {
	result, err := ParseSbatch("../../test/fixtures/pytorch_train.sh")
	if err != nil {
		t.Fatalf("Failed to parse script: %v", err)
	}

	spec := result.Spec

	// Test basic parsing
	tests := []struct {
		name     string
		got      interface{}
		expected interface{}
	}{
		{"JobName", spec.JobName, "pytorch-training"},
		{"Nodes", spec.Nodes, 4},
		{"GPUsPerNode", spec.GPUsPerNode, 8},
		{"Partition", spec.Partition, "gpu-queue"},
		{"Account", spec.Account, "QUANT_DESK"},
		{"CPUsPerTask", spec.CPUsPerTask, 16},
		{"Memory", spec.Memory, "256G"},
		{"Output", spec.Output, "logs/train_%j.out"},
		{"Error", spec.Error, "logs/train_%j.err"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.expected {
				t.Errorf("Expected %s to be %v, got %v", tt.name, tt.expected, tt.got)
			}
		})
	}

	// Test time parsing
	expectedDuration := 2*time.Hour + 30*time.Minute
	if spec.TimeLimit != expectedDuration {
		t.Errorf("Expected TimeLimit to be %v, got %v", expectedDuration, spec.TimeLimit)
	}

	// Test workload detection
	if result.WorkloadType != WorkloadTypePyTorch {
		t.Errorf("Expected workload type PyTorch, got %s", result.WorkloadType)
	}

	// Test script extraction
	if spec.Script == "" {
		t.Error("Expected script content, got empty string")
	}
	if len(spec.Script) < 100 {
		t.Errorf("Expected script to be substantial, got %d chars", len(spec.Script))
	}
}

func TestParseTimeLimit(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Duration
	}{
		{"30", 30 * time.Minute},                                    // 30 minutes
		{"45:00", 45 * time.Minute},                                 // 45:00 = 45 minutes
		{"01:30:00", 1*time.Hour + 30*time.Minute},                 // 1h 30m
		{"2-12:00:00", 2*24*time.Hour + 12*time.Hour},              // 2 days 12 hours
		{"10-00:00:00", 10 * 24 * time.Hour},                       // 10 days
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseTimeLimit(tt.input)
			if got != tt.expected {
				t.Errorf("parseTimeLimit(%s) = %v, expected %v", tt.input, got, tt.expected)
			}
		})
	}
}
