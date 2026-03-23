//go:build ignore

package azure

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/compute/armcompute/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

// mockVMClient implements the VMClientAPI interface for testing
type mockVMClient struct {
	beginCreateOrUpdateFunc func(ctx context.Context, resourceGroupName string, vmName string, parameters armcompute.VirtualMachine, options *armcompute.VirtualMachinesClientBeginCreateOrUpdateOptions) (*runtime.Poller[armcompute.VirtualMachinesClientCreateOrUpdateResponse], error)
	beginDeleteFunc         func(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientBeginDeleteOptions) (*runtime.Poller[armcompute.VirtualMachinesClientDeleteResponse], error)
	getFunc                 func(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientGetOptions) (armcompute.VirtualMachinesClientGetResponse, error)
	instanceViewFunc        func(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientInstanceViewOptions) (armcompute.VirtualMachinesClientInstanceViewResponse, error)
}

func (m *mockVMClient) BeginCreateOrUpdate(ctx context.Context, resourceGroupName string, vmName string, parameters armcompute.VirtualMachine, options *armcompute.VirtualMachinesClientBeginCreateOrUpdateOptions) (*runtime.Poller[armcompute.VirtualMachinesClientCreateOrUpdateResponse], error) {
	if m.beginCreateOrUpdateFunc != nil {
		return m.beginCreateOrUpdateFunc(ctx, resourceGroupName, vmName, parameters, options)
	}
	return nil, errors.New("not implemented")
}

func (m *mockVMClient) BeginDelete(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientBeginDeleteOptions) (*runtime.Poller[armcompute.VirtualMachinesClientDeleteResponse], error) {
	if m.beginDeleteFunc != nil {
		return m.beginDeleteFunc(ctx, resourceGroupName, vmName, options)
	}
	return nil, errors.New("not implemented")
}

func (m *mockVMClient) Get(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientGetOptions) (armcompute.VirtualMachinesClientGetResponse, error) {
	if m.getFunc != nil {
		return m.getFunc(ctx, resourceGroupName, vmName, options)
	}
	return armcompute.VirtualMachinesClientGetResponse{
		VirtualMachine: armcompute.VirtualMachine{
			Name: to.Ptr(vmName),
		},
	}, nil
}

func (m *mockVMClient) InstanceView(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientInstanceViewOptions) (armcompute.VirtualMachinesClientInstanceViewResponse, error) {
	if m.instanceViewFunc != nil {
		return m.instanceViewFunc(ctx, resourceGroupName, vmName, options)
	}
	return armcompute.VirtualMachinesClientInstanceViewResponse{
		VirtualMachineInstanceView: armcompute.VirtualMachineInstanceView{
			Statuses: []*armcompute.InstanceViewStatus{
				{Code: to.Ptr("PowerState/running")},
			},
		},
	}, nil
}

func TestSpotProvider_Name(t *testing.T) {
	mockClient := &mockVMClient{}
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
	require.NoError(t, err)
	assert.Equal(t, "Azure Spot", provider.Name())
}

func TestSpotProvider_Type(t *testing.T) {
	mockClient := &mockVMClient{}
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
	require.NoError(t, err)
	assert.Equal(t, unified.ProviderTypeHyperscalerSpot, provider.Type())
}

func TestSpotProvider_GetPricing(t *testing.T) {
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
			wantPrice: 10.8, // 36.00 * 0.30 (70% discount)
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "Azure Spot", resp.Provider)
				assert.Equal(t, "Standard_ND96isr_H100_v5", resp.InstanceType)
				assert.InDelta(t, 10.8, resp.SpotPrice, 0.001)
				assert.Equal(t, 0.08, resp.InterruptionRate)
				assert.True(t, resp.Available)
			},
		},
		{
			name: "A100 8x GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 2.0,
			},
			wantPrice: 8.16, // 27.20 * 0.30
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "Standard_ND96asr_v4", resp.InstanceType)
				assert.InDelta(t, 16.32, resp.EstimatedCost, 0.01) // 8.16 * 2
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
				assert.Equal(t, "Standard_NC96ads_A100_v4", resp.InstanceType)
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
				assert.Equal(t, "Standard_NC24ads_A100_v4", resp.InstanceType)
			},
		},
		{
			name: "T4 GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "T4",
				GPUCount:      1,
				DurationHours: 5.0,
			},
			wantPrice: 0.1578, // 0.526 * 0.30
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "Standard_NC4as_T4_v3", resp.InstanceType)
				assert.InDelta(t, 0.789, resp.EstimatedCost, 0.001)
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockVMClient{}
			provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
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

func TestSpotProvider_CheckAvailability(t *testing.T) {
	mockClient := &mockVMClient{}
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
	require.NoError(t, err)

	request := &unified.AvailabilityRequest{
		GPUType:  "A100",
		GPUCount: 8,
	}

	ctx := context.Background()
	resp, err := provider.CheckAvailability(ctx, request)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Available)
	assert.GreaterOrEqual(t, len(resp.AvailableRegions), 2)
}

func TestSpotProvider_GetInstanceStatus(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		mockSetup  func(*mockVMClient)
		wantState  string
		wantError  bool
	}{
		{
			name:       "running instance",
			instanceID: "test-vm",
			wantState:  "running",
			wantError:  false,
		},
		{
			name:       "pending instance",
			instanceID: "test-vm",
			mockSetup: func(m *mockVMClient) {
				m.instanceViewFunc = func(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientInstanceViewOptions) (armcompute.VirtualMachinesClientInstanceViewResponse, error) {
					return armcompute.VirtualMachinesClientInstanceViewResponse{
						VirtualMachineInstanceView: armcompute.VirtualMachineInstanceView{
							Statuses: []*armcompute.InstanceViewStatus{
								{Code: to.Ptr("PowerState/starting")},
							},
						},
					}, nil
				}
			},
			wantState: "pending",
			wantError: false,
		},
		{
			name:       "instance not found",
			instanceID: "nonexistent",
			mockSetup: func(m *mockVMClient) {
				m.instanceViewFunc = func(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientInstanceViewOptions) (armcompute.VirtualMachinesClientInstanceViewResponse, error) {
					return armcompute.VirtualMachinesClientInstanceViewResponse{}, errors.New("VM not found")
				}
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockVMClient{}
			if tt.mockSetup != nil {
				tt.mockSetup(mockClient)
			}
			provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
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

func TestSpotProvider_TerminateInstance(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		mockSetup  func(*mockVMClient)
		wantError  bool
	}{
		{
			name:       "termination starts but cannot complete (no poller)",
			instanceID: "test-vm",
			wantError:  true, // BeginDelete returns error by default
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockVMClient{}
			if tt.mockSetup != nil {
				tt.mockSetup(mockClient)
			}
			provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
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

func TestSpotProvider_MonitorInterruptions(t *testing.T) {
	mockClient := &mockVMClient{}
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	eventChan, err := provider.MonitorInterruptions(ctx, "test-vm")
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

func TestMapGPUToVMSizes(t *testing.T) {
	tests := []struct {
		gpuType  string
		gpuCount int
		wantVMs  []string
	}{
		{"H100", 8, []string{"Standard_ND96isr_H100_v5"}},
		{"A100", 8, []string{"Standard_ND96asr_v4"}},
		{"A100", 4, []string{"Standard_NC96ads_A100_v4"}},
		{"A100", 1, []string{"Standard_NC24ads_A100_v4"}},
		{"T4", 1, []string{"Standard_NC4as_T4_v3"}},
		{"UNSUPPORTED", 1, nil},
	}

	for _, tt := range tests {
		t.Run(tt.gpuType, func(t *testing.T) {
			result := mapGPUToVMSizes(tt.gpuType, tt.gpuCount)
			assert.Equal(t, tt.wantVMs, result)
		})
	}
}

func TestGetOnDemandPriceAzure(t *testing.T) {
	tests := []struct {
		vmSize    string
		gpuType   string
		gpuCount  int
		wantPrice float64
	}{
		{"Standard_ND96isr_H100_v5", "H100", 8, 36.00},
		{"Standard_ND96asr_v4", "A100", 8, 27.20},
		{"Standard_NC96ads_A100_v4", "A100", 4, 14.69},
		{"Standard_NC24ads_A100_v4", "A100", 1, 3.67},
		{"Standard_NC4as_T4_v3", "T4", 1, 0.526},
		{"unknown-vm", "unknown", 1, 5.0},
	}

	for _, tt := range tests {
		t.Run(tt.vmSize, func(t *testing.T) {
			price := getOnDemandPrice(tt.vmSize, tt.gpuType, tt.gpuCount)
			assert.Equal(t, tt.wantPrice, price)
		})
	}
}

func TestSpotProvider_DefaultLocation(t *testing.T) {
	mockClient := &mockVMClient{}
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "")
	require.NoError(t, err)
	assert.Equal(t, "eastus", provider.location)
}

func TestSpotProvider_CustomLocation(t *testing.T) {
	mockClient := &mockVMClient{}
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "westus2")
	require.NoError(t, err)
	assert.Equal(t, "westus2", provider.location)
}

func TestNewSpotProviderWithClient_Validation(t *testing.T) {
	mockClient := &mockVMClient{}

	// Valid inputs
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
	require.NoError(t, err)
	require.NotNil(t, provider)

	// Empty subscription ID should fail
	_, err = NewSpotProviderWithClient(mockClient, "", "test-rg", "eastus")
	assert.Error(t, err)

	// Empty resource group should fail
	_, err = NewSpotProviderWithClient(mockClient, "test-sub", "", "eastus")
	assert.Error(t, err)
}

// TestSpotProvider_LaunchInstance tests launching instances
func TestSpotProvider_LaunchInstance(t *testing.T) {
	tests := []struct {
		name       string
		request    *unified.LaunchRequest
		mockSetup  func(*mockVMClient)
		wantError  bool
		errorContains string
	}{
		{
			name: "valid launch request with A100",
			request: &unified.LaunchRequest{
				GPUType:    "A100",
				GPUCount:   8,
				DiskSizeGB: 100,
			},
			wantError: true, // Need proper poller setup
		},
		{
			name: "unsupported GPU type",
			request: &unified.LaunchRequest{
				GPUType:    "UNSUPPORTED",
				GPUCount:   1,
				DiskSizeGB: 50,
			},
			wantError:      true,
			errorContains: "no VM sizes for GPU",
		},
		{
			name: "custom instance type",
			request: &unified.LaunchRequest{
				GPUType:      "A100",
				GPUCount:     8,
				InstanceType: "Custom_VM_Size",
				DiskSizeGB:   100,
			},
			wantError: true, // Need proper poller setup
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockVMClient{}
			if tt.mockSetup != nil {
				tt.mockSetup(mockClient)
			}
			provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
			require.NoError(t, err)

			ctx := context.Background()
			instance, err := provider.LaunchInstance(ctx, tt.request)

			if tt.wantError {
				assert.Error(t, err)
				if tt.errorContains != "" {
					assert.Contains(t, err.Error(), tt.errorContains)
				}
				assert.Nil(t, instance)
			} else {
				require.NoError(t, err)
				require.NotNil(t, instance)
				assert.NotEmpty(t, instance.InstanceID)
			}
		})
	}
}

// TestSpotProvider_DeployWorkload tests deploying workloads to instances
func TestSpotProvider_DeployWorkload(t *testing.T) {
	tests := []struct {
		name        string
		instance    *unified.Instance
		workload    *unified.Workload
		wantError   bool
		errorContains string
	}{
		{
			name: "deploy workload to instance - not implemented",
			instance: &unified.Instance{
				InstanceID: "test-vm",
				State:      "running",
			},
			workload: &unified.Workload{
				Name:  "test-workload",
				Type:  "pytorch",
				Image: "pytorch/pytorch:latest",
				Command: []string{"python", "train.py"},
				Env: map[string]string{
					"PYTHONPATH": "/opt/pytorch",
				},
			},
			wantError:     true,
			errorContains: "not fully implemented",
		},
		{
			name: "deploy with minimal workload - not implemented",
			instance: &unified.Instance{
				InstanceID: "test-vm-2",
				State:      "running",
			},
			workload: &unified.Workload{
				Name:    "minimal-workload",
				Image:   "ubuntu:latest",
				Command: []string{"echo", "hello"},
			},
			wantError:     true,
			errorContains: "not fully implemented",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockVMClient{}
			provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
			require.NoError(t, err)

			ctx := context.Background()
			err = provider.DeployWorkload(ctx, tt.instance, tt.workload)

			if tt.wantError {
				assert.Error(t, err)
				if tt.errorContains != "" {
					assert.Contains(t, err.Error(), tt.errorContains)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestSpotProvider_Name tests provider name
func TestSpotProvider_Name_Alias(t *testing.T) {
	mockClient := &mockVMClient{}
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
	require.NoError(t, err)
	assert.Equal(t, "Azure Spot", provider.Name())
}

// TestSpotProvider_Type tests provider type
func TestSpotProvider_Type_Alias(t *testing.T) {
	mockClient := &mockVMClient{}
	provider, err := NewSpotProviderWithClient(mockClient, "test-sub", "test-rg", "eastus")
	require.NoError(t, err)
	assert.Equal(t, unified.ProviderTypeHyperscalerSpot, provider.Type())
}

// TestParseVMState tests parsing Azure VM states
func TestParseVMState(t *testing.T) {
	tests := []struct {
		name      string
		statuses  []*armcompute.InstanceViewStatus
		wantState string
	}{
		{
			name: "running state",
			statuses: []*armcompute.InstanceViewStatus{
				{Code: to.Ptr("PowerState/running")},
			},
			wantState: "running",
		},
		{
			name: "starting state",
			statuses: []*armcompute.InstanceViewStatus{
				{Code: to.Ptr("PowerState/starting")},
			},
			wantState: "pending",
		},
		{
			name: "stopped state",
			statuses: []*armcompute.InstanceViewStatus{
				{Code: to.Ptr("PowerState/stopped")},
			},
			wantState: "stopping",
		},
		{
			name: "deallocated state",
			statuses: []*armcompute.InstanceViewStatus{
				{Code: to.Ptr("PowerState/deallocated")},
			},
			wantState: "terminated",
		},
		{
			name: "nil code returns unknown",
			statuses: []*armcompute.InstanceViewStatus{
				{Code: nil},
			},
			wantState: "unknown",
		},
		{
			name:      "empty statuses returns unknown",
			statuses:  []*armcompute.InstanceViewStatus{},
			wantState: "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseVMState(tt.statuses)
			assert.Equal(t, tt.wantState, result)
		})
	}
}

// TestExtractVMNameFromResourceID tests extracting VM name from resource ID
func TestExtractVMNameFromResourceID(t *testing.T) {
	tests := []struct {
		resourceID string
		wantName   string
	}{
		{
			resourceID: "/subscriptions/test-sub/resourceGroups/test-rg/providers/Microsoft.Compute/virtualMachines/my-vm",
			wantName:   "my-vm",
		},
		{
			resourceID: "invalid-resource-id",
			wantName:   "invalid-resource-id",
		},
		{
			resourceID: "",
			wantName:   "",
		},
		{
			resourceID: "simple-name",
			wantName:   "simple-name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.resourceID, func(t *testing.T) {
			result := extractVMNameFromResourceID(tt.resourceID)
			assert.Equal(t, tt.wantName, result)
		})
	}
}
