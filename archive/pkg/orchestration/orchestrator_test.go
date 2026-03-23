//go:build ignore

package orchestration

import (
	"context"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler/meta"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
)

func TestDefaultOrchestratorConfig(t *testing.T) {
	config := DefaultOrchestratorConfig()

	assert.NotNil(t, config)
	assert.True(t, config.EnableMultiKueue)
	assert.True(t, config.EnableTopologyAware)
	assert.True(t, config.EnableElasticTraining)
	assert.True(t, config.EnableGPUSharing)
	assert.True(t, config.EnableInferenceOpt)
	assert.True(t, config.EnableMultiAccelerator)
	assert.True(t, config.EnableVolcano)
	assert.Equal(t, "aws", config.DefaultCloud)
	assert.Equal(t, []string{"aws", "gcp", "azure", "coreweave", "lambda"}, config.AllowedClouds)
	assert.True(t, config.SpotInstancesEnabled)
	assert.Equal(t, "default", config.Namespace)
}

func TestNewOrchestrator(t *testing.T) {
	tests := []struct {
		name        string
		config      *OrchestratorConfig
		expectError bool
	}{
		{
			name:        "nil config uses defaults",
			config:      nil,
			expectError: false,
		},
		{
			name: "custom config",
			config: &OrchestratorConfig{
				EnableMultiKueue:       false,
				EnableTopologyAware:    false,
				EnableElasticTraining:  false,
				EnableGPUSharing:       false,
				EnableInferenceOpt:     false,
				EnableMultiAccelerator: false,
				EnableVolcano:          false,
				DefaultCloud:           "gcp",
				Namespace:              "test-ns",
			},
			expectError: false,
		},
		{
			name: "minimal config",
			config: &OrchestratorConfig{
				Namespace: "test",
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orch, err := NewOrchestrator(tt.config)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, orch)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, orch)
				assert.True(t, orch.initialized)
				assert.NotNil(t, orch.metaScheduler)

				// Verify config defaults were applied if nil
				if tt.config == nil {
					assert.Equal(t, "default", orch.config.Namespace)
				} else {
					assert.Equal(t, tt.config.Namespace, orch.config.Namespace)
				}
			}
		})
	}
}

func TestOrchestrator_RegisterVolcanoBackend(t *testing.T) {
	orch, err := NewOrchestrator(nil)
	assert.NoError(t, err)
	assert.NotNil(t, orch)

	ctx := context.Background()

	// Test with nil client (should still work)
	err = orch.RegisterVolcanoBackend(ctx, nil)
	assert.NoError(t, err)

	// Verify meta-scheduler is set up
	assert.NotNil(t, orch.metaScheduler)
}

func TestOrchestrator_InitializeVolcano(t *testing.T) {
	orch, err := NewOrchestrator(nil)
	assert.NoError(t, err)

	ctx := context.Background()

	tests := []struct {
		name        string
		namespace   string
		expectError bool
	}{
		{
			name:        "default namespace",
			namespace:   "",
			expectError: false,
		},
		{
			name:        "custom namespace",
			namespace:   "test-namespace",
			expectError: false,
		},
		{
			name:        "kube-system namespace",
			namespace:   "kube-system",
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := orch.InitializeVolcano(ctx, tt.namespace)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestOrchestrator_GetMetaScheduler(t *testing.T) {
	orch, err := NewOrchestrator(nil)
	assert.NoError(t, err)

	metaSched := orch.GetMetaScheduler()
	assert.NotNil(t, metaSched)
	assert.Same(t, orch.metaScheduler, metaSched)
}

func TestOrchestrator_Orchestrate(t *testing.T) {
	orch, err := NewOrchestrator(nil)
	assert.NoError(t, err)

	ctx := context.Background()

	tests := []struct {
		name          string
		spec          *slurm.JobSpec
		workloadType  slurm.WorkloadType
		expectError   bool
		verifyFunc    func(*testing.T, *OrchestrationDecision)
	}{
		{
			name: "PyTorch training job",
			spec: &slurm.JobSpec{
				Name:        "pytorch-train",
				Nodes:       2,
				GPUsPerNode: 8,
				CPUsPerTask: 16,
				Memory:      "128G",
				GRES:        "gpu:a100:8",
				Partition:   "gpu",
			},
			workloadType: slurm.WorkloadTypePyTorch,
			expectError:  false,
			verifyFunc: func(t *testing.T, d *OrchestrationDecision) {
				assert.Equal(t, slurm.WorkloadTypePyTorch.String(), d.WorkloadType)
				assert.NotEmpty(t, d.Backend)
				assert.NotEmpty(t, d.Accelerator)
				assert.Equal(t, 16, d.AcceleratorCount)
				assert.NotNil(t, d.Annotations)
				assert.NotNil(t, d.Labels)
			},
		},
		{
			name: "vLLM inference job",
			spec: &slurm.JobSpec{
				Name:        "vllm-inference",
				Nodes:       1,
				GPUsPerNode: 2,
				CPUsPerTask: 8,
				Memory:      "64G",
			},
			workloadType: slurm.WorkloadTypevLLM,
			expectError:  false,
			verifyFunc: func(t *testing.T, d *OrchestrationDecision) {
				assert.Equal(t, slurm.WorkloadTypevLLM.String(), d.WorkloadType)
				assert.Equal(t, meta.ClassRealtimeInference, d.WorkloadClass)
				assert.NotNil(t, d.InferenceConfig)
				assert.True(t, d.InferenceConfig.EnableKVCache)
			},
		},
		{
			name: "large scale training",
			spec: &slurm.JobSpec{
				Name:        "large-train",
				Nodes:       8,
				GPUsPerNode: 8,
				CPUsPerTask: 32,
				Memory:      "512G",
				GRES:        "gpu:h100:8",
			},
			workloadType: slurm.WorkloadTypePyTorch,
			expectError:  false,
			verifyFunc: func(t *testing.T, d *OrchestrationDecision) {
				assert.Equal(t, 64, d.AcceleratorCount)
				assert.Equal(t, meta.ClassLargeTraining, d.WorkloadClass)
			},
		},
		{
			name: "TensorFlow job",
			spec: &slurm.JobSpec{
				Name:        "tf-train",
				Nodes:       1,
				GPUsPerNode: 4,
				CPUsPerTask: 12,
				Memory:      "32G",
			},
			workloadType: slurm.WorkloadTypeTensorFlow,
			expectError:  false,
			verifyFunc: func(t *testing.T, d *OrchestrationDecision) {
				assert.Equal(t, slurm.WorkloadTypeTensorFlow.String(), d.WorkloadType)
			},
		},
		{
			name: "generic batch job",
			spec: &slurm.JobSpec{
				Name:        "batch-job",
				Nodes:       1,
				GPUsPerNode: 1,
				CPUsPerTask: 4,
				Memory:      "16G",
			},
			workloadType: slurm.WorkloadTypeGenericBatch,
			expectError:  false,
			verifyFunc: func(t *testing.T, d *OrchestrationDecision) {
				assert.Equal(t, meta.ClassGenericBatch, d.WorkloadClass)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision, err := orch.Orchestrate(ctx, tt.spec, tt.workloadType)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, decision)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, decision)
				assert.NotNil(t, decision.Annotations)
				assert.NotNil(t, decision.Labels)

				if tt.verifyFunc != nil {
					tt.verifyFunc(t, decision)
				}
			}
		})
	}
}

func TestOrchestrator_ApplyToResource(t *testing.T) {
	orch, err := NewOrchestrator(nil)
	assert.NoError(t, err)

	decision := &OrchestrationDecision{
		Annotations: map[string]string{
			"test-annotation": "value",
		},
		Labels: map[string]string{
			"test-label": "value",
		},
	}

	tests := []struct {
		name     string
		resource map[string]interface{}
		verify   func(*testing.T, map[string]interface{})
	}{
		{
			name: "resource without metadata",
			resource: map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "Pod",
			},
			verify: func(t *testing.T, r map[string]interface{}) {
				metadata, ok := r["metadata"].(map[string]interface{})
				assert.True(t, ok)
				assert.NotNil(t, metadata)

				annotations, ok := metadata["annotations"].(map[string]interface{})
				assert.True(t, ok)
				assert.Equal(t, "value", annotations["test-annotation"])

				labels, ok := metadata["labels"].(map[string]interface{})
				assert.True(t, ok)
				assert.Equal(t, "value", labels["test-label"])
			},
		},
		{
			name: "resource with existing metadata",
			resource: map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "Pod",
				"metadata": map[string]interface{}{
					"name": "test",
					"annotations": map[string]interface{}{
						"existing": "annotation",
					},
					"labels": map[string]interface{}{
						"existing": "label",
					},
				},
			},
			verify: func(t *testing.T, r map[string]interface{}) {
				metadata := r["metadata"].(map[string]interface{})
				annotations := metadata["annotations"].(map[string]interface{})
				labels := metadata["labels"].(map[string]interface{})

				// Existing annotations should be preserved
				assert.Equal(t, "annotation", annotations["existing"])
				assert.Equal(t, "value", annotations["test-annotation"])

				// Existing labels should be preserved
				assert.Equal(t, "label", labels["existing"])
				assert.Equal(t, "value", labels["test-label"])
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := orch.ApplyToResource(tt.resource, decision)
			assert.NoError(t, err)
			tt.verify(t, tt.resource)
		})
	}
}

func TestInferenceWorkload(t *testing.T) {
	tests := []struct {
		workloadType slurm.WorkloadType
		expected     bool
	}{
		{slurm.WorkloadTypevLLM, true},
		{slurm.WorkloadTypeKServe, true},
		{slurm.WorkloadTypeTriton, true},
		{slurm.WorkloadTypeRayServe, true},
		{slurm.WorkloadTypePyTorch, false},
		{slurm.WorkloadTypeTensorFlow, false},
		{slurm.WorkloadTypeGenericBatch, false},
		{slurm.WorkloadTypeMPI, false},
	}

	for _, tt := range tests {
		t.Run(tt.workloadType.String(), func(t *testing.T) {
			result := isInferenceWorkload(tt.workloadType)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEstimateGPUMemory(t *testing.T) {
	tests := []struct {
		name     string
		spec     *slurm.JobSpec
		expected int
	}{
		{
			name: "empty memory",
			spec: &slurm.JobSpec{
				Memory: "",
			},
			expected: 16,
		},
		{
			name: "memory in GB",
			spec: &slurm.JobSpec{
				Memory: "64G",
			},
			expected: 64,
		},
		{
			name: "memory in GB explicit",
			spec: &slurm.JobSpec{
				Memory: "32GB",
			},
			expected: 32,
		},
		{
			name: "memory in TB",
			spec: &slurm.JobSpec{
				Memory: "1T",
			},
			expected: 1024,
		},
		{
			name: "memory in TB explicit",
			spec: &slurm.JobSpec{
				Memory: "2TB",
			},
			expected: 2048,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := estimateGPUMemory(tt.spec)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseMemoryBytes(t *testing.T) {
	tests := []struct {
		input    string
		expected int64
	}{
		{"", 0},
		{"1G", 1024 * 1024 * 1024},
		{"1GB", 1024 * 1024 * 1024},
		{"1Gi", 1024 * 1024 * 1024},
		{"512M", 512 * 1024 * 1024},
		{"512MB", 512 * 1024 * 1024},
		{"1T", 1024 * 1024 * 1024 * 1024},
		{"1TB", 1024 * 1024 * 1024 * 1024},
		{"2048", 2048},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseMemoryBytes(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMaxInt(t *testing.T) {
	tests := []struct {
		a, b     int
		expected int
	}{
		{1, 2, 2},
		{5, 3, 5},
		{-1, -2, -1},
		{0, 0, 0},
		{100, 100, 100},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			result := maxInt(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestOrchestrationDecision_PrintSummary(t *testing.T) {
	decision := &OrchestrationDecision{
		WorkloadType:        slurm.WorkloadTypePyTorch.String(),
		WorkloadClass:       meta.ClassMediumTraining,
		Backend:             meta.BackendVolcano,
		BackendReason:       "Gang scheduling required",
		Accelerator:         cloud.AccelNVIDIA_A100,
		AcceleratorCount:    8,
		AcceleratorReason:   "A100 for medium-scale training",
		K8sResourceName:     "nvidia.com/gpu",
		TopologyScore:       0.95,
		PlacementHints:      []string{"Prefer same-rack placement"},
		TopologyReason:      "Multi-GPU training benefits from topology awareness",
		ElasticEnabled:      true,
		ElasticMinWorkers:   2,
		ElasticMaxWorkers:   16,
		ElasticReason:       "PyTorch elastic training enabled",
		EstimatedCostPerHour: 16.0,
		RecommendedCloud:     "aws",
		Annotations: map[string]string{
			"test": "value",
		},
		Labels: map[string]string{
			"test": "value",
		},
	}

	// Just verify it doesn't panic
	assert.NotPanics(t, func() {
		decision.PrintSummary()
	})
}
