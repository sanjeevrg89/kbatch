package gcp

import (
	"context"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
)

func TestNewGCPProvider(t *testing.T) {
	tests := []struct {
		name      string
		projectID string
		region    string
		zone      string
		expectError bool
	}{
		{
			name:      "valid config",
			projectID: "test-project",
			region:    "us-west1",
			zone:      "us-west1-a",
			expectError: false,
		},
		{
			name:      "default region and zone",
			projectID: "test-project",
			region:    "",
			zone:      "",
			expectError: false,
		},
		{
			name:      "europe region",
			projectID: "test-project",
			region:    "europe-west1",
			zone:      "europe-west1-b",
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := NewGCPProvider(tt.projectID, tt.region, tt.zone)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, provider)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, provider)
				assert.NotNil(t, provider.logger)
				assert.Equal(t, tt.projectID, provider.projectID)

				expectedRegion := tt.region
				if expectedRegion == "" {
					expectedRegion = "us-central1"
				}
				assert.Equal(t, expectedRegion, provider.region)

				expectedZone := tt.zone
				if expectedZone == "" {
					expectedZone = "us-central1-a"
				}
				assert.Equal(t, expectedZone, provider.zone)
			}
		})
	}
}

func TestGCPProvider_CreateCluster(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

	config := &cloud.ClusterConfig{
		Name:              "test-cluster",
		KubernetesVersion: "1.28.3-gke.1500",
		Region:            "us-central1",
		GCP:               &cloud.GCPConfig{},
	}

	err = provider.CreateCluster(context.Background(), config)
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "GCPProvider.CreateCluster", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestGCPProvider_DeleteCluster(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

	err = provider.DeleteCluster(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "GCPProvider.DeleteCluster", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestGCPProvider_GetClusterStatus(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

	status, err := provider.GetClusterStatus(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a NotImplementedError
	notImplErr, ok := err.(*cloud.NotImplementedError)
	assert.True(t, ok, "Error should be NotImplementedError")
	assert.Equal(t, "GCPProvider.GetClusterStatus", notImplErr.Method)
	assert.Contains(t, notImplErr.Message, "container SDK")

	// Status should still be returned with error info
	assert.NotNil(t, status)
	assert.Equal(t, "Unknown", status.Phase)
	assert.False(t, status.Ready)
	assert.Contains(t, status.ErrorMessage, "container SDK")
}

func TestGCPProvider_GetKubeConfig(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

	kubeconfig, err := provider.GetKubeConfig(context.Background(), "test-cluster")
	assert.NoError(t, err)
	assert.Contains(t, kubeconfig, "test-cluster")
	assert.Contains(t, kubeconfig, "test-project")
	assert.Contains(t, kubeconfig, "us-central1")
	assert.Contains(t, kubeconfig, "get-credentials")
}

func TestGCPProvider_ScaleNodePool(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

	err = provider.ScaleNodePool(context.Background(), "test-cluster", "cpu-pool", 5)
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "GCPProvider.ScaleNodePool", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "autoscaler")
}

func TestGCPProvider_CreateParallelFS(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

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
	assert.Equal(t, "GCPProvider.CreateParallelFS", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestGCPProvider_DeleteParallelFS(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

	err = provider.DeleteParallelFS(context.Background(), "filestore-test")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "GCPProvider.DeleteParallelFS", deprecatedErr.Method)
}

func TestGCPProvider_EnableHighPerformanceNetwork(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

	err = provider.EnableHighPerformanceNetwork(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "GCPProvider.EnableHighPerformanceNetwork", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "GPUDirect")
}

func TestGCPProvider_GetClusterCost(t *testing.T) {
	provider, err := NewGCPProvider("test-project", "us-central1", "us-central1-a")
	require.NoError(t, err)

	cost, err := provider.GetClusterCost(context.Background(), "test-cluster")
	assert.Error(t, err)
	assert.Nil(t, cost)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "GCPProvider.GetClusterCost", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Billing API")
}

func TestGetRecommendedMachineTypes(t *testing.T) {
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
			machines := GetRecommendedMachineTypes(tt.gpuCount, tt.workloadType)
			assert.NotNil(t, machines)
			assert.GreaterOrEqual(t, len(machines), tt.minInstances)

			// Verify machine types are not empty
			for _, machine := range machines {
				assert.NotEmpty(t, machine)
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
	assert.Equal(t, "n2-standard-8", cpuPool.InstanceType)
	assert.Equal(t, 1, cpuPool.MinNodes)
	assert.Equal(t, 10, cpuPool.MaxNodes)
	assert.True(t, cpuPool.Autoscaling)
	assert.NotNil(t, cpuPool.Labels)
	assert.Contains(t, cpuPool.Labels, "taksha.io/node-type")
	assert.Contains(t, cpuPool.Labels, "cloud.google.com/gke-preemptible")

	// Check GPU pool
	gpuPool := pools[1]
	assert.Equal(t, "gpu-a100", gpuPool.Name)
	assert.Equal(t, "a2-highgpu-8g", gpuPool.InstanceType)
	assert.Equal(t, 0, gpuPool.MinNodes)
	assert.Equal(t, 20, gpuPool.MaxNodes)
	assert.Equal(t, "nvidia-tesla-a100", gpuPool.GPUType)
	assert.Equal(t, 8, gpuPool.GPUCount)
	assert.True(t, gpuPool.Autoscaling)
	assert.NotNil(t, gpuPool.Labels)
	assert.Contains(t, gpuPool.Labels, "taksha.io/node-type")
	assert.Contains(t, gpuPool.Labels, "taksha.io/gpu-direct")
	assert.NotNil(t, gpuPool.Taints)
	assert.Len(t, gpuPool.Taints, 1)
}

func TestGCPProvider_ValidateClusterConfig(t *testing.T) {
	provider := &GCPProvider{
		projectID: "test-project",
		region:    "us-central1",
		zone:      "us-central1-a",
		logger:    logrus.New(),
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
				KubernetesVersion: "1.28.3-gke.1500",
				GCP:               &cloud.GCPConfig{},
			},
			expectError: false,
		},
		{
			name: "missing cluster name",
			config: &cloud.ClusterConfig{
				KubernetesVersion: "1.28.3-gke.1500",
				GCP:               &cloud.GCPConfig{},
			},
			expectError: true,
			errorMsg:    "cluster name is required",
		},
		{
			name: "missing GCP config",
			config: &cloud.ClusterConfig{
				Name:              "test-cluster",
				KubernetesVersion: "1.28.3-gke.1500",
			},
			expectError: true,
			errorMsg:    "GCP configuration is required",
		},
		{
			name: "invalid kubernetes version",
			config: &cloud.ClusterConfig{
				Name:              "test-cluster",
				KubernetesVersion: "1.2",
				GCP:               &cloud.GCPConfig{},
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
