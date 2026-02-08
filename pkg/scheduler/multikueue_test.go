// Package scheduler provides tests for MultiKueue functionality
package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewMultiKueueManager(t *testing.T) {
	config := &MultiKueueConfig{
		Enabled:          true,
		DispatchStrategy: StrategyLeastLoaded,
		WorkerClusters: []WorkerCluster{
			{Name: "cluster-1", Region: "us-east-1", Priority: 1},
		},
	}

	manager := NewMultiKueueManager(config)

	assert.NotNil(t, manager)
	assert.NotNil(t, manager.clusters)
	assert.NotNil(t, manager.workloadQueue)
	assert.Equal(t, config, manager.config)
	assert.Equal(t, 0, manager.roundRobinIdx)
	assert.Contains(t, manager.clusters, "cluster-1")
}

func TestNewMultiKueueManager_NilConfig(t *testing.T) {
	manager := NewMultiKueueManager(nil)

	assert.NotNil(t, manager)
	assert.NotNil(t, manager.config)
	assert.True(t, manager.config.Enabled)
	assert.Equal(t, StrategyLeastLoaded, manager.config.DispatchStrategy)
}

func TestMultiKueueManager_RegisterCluster(t *testing.T) {
	manager := NewMultiKueueManager(nil)
	ctx := context.Background()

	cluster := &WorkerCluster{
		Name:     "test-cluster",
		Region:   "us-west-2",
		Provider: "aws",
		Priority: 10,
		Weight:   100,
		Labels: map[string]string{
			"env": "production",
		},
		Capacity: ClusterResourceCapacity{
			TotalGPUs: 160,
			AvailableGPUs: 160,
		},
	}

	err := manager.RegisterCluster(ctx, cluster)

	assert.NoError(t, err)
	assert.Contains(t, manager.clusters, "test-cluster")
	assert.Equal(t, ClusterConnected, manager.clusters["test-cluster"].Status)
	assert.False(t, manager.clusters["test-cluster"].LastHealthCheck.IsZero())
}

func TestMultiKueueManager_RegisterCluster_EmptyName(t *testing.T) {
	manager := NewMultiKueueManager(nil)
	ctx := context.Background()

	cluster := &WorkerCluster{
		Name: "",
	}

	err := manager.RegisterCluster(ctx, cluster)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cluster name is required")
}

func TestMultiKueueManager_UpdateClusterCapacity(t *testing.T) {
	manager := NewMultiKueueManager(nil)
	ctx := context.Background()

	// Register cluster first
	cluster := &WorkerCluster{
		Name: "test-cluster",
	}
	manager.RegisterCluster(ctx, cluster)

	newCapacity := ClusterResourceCapacity{
		TotalGPUs:     320,
		AvailableGPUs: 300,
		TotalCPU:      100000,
		AvailableCPU:  80000,
	}

	err := manager.UpdateClusterCapacity(ctx, "test-cluster", newCapacity)

	assert.NoError(t, err)
	assert.Equal(t, newCapacity, manager.clusters["test-cluster"].Capacity)
}

func TestMultiKueueManager_UpdateClusterCapacity_NotFound(t *testing.T) {
	manager := NewMultiKueueManager(nil)
	ctx := context.Background()

	err := manager.UpdateClusterCapacity(ctx, "non-existent", ClusterResourceCapacity{})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cluster not found")
}

func TestMultiKueueManager_DispatchWorkload(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		DispatchStrategy: StrategyLeastLoaded,
		WorkerClusters: []WorkerCluster{
			{
				Name: "cluster-1",
				Capacity: ClusterResourceCapacity{
					AvailableGPUs: 64,
					AvailableCPU:  50000,
					AvailableMemory: 400000,
					GPUTypes: map[string]int{"a100": 64},
				},
			},
		},
	})
	ctx := context.Background()

	workload := &QueuedWorkload{
		ID:       "workload-1",
		Name:     "test-workload",
		Priority: 1000,
		Resources: WorkloadResources{
			GPUs:          8,
			CPUMillicores: 8000,
			MemoryBytes:   64000,
		},
		Constraints: WorkloadConstraints{},
	}

	result, err := manager.DispatchWorkload(ctx, workload)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "workload-1", result.WorkloadID)
	assert.Equal(t, "cluster-1", result.ClusterName)
	assert.Equal(t, StrategyLeastLoaded, result.Strategy)
	assert.Equal(t, WorkloadDispatched, workload.Status)
	assert.Equal(t, "cluster-1", workload.AssignedCluster)
}

func TestMultiKueueManager_DispatchWorkload_NoEligibleClusters(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{
				Name: "cluster-1",
				Status: ClusterDisconnected,
			},
		},
	})
	ctx := context.Background()

	workload := &QueuedWorkload{
		ID: "workload-1",
		Resources: WorkloadResources{
			GPUs: 8,
		},
	}

	result, err := manager.DispatchWorkload(ctx, workload)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "no eligible clusters")
	assert.Equal(t, WorkloadRejected, workload.Status)
}

func TestMultiKueueManager_DispatchWorkload_ExcludedCluster(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{
				Name: "cluster-1",
				Capacity: ClusterResourceCapacity{
					AvailableGPUs: 64,
				},
			},
		},
	})
	ctx := context.Background()

	workload := &QueuedWorkload{
		ID: "workload-1",
		Resources: WorkloadResources{
			GPUs: 8,
		},
		Constraints: WorkloadConstraints{
			ExcludedClusters: []string{"cluster-1"},
		},
	}

	result, err := manager.DispatchWorkload(ctx, workload)

	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestMultiKueueManager_DispatchWorkload_RequiredLabels(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{
				Name: "cluster-1",
				Labels: map[string]string{
					"env": "test",
				},
				Capacity: ClusterResourceCapacity{
					AvailableGPUs: 64,
				},
			},
		},
	})
	ctx := context.Background()

	workload := &QueuedWorkload{
		ID: "workload-1",
		Resources: WorkloadResources{
			GPUs: 8,
		},
		Constraints: WorkloadConstraints{
			RequiredLabels: map[string]string{
				"env": "production",
			},
		},
	}

	result, err := manager.DispatchWorkload(ctx, workload)

	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestMultiKueueManager_DispatchWorkload_PreferredCluster(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		DispatchStrategy: StrategyLeastLoaded,
		WorkerClusters: []WorkerCluster{
			{
				Name: "preferred-cluster",
				Priority: 1,
				Capacity: ClusterResourceCapacity{
					AvailableGPUs: 32,
				},
			},
			{
				Name: "other-cluster",
				Priority: 10,
				Capacity: ClusterResourceCapacity{
					AvailableGPUs: 64,
				},
			},
		},
	})
	ctx := context.Background()

	workload := &QueuedWorkload{
		ID: "workload-1",
		Resources: WorkloadResources{
			GPUs: 8,
		},
		Constraints: WorkloadConstraints{
			PreferredClusters: []string{"preferred-cluster"},
		},
	}

	result, err := manager.DispatchWorkload(ctx, workload)

	assert.NoError(t, err)
	assert.Equal(t, "preferred-cluster", result.ClusterName)
}

func TestMultiKueueManager_CreateAdmissionCheck(t *testing.T) {
	manager := NewMultiKueueManager(nil)
	ctx := context.Background()

	check := &AdmissionCheck{
		Name:              "multikueue-check",
		ControllerName:    "kueue.x-k8s.io/multikueue",
		RetryDelayMinutes: 5,
		ClusterQueues:     []string{"cluster-1", "cluster-2"},
	}

	err := manager.CreateAdmissionCheck(ctx, check)

	assert.NoError(t, err)
	assert.Contains(t, manager.admissionChecks, "multikueue-check")
}

func TestMultiKueueManager_CreateAdmissionCheck_DefaultController(t *testing.T) {
	manager := NewMultiKueueManager(nil)
	ctx := context.Background()

	check := &AdmissionCheck{
		Name: "test-check",
	}

	err := manager.CreateAdmissionCheck(ctx, check)

	assert.NoError(t, err)
	assert.Equal(t, "kueue.x-k8s.io/multikueue", manager.admissionChecks["test-check"].ControllerName)
}

func TestMultiKueueManager_CreateAdmissionCheck_EmptyName(t *testing.T) {
	manager := NewMultiKueueManager(nil)
	ctx := context.Background()

	check := &AdmissionCheck{
		Name: "",
	}

	err := manager.CreateAdmissionCheck(ctx, check)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "admission check name is required")
}

func TestMultiKueueManager_GetClusterStatus(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{
				Name:     "cluster-1",
				Region:   "us-east-1",
				Provider: "aws",
				Priority: 10,
				Capacity: ClusterResourceCapacity{
					TotalGPUs:     160,
					AvailableGPUs: 120,
				},
			},
		},
	})
	ctx := context.Background()

	statuses := manager.GetClusterStatus(ctx)

	assert.Len(t, statuses, 1)
	assert.Equal(t, "cluster-1", statuses[0].Name)
	assert.Equal(t, "us-east-1", statuses[0].Region)
	assert.Equal(t, "aws", statuses[0].Provider)
	assert.Equal(t, ClusterConnected, statuses[0].ConnectionStatus)
	assert.Equal(t, 120, statuses[0].AvailableGPUs)
	assert.Equal(t, 160, statuses[0].TotalGPUs)
}

func TestMultiKueueManager_SelectLeastLoaded(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{
				Name: "busy-cluster",
				Capacity: ClusterResourceCapacity{
					TotalGPUs:     160,
					AvailableGPUs: 16, // Only 10% available
					TotalCPU:      100000,
					AvailableCPU:  10000,
					TotalMemory:   800000,
					AvailableMemory: 80000,
				},
			},
			{
				Name: "empty-cluster",
				Capacity: ClusterResourceCapacity{
					TotalGPUs:     160,
					AvailableGPUs: 160, // 100% available
					TotalCPU:      100000,
					AvailableCPU:  100000,
					TotalMemory:   800000,
					AvailableMemory: 800000,
				},
			},
		},
	})

	workload := &QueuedWorkload{
		Resources: WorkloadResources{
			GPUs: 8,
		},
	}

	selected := manager.selectLeastLoaded(
		[]*WorkerCluster{
			manager.clusters["busy-cluster"],
			manager.clusters["empty-cluster"],
		},
		workload,
	)

	assert.NotNil(t, selected)
	assert.Equal(t, "empty-cluster", selected.Name)
}

func TestMultiKueueManager_SelectRoundRobin(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{Name: "cluster-1"},
			{Name: "cluster-2"},
			{Name: "cluster-3"},
		},
	})

	clusters := []*WorkerCluster{
		manager.clusters["cluster-1"],
		manager.clusters["cluster-2"],
		manager.clusters["cluster-3"],
	}

	// First selection
	selected := manager.selectRoundRobin(clusters)
	assert.Equal(t, "cluster-1", selected.Name)
	assert.Equal(t, 1, manager.roundRobinIdx)

	// Second selection
	selected = manager.selectRoundRobin(clusters)
	assert.Equal(t, "cluster-2", selected.Name)
	assert.Equal(t, 2, manager.roundRobinIdx)

	// Third selection
	selected = manager.selectRoundRobin(clusters)
	assert.Equal(t, "cluster-3", selected.Name)
	assert.Equal(t, 3, manager.roundRobinIdx)

	// Fourth selection - should wrap around
	selected = manager.selectRoundRobin(clusters)
	assert.Equal(t, "cluster-1", selected.Name)
}

func TestMultiKueueManager_SelectWeighted(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{
				Name:   "light-cluster",
				Weight: 10,
			},
			{
				Name:   "heavy-cluster",
				Weight: 90,
			},
		},
	})

	clusters := []*WorkerCluster{
		manager.clusters["light-cluster"],
		manager.clusters["heavy-cluster"],
	}

	// With 90% weight, should mostly select heavy-cluster
	heavyCount := 0
	for i := 0; i < 10; i++ {
		selected := manager.selectWeighted(clusters)
		if selected.Name == "heavy-cluster" {
			heavyCount++
		}
	}

	assert.Greater(t, heavyCount, 5) // Should be biased towards heavy cluster
}

func TestMultiKueueManager_SelectCostOptimized(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{
				Name:     "expensive-cluster",
				Provider: "azure",
				Region:   "eu-west-1",
			},
			{
				Name:     "cheap-cluster",
				Provider: "lambda",
				Region:   "us-east-1",
			},
		},
	})

	clusters := []*WorkerCluster{
		manager.clusters["expensive-cluster"],
		manager.clusters["cheap-cluster"],
	}

	selected := manager.selectCostOptimized(clusters, &QueuedWorkload{})

	assert.Equal(t, "cheap-cluster", selected.Name)
}

func TestMultiKueueManager_SelectResourceFit(t *testing.T) {
	manager := NewMultiKueueManager(&MultiKueueConfig{
		WorkerClusters: []WorkerCluster{
			{
				Name: "large-cluster",
				Capacity: ClusterResourceCapacity{
					TotalGPUs:     320,
					AvailableGPUs: 320,
				},
			},
			{
				Name: "small-cluster",
				Capacity: ClusterResourceCapacity{
					TotalGPUs:     32,
					AvailableGPUs: 32,
				},
			},
		},
	})

	workload := &QueuedWorkload{
		Resources: WorkloadResources{
			GPUs: 16,
		},
	}

	clusters := []*WorkerCluster{
		manager.clusters["large-cluster"],
		manager.clusters["small-cluster"],
	}

	// Small cluster should be selected (tighter fit, less waste)
	selected := manager.selectResourceFit(clusters, workload)

	assert.Equal(t, "small-cluster", selected.Name)
}

func TestGenerateMultiKueueManifests(t *testing.T) {
	config := &MultiKueueConfig{
		AdmissionCheckName: "multikueue-admission",
		WorkerClusters: []WorkerCluster{
			{Name: "cluster-1"},
			{Name: "cluster-2"},
		},
	}

	manifests := GenerateMultiKueueManifests(config)

	assert.NotNil(t, manifests)
	assert.Contains(t, manifests, "admissionCheck")
	assert.Contains(t, manifests, "multiKueueConfig")
	assert.Contains(t, manifests, "cluster-cluster-1")
	assert.Contains(t, manifests, "cluster-cluster-2")

	// Verify admission check
	ac := manifests["admissionCheck"].(map[string]interface{})
	assert.Equal(t, "multikueue-admission", ac["metadata"].(map[string]interface{})["name"])

	// Verify cluster config
	mkConfig := manifests["multiKueueConfig"].(map[string]interface{})
	assert.Equal(t, "quantum-multikueue", mkConfig["metadata"].(map[string]interface{})["name"])
}

func TestDispatchStrategy_String(t *testing.T) {
	tests := []struct {
		strategy DispatchStrategy
		expected string
	}{
		{StrategyLeastLoaded, "least-loaded"},
		{StrategyRoundRobin, "round-robin"},
		{StrategyWeighted, "weighted"},
		{StrategyCostOptimized, "cost-optimized"},
		{StrategyLatencyOptimized, "latency-optimized"},
		{StrategyResourceFit, "resource-fit"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.strategy))
		})
	}
}

func TestClusterConnectionStatus_String(t *testing.T) {
	tests := []struct {
		status   ClusterConnectionStatus
		expected string
	}{
		{ClusterConnected, "connected"},
		{ClusterDisconnected, "disconnected"},
		{ClusterDegraded, "degraded"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.status))
		})
	}
}

func TestWorkloadDispatchStatus_String(t *testing.T) {
	tests := []struct {
		status   WorkloadDispatchStatus
		expected string
	}{
		{WorkloadPending, "pending"},
		{WorkloadDispatched, "dispatched"},
		{WorkloadAdmitted, "admitted"},
		{WorkloadRejected, "rejected"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.status))
		})
	}
}

func TestElasticPolicy_String(t *testing.T) {
	tests := []struct {
		policy   ElasticPolicy
		expected string
	}{
		{ElasticManual, "manual"},
		{ElasticAuto, "auto"},
		{ElasticSpotAware, "spot-aware"},
		{ElasticCostAware, "cost-aware"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.policy))
		})
	}
}

func TestMax_Int64(t *testing.T) {
	tests := []struct {
		a, b     int64
		expected int64
	}{
		{100, 50, 100},
		{50, 100, 100},
		{-10, -20, -10},
		{0, 0, 0},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			result := max(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}
