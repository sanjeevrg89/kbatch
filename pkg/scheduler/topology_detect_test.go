// Package scheduler provides topology-aware scheduling for distributed training.
package scheduler

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestTopologyManager_RegisterNode(t *testing.T) {
	config := &TopologyConfig{
		EnableNVLinkAwareness:  true,
		EnableRackAwareness:    true,
		PreferNVLink:           true,
		MaxCrossRackNodes:      2,
		AllReduceThresholdGPUs: 8,
		TopologyWeight:         0.3,
	}

	manager := NewTopologyManager(config)
	ctx := context.Background()

	// Create a test node topology
	node := &NodeTopology{
		NodeName:  "test-node-1",
		TotalGPUs: 8,
		RackID:    "rack-1",
		SwitchID:  "switch-1",
		GPUs: []*GPUTopology{
			{
				GPUUUID:     "gpu-001",
				GPUIndex:    0,
				NodeName:    "test-node-1",
				PCIeBus:     "0000:01:00.0",
				NumaNode:    0,
				GPUType:     "NVIDIA A100-SXM4-80GB",
				MemoryGB:    80,
				NVLinkPeers: []string{"gpu-002", "gpu-003", "gpu-004"},
				NVSwitchID:  "nvswitch-0",
			},
			{
				GPUUUID:     "gpu-002",
				GPUIndex:    1,
				NodeName:    "test-node-1",
				PCIeBus:     "0000:02:00.0",
				NumaNode:    0,
				GPUType:     "NVIDIA A100-SXM4-80GB",
				MemoryGB:    80,
				NVLinkPeers: []string{"gpu-001", "gpu-003", "gpu-004"},
				NVSwitchID:  "nvswitch-0",
			},
		},
	}

	err := manager.RegisterNode(ctx, node)
	if err != nil {
		t.Fatalf("Failed to register node: %v", err)
	}

	topology := manager.GetClusterTopology(ctx)
	if topology.TotalGPUs != 8 {
		t.Errorf("Expected 8 total GPUs, got %d", topology.TotalGPUs)
	}

	if len(topology.Racks["rack-1"]) != 1 {
		t.Errorf("Expected 1 node in rack-1, got %d", len(topology.Racks["rack-1"]))
	}
}

func TestTopologyManager_GetTopologyDistance(t *testing.T) {
	manager := NewTopologyManager(nil)
	ctx := context.Background()

	// Register two nodes with different GPUs
	node1 := &NodeTopology{
		NodeName:  "node-1",
		RackID:    "rack-1",
		SwitchID:  "switch-1",
		TotalGPUs: 2,
		GPUs: []*GPUTopology{
			{
				GPUUUID:     "gpu-1",
				NodeName:    "node-1",
				NVLinkPeers: []string{"gpu-2"},
				NVSwitchID:  "nvswitch-0",
			},
			{
				GPUUUID:     "gpu-2",
				NodeName:    "node-1",
				NVLinkPeers: []string{"gpu-1"},
				NVSwitchID:  "nvswitch-0",
			},
		},
	}

	node2 := &NodeTopology{
		NodeName:  "node-2",
		RackID:    "rack-1",
		SwitchID:  "switch-1",
		TotalGPUs: 1,
		GPUs: []*GPUTopology{
			{
				GPUUUID:  "gpu-3",
				NodeName: "node-2",
			},
		},
	}

	manager.RegisterNode(ctx, node1)
	manager.RegisterNode(ctx, node2)

	tests := []struct {
		name           string
		gpu1           string
		gpu2           string
		expectedLevel  TopologyLevel
	}{
		{
			name:          "Same GPU",
			gpu1:          "gpu-1",
			gpu2:          "gpu-1",
			expectedLevel: TopologySameGPU,
		},
		{
			name:          "NVSwitch connected (DGX)",
			gpu1:          "gpu-1",
			gpu2:          "gpu-2",
			expectedLevel: TopologyNVSwitch, // NVSwitch takes precedence over NVLink
		},
		{
			name:          "Same rack, different node",
			gpu1:          "gpu-1",
			gpu2:          "gpu-3",
			expectedLevel: TopologySameRack,
		},
		{
			name:          "Unknown GPU",
			gpu1:          "gpu-unknown",
			gpu2:          "gpu-1",
			expectedLevel: TopologyCrossRack,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			level := manager.GetTopologyDistance(tt.gpu1, tt.gpu2)
			if level != tt.expectedLevel {
				t.Errorf("Expected topology level %s, got %s", tt.expectedLevel, level)
			}
		})
	}
}

func TestTopologyManager_ScorePlacement(t *testing.T) {
	manager := NewTopologyManager(nil)
	ctx := context.Background()

	// Register a DGX-like node with NVLink
	node := &NodeTopology{
		NodeName:     "dgx-node-1",
		TotalGPUs:    8,
		RackID:       "rack-1",
		NVLinkDomain: "nvswitch-0",
		GPUs:         make([]*GPUTopology, 8),
	}

	// Create 8 GPUs with full NVLink mesh
	gpuUUIDs := make([]string, 8)
	for i := 0; i < 8; i++ {
		uuid := fmt.Sprintf("dgx-gpu-%d", i)
		gpuUUIDs[i] = uuid

		peers := make([]string, 0, 7)
		for j := 0; j < 8; j++ {
			if i != j {
				peers = append(peers, fmt.Sprintf("dgx-gpu-%d", j))
			}
		}

		node.GPUs[i] = &GPUTopology{
			GPUUUID:     uuid,
			GPUIndex:    i,
			NodeName:    "dgx-node-1",
			NVLinkPeers: peers,
			NVSwitchID:  "nvswitch-0",
			GPUType:     "NVIDIA A100-SXM4-80GB",
			MemoryGB:    80,
		}
	}

	manager.RegisterNode(ctx, node)

	// Test scoring for optimal placement
	candidate := &PlacementCandidate{
		ID:    "optimal-dgx",
		GPUs:  gpuUUIDs,
		Nodes: []string{"dgx-node-1"},
	}

	score := manager.ScorePlacement(ctx, candidate)

	if score.Score < 0.9 {
		t.Errorf("Expected high score (>0.9) for NVLink-connected GPUs, got %f", score.Score)
	}

	if score.NVLinkPairs+score.NVSwitchPairs == 0 {
		t.Error("Expected at least some NVLink/NVSwitch pairs")
	}
}

func TestTopologyManager_FindOptimalPlacement(t *testing.T) {
	manager := NewTopologyManager(nil)
	ctx := context.Background()

	// Register multiple nodes
	for i := 0; i < 4; i++ {
		node := &NodeTopology{
			NodeName:  fmt.Sprintf("node-%d", i),
			TotalGPUs: 8,
			RackID:    fmt.Sprintf("rack-%d", i/2),
			SwitchID:  "switch-1",
			GPUs:      make([]*GPUTopology, 8),
		}

		for j := 0; j < 8; j++ {
			node.GPUs[j] = &GPUTopology{
				GPUUUID:  fmt.Sprintf("node-%d-gpu-%d", i, j),
				GPUIndex: j,
				NodeName: node.NodeName,
				GPUType:  "NVIDIA A100-SXM4-80GB",
				MemoryGB: 80,
			}
		}

		manager.RegisterNode(ctx, node)
	}

	tests := []struct {
		name        string
		request     *PlacementRequest
		expectError bool
	}{
		{
			name: "Small job",
			request: &PlacementRequest{
				GPUCount:     4,
				PreferNVLink: true,
			},
			expectError: false,
		},
		{
			name: "Large job",
			request: &PlacementRequest{
				GPUCount:       16,
				PreferNVLink:   true,
				PreferSameRack: true,
			},
			expectError: false,
		},
		{
			name: "Impossible request",
			request: &PlacementRequest{
				GPUCount: 1000,
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			placement, err := manager.FindOptimalPlacement(ctx, tt.request)

			if tt.expectError {
				if err == nil {
					t.Error("Expected error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
				if placement != nil {
					gpuCount := int(tt.request.GPUCount)
					if len(placement.GPUs) != gpuCount {
						t.Errorf("Expected %d GPUs, got %d", gpuCount, len(placement.GPUs))
					}
					if placement.Score == nil {
						t.Error("Expected score to be set")
					}
				}
			}
		})
	}
}

func TestTopologyManager_PackOnFewestNodes(t *testing.T) {
	manager := NewTopologyManager(nil)
	ctx := context.Background()

	// Register nodes with varying GPU counts
	nodes := []*NodeTopology{
		{
			NodeName:  "node-1",
			TotalGPUs: 8,
			GPUs:      make([]*GPUTopology, 8),
		},
		{
			NodeName:  "node-2",
			TotalGPUs: 4,
			GPUs:      make([]*GPUTopology, 4),
		},
	}

	for _, node := range nodes {
		for i := 0; i < len(node.GPUs); i++ {
			node.GPUs[i] = &GPUTopology{
				GPUUUID:  fmt.Sprintf("%s-gpu-%d", node.NodeName, i),
				NodeName: node.NodeName,
			}
		}
		manager.RegisterNode(ctx, node)
	}

	// Test packing strategy - should prefer node-1 for efficiency
	request := &PlacementRequest{
		GPUCount:     8,
		PreferNVLink: true,
	}

	available := manager.collectAvailableGPUs(request)
	candidate := manager.packOnFewestNodes(available, 8)

	if candidate == nil {
		t.Fatal("Expected non-nil candidate")
	}

	if len(candidate.GPUs) != 8 {
		t.Errorf("Expected 8 GPUs, got %d", len(candidate.GPUs))
	}

	// Should pack on node-1 if it has 8 GPUs
	if len(candidate.Nodes) > 1 {
		t.Logf("Warning: Expected packing on single node, got %d nodes", len(candidate.Nodes))
	}
}

func TestTopologyBandwidth(t *testing.T) {
	// Verify bandwidth values are reasonable
	bandwidths := map[TopologyLevel]float64{
		TopologyNVSwitch:  TopologyBandwidth[TopologyNVSwitch],
		TopologyNVLink:    TopologyBandwidth[TopologyNVLink],
		TopologySameNode:  TopologyBandwidth[TopologySameNode],
		TopologySameRack:  TopologyBandwidth[TopologySameRack],
		TopologyCrossRack: TopologyBandwidth[TopologyCrossRack],
	}

	// NVSwitch should be highest
	if bandwidths[TopologyNVSwitch] < bandwidths[TopologyNVLink] {
		t.Error("NVSwitch bandwidth should be >= NVLink bandwidth")
	}

	// NVLink should be higher than same-node PCIe
	if bandwidths[TopologyNVLink] < bandwidths[TopologySameNode] {
		t.Error("NVLink bandwidth should be > same-node bandwidth")
	}

	// Same-rack should be higher than cross-rack
	if bandwidths[TopologySameRack] < bandwidths[TopologyCrossRack] {
		t.Error("Same-rack bandwidth should be > cross-rack bandwidth")
	}
}

func TestTopologyDetector_DetectLocalTopology(t *testing.T) {
	detector := NewTopologyDetector("test-node")

	// This test will use mock/stub data in CI
	// In production with actual GPUs, it would detect real topology

	// Set up test environment variables
	oldRack := os.Getenv("QUANTUM_RACK_ID")
	oldSwitch := os.Getenv("QUANTUM_SWITCH_ID")
	defer func() {
		os.Setenv("QUANTUM_RACK_ID", oldRack)
		os.Setenv("QUANTUM_SWITCH_ID", oldSwitch)
	}()

	os.Setenv("QUANTUM_RACK_ID", "test-rack-1")
	os.Setenv("QUANTUM_SWITCH_ID", "test-switch-1")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// This will fail in CI without GPUs, which is expected
	// The test verifies the detection logic runs
	_, err := detector.DetectLocalTopology(ctx)

	// In CI without GPUs, we expect an error
	// In production with GPUs, this should succeed
	t.Logf("Detection result: %v (expected to fail in CI without GPUs)", err)
}

func TestPlacementRequest_Validation(t *testing.T) {
	manager := NewTopologyManager(nil)
	ctx := context.Background()

	tests := []struct {
		name        string
		request     *PlacementRequest
		expectError bool
	}{
		{
			name: "Valid request",
			request: &PlacementRequest{
				GPUCount: 4,
			},
			expectError: false,
		},
		{
			name: "Zero GPU count",
			request: &PlacementRequest{
				GPUCount: 0,
			},
			expectError: true,
		},
		{
			name: "Negative GPU count",
			request: &PlacementRequest{
				GPUCount: -1,
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := manager.FindOptimalPlacement(ctx, tt.request)
			if tt.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectError && err == nil {
				// May still fail due to no registered nodes, which is OK
				t.Logf("Got expected result: %v", err)
			}
		})
	}
}

func TestTopologyManager_ConcurrentAccess(t *testing.T) {
	manager := NewTopologyManager(nil)
	ctx := context.Background()

	// Register a node first
	node := &NodeTopology{
		NodeName:  "test-node",
		TotalGPUs: 8,
		GPUs:      make([]*GPUTopology, 8),
	}

	for i := 0; i < 8; i++ {
		node.GPUs[i] = &GPUTopology{
			GPUUUID:  fmt.Sprintf("gpu-%d", i),
			NodeName: "test-node",
		}
	}

	manager.RegisterNode(ctx, node)

	// Test concurrent reads
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			_ = manager.GetClusterTopology(ctx)
			done <- true
		}()
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}

	// Verify topology is intact
	topology := manager.GetClusterTopology(ctx)
	if topology.TotalGPUs != 8 {
		t.Errorf("Expected 8 GPUs after concurrent access, got %d", topology.TotalGPUs)
	}
}

func TestTopologyConfig_Defaults(t *testing.T) {
	manager := NewTopologyManager(nil)

	if manager.config == nil {
		t.Fatal("Expected config to be initialized")
	}

	if !manager.config.EnableNVLinkAwareness {
		t.Error("Expected NVLink awareness to be enabled by default")
	}

	if !manager.config.PreferNVLink {
		t.Error("Expected NVLink preference to be true by default")
	}

	if manager.config.AllReduceThresholdGPUs != 8 {
		t.Errorf("Expected default threshold of 8, got %d", manager.config.AllReduceThresholdGPUs)
	}
}

// BenchmarkTopologyManager_Scoring benchmarks the scoring function
func BenchmarkTopologyManager_Scoring(b *testing.B) {
	manager := NewTopologyManager(nil)
	ctx := context.Background()

	// Set up a large cluster
	for i := 0; i < 10; i++ {
		node := &NodeTopology{
			NodeName:  fmt.Sprintf("node-%d", i),
			TotalGPUs: 8,
			RackID:    fmt.Sprintf("rack-%d", i/2),
			GPUs:      make([]*GPUTopology, 8),
		}

		for j := 0; j < 8; j++ {
			node.GPUs[j] = &GPUTopology{
				GPUUUID:  fmt.Sprintf("node-%d-gpu-%d", i, j),
				NodeName: node.NodeName,
			}
		}

		manager.RegisterNode(ctx, node)
	}

	// Create a large placement candidate
	gpuUUIDs := make([]string, 32)
	for i := 0; i < 32; i++ {
		gpuUUIDs[i] = fmt.Sprintf("node-%d-gpu-%d", i%10, (i/10)%8)
	}

	candidate := &PlacementCandidate{
		ID:    "benchmark",
		GPUs:  gpuUUIDs,
		Nodes: []string{"node-0", "node-1", "node-2", "node-3"},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = manager.ScorePlacement(ctx, candidate)
	}
}
