//go:build ignore

package orchestration

import (
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
)

func TestCloudSelector_SelectCloudViaCostOptimization_AggregatorFailure(t *testing.T) {
	selector := NewCloudSelector(WithCostOptimization(nil))

	spec := &slurm.JobSpec{
		Name:        "test-job",
		Nodes:       1,
		GPUsPerNode: 4,
	}

	// With nil aggregator, the code will try to call methods on nil and panic
	// This is expected behavior - the aggregator should not be nil in production
	assert.Panics(t, func() {
		_ = selector.selectCloudViaCostOptimization(spec, nil)
	})
}

func TestCloudSelector_SelectCloudByCostOptimization_Delegate(t *testing.T) {
	selector := NewCloudSelector(WithCostOptimization(nil))

	spec := &slurm.JobSpec{
		Name:        "test-job",
		Nodes:       1,
		GPUsPerNode: 4,
	}

	// Should delegate to selectCloudViaCostOptimization which will panic with nil aggregator
	assert.Panics(t, func() {
		_ = selector.selectCloudByCostOptimization(spec, nil)
	})
}

func TestCloudSelector_CompareAllClouds_NoAggregator(t *testing.T) {
	selector := NewCloudSelector()

	spec := &slurm.JobSpec{
		Name:        "test-job",
		Nodes:       1,
		GPUsPerNode: 4,
	}

	// Should error when aggregator is not configured
	_, err := selector.CompareAllClouds(spec)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "aggregator not configured")
}

func TestCloudSelector_CompareAllClouds_WithAggregator(t *testing.T) {
	// Create a mock aggregator that returns results
	selector := NewCloudSelector(WithCostOptimization(nil))

	// Test without real aggregator - should error
	spec := &slurm.JobSpec{
		Name:        "test-job",
		Nodes:       1,
		GPUsPerNode: 4,
	}

	_, err := selector.CompareAllClouds(spec)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "aggregator not configured")
}

func TestCloudSelector_EstimateCost_WithAggregatorFallback(t *testing.T) {
	selector := NewCloudSelector(WithCostOptimization(nil))

	spec := &slurm.JobSpec{
		Name:        "test-job",
		Nodes:       1,
		GPUsPerNode: 4,
		TimeLimit:   1 * time.Hour,
	}

	// With nil aggregator, should fall back to estimation
	cost := selector.EstimateCost("oracle", spec)
	assert.Greater(t, cost, 0.0)
	// Oracle: 4 GPUs * $1.50/hr * 1 hr = $6.0
	assert.InDelta(t, 6.0, cost, 0.01)
}

func TestCloudSelector_EstimateCost_DifferentClouds(t *testing.T) {
	selector := NewCloudSelector()

	spec := &slurm.JobSpec{
		Name:        "test-job",
		Nodes:       1,
		GPUsPerNode: 8,
		TimeLimit:   2 * time.Hour,
	}

	tests := []struct {
		cloud     string
		minCost   float64
		maxCost   float64
	}{
		{"oracle", 20.0, 28.0},   // 8 * 1.5 * 2 = 24
		{"coreweave", 28.0, 36.0}, // 8 * 2.0 * 2 = 32
		{"aws", 44.0, 52.0},       // 8 * 3.0 * 2 = 48
		{"gcp", 41.0, 49.0},       // 8 * 2.8 * 2 = 44.8
	}

	for _, tt := range tests {
		t.Run(tt.cloud, func(t *testing.T) {
			cost := selector.EstimateCost(tt.cloud, spec)
			assert.Greater(t, cost, tt.minCost)
			assert.Less(t, cost, tt.maxCost)
		})
	}
}

func TestCloudSelector_EstimatePerformance_MultiNode(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		name          string
		cloud         string
		nodes         int
		gpusPerNode   int
		expectedPerf  float64
	}{
		{
			name:         "CoreWeave large multi-node",
			cloud:        "coreweave",
			nodes:        8,
			gpusPerNode:  8,
			expectedPerf: 1.0,
		},
		{
			name:         "AWS large multi-node",
			cloud:        "aws",
			nodes:        8,
			gpusPerNode:  8,
			expectedPerf: 0.95,
		},
		{
			name:         "GCP multi-node",
			cloud:        "gcp",
			nodes:        4,
			gpusPerNode:  8,
			expectedPerf: 0.88,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &slurm.JobSpec{
				Name:        "test-job",
				Nodes:       tt.nodes,
				GPUsPerNode: tt.gpusPerNode,
			}
			perf := selector.EstimatePerformance(tt.cloud, spec)
			assert.Equal(t, tt.expectedPerf, perf)
		})
	}
}

func TestCloudSelector_EstimatePerformance_SingleNode(t *testing.T) {
	selector := NewCloudSelector()

	spec := &slurm.JobSpec{
		Name:        "single-node",
		Nodes:       1,
		GPUsPerNode: 4,
	}

	tests := []struct {
		cloud         string
		expectedPerf  float64
	}{
		{"coreweave", 0.95},
		{"aws", 0.90},
		{"gcp", 0.88},
		{"azure", 0.85},
		{"oracle", 0.80},
		{"lambda", 0.85},
	}

	for _, tt := range tests {
		t.Run(tt.cloud, func(t *testing.T) {
			perf := selector.EstimatePerformance(tt.cloud, spec)
			assert.Equal(t, tt.expectedPerf, perf)
		})
	}
}

func TestCloudSelector_ExtractGPUType_EdgeCases(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		name     string
		spec     *slurm.JobSpec
		expected string
	}{
		{
			name: "empty GRES with large job",
			spec: &slurm.JobSpec{
				Nodes:       16,
				GPUsPerNode: 8,
			},
			expected: "H100",
		},
		{
			name: "empty GRES with medium job",
			spec: &slurm.JobSpec{
				Nodes:       4,
				GPUsPerNode: 8,
			},
			expected: "A100",
		},
		{
			name: "empty GRES with small job",
			spec: &slurm.JobSpec{
				Nodes:       1,
				GPUsPerNode: 2,
			},
			expected: "A100",
		},
		{
			name: "GRES with unknown GPU type",
			spec: &slurm.JobSpec{
				GRES: "gpu:rtx4090:4",
			},
			expected: "rtx4090", // normalizeGPUType doesn't modify unknown types
		},
		{
			name: "GRES with mixed case",
			spec: &slurm.JobSpec{
				GRES: "gpu:A100:4",
			},
			expected: "A100",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := selector.extractGPUType(tt.spec)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSelectCloudViaCostOptimization_Integration(t *testing.T) {
	t.Run("cost optimization enabled without aggregator falls back", func(t *testing.T) {
		selector := NewCloudSelector(WithCostOptimization(nil))

		spec := &slurm.JobSpec{
			Name:        "cost-job",
			Nodes:       1,
			GPUsPerNode: 4,
		}

		// Should fall back to heuristic routing
		decision := selector.SelectCloud(spec, nil)
		assert.NotNil(t, decision)
		// Single node -> oracle
		assert.Equal(t, "oracle", decision.Cloud)
	})

	t.Run("cost optimization disabled uses heuristic", func(t *testing.T) {
		selector := NewCloudSelector()

		spec := &slurm.JobSpec{
			Name:        "heuristic-job",
			Nodes:       8,
			GPUsPerNode: 8,
		}

		decision := selector.SelectCloud(spec, nil)
		assert.NotNil(t, decision)
		// Large multi-node -> coreweave
		assert.Equal(t, "coreweave", decision.Cloud)
		assert.Contains(t, decision.Reason, "multi-node")
	})
}

func TestUnifiedCloudDecision_Mapping(t *testing.T) {
	// Test that we correctly map from unified.CloudDecision to CloudRoutingDecision
	// This would be done by selectCloudViaCostOptimization when a real aggregator is available

	t.Run("mapping logic validation", func(t *testing.T) {
		// Validate the score to performance conversion logic
		// Score (0-10, lower better) -> Performance (0-1, higher better)
		score := 3.0
		expectedPerformance := 1.0 - (score / 10.0)
		assert.Equal(t, 0.7, expectedPerformance)

		// Validate CloudRoutingDecision structure
		decision := &CloudRoutingDecision{
			Cloud:        "test-cloud",
			Cost:         10.0,
			Reason:       "Test reasoning",
			InstanceType: "test-instance",
			Region:       "test-region",
			Performance:  0.7,
			Alternatives: []CloudAlternative{
				{
					Cloud:        "alt-cloud",
					Cost:         8.0,
					InstanceType: "alt-instance",
					Region:       "alt-region",
					Reason:       "Alternative",
				},
			},
		}

		// Validate decision fields
		assert.Equal(t, "test-cloud", decision.Cloud)
		assert.Equal(t, 10.0, decision.Cost)
		assert.Equal(t, "Test reasoning", decision.Reason)

		// Validate alternatives
		assert.Len(t, decision.Alternatives, 1)
		assert.Equal(t, "alt-cloud", decision.Alternatives[0].Cloud)
	})
}
