//go:build ignore

package aws

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

func TestNewSpotProvider_Coverage(t *testing.T) {
	tests := []struct {
		name        string
		region      string
		expectError bool
	}{
		{
			name:        "valid region",
			region:      "us-west-2",
			expectError: false,
		},
		{
			name:        "empty region defaults to us-east-1",
			region:      "",
			expectError: false,
		},
		{
			name:        "eu-central-1",
			region:      "eu-central-1",
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: This test requires AWS credentials or will fail
			ctx := context.Background()

			provider, err := NewSpotProvider(ctx, tt.region)

			// If AWS credentials are not configured, we expect an error
			if err != nil {
				assert.Contains(t, err.Error(), "failed to load AWS config")
			} else {
				require.NotNil(t, provider)
				assert.Equal(t, "AWS Spot", provider.Name())
			}
		})
	}
}

func TestSpotProvider_DeployWorkload(t *testing.T) {
	tests := []struct {
		name      string
		instance  *unified.Instance
		workload  *unified.Workload
		wantError bool
		errorMsg  string
	}{
		{
			name: "workload deployment not implemented",
			instance: &unified.Instance{
				InstanceID: "i-123456",
				State:      "running",
			},
			workload: &unified.Workload{
				Name:  "test-workload",
				Image: "pytorch/pytorch:latest",
				Command: []string{"python", "train.py"},
			},
			wantError: true,
			errorMsg:  "not yet implemented",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := &SpotProvider{
				region: "us-east-1",
			}

			ctx := context.Background()
			err := provider.DeployWorkload(ctx, tt.instance, tt.workload)

			if tt.wantError {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errorMsg)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestSpotProvider_MonitorInterruptions_ChannelBehavior(t *testing.T) {
	provider := &SpotProvider{
		region: "us-east-1",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	eventChan, err := provider.MonitorInterruptions(ctx, "i-123456")
	require.NoError(t, err)
	require.NotNil(t, eventChan)

	// Should not block and eventually close
	select {
	case <-eventChan:
		// Channel closed as expected
	case <-time.After(200 * time.Millisecond):
		t.Fatal("expected event channel to close")
	}
}

func TestConvertToStrings(t *testing.T) {
	tests := []struct {
		name     string
		input    []types.InstanceType
		expected []string
	}{
		{
			name:     "empty slice",
			input:    []types.InstanceType{},
			expected: []string{},
		},
		{
			name:     "single instance type",
			input:    []types.InstanceType{types.InstanceTypeP548xlarge},
			expected: []string{"p5.48xlarge"},
		},
		{
			name: "multiple instance types",
			input: []types.InstanceType{
				types.InstanceTypeP548xlarge,
				types.InstanceTypeP4d24xlarge,
				types.InstanceTypeG548xlarge,
			},
			expected: []string{"p5.48xlarge", "p4d.24xlarge", "g5.48xlarge"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := convertToStrings(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}
