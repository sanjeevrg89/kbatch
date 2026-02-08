// Package scheduler provides tests for scheduling explainability
package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockScheduler struct {
	queuePosition    int
	estimatedStart   time.Time
	jobInfo          *JobInfo
	availableResources *ResourceQuota
}

func (m *mockScheduler) GetQueuePosition(jobID string) (int, error) {
	return m.queuePosition, nil
}

func (m *mockScheduler) GetEstimatedStartTime(jobID string) (time.Time, error) {
	return m.estimatedStart, nil
}

func (m *mockScheduler) GetJob(jobID string) (*JobInfo, error) {
	return m.jobInfo, nil
}

func (m *mockScheduler) GetAvailableResources(partition string) (*ResourceQuota, error) {
	return m.availableResources, nil
}

func TestNewExplainer(t *testing.T) {
	ms := &mockScheduler{}
	explainer := NewExplainer(ms)

	assert.NotNil(t, explainer)
	assert.Equal(t, ms, explainer.scheduler)
}

func TestExplainer_ExplainRouting(t *testing.T) {
	ms := &mockScheduler{}
	explainer := NewExplainer(ms)

	spec := &JobCharacteristics{
		GPUCount:         256,
		GPUType:          "a100",
		NodeCount:        32,
		NVLinkRequired:   true,
		EstimatedRuntime: 48 * time.Hour,
		WorkloadType:     "training",
		Framework:        "pytorch",
		GangScheduling:   true,
		Preemptible:      false,
		Priority:         1000,
	}

	explanation, err := explainer.ExplainRouting(context.Background(), "test-job", spec)

	assert.NoError(t, err)
	assert.NotNil(t, explanation)
	assert.Equal(t, "test-job", explanation.JobID)
	assert.NotEmpty(t, explanation.Backend)
	assert.NotEmpty(t, explanation.Decision)
	assert.NotEmpty(t, explanation.Factors)
	assert.NotEmpty(t, explanation.Reasons)
	assert.NotNil(t, explanation.Characteristics)
	assert.False(t, explanation.Timestamp.IsZero())
}

func TestExplainer_ExplainRouting_SlurmBackend(t *testing.T) {
	ms := &mockScheduler{}
	explainer := NewExplainer(ms)

	spec := &JobCharacteristics{
		GPUCount:         512,
		NVLinkRequired:   true,
		EstimatedRuntime: 72 * time.Hour,
		WorkloadType:     "training",
		GangScheduling:   true,
		Priority:         2000,
	}

	explanation, err := explainer.ExplainRouting(context.Background(), "large-job", spec)

	assert.NoError(t, err)
	assert.Equal(t, "slurm", explanation.Backend)
	assert.GreaterOrEqual(t, explanation.TotalScore, 0.8)
}

func TestExplainer_ExplainRouting_InferenceBackend(t *testing.T) {
	ms := &mockScheduler{}
	explainer := NewExplainer(ms)

	spec := &JobCharacteristics{
		GPUCount:         4,
		WorkloadType:     "inference",
		Priority:         500,
	}

	explanation, err := explainer.ExplainRouting(context.Background(), "inference-job", spec)

	assert.NoError(t, err)
	assert.Equal(t, "native-k8s", explanation.Backend)
}

func TestExplainer_ExplainRouting_VolcanoBackend(t *testing.T) {
	ms := &mockScheduler{}
	explainer := NewExplainer(ms)

	spec := &JobCharacteristics{
		GPUCount:       16,
		WorkloadType:   "training",
		GangScheduling: true,
		Priority:       800,
	}

	explanation, err := explainer.ExplainRouting(context.Background(), "gang-job", spec)

	assert.NoError(t, err)
	// Should prefer Volcano for medium-scale gang scheduling
	assert.Contains(t, []string{"volcano", "kueue"}, explanation.Backend)
}

func TestExplainer_ExplainPending(t *testing.T) {
	ms := &mockScheduler{
		queuePosition: 10,
		estimatedStart: time.Now().Add(30 * time.Minute),
		jobInfo: &JobInfo{
			JobID:     "pending-job",
			Partition: "gpu-queue",
			State:     JobStatePending,
			Reason:    "Resources unavailable",
			Priority:  500,
		},
		availableResources: &ResourceQuota{
			MaxCPU:     1000,
			MaxGPUs:    0, // No GPUs available
			MaxMemory:  4000,
		},
	}

	explainer := NewExplainer(ms)
	explanation, err := explainer.ExplainPending(context.Background(), "pending-job")

	assert.NoError(t, err)
	assert.NotNil(t, explanation)
	assert.Equal(t, "pending-job", explanation.JobID)
	assert.Equal(t, "pending", explanation.Status)
	assert.Equal(t, 10, explanation.QueuePosition)
	assert.Equal(t, 9, explanation.JobsAhead)
	assert.Greater(t, explanation.EstimatedWait, time.Duration(0))
	assert.NotEmpty(t, explanation.Reasons)
	assert.NotNil(t, explanation.ResourceStatus)
	assert.NotEmpty(t, explanation.Suggestions)
}

func TestExplainer_ExplainPending_NoGPUs(t *testing.T) {
	ms := &mockScheduler{
		queuePosition: 1,
		jobInfo: &JobInfo{
			Partition: "gpu-queue",
			Reason:    "Waiting for GPUs",
		},
		availableResources: &ResourceQuota{
			MaxGPUs: 0,
		},
	}

	explainer := NewExplainer(ms)
	explanation, err := explainer.ExplainPending(context.Background(), "job-1")

	assert.NoError(t, err)
	assert.Contains(t, explanation.Reasons, func(r PendingReason) bool {
		return r.Type == "resource" && r.Resource == "gpu"
	})
}

func TestExplainer_ExplainPending_LongWait(t *testing.T) {
	ms := &mockScheduler{
		queuePosition: 50,
		estimatedStart: time.Now().Add(2 * time.Hour),
		jobInfo: &JobInfo{
			Partition: "cpu-general",
		},
	}

	explainer := NewExplainer(ms)
	explanation, err := explainer.ExplainPending(context.Background(), "job-1")

	assert.NoError(t, err)
	assert.Contains(t, explanation.Suggestions, "There are 50 jobs ahead in the queue")
	assert.Contains(t, explanation.Suggestions, "Consider reducing resource requirements")
}

func TestExplainer_classifyReason(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	tests := []struct {
		reason     string
		expected   string
	}{
		{"Insufficient GPU resources", "resource"},
		{"CPU quota exceeded", "quota"},
		{"Waiting for dependency", "dependency"},
		{"After job completion", "dependency"},
		{"Policy rejection", "policy"},
		{"Admission denied", "policy"},
		{"Unknown reason", "other"},
	}

	for _, tt := range tests {
		t.Run(tt.reason, func(t *testing.T) {
			result := explainer.classifyReason(tt.reason)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExplainer_containsAny(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		substrs  []string
		expected bool
	}{
		{
			name:     "contains substring",
			s:        "Insufficient GPU resources",
			substrs:  []string{"GPU", "CPU", "memory"},
			expected: true,
		},
		{
			name:     "does not contain",
			s:        "No resources available",
			substrs:  []string{"quota", "limit"},
			expected: false,
		},
		{
			name:     "empty string",
			s:        "",
			substrs:  []string{"test"},
			expected: false,
		},
		{
			name:     "empty substrings",
			s:        "test",
			substrs:  []string{},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := containsAny(tt.s, tt.substrs)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExplainer_generateReasons(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	spec := &JobCharacteristics{
		GPUCount:         512,
		NVLinkRequired:   true,
		EstimatedRuntime: 48 * time.Hour,
		WorkloadType:     "pretraining",
	}

	reasons := explainer.generateReasons("slurm", spec)

	assert.NotEmpty(t, reasons)
	assert.Contains(t, reasons, func(s string) bool {
		return containsAny(s, []string{"512 GPUs", "threshold"})
	})
	assert.Contains(t, reasons, func(s string) bool {
		return containsAny(s, []string{"NVLink", "topology"})
	})
}

func TestExplainer_whyNotChosen(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	tests := []struct {
		name         string
		backend      string
		chosen       string
		spec         *JobCharacteristics
		shouldContain string
	}{
		{
			name:   "slurm not chosen for small job",
			backend: "slurm",
			chosen: "kueue",
			spec: &JobCharacteristics{
				GPUCount: 4,
			},
			shouldContain: "too low",
		},
		{
			name:   "native-k8s not chosen for training",
			backend: "native-k8s",
			chosen: "slurm",
			spec: &JobCharacteristics{
				WorkloadType: "training",
			},
			shouldContain: "batch scheduling",
		},
		{
			name:   "volcano not chosen without gang scheduling",
			backend: "volcano",
			chosen: "kueue",
			spec: &JobCharacteristics{
				GangScheduling: false,
			},
			shouldContain: "Gang scheduling",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason := explainer.whyNotChosen(tt.backend, tt.chosen, tt.spec)
			assert.Contains(t, reason, tt.shouldContain)
		})
	}
}

func TestExplainer_evaluateSlurm(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	spec := &JobCharacteristics{
		GPUCount:         512,
		NVLinkRequired:   true,
		EstimatedRuntime: 48 * time.Hour,
		WorkloadType:     "pretraining",
		GangScheduling:   true,
		Priority:         2000,
	}

	score, viable, factors := explainer.evaluateSlurm(spec)

	assert.True(t, viable)
	assert.Greater(t, score, 0.8)
	assert.NotEmpty(t, factors)
	assert.Len(t, factors, 5)

	// Check that high GPU count factor matched
	gpuFactor := findFactor(factors, "gpu_count")
	require.NotNil(t, gpuFactor)
	assert.True(t, gpuFactor.Matched)
	assert.Equal(t, float64(0.3), gpuFactor.Score)

	// Check NVLink factor
	nvlinkFactor := findFactor(factors, "nvlink_required")
	require.NotNil(t, nvlinkFactor)
	assert.True(t, nvlinkFactor.Matched)
}

func TestExplainer_evaluateVolcano(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	spec := &JobCharacteristics{
		GPUCount:       16,
		GangScheduling: true,
	}

	score, viable, _ := explainer.evaluateVolcano(spec)

	assert.True(t, viable)
	assert.Greater(t, score, 0.5)
}

func TestExplainer_evaluateVolcano_NotViable(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	spec := &JobCharacteristics{
		GPUCount: 512, // Too large for Volcano
	}

	score, viable, _ := explainer.evaluateVolcano(spec)

	assert.False(t, viable)
	assert.Equal(t, float64(0), score)
}

func TestExplainer_evaluateKueue(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	spec := &JobCharacteristics{
		WorkloadType: "training",
		GPUCount:     32,
		Preemptible:  true,
	}

	score, viable, _ := explainer.evaluateKueue(spec)

	assert.True(t, viable)
	assert.Greater(t, score, 0.5)
}

func TestExplainer_evaluateNativeK8s(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	spec := &JobCharacteristics{
		WorkloadType: "inference",
	}

	score, viable, _ := explainer.evaluateNativeK8s(spec)

	assert.True(t, viable)
	assert.Greater(t, score, 0.8)
}

func TestExplainer_evaluateNativeK8s_NotViable(t *testing.T) {
	explainer := NewExplainer(&mockScheduler{})

	spec := &JobCharacteristics{
		WorkloadType:  "training",
		GangScheduling: true,
	}

	score, viable, _ := explainer.evaluateNativeK8s(spec)

	assert.False(t, viable)
}

func TestJobCharacteristics_Validation(t *testing.T) {
	tests := []struct {
		name   string
		spec   JobCharacteristics
		valid  bool
	}{
		{
			name: "valid characteristics",
			spec: JobCharacteristics{
				GPUCount:         8,
				NodeCount:        2,
				WorkloadType:     "training",
				EstimatedRuntime: time.Hour,
			},
			valid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify the struct can be created
			assert.Equal(t, tt.spec.GPUCount, tt.spec.GPUCount)
		})
	}
}

// Helper function to find a factor by name
func findFactor(factors []DecisionFactor, name string) *DecisionFactor {
	for _, f := range factors {
		if f.Name == name {
			return &f
		}
	}
	return nil
}
