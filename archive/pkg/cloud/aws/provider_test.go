//go:build ignore

package aws

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
)

// skipIfNoAWS skips the test if AWS provider cannot be created
func skipIfNoAWS(t *testing.T) *AWSProvider {
	t.Helper()

	// Try to create AWS provider with a short timeout
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	// Create a minimal provider without trying to connect to AWS
	// This avoids the timeout issues when AWS services aren't available
	logger := logrus.New()
	logger.SetLevel(logrus.ErrorLevel) // Suppress warnings in tests

	cfg, err := createTestAWSConfig(ctx)
	if err != nil {
		t.Skipf("AWS config not available (expected in test environment): %v", err)
		return nil
	}

	provider := &AWSProvider{
		region:    "us-east-1",
		accountID: "test-account",
		config:    cfg,
		logger:    logger,
	}

	return provider
}

// createTestAWSConfig creates a minimal AWS config for testing
func createTestAWSConfig(ctx context.Context) (aws.Config, error) {
	// Load the default region without attempting to load credentials
	// This is faster than LoadDefaultConfig when credentials aren't available
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion("us-east-1"))
	if err != nil {
		return aws.Config{}, err
	}
	return cfg, nil
}

func TestNewAWSProvider(t *testing.T) {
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
			name:        "default region",
			region:      "",
			expectError: false,
		},
		{
			name:        "eu region",
			region:      "eu-central-1",
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := NewAWSProvider(tt.region)

			// AWS provider creation may fail if credentials are not available
			// In CI/CD, you'd mock the AWS config
			if err != nil {
				// If we get an error, it's likely due to missing credentials
				// which is expected in a test environment
				t.Logf("AWS provider creation failed (expected in test env): %v", err)
				return
			}

			assert.NotNil(t, provider)
			assert.NotNil(t, provider.logger)

			expectedRegion := tt.region
			if expectedRegion == "" {
				expectedRegion = "us-east-1"
			}
			assert.Equal(t, expectedRegion, provider.region)
		})
	}
}

func TestAWSProvider_CreateCluster(t *testing.T) {
	provider, err := NewAWSProvider("us-east-1")
	require.NoError(t, err)

	config := &cloud.ClusterConfig{
		Name:               "test-cluster",
		KubernetesVersion:  "1.28",
		Region:             "us-east-1",
		AWS:                &cloud.AWSConfig{},
	}

	err = provider.CreateCluster(context.Background(), config)
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AWSProvider.CreateCluster", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestAWSProvider_DeleteCluster(t *testing.T) {
	provider, err := NewAWSProvider("us-east-1")
	require.NoError(t, err)

	err = provider.DeleteCluster(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AWSProvider.DeleteCluster", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestAWSProvider_GetClusterStatus(t *testing.T) {
	provider := skipIfNoAWS(t)
	if provider == nil {
		return
	}

	status, err := provider.GetClusterStatus(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a NotImplementedError
	notImplErr, ok := err.(*cloud.NotImplementedError)
	assert.True(t, ok, "Error should be NotImplementedError")
	assert.Equal(t, "AWSProvider.GetClusterStatus", notImplErr.Method)
	assert.Contains(t, notImplErr.Message, "EKS SDK")

	// Status should still be returned with error info
	assert.NotNil(t, status)
	assert.Equal(t, "Unknown", status.Phase)
	assert.False(t, status.Ready)
	assert.Contains(t, status.ErrorMessage, "EKS SDK")
}

func TestAWSProvider_GetKubeConfig(t *testing.T) {
	provider := skipIfNoAWS(t)
	if provider == nil {
		return
	}

	kubeconfig, err := provider.GetKubeConfig(context.Background(), "test-cluster")
	assert.NoError(t, err)
	assert.Contains(t, kubeconfig, "test-cluster")
	assert.Contains(t, kubeconfig, "us-east-1")
	assert.Contains(t, kubeconfig, "update-kubeconfig")
}

func TestAWSProvider_ScaleNodePool(t *testing.T) {
	provider := skipIfNoAWS(t)
	if provider == nil {
		return
	}

	err := provider.ScaleNodePool(context.Background(), "test-cluster", "cpu-pool", 5)
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AWSProvider.ScaleNodePool", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Karpenter")
}

func TestAWSProvider_CreateParallelFS(t *testing.T) {
	provider := skipIfNoAWS(t)
	if provider == nil {
		return
	}

	config := &cloud.StorageConfig{
		EnableParallelFS: true,
		Capacity:         1200,
		Throughput:       500,
	}

	err := provider.CreateParallelFS(context.Background(), config)
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AWSProvider.CreateParallelFS", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Terraform")
}

func TestAWSProvider_DeleteParallelFS(t *testing.T) {
	provider := skipIfNoAWS(t)
	if provider == nil {
		return
	}

	err := provider.DeleteParallelFS(context.Background(), "fs-lustre-test")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AWSProvider.DeleteParallelFS", deprecatedErr.Method)
}

func TestAWSProvider_EnableHighPerformanceNetwork(t *testing.T) {
	provider := skipIfNoAWS(t)
	if provider == nil {
		return
	}

	err := provider.EnableHighPerformanceNetwork(context.Background(), "test-cluster")
	assert.Error(t, err)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AWSProvider.EnableHighPerformanceNetwork", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "EFA")
}

func TestAWSProvider_GetClusterCost(t *testing.T) {
	provider := skipIfNoAWS(t)
	if provider == nil {
		return
	}

	cost, err := provider.GetClusterCost(context.Background(), "test-cluster")
	assert.Error(t, err)
	assert.Nil(t, cost)

	// Check that it's a DeprecatedError
	deprecatedErr, ok := err.(*cloud.DeprecatedError)
	assert.True(t, ok, "Error should be DeprecatedError")
	assert.Equal(t, "AWSProvider.GetClusterCost", deprecatedErr.Method)
	assert.Contains(t, deprecatedErr.Message, "Cost Explorer")
}

func TestGetRecommendedInstanceTypes(t *testing.T) {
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
			instances := GetRecommendedInstanceTypes(tt.gpuCount, tt.workloadType)
			assert.NotNil(t, instances)
			assert.GreaterOrEqual(t, len(instances), tt.minInstances)

			// Verify instance types are not empty
			for _, instance := range instances {
				assert.NotEmpty(t, instance)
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
	assert.Equal(t, "m5.2xlarge", cpuPool.InstanceType)
	assert.Equal(t, 1, cpuPool.MinNodes)
	assert.Equal(t, 10, cpuPool.MaxNodes)
	assert.True(t, cpuPool.Autoscaling)
	assert.NotNil(t, cpuPool.Labels)
	assert.Contains(t, cpuPool.Labels, "quantum.io/node-type")

	// Check GPU pool
	gpuPool := pools[1]
	assert.Equal(t, "gpu-a100", gpuPool.Name)
	assert.Equal(t, "p4d.24xlarge", gpuPool.InstanceType)
	assert.Equal(t, 0, gpuPool.MinNodes)
	assert.Equal(t, 20, gpuPool.MaxNodes)
	assert.Equal(t, "nvidia-tesla-a100", gpuPool.GPUType)
	assert.Equal(t, 8, gpuPool.GPUCount)
	assert.True(t, gpuPool.Autoscaling)
	assert.NotNil(t, gpuPool.Labels)
	assert.NotNil(t, gpuPool.Taints)
	assert.Len(t, gpuPool.Taints, 1)
}

func TestAWSProvider_ValidateClusterConfig(t *testing.T) {
	provider := &AWSProvider{
		region: "us-east-1",
		logger: logrus.New(),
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
				KubernetesVersion: "1.28",
				AWS:               &cloud.AWSConfig{},
			},
			expectError: false,
		},
		{
			name: "missing cluster name",
			config: &cloud.ClusterConfig{
				KubernetesVersion: "1.28",
				AWS:               &cloud.AWSConfig{},
			},
			expectError: true,
			errorMsg:    "cluster name is required",
		},
		{
			name: "missing AWS config",
			config: &cloud.ClusterConfig{
				Name:              "test-cluster",
				KubernetesVersion: "1.28",
			},
			expectError: true,
			errorMsg:    "AWS configuration is required",
		},
		{
			name: "invalid kubernetes version",
			config: &cloud.ClusterConfig{
				Name:              "test-cluster",
				KubernetesVersion: "1.2",
				AWS:               &cloud.AWSConfig{},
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
