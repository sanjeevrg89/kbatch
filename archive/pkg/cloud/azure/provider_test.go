//go:build ignore

package azure

import (
	"context"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
)

func TestNewAzureProvider(t *testing.T) {
	tests := []struct {
		name          string
		subscriptionID string
		location      string
	}{
		{
			name:          "valid config",
			subscriptionID: "test-sub-id",
			location:      "westus2",
		},
		{
			name:          "default location",
			subscriptionID: "test-sub-id",
			location:      "",
		},
		{
			name:          "eu location",
			subscriptionID: "test-sub-id",
			location:      "westeurope",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: This will fail if Azure credentials are not configured
			// In CI/CD, you'd mock the Azure credential
			provider, err := NewAzureProvider(tt.subscriptionID, tt.location)

			// Azure provider creation may fail if credentials are not available
			if err != nil {
				t.Logf("Azure provider creation failed (expected in test env): %v", err)
				return
			}

			assert.NotNil(t, provider)
			assert.NotNil(t, provider.logger)
			assert.Equal(t, tt.subscriptionID, provider.subscriptionID)

			expectedLocation := tt.location
			if expectedLocation == "" {
				expectedLocation = "eastus"
			}
			assert.Equal(t, expectedLocation, provider.location)
		})
	}
}

func TestAzureProvider_CreateCluster(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	config := &cloud.ClusterConfig{
		Name:              "test-cluster",
		KubernetesVersion: "1.28.3",
		Region:            "eastus",
		Azure:             &cloud.AzureConfig{},
	}

	err = provider.CreateCluster(context.Background(), config)
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AzureProvider.CreateCluster", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestAzureProvider_DeleteCluster(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	err = provider.DeleteCluster(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AzureProvider.DeleteCluster", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestAzureProvider_GetClusterStatus(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	status, err := provider.GetClusterStatus(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a NotImplementedError
	notImplErr, ok := err.(*cloud.NotImplementedError)
	assert.True(t, ok, "Error should be NotImplementedError")
	assert.Equal(t, "AzureProvider.GetClusterStatus", notImplErr.Method)
	assert.Contains(t, notImplErr.Message, "Resource group")

	// Status should still be returned with error info
	assert.NotNil(t, status)
	assert.Equal(t, "Unknown", status.Phase)
	assert.False(t, status.Ready)
	assert.Contains(t, status.ErrorMessage, "Resource group")
}

func TestAzureProvider_GetKubeConfig(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	kubeconfig, err := provider.GetKubeConfig(context.Background(), "test-cluster")
	assert.NoError(t, err)
	assert.Contains(t, kubeconfig, "test-cluster")
	assert.Contains(t, kubeconfig, "eastus")
	assert.Contains(t, kubeconfig, "get-credentials")
}

func TestAzureProvider_ScaleNodePool(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	err = provider.ScaleNodePool(context.Background(), "test-cluster", "cpu-pool", 5)
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AzureProvider.ScaleNodePool", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "autoscaler")
}

func TestAzureProvider_CreateParallelFS(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	config := &cloud.StorageConfig{
		EnableParallelFS: true,
		Capacity:         1200,
		Throughput:       500,
	}

	err = provider.CreateParallelFS(context.Background(), config)
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AzureProvider.CreateParallelFS", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestAzureProvider_DeleteParallelFS(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	err = provider.DeleteParallelFS(context.Background(), "netapp-test")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AzureProvider.DeleteParallelFS", deprecatedErr.Method)
}

func TestAzureProvider_EnableHighPerformanceNetwork(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	err = provider.EnableHighPerformanceNetwork(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AzureProvider.EnableHighPerformanceNetwork", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "InfiniBand")
}

func TestAzureProvider_GetClusterCost(t *testing.T) {
	provider, err := NewAzureProvider("test-sub-id", "eastus")
	if err != nil {
		t.Skip("Skipping test - Azure credentials not available")
		return
	}

	cost, err := provider.GetClusterCost(context.Background(), "test-cluster")
	assert.Error(t, err)
	assert.Nil(t, cost)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AzureProvider.GetClusterCost", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Cost Management")
}

func TestGetRecommendedVMSizes(t *testing.T) {
	tests := []struct {
		name         string
		gpuCount     int
		workloadType string
		minInstances int
	}{
		{
			name:         "CPU only",
			gpuCount:     0,
			workloadType: "general",
			minInstances: 3,
		},
		{
			name:         "Single GPU",
			gpuCount:     1,
			workloadType: "training",
			minInstances: 2,
		},
		{
			name:         "4 GPUs",
			gpuCount:     4,
			workloadType: "training",
			minInstances: 2,
		},
		{
			name:         "8 GPUs",
			gpuCount:     8,
			workloadType: "training",
			minInstances: 2,
		},
		{
			name:         "Many GPUs - default",
			gpuCount:     16,
			workloadType: "training",
			minInstances: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vms := GetRecommendedVMSizes(tt.gpuCount, tt.workloadType)
			assert.NotNil(t, vms)
			assert.GreaterOrEqual(t, len(vms), tt.minInstances)

			// Verify VM sizes start with "Standard_"
			for _, vm := range vms {
				assert.NotEmpty(t, vm)
				assert.Contains(t, vm, "Standard_")
			}
		})
	}
}

func TestGetDefaultNodePools(t *testing.T) {
	pools := GetDefaultNodePools()

	assert.NotNil(t, pools)
	assert.Len(t, pools, 2)

	// Check CPU pool
	cpuPool := pools[0]
	assert.Equal(t, "cpu-general", cpuPool.Name)
	assert.Equal(t, "Standard_D8s_v3", cpuPool.InstanceType)
	assert.Equal(t, 1, cpuPool.MinNodes)
	assert.Equal(t, 10, cpuPool.MaxNodes)
	assert.True(t, cpuPool.Autoscaling)
	assert.NotNil(t, cpuPool.Labels)
	assert.Contains(t, cpuPool.Labels, "quantum.io/node-type")
	assert.Contains(t, cpuPool.Labels, "kubernetes.azure.com/scalesetpriority")

	// Check GPU pool
	gpuPool := pools[1]
	assert.Equal(t, "gpu-a100", gpuPool.Name)
	assert.Equal(t, "Standard_ND96asr_v4", gpuPool.InstanceType)
	assert.Equal(t, 0, gpuPool.MinNodes)
	assert.Equal(t, 20, gpuPool.MaxNodes)
	assert.Equal(t, "nvidia-tesla-a100", gpuPool.GPUType)
	assert.Equal(t, 8, gpuPool.GPUCount)
	assert.True(t, gpuPool.Autoscaling)
	assert.NotNil(t, gpuPool.Labels)
	assert.Contains(t, gpuPool.Labels, "quantum.io/node-type")
	assert.Contains(t, gpuPool.Labels, "quantum.io/infiniband")
	assert.NotNil(t, gpuPool.Taints)
	assert.Len(t, gpuPool.Taints, 1)
}

func TestAzureProvider_ValidateClusterConfig(t *testing.T) {
	provider := &AzureProvider{
		subscriptionID: "test-sub-id",
		location:       "eastus",
		logger:         logrus.New(),
	}

	tests := []struct {
		name        string
		config      *cloud.ClusterConfig
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid config",
			config: &cloud.ClusterConfig{
				Name:              "test-cluster",
				KubernetesVersion: "1.28.3",
				Azure:             &cloud.AzureConfig{},
			},
			expectError: false,
		},
		{
			name: "missing cluster name",
			config: &cloud.ClusterConfig{
				KubernetesVersion: "1.28.3",
				Azure:             &cloud.AzureConfig{},
			},
			expectError: true,
			errorMsg:    "cluster name is required",
		},
		{
			name: "missing Azure config",
			config: &cloud.ClusterConfig{
				Name:              "test-cluster",
				KubernetesVersion: "1.28.3",
			},
			expectError: true,
			errorMsg:    "Azure configuration is required",
		},
		{
			name: "invalid kubernetes version",
			config: &cloud.ClusterConfig{
				Name:              "test-cluster",
				KubernetesVersion: "1.2",
				Azure:             &cloud.AzureConfig{},
			},
			expectError: true,
			errorMsg:    "invalid Kubernetes version format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := provider.ValidateClusterConfig(tt.config)

			if tt.expectError {
				assert.Error(t, err)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
