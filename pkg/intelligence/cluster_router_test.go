package intelligence

import (
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// helper to build a minimal JobSpec with GPU GRES.
func gpuSpec(gres string, nodes int, walltime time.Duration) *slurm.JobSpec {
	return &slurm.JobSpec{
		GRES:      gres,
		Nodes:     nodes,
		TimeLimit: walltime,
	}
}

func TestSingleEligibleCluster(t *testing.T) {
	clusters := []ClusterInfo{
		{
			Name:          "cluster-a",
			Provider:      "aws",
			Region:        "us-east-1",
			AvailableGPUs: map[string]int{"a100": 8},
			GPUPricePerHr: 3.00,
			Latency:       "local",
			Features:      []string{"nvlink"},
		},
	}

	spec := gpuSpec("gpu:a100:4", 1, 2*time.Hour)
	result := RouteWorkload(spec, slurm.WorkloadTypePyTorch, clusters)

	if result.RecommendedCluster != "cluster-a" {
		t.Errorf("expected cluster-a, got %s", result.RecommendedCluster)
	}
	if len(result.Alternatives) != 0 {
		t.Errorf("expected 0 alternatives for single cluster, got %d", len(result.Alternatives))
	}
}

func TestMultiClusterCostOptimization(t *testing.T) {
	clusters := []ClusterInfo{
		{
			Name:          "expensive",
			Provider:      "azure",
			Region:        "eastus",
			AvailableGPUs: map[string]int{"a100": 16},
			GPUPricePerHr: 5.00,
			Latency:       "local",
			Features:      []string{"nvlink"},
		},
		{
			Name:          "cheap",
			Provider:      "lambda",
			Region:        "us-tx-3",
			AvailableGPUs: map[string]int{"a100": 16},
			GPUPricePerHr: 1.10,
			Latency:       "local",
			Features:      []string{"nvlink"},
		},
	}

	spec := gpuSpec("gpu:a100:8", 1, 2*time.Hour)
	result := RouteWorkload(spec, slurm.WorkloadTypePyTorch, clusters)

	if result.RecommendedCluster != "cheap" {
		t.Errorf("expected cheap cluster, got %s", result.RecommendedCluster)
	}
	if result.EstimatedCost >= 5.00*8 {
		t.Errorf("expected cost below expensive cluster, got %.2f", result.EstimatedCost)
	}
}

func TestMPIRequiresInfiniBand(t *testing.T) {
	clusters := []ClusterInfo{
		{
			Name:          "no-ib",
			Provider:      "aws",
			AvailableGPUs: map[string]int{"a100": 16},
			GPUPricePerHr: 2.00,
			Latency:       "local",
			Features:      []string{"nvlink"},
		},
		{
			Name:          "has-ib",
			Provider:      "coreweave",
			AvailableGPUs: map[string]int{"a100": 16},
			GPUPricePerHr: 2.50,
			Latency:       "regional",
			Features:      []string{"nvlink", "infiniband", "rdma"},
		},
	}

	spec := gpuSpec("gpu:a100:4", 2, 1*time.Hour)
	result := RouteWorkload(spec, slurm.WorkloadTypeMPI, clusters)

	if result.RecommendedCluster != "has-ib" {
		t.Errorf("MPI should route to InfiniBand cluster, got %s", result.RecommendedCluster)
	}
}

func TestSpotPreference(t *testing.T) {
	clusters := []ClusterInfo{
		{
			Name:          "on-demand",
			Provider:      "aws",
			AvailableGPUs: map[string]int{"a100": 8},
			GPUPricePerHr: 3.00,
			SpotAvailable: false,
			Latency:       "local",
			Features:      []string{"nvlink"},
		},
		{
			Name:          "spot-cluster",
			Provider:      "gcp",
			AvailableGPUs: map[string]int{"a100": 8},
			GPUPricePerHr: 3.00,
			SpotAvailable: true,
			SpotPrice:     1.05,
			Latency:       "local",
			Features:      []string{"nvlink"},
		},
	}

	// Long-running checkpointable job should prefer spot.
	spec := gpuSpec("gpu:a100:4", 1, 8*time.Hour)
	result := RouteWorkload(spec, slurm.WorkloadTypePyTorch, clusters)

	if result.RecommendedCluster != "spot-cluster" {
		t.Errorf("expected spot-cluster for checkpointable long job, got %s", result.RecommendedCluster)
	}
	// Effective price should use spot rate.
	expectedCost := 1.05 * 4
	if result.EstimatedCost != expectedCost {
		t.Errorf("expected estimated cost %.2f (spot), got %.2f", expectedCost, result.EstimatedCost)
	}
}

func TestNoEligibleCluster(t *testing.T) {
	clusters := []ClusterInfo{
		{
			Name:          "small",
			Provider:      "aws",
			AvailableGPUs: map[string]int{"a100": 2},
			GPUPricePerHr: 3.00,
			Latency:       "local",
		},
	}

	// Request more GPUs than available.
	spec := gpuSpec("gpu:a100:8", 1, 1*time.Hour)
	result := RouteWorkload(spec, slurm.WorkloadTypePyTorch, clusters)

	if result.RecommendedCluster != "" {
		t.Errorf("expected no recommended cluster, got %s", result.RecommendedCluster)
	}
	if result.Reason == "" {
		t.Error("expected a reason explaining why no cluster was eligible")
	}
}

func TestInferenceLatencyPriority(t *testing.T) {
	clusters := []ClusterInfo{
		{
			Name:          "far-cheap",
			Provider:      "lambda",
			AvailableGPUs: map[string]int{"a100": 8},
			GPUPricePerHr: 1.00,
			Latency:       "cross-region",
			Features:      []string{"nvlink"},
		},
		{
			Name:          "local-pricey",
			Provider:      "aws",
			AvailableGPUs: map[string]int{"a100": 8},
			GPUPricePerHr: 3.00,
			Latency:       "local",
			Features:      []string{"nvlink"},
		},
	}

	spec := gpuSpec("gpu:a100:2", 1, 24*time.Hour)
	result := RouteWorkload(spec, slurm.WorkloadTypevLLM, clusters)

	// Inference should prefer local latency even if more expensive.
	if result.RecommendedCluster != "local-pricey" {
		t.Errorf("inference should prefer local-latency cluster, got %s", result.RecommendedCluster)
	}
}

func TestLargeTrainingNVLinkRequirement(t *testing.T) {
	clusters := []ClusterInfo{
		{
			Name:          "no-nvlink",
			Provider:      "aws",
			AvailableGPUs: map[string]int{"a100": 64},
			GPUPricePerHr: 2.00,
			Latency:       "local",
			Features:      []string{"infiniband"},
		},
		{
			Name:          "has-nvlink",
			Provider:      "coreweave",
			AvailableGPUs: map[string]int{"a100": 64},
			GPUPricePerHr: 2.50,
			Latency:       "local",
			Features:      []string{"nvlink", "infiniband"},
		},
	}

	// >32 GPUs triggers large training rule.
	spec := gpuSpec("gpu:a100:8", 8, 4*time.Hour)
	result := RouteWorkload(spec, slurm.WorkloadTypePyTorch, clusters)

	if result.RecommendedCluster != "has-nvlink" {
		t.Errorf("large training (>32 GPUs) should require NVLink, got %s", result.RecommendedCluster)
	}
}

func TestAlternativeRanking(t *testing.T) {
	clusters := []ClusterInfo{
		{
			Name:          "cluster-1",
			Provider:      "aws",
			AvailableGPUs: map[string]int{"h100": 16},
			GPUPricePerHr: 4.76,
			Latency:       "local",
			Features:      []string{"nvlink", "efa"},
		},
		{
			Name:          "cluster-2",
			Provider:      "coreweave",
			AvailableGPUs: map[string]int{"h100": 16},
			GPUPricePerHr: 2.49,
			Latency:       "regional",
			Features:      []string{"nvlink", "infiniband"},
		},
		{
			Name:          "cluster-3",
			Provider:      "gcp",
			AvailableGPUs: map[string]int{"h100": 16},
			GPUPricePerHr: 4.54,
			Latency:       "local",
			Features:      []string{"nvlink"},
		},
		{
			Name:          "cluster-4",
			Provider:      "lambda",
			AvailableGPUs: map[string]int{"h100": 16},
			GPUPricePerHr: 2.49,
			Latency:       "cross-region",
			Features:      []string{"nvlink"},
		},
	}

	spec := gpuSpec("gpu:h100:4", 1, 2*time.Hour)
	result := RouteWorkload(spec, slurm.WorkloadTypePyTorch, clusters)

	if result.RecommendedCluster == "" {
		t.Fatal("expected a recommended cluster")
	}

	// Should have alternatives (up to 3).
	if len(result.Alternatives) == 0 {
		t.Error("expected at least one alternative")
	}
	if len(result.Alternatives) > 3 {
		t.Errorf("expected at most 3 alternatives, got %d", len(result.Alternatives))
	}

	// Alternatives should not include the recommended cluster.
	for _, alt := range result.Alternatives {
		if alt.Cluster == result.RecommendedCluster {
			t.Errorf("alternatives should not include recommended cluster %s", result.RecommendedCluster)
		}
	}
}
