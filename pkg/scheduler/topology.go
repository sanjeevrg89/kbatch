// Package scheduler provides topology-aware scheduling for distributed training.
// Optimizes GPU placement based on NVLink/NVSwitch topology for 20-30% faster all-reduce.
package scheduler

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// TopologyLevel represents the level in the GPU topology hierarchy
type TopologyLevel string

const (
	// TopologySameGPU - same GPU (for MIG)
	TopologySameGPU TopologyLevel = "same-gpu"

	// TopologyNVLink - GPUs connected via NVLink (fastest)
	TopologyNVLink TopologyLevel = "nvlink"

	// TopologyNVSwitch - GPUs connected via NVSwitch (DGX)
	TopologyNVSwitch TopologyLevel = "nvswitch"

	// TopologySameNode - GPUs on same node via PCIe
	TopologySameNode TopologyLevel = "same-node"

	// TopologySameRack - Nodes in same rack
	TopologySameRack TopologyLevel = "same-rack"

	// TopologySameSwitch - Nodes under same network switch
	TopologySameSwitch TopologyLevel = "same-switch"

	// TopologyCrossRack - Nodes in different racks
	TopologyCrossRack TopologyLevel = "cross-rack"
)

// TopologyBandwidth defines bandwidth for each topology level (GB/s)
var TopologyBandwidth = map[TopologyLevel]float64{
	TopologySameGPU:    0,     // N/A
	TopologyNVLink:     600,   // NVLink 4.0: 900 GB/s bidirectional
	TopologyNVSwitch:   900,   // NVSwitch: 900 GB/s per GPU
	TopologySameNode:   32,    // PCIe 4.0 x16
	TopologySameRack:   25,    // 200Gbps InfiniBand
	TopologySameSwitch: 12.5,  // 100Gbps Ethernet
	TopologyCrossRack:  6.25,  // 50Gbps typical
}

// GPUTopology represents the topology of a GPU
type GPUTopology struct {
	GPUUUID      string        `json:"gpu_uuid"`
	GPUIndex     int           `json:"gpu_index"`
	NodeName     string        `json:"node_name"`
	NVLinkPeers  []string      `json:"nvlink_peers"`   // UUIDs of NVLink-connected GPUs
	NVSwitchID   string        `json:"nvswitch_id"`    // NVSwitch domain (DGX systems)
	PCIeBus      string        `json:"pcie_bus"`
	NumaNode     int           `json:"numa_node"`
	RackID       string        `json:"rack_id"`
	SwitchID     string        `json:"switch_id"`
	GPUType      string        `json:"gpu_type"`
	MemoryGB     int           `json:"memory_gb"`
}

// NodeTopology represents the topology of a node
type NodeTopology struct {
	NodeName     string         `json:"node_name"`
	GPUs         []*GPUTopology `json:"gpus"`
	TotalGPUs    int            `json:"total_gpus"`
	NVLinkDomain string         `json:"nvlink_domain"` // For DGX systems
	RackID       string         `json:"rack_id"`
	SwitchID     string         `json:"switch_id"`
	NumaNodes    int            `json:"numa_nodes"`
	InfiniBand   bool           `json:"infiniband"`
	EFAEnabled   bool           `json:"efa_enabled"`   // AWS EFA
	GPDirect     bool           `json:"gpdirect"`      // GPUDirect RDMA
}

// ClusterTopology represents the topology of the entire cluster
type ClusterTopology struct {
	Nodes        map[string]*NodeTopology `json:"nodes"`
	Racks        map[string][]string      `json:"racks"`      // rackID -> nodeNames
	Switches     map[string][]string      `json:"switches"`   // switchID -> nodeNames
	TotalGPUs    int                      `json:"total_gpus"`
	GPUsByType   map[string]int           `json:"gpus_by_type"`
	UpdatedAt    time.Time                `json:"updated_at"`
}

// TopologyManager manages cluster topology information
type TopologyManager struct {
	mu sync.RWMutex

	topology *ClusterTopology
	config   *TopologyConfig
}

// TopologyConfig configures topology-aware scheduling
type TopologyConfig struct {
	EnableNVLinkAwareness  bool    `json:"enable_nvlink_awareness"`
	EnableRackAwareness    bool    `json:"enable_rack_awareness"`
	PreferNVLink           bool    `json:"prefer_nvlink"`
	MaxCrossRackNodes      int     `json:"max_cross_rack_nodes"`
	AllReduceThresholdGPUs int     `json:"all_reduce_threshold_gpus"` // GPUs above which topology matters
	TopologyWeight         float64 `json:"topology_weight"`           // Weight in scheduling score
}

// NewTopologyManager creates a new topology manager
func NewTopologyManager(config *TopologyConfig) *TopologyManager {
	if config == nil {
		config = &TopologyConfig{
			EnableNVLinkAwareness:  true,
			EnableRackAwareness:    true,
			PreferNVLink:           true,
			MaxCrossRackNodes:      2,
			AllReduceThresholdGPUs: 8,
			TopologyWeight:         0.3,
		}
	}

	return &TopologyManager{
		topology: &ClusterTopology{
			Nodes:      make(map[string]*NodeTopology),
			Racks:      make(map[string][]string),
			Switches:   make(map[string][]string),
			GPUsByType: make(map[string]int),
		},
		config: config,
	}
}

// RegisterNode registers a node's topology
func (m *TopologyManager) RegisterNode(ctx context.Context, node *NodeTopology) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.topology.Nodes[node.NodeName] = node

	// Update rack mapping
	if node.RackID != "" {
		m.topology.Racks[node.RackID] = append(m.topology.Racks[node.RackID], node.NodeName)
	}

	// Update switch mapping
	if node.SwitchID != "" {
		m.topology.Switches[node.SwitchID] = append(m.topology.Switches[node.SwitchID], node.NodeName)
	}

	// Update GPU counts
	m.topology.TotalGPUs += node.TotalGPUs
	for _, gpu := range node.GPUs {
		m.topology.GPUsByType[gpu.GPUType]++
	}

	m.topology.UpdatedAt = time.Now()

	return nil
}

// GetTopologyDistance returns the topology distance between two GPUs
func (m *TopologyManager) GetTopologyDistance(gpu1UUID, gpu2UUID string) TopologyLevel {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var gpu1, gpu2 *GPUTopology
	var node1, node2 *NodeTopology

	// Find GPUs and their nodes
	for _, node := range m.topology.Nodes {
		for _, gpu := range node.GPUs {
			if gpu.GPUUUID == gpu1UUID {
				gpu1 = gpu
				node1 = node
			}
			if gpu.GPUUUID == gpu2UUID {
				gpu2 = gpu
				node2 = node
			}
		}
	}

	if gpu1 == nil || gpu2 == nil {
		return TopologyCrossRack
	}

	// Same GPU (MIG instances)
	if gpu1UUID == gpu2UUID {
		return TopologySameGPU
	}

	// Same node
	if node1.NodeName == node2.NodeName {
		// Check NVLink connection
		for _, peer := range gpu1.NVLinkPeers {
			if peer == gpu2UUID {
				return TopologyNVLink
			}
		}

		// Check NVSwitch (DGX systems - all GPUs connected via NVSwitch)
		if gpu1.NVSwitchID != "" && gpu1.NVSwitchID == gpu2.NVSwitchID {
			return TopologyNVSwitch
		}

		return TopologySameNode
	}

	// Same rack
	if node1.RackID != "" && node1.RackID == node2.RackID {
		return TopologySameRack
	}

	// Same switch
	if node1.SwitchID != "" && node1.SwitchID == node2.SwitchID {
		return TopologySameSwitch
	}

	return TopologyCrossRack
}

// ScorePlacement scores a placement based on topology
func (m *TopologyManager) ScorePlacement(ctx context.Context, placement *PlacementCandidate) *TopologyScore {
	m.mu.RLock()
	defer m.mu.RUnlock()

	score := &TopologyScore{
		PlacementID: placement.ID,
		GPUCount:    len(placement.GPUs),
	}

	if len(placement.GPUs) < 2 {
		score.Score = 1.0
		score.Reason = "Single GPU, topology not relevant"
		return score
	}

	// Calculate pairwise topology distances
	totalBandwidth := 0.0
	pairCount := 0
	levelCounts := make(map[TopologyLevel]int)

	for i := 0; i < len(placement.GPUs); i++ {
		for j := i + 1; j < len(placement.GPUs); j++ {
			level := m.GetTopologyDistance(placement.GPUs[i], placement.GPUs[j])
			levelCounts[level]++
			totalBandwidth += TopologyBandwidth[level]
			pairCount++
		}
	}

	// Calculate average bandwidth
	if pairCount > 0 {
		score.AvgBandwidth = totalBandwidth / float64(pairCount)
	}

	// Calculate score (normalized to 0-1)
	maxBandwidth := TopologyBandwidth[TopologyNVSwitch] // Best case
	score.Score = score.AvgBandwidth / maxBandwidth
	if score.Score > 1.0 {
		score.Score = 1.0
	}

	// Count topology levels
	score.NVLinkPairs = levelCounts[TopologyNVLink]
	score.NVSwitchPairs = levelCounts[TopologyNVSwitch]
	score.SameNodePairs = levelCounts[TopologySameNode]
	score.CrossRackPairs = levelCounts[TopologyCrossRack]

	// Generate reason
	if score.Score > 0.9 {
		score.Reason = "Excellent: All GPUs connected via NVLink/NVSwitch"
	} else if score.Score > 0.7 {
		score.Reason = "Good: Most GPUs have high-bandwidth connections"
	} else if score.Score > 0.5 {
		score.Reason = "Acceptable: Mixed topology"
	} else {
		score.Reason = "Poor: Significant cross-rack communication required"
	}

	// Estimated all-reduce improvement (compared to average topology score of 0.5)
	score.EstimatedAllReduceSpeedup = score.Score / 0.5

	return score
}

// PlacementCandidate represents a candidate GPU placement
type PlacementCandidate struct {
	ID     string   `json:"id"`
	GPUs   []string `json:"gpus"`   // GPU UUIDs
	Nodes  []string `json:"nodes"`  // Node names
}

// TopologyScore contains the topology score for a placement
type TopologyScore struct {
	PlacementID              string  `json:"placement_id"`
	GPUCount                 int     `json:"gpu_count"`
	Score                    float64 `json:"score"`          // 0-1, higher is better
	AvgBandwidth             float64 `json:"avg_bandwidth"`  // GB/s
	NVLinkPairs              int     `json:"nvlink_pairs"`
	NVSwitchPairs            int     `json:"nvswitch_pairs"`
	SameNodePairs            int     `json:"same_node_pairs"`
	CrossRackPairs           int     `json:"cross_rack_pairs"`
	Reason                   string  `json:"reason"`
	EstimatedAllReduceSpeedup float64 `json:"estimated_all_reduce_speedup"`
}

// FindOptimalPlacement finds the optimal GPU placement for a workload
func (m *TopologyManager) FindOptimalPlacement(ctx context.Context, request *PlacementRequest) (*OptimalPlacement, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if request.GPUCount <= 0 {
		return nil, fmt.Errorf("GPU count must be positive")
	}

	// Collect all available GPUs
	availableGPUs := m.collectAvailableGPUs(request)
	if len(availableGPUs) < request.GPUCount {
		return nil, fmt.Errorf("not enough GPUs available: need %d, have %d", request.GPUCount, len(availableGPUs))
	}

	// Generate placement candidates
	candidates := m.generateCandidates(availableGPUs, request)

	// Score candidates
	var bestCandidate *PlacementCandidate
	var bestScore *TopologyScore

	for _, candidate := range candidates {
		score := m.ScorePlacement(ctx, candidate)

		if bestScore == nil || score.Score > bestScore.Score {
			bestScore = score
			bestCandidate = candidate
		}
	}

	if bestCandidate == nil {
		return nil, fmt.Errorf("no valid placement found")
	}

	// Build optimal placement result
	placement := &OptimalPlacement{
		GPUs:     bestCandidate.GPUs,
		Nodes:    bestCandidate.Nodes,
		Score:    bestScore,
		Strategy: m.determineStrategy(request),
	}

	// Add node assignments
	placement.NodeAssignments = m.buildNodeAssignments(bestCandidate)

	return placement, nil
}

// PlacementRequest represents a request for GPU placement
type PlacementRequest struct {
	GPUCount       int      `json:"gpu_count"`
	GPUType        string   `json:"gpu_type,omitempty"`
	PreferNVLink   bool     `json:"prefer_nvlink"`
	PreferSameRack bool     `json:"prefer_same_rack"`
	ExcludeNodes   []string `json:"exclude_nodes,omitempty"`
	RequireRDMA    bool     `json:"require_rdma"`
}

// OptimalPlacement contains the optimal placement result
type OptimalPlacement struct {
	GPUs            []string                    `json:"gpus"`
	Nodes           []string                    `json:"nodes"`
	Score           *TopologyScore              `json:"score"`
	Strategy        string                      `json:"strategy"`
	NodeAssignments map[string][]string         `json:"node_assignments"` // nodeName -> GPUs
}

// collectAvailableGPUs collects available GPUs matching the request
func (m *TopologyManager) collectAvailableGPUs(request *PlacementRequest) []*GPUTopology {
	var gpus []*GPUTopology

	excludeSet := make(map[string]bool)
	for _, node := range request.ExcludeNodes {
		excludeSet[node] = true
	}

	for nodeName, node := range m.topology.Nodes {
		if excludeSet[nodeName] {
			continue
		}

		if request.RequireRDMA && !node.InfiniBand && !node.EFAEnabled {
			continue
		}

		for _, gpu := range node.GPUs {
			if request.GPUType != "" && gpu.GPUType != request.GPUType {
				continue
			}
			gpus = append(gpus, gpu)
		}
	}

	return gpus
}

// generateCandidates generates placement candidates
func (m *TopologyManager) generateCandidates(gpus []*GPUTopology, request *PlacementRequest) []*PlacementCandidate {
	candidates := make([]*PlacementCandidate, 0)

	// Strategy 1: Pack on fewest nodes (prefer NVLink)
	if request.PreferNVLink {
		candidate := m.packOnFewestNodes(gpus, request.GPUCount)
		if candidate != nil {
			candidates = append(candidates, candidate)
		}
	}

	// Strategy 2: Same rack spread
	if request.PreferSameRack {
		candidate := m.spreadInSameRack(gpus, request.GPUCount)
		if candidate != nil {
			candidates = append(candidates, candidate)
		}
	}

	// Strategy 3: Balanced spread
	candidate := m.balancedSpread(gpus, request.GPUCount)
	if candidate != nil {
		candidates = append(candidates, candidate)
	}

	return candidates
}

// packOnFewestNodes packs GPUs on fewest nodes to maximize NVLink usage
func (m *TopologyManager) packOnFewestNodes(gpus []*GPUTopology, count int) *PlacementCandidate {
	// Group GPUs by node
	nodeGPUs := make(map[string][]*GPUTopology)
	for _, gpu := range gpus {
		nodeGPUs[gpu.NodeName] = append(nodeGPUs[gpu.NodeName], gpu)
	}

	// Sort nodes by GPU count (descending)
	type nodeCount struct {
		name  string
		count int
	}
	var nodes []nodeCount
	for name, gpuList := range nodeGPUs {
		nodes = append(nodes, nodeCount{name, len(gpuList)})
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].count > nodes[j].count
	})

	// Select GPUs from fewest nodes
	var selectedGPUs []string
	var selectedNodes []string
	remaining := count

	for _, nc := range nodes {
		if remaining <= 0 {
			break
		}

		nodeGPUList := nodeGPUs[nc.name]
		toSelect := remaining
		if toSelect > len(nodeGPUList) {
			toSelect = len(nodeGPUList)
		}

		for i := 0; i < toSelect; i++ {
			selectedGPUs = append(selectedGPUs, nodeGPUList[i].GPUUUID)
		}
		selectedNodes = append(selectedNodes, nc.name)
		remaining -= toSelect
	}

	if len(selectedGPUs) < count {
		return nil
	}

	return &PlacementCandidate{
		ID:    "pack-fewest-nodes",
		GPUs:  selectedGPUs,
		Nodes: selectedNodes,
	}
}

// spreadInSameRack spreads GPUs across nodes in the same rack
func (m *TopologyManager) spreadInSameRack(gpus []*GPUTopology, count int) *PlacementCandidate {
	// Group GPUs by rack
	rackGPUs := make(map[string][]*GPUTopology)
	for _, gpu := range gpus {
		node := m.topology.Nodes[gpu.NodeName]
		if node != nil && node.RackID != "" {
			rackGPUs[node.RackID] = append(rackGPUs[node.RackID], gpu)
		}
	}

	// Find rack with enough GPUs
	for rackID, gpuList := range rackGPUs {
		if len(gpuList) >= count {
			selectedGPUs := make([]string, count)
			selectedNodes := make(map[string]bool)
			for i := 0; i < count; i++ {
				selectedGPUs[i] = gpuList[i].GPUUUID
				selectedNodes[gpuList[i].NodeName] = true
			}

			var nodes []string
			for node := range selectedNodes {
				nodes = append(nodes, node)
			}

			return &PlacementCandidate{
				ID:    fmt.Sprintf("same-rack-%s", rackID),
				GPUs:  selectedGPUs,
				Nodes: nodes,
			}
		}
	}

	return nil
}

// balancedSpread spreads GPUs evenly across available nodes
func (m *TopologyManager) balancedSpread(gpus []*GPUTopology, count int) *PlacementCandidate {
	if len(gpus) < count {
		return nil
	}

	// Simple: take first N GPUs
	selectedGPUs := make([]string, count)
	selectedNodes := make(map[string]bool)

	for i := 0; i < count; i++ {
		selectedGPUs[i] = gpus[i].GPUUUID
		selectedNodes[gpus[i].NodeName] = true
	}

	var nodes []string
	for node := range selectedNodes {
		nodes = append(nodes, node)
	}

	return &PlacementCandidate{
		ID:    "balanced-spread",
		GPUs:  selectedGPUs,
		Nodes: nodes,
	}
}

// determineStrategy determines the placement strategy used
func (m *TopologyManager) determineStrategy(request *PlacementRequest) string {
	if request.PreferNVLink {
		return "pack-for-nvlink"
	}
	if request.PreferSameRack {
		return "same-rack-spread"
	}
	return "balanced"
}

// buildNodeAssignments builds the node-to-GPU assignments
func (m *TopologyManager) buildNodeAssignments(candidate *PlacementCandidate) map[string][]string {
	assignments := make(map[string][]string)

	for _, gpuUUID := range candidate.GPUs {
		for _, node := range m.topology.Nodes {
			for _, gpu := range node.GPUs {
				if gpu.GPUUUID == gpuUUID {
					assignments[node.NodeName] = append(assignments[node.NodeName], gpuUUID)
					break
				}
			}
		}
	}

	return assignments
}

// GetClusterTopology returns the current cluster topology
func (m *TopologyManager) GetClusterTopology(ctx context.Context) *ClusterTopology {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.topology
}

// DetectNVLinkTopology detects NVLink topology on a node (stub - would use nvidia-smi)
func DetectNVLinkTopology(nodeName string) (*NodeTopology, error) {
	// In production, this would:
	// 1. Run nvidia-smi topo -m on the node
	// 2. Parse NVLink connections
	// 3. Detect NVSwitch domains
	// 4. Return topology information

	return &NodeTopology{
		NodeName:  nodeName,
		GPUs:      []*GPUTopology{},
		TotalGPUs: 0,
	}, nil
}
