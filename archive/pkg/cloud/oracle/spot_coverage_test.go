//go:build ignore

package oracle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

func TestOracleSpotProvider_NewSpotProvider(t *testing.T) {
	tests := []struct {
		name          string
		compartmentID string
		region        string
		expectError   bool
	}{
		{
			name:          "valid parameters",
			compartmentID: "ocid1.compartment.oc1..test",
			region:        "us-ashburn-1",
			expectError:   false,
		},
		{
			name:          "empty region defaults to us-ashburn-1",
			compartmentID: "ocid1.compartment.oc1..test",
			region:        "",
			expectError:   false,
		},
		{
			name:          "eu-frankfurt-1 region",
			compartmentID: "ocid1.compartment.oc1..test",
			region:        "eu-frankfurt-1",
			expectError:   false,
		},
		{
			name:          "uk-london-1 region",
			compartmentID: "ocid1.compartment.oc1..test",
			region:        "uk-london-1",
			expectError:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			provider, err := NewSpotProvider(ctx, tt.compartmentID, tt.region)

			require.NoError(t, err)
			require.NotNil(t, provider)

			assert.Equal(t, "Oracle Cloud", provider.Name())
			assert.Equal(t, tt.compartmentID, provider.compartmentID)
			if tt.region == "" {
				assert.Equal(t, "us-ashburn-1", provider.region)
			} else {
				assert.Equal(t, tt.region, provider.region)
			}
			assert.Equal(t, unified.ProviderTypeHyperscalerSpot, provider.Type())
		})
	}
}

func TestOracleSpotProvider_GetPricingExtended(t *testing.T) {
	tests := []struct {
		name         string
		request      *unified.PricingRequest
		checkResult  func(*testing.T, *unified.PricingResponse)
		expectError  bool
		errorMsg     string
	}{
		{
			name: "A100 8 GPU on-demand pricing",
			request: &unified.PricingRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 10.0,
				SpotOnly:      false,
			},
			checkResult: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "Oracle Cloud", resp.Provider)
				assert.Equal(t, "us-ashburn-1", resp.Region)
				assert.Equal(t, "BM.GPU.A100-v2.8", resp.InstanceType) // Best match (exact GPU type)
				assert.Equal(t, 24.00, resp.PricePerHour)
				assert.Equal(t, 0.0, resp.SpotPrice)
				assert.Equal(t, 0.0, resp.InterruptionRate)
				assert.Equal(t, 240.00, resp.EstimatedCost) // 24 * 10
				assert.True(t, resp.Available)
			},
			expectError: false,
		},
		{
			name: "A100 8 GPU spot pricing",
			request: &unified.PricingRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 5.0,
				SpotOnly:      true,
			},
			checkResult: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, 12.00, resp.PricePerHour)
				assert.Equal(t, 12.00, resp.SpotPrice)
				assert.Equal(t, 0.05, resp.InterruptionRate)
				assert.Equal(t, 60.00, resp.EstimatedCost) // 12 * 5
			},
			expectError: false,
		},
		{
			name: "H100 8 GPU spot pricing",
			request: &unified.PricingRequest{
				GPUType:  "H100",
				GPUCount: 8,
				SpotOnly: true,
			},
			checkResult: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "BM.GPU.H100.8", resp.InstanceType)
				assert.Equal(t, 19.20, resp.SpotPrice)
				assert.False(t, resp.Available) // H100 spot has limited availability
			},
			expectError: false,
		},
		{
			name: "A10 1 GPU spot pricing",
			request: &unified.PricingRequest{
				GPUType:  "A10",
				GPUCount: 1,
				SpotOnly: true,
			},
			checkResult: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "VM.GPU.A10.1", resp.InstanceType)
				assert.Equal(t, 0.75, resp.SpotPrice)
				assert.True(t, resp.Available)
			},
			expectError: false,
		},
		{
			name: "A10 2 GPU pricing",
			request: &unified.PricingRequest{
				GPUType:  "A10",
				GPUCount: 2,
				SpotOnly: false,
			},
			checkResult: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "VM.GPU.A10.2", resp.InstanceType)
				assert.Equal(t, 3.00, resp.PricePerHour)
			},
			expectError: false,
		},
		{
			name: "unsupported GPU type",
			request: &unified.PricingRequest{
				GPUType:  "UNKNOWN_GPU",
				GPUCount: 1,
			},
			expectError: true,
			errorMsg:    "no Oracle shape found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
			require.NoError(t, err)

			ctx := context.Background()
			resp, err := provider.GetPricing(ctx, tt.request)

			if tt.expectError {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errorMsg)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				if tt.checkResult != nil {
					tt.checkResult(t, resp)
				}
			}
		})
	}
}

func TestOracleSpotProvider_CheckAvailabilityExtended(t *testing.T) {
	tests := []struct {
		name         string
		request      *unified.AvailabilityRequest
		expectAvail  bool
		checkRegions func(*testing.T, *unified.AvailabilityResponse)
	}{
		{
			name: "A100 available",
			request: &unified.AvailabilityRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			expectAvail: true,
			checkRegions: func(t *testing.T, resp *unified.AvailabilityResponse) {
				assert.Contains(t, resp.AvailableRegions, "us-ashburn-1")
				assert.Contains(t, resp.AvailableRegions, "us-phoenix-1")
			},
		},
		{
			name: "H100 available",
			request: &unified.AvailabilityRequest{
				GPUType:  "H100",
				GPUCount: 8,
			},
			expectAvail: true,
		},
		{
			name: "A10 available",
			request: &unified.AvailabilityRequest{
				GPUType:  "A10",
				GPUCount: 1,
			},
			expectAvail: true,
		},
		{
			name: "T4 not available (not supported by Oracle)",
			request: &unified.AvailabilityRequest{
				GPUType:  "T4",
				GPUCount: 4,
			},
			expectAvail: false,
		},
		{
			name: "V100 not available (not supported by Oracle)",
			request: &unified.AvailabilityRequest{
				GPUType:  "V100",
				GPUCount: 4,
			},
			expectAvail: false,
		},
		{
			name: "unsupported GPU type",
			request: &unified.AvailabilityRequest{
				GPUType:  "UNKNOWN_GPU",
				GPUCount: 1,
			},
			expectAvail: false,
		},
		{
			name: "case insensitive",
			request: &unified.AvailabilityRequest{
				GPUType:  "a100",
				GPUCount: 8,
			},
			expectAvail: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
			require.NoError(t, err)

			ctx := context.Background()
			resp, err := provider.CheckAvailability(ctx, tt.request)
			require.NoError(t, err)
			require.NotNil(t, resp)

			assert.Equal(t, tt.expectAvail, resp.Available)
			if tt.checkRegions != nil {
				tt.checkRegions(t, resp)
			}
		})
	}
}

func TestOracleSpotProvider_LaunchInstance(t *testing.T) {
	tests := []struct {
		name        string
		request     *unified.LaunchRequest
		expectError bool
		checkResult func(*testing.T, *unified.Instance)
	}{
		{
			name: "successful A100 spot launch",
			request: &unified.LaunchRequest{
				GPUType:      "A100",
				GPUCount:     8,
				InstanceType: "BM.GPU4.8",
				SpotInstance: true,
				Tags: map[string]string{
					"Environment": "test",
				},
			},
			expectError: false,
			checkResult: func(t *testing.T, inst *unified.Instance) {
				assert.Contains(t, inst.InstanceID, "ocid1.instance.oc1.")
				assert.Equal(t, "Oracle Cloud", inst.Provider)
				assert.Equal(t, "us-ashburn-1", inst.Region)
				assert.Equal(t, "BM.GPU4.8", inst.InstanceType)
				assert.Equal(t, "A100", inst.GPUType)
				assert.Equal(t, 8, inst.GPUCount)
				assert.True(t, inst.SpotInstance)
				assert.Equal(t, 9.00, inst.PricePerHour) // Spot price
				assert.Equal(t, "PROVISIONING", inst.State)
				assert.Equal(t, "test", inst.Tags["Environment"])
			},
		},
		{
			name: "H100 on-demand launch",
			request: &unified.LaunchRequest{
				GPUType:      "H100",
				GPUCount:     8,
				InstanceType: "BM.GPU.H100.8",
				SpotInstance: false,
			},
			expectError: false,
			checkResult: func(t *testing.T, inst *unified.Instance) {
				assert.False(t, inst.SpotInstance)
				assert.Equal(t, 38.40, inst.PricePerHour) // On-demand price
			},
		},
		{
			name: "A10 launch",
			request: &unified.LaunchRequest{
				GPUType:      "A10",
				GPUCount:     1,
				InstanceType: "VM.GPU.A10.1",
				SpotInstance: true,
			},
			expectError: false,
			checkResult: func(t *testing.T, inst *unified.Instance) {
				assert.Equal(t, "A10", inst.GPUType)
				assert.Equal(t, 1, inst.GPUCount)
				assert.Equal(t, 0.75, inst.PricePerHour)
			},
		},
		{
			name: "missing instance type",
			request: &unified.LaunchRequest{
				GPUType:      "A100",
				GPUCount:     8,
				InstanceType: "",
			},
			expectError: true,
		},
		{
			name: "unknown instance type",
			request: &unified.LaunchRequest{
				GPUType:      "A100",
				GPUCount:     8,
				InstanceType: "UNKNOWN.Shape",
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
			require.NoError(t, err)

			ctx := context.Background()
			inst, err := provider.LaunchInstance(ctx, tt.request)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, inst)
			} else {
				require.NoError(t, err)
				require.NotNil(t, inst)
				if tt.checkResult != nil {
					tt.checkResult(t, inst)
				}
			}
		})
	}
}

func TestOracleSpotProvider_GetInstanceStatus(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		checkState string
	}{
		{
			name:       "running instance",
			instanceID: "ocid1.instance.oc1.us-ashburn-1.test",
			checkState: "RUNNING",
		},
		{
			name:       "simple instance ID",
			instanceID: "test-instance-123",
			checkState: "RUNNING",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
			require.NoError(t, err)

			ctx := context.Background()
			status, err := provider.GetInstanceStatus(ctx, tt.instanceID)

			require.NoError(t, err)
			require.NotNil(t, status)

			assert.Equal(t, tt.instanceID, status.InstanceID)
			assert.Equal(t, tt.checkState, status.State)
			assert.Greater(t, status.RunningTime, time.Duration(0))
			assert.Greater(t, status.CostSoFar, 0.0)
		})
	}
}

func TestOracleSpotProvider_TerminateInstance(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
	}{
		{
			name:       "terminate with OCID",
			instanceID: "ocid1.instance.oc1.us-ashburn-1.test123",
		},
		{
			name:       "terminate with simple ID",
			instanceID: "test-instance-123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
			require.NoError(t, err)

			ctx := context.Background()
			err = provider.TerminateInstance(ctx, tt.instanceID)
			assert.NoError(t, err)
		})
	}
}

func TestOracleSpotProvider_DeployWorkload(t *testing.T) {
	provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
	require.NoError(t, err)

	ctx := context.Background()
	instance := &unified.Instance{
		InstanceID: "test-instance",
	}
	workload := &unified.Workload{
		Name:  "test-workload",
		Image: "pytorch/pytorch:latest",
	}

	err = provider.DeployWorkload(ctx, instance, workload)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not yet implemented")
}

func TestOracleSpotProvider_MonitorInterruptions(t *testing.T) {
	provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	eventChan, err := provider.MonitorInterruptions(ctx, "test-instance")
	require.NoError(t, err)
	require.NotNil(t, eventChan)

	// Channel should close when context is cancelled
	select {
	case <-eventChan:
		// Channel closed
	case <-time.After(200 * time.Millisecond):
		t.Fatal("expected channel to close")
	}
}

func TestOracleSpotProvider_FindBestShape(t *testing.T) {
	provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
	require.NoError(t, err)

	tests := []struct {
		name     string
		request  *unified.PricingRequest
		expected string
	}{
		{
			name: "A100 8 GPU exact match",
			request: &unified.PricingRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			expected: "BM.GPU.A100-v2.8", // Highest priority match
		},
		{
			name: "A100 4 GPU finds larger",
			request: &unified.PricingRequest{
				GPUType:  "A100",
				GPUCount: 4,
			},
			expected: "BM.GPU.A100-v2.8", // Finds larger instance
		},
		{
			name: "H100 8 GPU",
			request: &unified.PricingRequest{
				GPUType:  "H100",
				GPUCount: 8,
			},
			expected: "BM.GPU.H100.8",
		},
		{
			name: "A10 1 GPU",
			request: &unified.PricingRequest{
				GPUType:  "A10",
				GPUCount: 1,
			},
			expected: "VM.GPU.A10.1",
		},
		{
			name: "A10 2 GPU exact match",
			request: &unified.PricingRequest{
				GPUType:  "A10",
				GPUCount: 2,
			},
			expected: "VM.GPU.A10.2",
		},
		{
			name: "unsupported GPU",
			request: &unified.PricingRequest{
				GPUType:  "UNKNOWN",
				GPUCount: 1,
			},
			expected: "",
		},
		{
			name: "case insensitive",
			request: &unified.PricingRequest{
				GPUType:  "a100",
				GPUCount: 8,
			},
			expected: "BM.GPU.A100-v2.8",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := provider.findBestShape(tt.request)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestOracleSpotProvider_CheckShapeAvailability(t *testing.T) {
	provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
	require.NoError(t, err)

	tests := []struct {
		name      string
		shape     string
		spotOnly  bool
		expected  bool
	}{
		{
			name:     "A100 on-demand available",
			shape:    "BM.GPU4.8",
			spotOnly: false,
			expected: true,
		},
		{
			name:     "A100 spot available",
			shape:    "BM.GPU4.8",
			spotOnly: true,
			expected: true,
		},
		{
			name:     "H100 on-demand available",
			shape:    "BM.GPU.H100.8",
			spotOnly: false,
			expected: true,
		},
		{
			name:     "H100 spot limited availability",
			shape:    "BM.GPU.H100.8",
			spotOnly: true,
			expected: false,
		},
		{
			name:     "A10 spot available",
			shape:    "VM.GPU.A10.1",
			spotOnly: true,
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := provider.checkShapeAvailability(tt.shape, tt.spotOnly)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGenerateMockID(t *testing.T) {
	// Generate IDs and verify they have the expected format
	for i := 0; i < 10; i++ {
		id := generateMockID()
		assert.NotEmpty(t, id)
		assert.Contains(t, id, "anyhqljr")
	}
}

func TestOracleSpotProvider_Integration(t *testing.T) {
	t.Run("pricing then availability then launch", func(t *testing.T) {
		provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
		require.NoError(t, err)

		ctx := context.Background()

		// Step 1: Get pricing
		pricing, err := provider.GetPricing(ctx, &unified.PricingRequest{
			GPUType:       "A100",
			GPUCount:      8,
			DurationHours: 5.0,
			SpotOnly:      true,
		})
		require.NoError(t, err)
		assert.Equal(t, 12.00, pricing.PricePerHour)
		assert.True(t, pricing.Available)

		// Step 2: Check availability
		avail, err := provider.CheckAvailability(ctx, &unified.AvailabilityRequest{
			GPUType:  "A100",
			GPUCount: 8,
		})
		require.NoError(t, err)
		assert.True(t, avail.Available)

		// Step 3: Launch instance
		instance, err := provider.LaunchInstance(ctx, &unified.LaunchRequest{
			GPUType:      "A100",
			GPUCount:     8,
			InstanceType: pricing.InstanceType,
			SpotInstance: true,
		})
		require.NoError(t, err)
		assert.NotNil(t, instance)
		assert.Equal(t, pricing.InstanceType, instance.InstanceType)

		// Step 4: Get status
		status, err := provider.GetInstanceStatus(ctx, instance.InstanceID)
		require.NoError(t, err)
		assert.Equal(t, "RUNNING", status.State)

		// Step 5: Terminate
		err = provider.TerminateInstance(ctx, instance.InstanceID)
		assert.NoError(t, err)
	})
}

func TestOracleGPUShapes(t *testing.T) {
	// Verify all defined shapes have valid data
	for shapeName, info := range oracleGPUShapes {
		t.Run(shapeName, func(t *testing.T) {
			assert.NotEmpty(t, info.gpuType)
			assert.Greater(t, info.gpuCount, 0)
			assert.Greater(t, info.gpuMemoryGB, 0)
			assert.Greater(t, info.cpuCores, 0)
			assert.Greater(t, info.memoryGB, 0)
			assert.Greater(t, info.onDemandPrice, 0.0)
			assert.Greater(t, info.spotPrice, 0.0)
			assert.Less(t, info.spotPrice, info.onDemandPrice, "Spot price should be less than on-demand")
		})
	}
}
