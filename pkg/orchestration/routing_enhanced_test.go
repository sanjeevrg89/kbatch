package orchestration

import (
	"database/sql"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/db"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
)

func TestWithCostOptimization(t *testing.T) {
	selector := NewCloudSelector()
	assert.False(t, selector.costOptimizationMode)
	assert.Nil(t, selector.aggregator)

	// This option requires an aggregator, which we'll mock
	// For now, just verify the option function can be called
	opt := WithCostOptimization(nil)
	assert.NotNil(t, opt)

	opt(selector)
	assert.True(t, selector.costOptimizationMode)
}

func TestWithComplianceMode(t *testing.T) {
	selector := NewCloudSelector()

	// Enable compliance mode
	selector = NewCloudSelector(WithComplianceMode(true))
	assert.True(t, selector.complianceEnabled)

	// Disable compliance mode
	selector = NewCloudSelector(WithComplianceMode(false))
	assert.False(t, selector.complianceEnabled)
}

func TestNewCloudSelector(t *testing.T) {
	tests := []struct {
		name         string
		opts         []CloudSelectorOption
		verifyFunc   func(*testing.T, *CloudSelector)
	}{
		{
			name: "default configuration",
			opts: nil,
			verifyFunc: func(t *testing.T, s *CloudSelector) {
				assert.Equal(t, 4, s.multiNodeThreshold)
				assert.Equal(t, 8, s.multiGPUThreshold)
				assert.True(t, s.complianceEnabled)
				assert.False(t, s.costOptimizationMode)
			},
		},
		{
			name: "with options",
			opts: []CloudSelectorOption{
				WithComplianceMode(false),
			},
			verifyFunc: func(t *testing.T, s *CloudSelector) {
				assert.False(t, s.complianceEnabled)
			},
		},
		{
			name: "multiple options",
			opts: []CloudSelectorOption{
				WithComplianceMode(true),
				WithCostOptimization(nil),
			},
			verifyFunc: func(t *testing.T, s *CloudSelector) {
				assert.True(t, s.complianceEnabled)
				assert.True(t, s.costOptimizationMode)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selector := NewCloudSelector(tt.opts...)
			assert.NotNil(t, selector)
			if tt.verifyFunc != nil {
				tt.verifyFunc(t, selector)
			}
		})
	}
}

func TestCloudSelector_SelectCloud(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		name        string
		parsed      *slurm.JobSpec
		job         *db.Job
		verifyFunc  func(*testing.T, *CloudRoutingDecision)
	}{
		{
			name: "large multi-node workload",
			parsed: &slurm.JobSpec{
				Name:        "large-job",
				Nodes:       8,
				GPUsPerNode: 8,
			},
			job: &db.Job{},
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "coreweave", d.Cloud)
				assert.Contains(t, d.Reason, "multi-node")
				assert.Equal(t, 1.0, d.Performance)
			},
		},
		{
			name: "single-node workload",
			parsed: &slurm.JobSpec{
				Name:        "single-node",
				Nodes:       1,
				GPUsPerNode: 4,
			},
			job: &db.Job{},
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "oracle", d.Cloud)
				assert.Contains(t, d.Reason, "cost")
			},
		},
		{
			name: "multi-node but below threshold",
			parsed: &slurm.JobSpec{
				Name:        "medium-job",
				Nodes:       2,
				GPUsPerNode: 4,
			},
			job: &db.Job{},
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "coreweave", d.Cloud)
				assert.Contains(t, d.Reason, "performance")
			},
		},
		{
			name: "nil parsed spec - default",
			parsed: nil,
			job:    &db.Job{},
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "coreweave", d.Cloud)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision := selector.SelectCloud(tt.parsed, tt.job)
			assert.NotNil(t, decision)
			if tt.verifyFunc != nil {
				tt.verifyFunc(t, decision)
			}
		})
	}
}

func TestSplitGRES(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"gpu:a100:4", []string{"gpu", "a100", "4"}},
		{"gpu:h100:8", []string{"gpu", "h100", "8"}},
		{"gpu:l4:1", []string{"gpu", "l4", "1"}},
		{"single", []string{"single"}},
		{"a:b:c:d", []string{"a", "b", "c", "d"}},
		{"", nil}, // splitGRES returns nil for empty string
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := splitGRES(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestNormalizeGPUType(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"a100", "A100"},
		{"A100", "A100"},
		{"nvidia-a100", "A100"},
		{"h100", "H100"},
		{"H100", "H100"},
		{"nvidia-h100", "H100"},
		{"v100", "V100"},
		{"V100", "V100"},
		{"nvidia-v100", "V100"},
		{"l4", "L4"},
		{"L4", "L4"},
		{"nvidia-l4", "L4"},
		{"l40s", "L40S"},
		{"L40S", "L40S"},
		{"nvidia-l40s", "L40S"},
		{"unknown", "unknown"},
		{"rtx3090", "rtx3090"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := normalizeGPUType(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCloudSelector_ParseMemoryGB(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		input    string
		expected int
	}{
		{"64G", 64},
		{"64GB", 64},
		{"64Gi", 64},
		{"128M", 0}, // 128/1024 = 0
		{"128MB", 0},
		{"1T", 1024},
		{"1TB", 1024},
		{"1Ti", 1024},
		{"", 64}, // default
		{"invalid", 64}, // default
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := selector.parseMemoryGB(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCloudSelector_SelectCloudByUserPreference(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		name        string
		job         *db.Job
		expectNil   bool
		verifyFunc  func(*testing.T, *CloudRoutingDecision)
	}{
		{
			name: "user prefers AWS",
			job: &db.Job{
				CloudProvider: sql.NullString{String: "aws", Valid: true},
			},
			expectNil: false,
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "aws", d.Cloud)
				assert.Contains(t, d.Reason, "preference")
			},
		},
		{
			name: "user prefers GCP",
			job: &db.Job{
				CloudProvider: sql.NullString{String: "gcp", Valid: true},
			},
			expectNil: false,
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "gcp", d.Cloud)
			},
		},
		{
			name: "no preference",
			job: &db.Job{
				CloudProvider: sql.NullString{Valid: false},
			},
			expectNil: true,
		},
		{
			name: "nil job",
			job:  nil,
			expectNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision := selector.selectCloudByUserPreference(tt.job)
			if tt.expectNil {
				assert.Nil(t, decision)
			} else {
				assert.NotNil(t, decision)
				if tt.verifyFunc != nil {
					tt.verifyFunc(t, decision)
				}
			}
		})
	}
}

func TestCloudSelector_SelectCloudByWorkloadSize(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		name       string
		parsed     *slurm.JobSpec
		job        *db.Job
		verifyFunc func(*testing.T, *CloudRoutingDecision)
	}{
		{
			name: "large workload (64+ GPUs)",
			parsed: &slurm.JobSpec{
				Name:        "large-job",
				Nodes:       8,
				GPUsPerNode: 8,
			},
			job: &db.Job{},
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "coreweave", d.Cloud)
				assert.Contains(t, d.Reason, "high-bandwidth")
			},
		},
		{
			name: "medium workload (8-63 GPUs)",
			parsed: &slurm.JobSpec{
				Name:        "medium-job",
				Nodes:       2,
				GPUsPerNode: 8,
			},
			job: &db.Job{},
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "aws", d.Cloud)
				assert.Contains(t, d.Reason, "Medium")
			},
		},
		{
			name: "small workload",
			parsed: &slurm.JobSpec{
				Name:        "small-job",
				Nodes:       1,
				GPUsPerNode: 2,
			},
			job: &db.Job{},
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Equal(t, "oracle", d.Cloud)
				assert.Contains(t, d.Reason, "cost")
			},
		},
		{
			name:   "nil parsed spec",
			parsed: nil,
			job:    &db.Job{},
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Nil(t, d)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision := selector.selectCloudByWorkloadSize(tt.parsed, tt.job)
			if tt.verifyFunc != nil {
				tt.verifyFunc(t, decision)
			}
		})
	}
}

func TestCloudSelector_SelectCloudByCompliance(t *testing.T) {
	tests := []struct {
		name              string
		complianceEnabled bool
		verifyFunc        func(*testing.T, *CloudRoutingDecision)
	}{
		{
			name:              "compliance enabled",
			complianceEnabled: true,
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.NotNil(t, d)
				assert.Equal(t, "gcp", d.Cloud)
				assert.True(t, d.Compliance)
				assert.Contains(t, d.Reason, "Compliance")
			},
		},
		{
			name:              "compliance disabled",
			complianceEnabled: false,
			verifyFunc: func(t *testing.T, d *CloudRoutingDecision) {
				assert.Nil(t, d)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selector := NewCloudSelector(WithComplianceMode(tt.complianceEnabled))
			decision := selector.selectCloudByCompliance(&db.Job{})
			tt.verifyFunc(t, decision)
		})
	}
}

func TestCloudSelector_EstimateCost(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		name         string
		cloud        string
		spec         *slurm.JobSpec
		expectZero   bool
		verifyFunc   func(*testing.T, float64)
	}{
		{
			name:  "estimate for AWS",
			cloud: "aws",
			spec: &slurm.JobSpec{
				Name:        "test-job",
				Nodes:       1,
				GPUsPerNode: 4,
				TimeLimit:   2 * time.Hour,
			},
			expectZero: false,
			verifyFunc: func(t *testing.T, cost float64) {
				// AWS is more expensive ($3/hr per GPU)
				assert.Greater(t, cost, 20.0)
			},
		},
		{
			name:  "estimate for Oracle",
			cloud: "oracle",
			spec: &slurm.JobSpec{
				Name:        "test-job",
				Nodes:       1,
				GPUsPerNode: 4,
				TimeLimit:   1 * time.Hour,
			},
			expectZero: false,
			verifyFunc: func(t *testing.T, cost float64) {
				// Oracle is cheaper ($1.5/hr per GPU)
				assert.Greater(t, cost, 0.0)
				assert.Less(t, cost, 10.0)
			},
		},
		{
			name:  "estimate for CoreWeave",
			cloud: "coreweave",
			spec: &slurm.JobSpec{
				Name:        "test-job",
				Nodes:       2,
				GPUsPerNode: 8,
				TimeLimit:   4 * time.Hour,
			},
			expectZero: false,
		},
		{
			name:  "zero time limit defaults to 1 hour",
			cloud: "aws",
			spec: &slurm.JobSpec{
				Name:        "test-job",
				Nodes:       1,
				GPUsPerNode: 2,
				TimeLimit:   0,
			},
			expectZero: false,
		},
		{
			name:       "nil spec",
			cloud:      "aws",
			spec:       nil,
			expectZero: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cost := selector.EstimateCost(tt.cloud, tt.spec)
			if tt.expectZero {
				assert.Equal(t, 0.0, cost)
			} else {
				assert.Greater(t, cost, 0.0)
				if tt.verifyFunc != nil {
					tt.verifyFunc(t, cost)
				}
			}
		})
	}
}

func TestCloudSelector_EstimatePerformance(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		name     string
		cloud    string
		spec     *slurm.JobSpec
		expected float64
	}{
		{
			name:  "CoreWeave multi-node",
			cloud: "coreweave",
			spec: &slurm.JobSpec{
				Name:        "multi-node",
				Nodes:       8,
				GPUsPerNode: 8,
			},
			expected: 1.0,
		},
		{
			name:  "CoreWeave single-node",
			cloud: "coreweave",
			spec: &slurm.JobSpec{
				Name:        "single-node",
				Nodes:       1,
				GPUsPerNode: 4,
			},
			expected: 0.95,
		},
		{
			name:  "AWS large scale",
			cloud: "aws",
			spec: &slurm.JobSpec{
				Name:        "large-aws",
				Nodes:       8,
				GPUsPerNode: 8,
			},
			expected: 0.95,
		},
		{
			name:  "AWS medium scale",
			cloud: "aws",
			spec: &slurm.JobSpec{
				Name:        "medium-aws",
				Nodes:       1,
				GPUsPerNode: 4,
			},
			expected: 0.90,
		},
		{
			name:  "GCP",
			cloud: "gcp",
			spec: &slurm.JobSpec{
				Name:        "gcp-job",
				Nodes:       1,
				GPUsPerNode: 2,
			},
			expected: 0.88,
		},
		{
			name:  "Oracle",
			cloud: "oracle",
			spec: &slurm.JobSpec{
				Name:        "oracle-job",
				Nodes:       1,
				GPUsPerNode: 2,
			},
			expected: 0.80,
		},
		{
			name:     "nil spec",
			cloud:    "aws",
			spec:     nil,
			expected: 1.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			perf := selector.EstimatePerformance(tt.cloud, tt.spec)
			assert.Equal(t, tt.expected, perf)
		})
	}
}

func TestCloudSelector_CompareAllClouds(t *testing.T) {
	selector := NewCloudSelector(WithCostOptimization(nil))

	spec := &slurm.JobSpec{
		Name:        "test-job",
		Nodes:       1,
		GPUsPerNode: 4,
	}

	// Without a real aggregator, this should error
	_, err := selector.CompareAllClouds(spec)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "aggregator not configured")
}

func TestCloudSelector_ExtractGPUType(t *testing.T) {
	selector := NewCloudSelector()

	tests := []struct {
		name     string
		spec     *slurm.JobSpec
		expected string
	}{
		{
			name: "from GRES - A100",
			spec: &slurm.JobSpec{
				GRES: "gpu:a100:4",
			},
			expected: "A100",
		},
		{
			name: "from GRES - H100",
			spec: &slurm.JobSpec{
				GRES: "gpu:h100:8",
			},
			expected: "H100",
		},
		{
			name: "from GRES - L4",
			spec: &slurm.JobSpec{
				GRES: "gpu:l4:1",
			},
			expected: "L4",
		},
		{
			name: "large job without GRES",
			spec: &slurm.JobSpec{
				Nodes:       8,
				GPUsPerNode: 8,
			},
			expected: "H100",
		},
		{
			name: "medium job without GRES",
			spec: &slurm.JobSpec{
				Nodes:       2,
				GPUsPerNode: 8,
			},
			expected: "A100",
		},
		{
			name: "small job without GRES",
			spec: &slurm.JobSpec{
				Nodes:       1,
				GPUsPerNode: 2,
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

func TestCloudRoutingDecision(t *testing.T) {
	decision := &CloudRoutingDecision{
		Cloud:        "aws",
		Reason:       "Test decision",
		Cost:         100.0,
		Performance:  0.95,
		Compliance:   true,
		InstanceType: "p4d.24xlarge",
		Region:       "us-east-1",
		Alternatives: []CloudAlternative{
			{
				Cloud:        "gcp",
				Cost:         90.0,
				InstanceType: "a2-highgpu-8g",
				Region:       "us-central1",
				Reason:       "Lower cost option",
			},
		},
	}

	assert.Equal(t, "aws", decision.Cloud)
	assert.Equal(t, 100.0, decision.Cost)
	assert.True(t, decision.Compliance)
	assert.Len(t, decision.Alternatives, 1)
	assert.Equal(t, "gcp", decision.Alternatives[0].Cloud)
}

func TestSelectCloudViaCostOptimization(t *testing.T) {
	t.Skip("Skipping - requires aggregator setup")
}

func TestCloudRoutingAlternatives(t *testing.T) {
	alternatives := []CloudAlternative{
		{
			Cloud:        "gcp",
			Cost:         80.0,
			InstanceType: "a2-highgpu-4g",
			Region:       "us-central1",
			Reason:       "Best price",
		},
		{
			Cloud:        "azure",
			Cost:         85.0,
			InstanceType: "Standard_ND96asr_v4",
			Region:       "eastus",
			Reason:       "Good availability",
		},
		{
			Cloud:        "lambda",
			Cost:         75.0,
			InstanceType: "gpu-8x-a100",
			Region:       "us-west-1",
			Reason:       "Cost effective",
		},
	}

	for i, alt := range alternatives {
		assert.NotEmpty(t, alt.Cloud, "Alternative %d: Cloud should not be empty", i)
		assert.Greater(t, alt.Cost, 0.0, "Alternative %d: Cost should be positive", i)
		assert.NotEmpty(t, alt.InstanceType, "Alternative %d: InstanceType should not be empty", i)
		assert.NotEmpty(t, alt.Region, "Alternative %d: Region should not be empty", i)
		assert.NotEmpty(t, alt.Reason, "Alternative %d: Reason should not be empty", i)
	}
}
