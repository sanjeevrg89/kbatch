package gcp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/compute/v1"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

// mockComputeAPI implements the ComputeAPI interface for testing
type mockComputeAPI struct {
	getMachineTypeFunc    func(project, zone, machineType string) (*compute.MachineType, error)
	insertInstanceFunc    func(project, zone string, instance *compute.Instance) (*compute.Operation, error)
	getInstanceFunc       func(project, zone, instanceName string) (*compute.Instance, error)
	deleteInstanceFunc    func(project, zone, instanceName string) (*compute.Operation, error)
	getZoneOperationFunc  func(project, zone, operationName string) (*compute.Operation, error)
}

func (m *mockComputeAPI) GetMachineType(project, zone, machineType string) (*compute.MachineType, error) {
	if m.getMachineTypeFunc != nil {
		return m.getMachineTypeFunc(project, zone, machineType)
	}
	return &compute.MachineType{Name: machineType}, nil
}

func (m *mockComputeAPI) InsertInstance(project, zone string, instance *compute.Instance) (*compute.Operation, error) {
	if m.insertInstanceFunc != nil {
		return m.insertInstanceFunc(project, zone, instance)
	}
	return &compute.Operation{Name: "op-12345", Status: "DONE"}, nil
}

func (m *mockComputeAPI) GetInstance(project, zone, instanceName string) (*compute.Instance, error) {
	if m.getInstanceFunc != nil {
		return m.getInstanceFunc(project, zone, instanceName)
	}
	return &compute.Instance{
		Name:   instanceName,
		Status: "RUNNING",
		NetworkInterfaces: []*compute.NetworkInterface{
			{
				NetworkIP: "10.0.0.1",
				AccessConfigs: []*compute.AccessConfig{
					{NatIP: "35.192.0.1"},
				},
			},
		},
	}, nil
}

func (m *mockComputeAPI) DeleteInstance(project, zone, instanceName string) (*compute.Operation, error) {
	if m.deleteInstanceFunc != nil {
		return m.deleteInstanceFunc(project, zone, instanceName)
	}
	return &compute.Operation{Name: "op-delete", Status: "DONE"}, nil
}

func (m *mockComputeAPI) GetZoneOperation(project, zone, operationName string) (*compute.Operation, error) {
	if m.getZoneOperationFunc != nil {
		return m.getZoneOperationFunc(project, zone, operationName)
	}
	return &compute.Operation{Name: operationName, Status: "DONE"}, nil
}

func TestPreemptibleProvider_Name(t *testing.T) {
	mockAPI := &mockComputeAPI{}
	provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
	require.NoError(t, err)
	assert.Equal(t, "GCP Preemptible", provider.Name())
}

func TestPreemptibleProvider_Type(t *testing.T) {
	mockAPI := &mockComputeAPI{}
	provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
	require.NoError(t, err)
	assert.Equal(t, unified.ProviderTypeHyperscalerSpot, provider.Type())
}

func TestPreemptibleProvider_GetPricing(t *testing.T) {
	tests := []struct {
		name        string
		request     *unified.PricingRequest
		wantPrice   float64
		wantError   bool
		checkFields func(*testing.T, *unified.PricingResponse)
	}{
		{
			name: "H100 8x GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "H100",
				GPUCount:      8,
				DurationHours: 1.0,
			},
			wantPrice: 12.0, // 40.00 * 0.30 (70% discount)
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "GCP Preemptible", resp.Provider)
				assert.Equal(t, "a3-highgpu-8g", resp.InstanceType)
				assert.Equal(t, 12.0, resp.SpotPrice)
				assert.Equal(t, 0.05, resp.InterruptionRate) // Low interruption rate
				assert.True(t, resp.Available)
				assert.Contains(t, resp.Region, "us-central1")
			},
		},
		{
			name: "A100 8x GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 2.0,
			},
			wantPrice: 7.92, // 26.40 * 0.30
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "a2-highgpu-8g", resp.InstanceType)
				assert.InDelta(t, 15.84, resp.EstimatedCost, 0.01) // 7.92 * 2
			},
		},
		{
			name: "A100 4x GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "A100",
				GPUCount:      4,
				DurationHours: 1.0,
			},
			wantPrice: 4.407, // 14.69 * 0.30
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "a2-highgpu-4g", resp.InstanceType)
			},
		},
		{
			name: "A100 1x GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "A100",
				GPUCount:      1,
				DurationHours: 1.0,
			},
			wantPrice: 1.101, // 3.67 * 0.30
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "a2-highgpu-1g", resp.InstanceType)
			},
		},
		{
			name: "L4 GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "L4",
				GPUCount:      1,
				DurationHours: 1.0,
			},
			wantPrice: 0.288, // 0.96 * 0.30
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "g2-standard-4", resp.InstanceType)
			},
		},
		{
			name: "T4 GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "T4",
				GPUCount:      1,
				DurationHours: 10.0,
			},
			wantPrice: 0.282, // (0.59 + 0.35) * 0.30 (base + GPU cost)
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "n1-standard-4", resp.InstanceType)
				assert.InDelta(t, 2.82, resp.EstimatedCost, 0.01)
			},
		},
		{
			name: "unsupported GPU type",
			request: &unified.PricingRequest{
				GPUType:       "UNSUPPORTED",
				GPUCount:      1,
				DurationHours: 1.0,
			},
			wantError: true,
		},
		{
			name: "case insensitive",
			request: &unified.PricingRequest{
				GPUType:       "h100",
				GPUCount:      8,
				DurationHours: 1.0,
			},
			wantPrice: 12.0,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockAPI := &mockComputeAPI{}
			provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
			require.NoError(t, err)

			ctx := context.Background()
			resp, err := provider.GetPricing(ctx, tt.request)

			if tt.wantError {
				assert.Error(t, err)
				assert.Nil(t, resp)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.InDelta(t, tt.wantPrice, resp.PricePerHour, 0.001)

			if tt.checkFields != nil {
				tt.checkFields(t, resp)
			}
		})
	}
}

func TestPreemptibleProvider_CheckAvailability(t *testing.T) {
	tests := []struct {
		name        string
		request     *unified.AvailabilityRequest
		mockSetup   func(*mockComputeAPI)
		wantAvail   bool
		wantRegions int
	}{
		{
			name: "H100 available in all zones",
			request: &unified.AvailabilityRequest{
				GPUType:  "H100",
				GPUCount: 8,
			},
			mockSetup: func(m *mockComputeAPI) {
				// Default mock returns success for all zones
			},
			wantAvail:   true,
			wantRegions: 3,
		},
		{
			name: "A100 available in some zones",
			request: &unified.AvailabilityRequest{
				GPUType:  "A100",
				GPUCount: 4,
			},
			mockSetup: func(m *mockComputeAPI) {
				callCount := 0
				m.getMachineTypeFunc = func(project, zone, machineType string) (*compute.MachineType, error) {
					callCount++
					if callCount == 3 { // Third zone fails
						return nil, errors.New("not found")
					}
					return &compute.MachineType{Name: machineType}, nil
				}
			},
			wantAvail:   true,
			wantRegions: 2,
		},
		{
			name: "no zones available",
			request: &unified.AvailabilityRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockSetup: func(m *mockComputeAPI) {
				m.getMachineTypeFunc = func(project, zone, machineType string) (*compute.MachineType, error) {
					return nil, errors.New("not found")
				}
			},
			wantAvail:   false,
			wantRegions: 0,
		},
		{
			name: "unsupported GPU",
			request: &unified.AvailabilityRequest{
				GPUType:  "UNSUPPORTED",
				GPUCount: 1,
			},
			wantAvail:   false,
			wantRegions: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockAPI := &mockComputeAPI{}
			if tt.mockSetup != nil {
				tt.mockSetup(mockAPI)
			}
			provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
			require.NoError(t, err)

			ctx := context.Background()
			resp, err := provider.CheckAvailability(ctx, tt.request)

			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, tt.wantAvail, resp.Available)

			if tt.wantAvail {
				assert.Equal(t, tt.wantRegions, len(resp.AvailableRegions))
				assert.Zero(t, resp.EstimatedWait)
			}
		})
	}
}

func TestPreemptibleProvider_LaunchInstance(t *testing.T) {
	tests := []struct {
		name        string
		request     *unified.LaunchRequest
		mockSetup   func(*mockComputeAPI)
		wantError   bool
		checkResult func(*testing.T, *unified.Instance)
	}{
		{
			name: "successful launch",
			request: &unified.LaunchRequest{
				GPUType:  "A100",
				GPUCount: 8,
				Region:   "us-central1-a",
			},
			wantError: false,
			checkResult: func(t *testing.T, inst *unified.Instance) {
				assert.Equal(t, "GCP Preemptible", inst.Provider)
				assert.Equal(t, "us-central1-a", inst.Region)
				assert.Equal(t, "A100", inst.GPUType)
				assert.Equal(t, 8, inst.GPUCount)
				assert.True(t, inst.SpotInstance)
				assert.Equal(t, "35.192.0.1", inst.PublicIP)
				assert.Equal(t, "10.0.0.1", inst.PrivateIP)
			},
		},
		{
			name: "launch failure",
			request: &unified.LaunchRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockSetup: func(m *mockComputeAPI) {
				m.insertInstanceFunc = func(project, zone string, instance *compute.Instance) (*compute.Operation, error) {
					return nil, errors.New("quota exceeded")
				}
			},
			wantError: true,
		},
		{
			name: "unsupported GPU",
			request: &unified.LaunchRequest{
				GPUType:  "UNSUPPORTED",
				GPUCount: 1,
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockAPI := &mockComputeAPI{}
			if tt.mockSetup != nil {
				tt.mockSetup(mockAPI)
			}
			provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
			require.NoError(t, err)

			ctx := context.Background()
			inst, err := provider.LaunchInstance(ctx, tt.request)

			if tt.wantError {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, inst)

			if tt.checkResult != nil {
				tt.checkResult(t, inst)
			}
		})
	}
}

func TestPreemptibleProvider_GetInstanceStatus(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		mockSetup  func(*mockComputeAPI)
		wantState  string
		wantError  bool
	}{
		{
			name:       "running instance",
			instanceID: "test-instance",
			wantState:  "running",
			wantError:  false,
		},
		{
			name:       "pending instance",
			instanceID: "test-instance",
			mockSetup: func(m *mockComputeAPI) {
				m.getInstanceFunc = func(project, zone, instanceName string) (*compute.Instance, error) {
					return &compute.Instance{
						Name:              instanceName,
						Status:            "PROVISIONING",
						CreationTimestamp: time.Now().Format(time.RFC3339),
					}, nil
				}
			},
			wantState: "pending",
			wantError: false,
		},
		{
			name:       "instance with zone prefix",
			instanceID: "us-central1-a/test-instance",
			wantState:  "running",
			wantError:  false,
		},
		{
			name:       "instance not found",
			instanceID: "nonexistent",
			mockSetup: func(m *mockComputeAPI) {
				m.getInstanceFunc = func(project, zone, instanceName string) (*compute.Instance, error) {
					return nil, errors.New("instance not found")
				}
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockAPI := &mockComputeAPI{}
			if tt.mockSetup != nil {
				tt.mockSetup(mockAPI)
			}
			provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
			require.NoError(t, err)

			ctx := context.Background()
			status, err := provider.GetInstanceStatus(ctx, tt.instanceID)

			if tt.wantError {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, status)
			assert.Equal(t, tt.wantState, status.State)
		})
	}
}

func TestPreemptibleProvider_TerminateInstance(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		mockSetup  func(*mockComputeAPI)
		wantError  bool
	}{
		{
			name:       "successful termination",
			instanceID: "test-instance",
			wantError:  false,
		},
		{
			name:       "termination failure",
			instanceID: "test-instance",
			mockSetup: func(m *mockComputeAPI) {
				m.deleteInstanceFunc = func(project, zone, instanceName string) (*compute.Operation, error) {
					return nil, errors.New("instance not found")
				}
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockAPI := &mockComputeAPI{}
			if tt.mockSetup != nil {
				tt.mockSetup(mockAPI)
			}
			provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
			require.NoError(t, err)

			ctx := context.Background()
			err = provider.TerminateInstance(ctx, tt.instanceID)

			if tt.wantError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestPreemptibleProvider_MonitorInterruptions(t *testing.T) {
	mockAPI := &mockComputeAPI{}
	provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	eventChan, err := provider.MonitorInterruptions(ctx, "test-instance")
	require.NoError(t, err)
	require.NotNil(t, eventChan)

	// Should not block and eventually close when context is cancelled
	select {
	case <-eventChan:
		// Channel closed
	case <-time.After(200 * time.Millisecond):
		t.Fatal("expected event channel to close")
	}
}

func TestMapGPUToMachineTypes(t *testing.T) {
	tests := []struct {
		gpuType      string
		gpuCount     int
		wantMachines []string
	}{
		{"H100", 8, []string{"a3-highgpu-8g"}},
		{"A100", 8, []string{"a2-highgpu-8g"}},
		{"A100", 4, []string{"a2-highgpu-4g"}},
		{"A100", 1, []string{"a2-highgpu-1g"}},
		{"L4", 1, []string{"g2-standard-4"}},
		{"T4", 1, []string{"n1-standard-4"}},
		{"UNSUPPORTED", 1, nil},
	}

	for _, tt := range tests {
		t.Run(tt.gpuType, func(t *testing.T) {
			result := mapGPUToMachineTypes(tt.gpuType, tt.gpuCount)
			assert.Equal(t, tt.wantMachines, result)
		})
	}
}

func TestGetOnDemandPrice(t *testing.T) {
	tests := []struct {
		machineType string
		gpuType     string
		gpuCount    int
		wantPrice   float64
	}{
		{"a3-highgpu-8g", "H100", 8, 40.00},
		{"a2-highgpu-8g", "A100", 8, 26.40},
		{"a2-highgpu-4g", "A100", 4, 14.69},
		{"a2-highgpu-1g", "A100", 1, 3.67},
		{"g2-standard-4", "L4", 1, 0.96},
		{"n1-standard-4", "T4", 1, 0.94},  // 0.59 base + 0.35 GPU
		{"unknown-machine", "unknown", 1, 5.0}, // Fallback
	}

	for _, tt := range tests {
		t.Run(tt.machineType, func(t *testing.T) {
			price := getOnDemandPrice(tt.machineType, tt.gpuType, tt.gpuCount)
			assert.Equal(t, tt.wantPrice, price)
		})
	}
}

func TestPreemptibleProvider_DefaultRegion(t *testing.T) {
	mockAPI := &mockComputeAPI{}
	provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "")
	require.NoError(t, err)
	assert.Equal(t, "us-central1", provider.region)
}

func TestPreemptibleProvider_CustomRegion(t *testing.T) {
	mockAPI := &mockComputeAPI{}
	provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "europe-west1")
	require.NoError(t, err)
	assert.Equal(t, "europe-west1", provider.region)
}

func TestNewSpotProviderWithClient(t *testing.T) {
	// Test that NewSpotProviderWithClient properly validates inputs
	mockAPI := &mockComputeAPI{}

	// Valid inputs
	provider, err := NewSpotProviderWithClient(mockAPI, "test-project", "us-central1")
	require.NoError(t, err)
	require.NotNil(t, provider)

	// Empty project should fail
	_, err = NewSpotProviderWithClient(mockAPI, "", "us-central1")
	assert.Error(t, err)
}
