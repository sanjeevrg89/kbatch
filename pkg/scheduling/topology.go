// Package scheduling provides production-grade topology-aware scheduling
// for GPU workloads with NVLink, NVSwitch, and RDMA awareness.
package scheduling

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// =============================================================================
// TOPOLOGY-AWARE SCHEDULER
// =============================================================================

// TopologyScheduler provides topology-aware GPU scheduling
type TopologyScheduler struct {
	config    *TopologyConfig
	topology  *ClusterTopology
	allocator *TopologyAllocator
	metrics   *SchedulerMetrics
	mu        sync.RWMutex
}

// TopologyConfig configures topology-aware scheduling
type TopologyConfig struct {
	// Scheduling latency SLO
	TargetLatencyP50 time.Duration `json:"targetLatencyP50"`
	TargetLatencyP99 time.Duration `json:"targetLatencyP99"`
	MaxSchedulingTime time.Duration `json:"maxSchedulingTime"`

	// Topology preferences
	PreferNVLink     bool    `json:"preferNvlink"`
	PreferNVSwitch   bool    `json:"preferNvswitch"`
	PreferRDMA       bool    `json:"preferRdma"`
	PreferSameRack   bool    `json:"preferSameRack"`
	PreferSameSwitch bool    `json:"preferSameSwitch"`

	// Scoring weights (must sum to 1.0)
	TopologyWeight    float64 `json:"topologyWeight"`
	LocalityWeight    float64 `json:"localityWeight"`
	LoadBalanceWeight float64 `json:"loadBalanceWeight"`
	AffinityWeight    float64 `json:"affinityWeight"`

	// Fragmentation control
	PackingStrategy     string  `json:"packingStrategy"` // "best-fit", "first-fit", "worst-fit"
	FragmentationLimit  float64 `json:"fragmentationLimit"`
	CompactionEnabled   bool    `json:"compactionEnabled"`
	CompactionThreshold float64 `json:"compactionThreshold"`

	// Gang scheduling
	EnableGangScheduling bool `json:"enableGangScheduling"`
	GangTimeoutSeconds   int  `json:"gangTimeoutSeconds"`

	// Preemption
	EnablePreemption    bool `json:"enablePreemption"`
	PreemptionGraceSec  int  `json:"preemptionGraceSec"`
}

// DefaultTopologyConfig returns production-ready defaults
func DefaultTopologyConfig() *TopologyConfig {
	return &TopologyConfig{
		TargetLatencyP50:    50 * time.Millisecond,
		TargetLatencyP99:    100 * time.Millisecond,
		MaxSchedulingTime:   500 * time.Millisecond,
		PreferNVLink:        true,
		PreferNVSwitch:      true,
		PreferRDMA:          true,
		PreferSameRack:      true,
		PreferSameSwitch:    true,
		TopologyWeight:      0.4,
		LocalityWeight:      0.25,
		LoadBalanceWeight:   0.2,
		AffinityWeight:      0.15,
		PackingStrategy:     "best-fit",
		FragmentationLimit:  0.3,
		CompactionEnabled:   true,
		CompactionThreshold: 0.5,
		EnableGangScheduling: true,
		GangTimeoutSeconds:  60,
		EnablePreemption:    true,
		PreemptionGraceSec:  30,
	}
}

// =============================================================================
// CLUSTER TOPOLOGY
// =============================================================================

// ClusterTopology represents the GPU cluster topology
type ClusterTopology struct {
	Nodes       map[string]*NodeTopology  `json:"nodes"`
	Racks       map[string]*RackTopology  `json:"racks"`
	Switches    map[string]*SwitchTopology `json:"switches"`
	NVSwitches  map[string]*NVSwitchFabric `json:"nvswitches"`
	RDMAFabric  *RDMAFabric               `json:"rdmaFabric"`
	LastUpdated time.Time                 `json:"lastUpdated"`
}

// NodeTopology represents a node's GPU topology
type NodeTopology struct {
	NodeName     string                    `json:"nodeName"`
	RackID       string                    `json:"rackId"`
	SwitchID     string                    `json:"switchId"`
	GPUs         []*GPUTopology            `json:"gpus"`
	TotalGPUs    int                       `json:"totalGpus"`
	AvailableGPUs int                      `json:"availableGpus"`
	NVLinkMatrix [][]int                   `json:"nvlinkMatrix"` // NVLink connections between GPUs
	HasNVSwitch  bool                      `json:"hasNvswitch"`
	NVSwitchID   string                    `json:"nvswitchId"`
	RDMAEnabled  bool                      `json:"rdmaEnabled"`
	RDMADevices  []string                  `json:"rdmaDevices"`
	CPUSockets   int                       `json:"cpuSockets"`
	NUMANodes    int                       `json:"numaNodes"`
	GPUNUMAMapping map[int]int             `json:"gpuNumaMapping"` // GPU index -> NUMA node
	Health       string                    `json:"health"`
	Labels       map[string]string         `json:"labels"`
}

// GPUTopology represents a single GPU's topology
type GPUTopology struct {
	Index         int               `json:"index"`
	UUID          string            `json:"uuid"`
	Model         string            `json:"model"`
	MemoryGB      int               `json:"memoryGb"`
	PCIeBusID     string            `json:"pcieBusId"`
	NUMANode      int               `json:"numaNode"`
	NVLinkPeers   []int             `json:"nvlinkPeers"` // GPU indices connected via NVLink
	NVLinkVersion int               `json:"nvlinkVersion"`
	NVSwitchPort  int               `json:"nvswitchPort"`
	Allocated     bool              `json:"allocated"`
	AllocationID  string            `json:"allocationId"`
	Health        string            `json:"health"`
}

// RackTopology represents a rack's topology
type RackTopology struct {
	RackID       string   `json:"rackId"`
	Location     string   `json:"location"`
	Nodes        []string `json:"nodes"`
	Switches     []string `json:"switches"`
	TotalGPUs    int      `json:"totalGpus"`
	AvailableGPUs int     `json:"availableGpus"`
	PowerCapacity float64 `json:"powerCapacityKw"`
	CoolingCapacity float64 `json:"coolingCapacityKw"`
}

// SwitchTopology represents a network switch topology
type SwitchTopology struct {
	SwitchID     string   `json:"switchId"`
	Type         string   `json:"type"` // "tor", "spine", "leaf"
	RackID       string   `json:"rackId"`
	Ports        int      `json:"ports"`
	Bandwidth    int      `json:"bandwidthGbps"`
	ConnectedNodes []string `json:"connectedNodes"`
	Latency      float64  `json:"latencyUs"` // microseconds
}

// NVSwitchFabric represents an NVSwitch fabric
type NVSwitchFabric struct {
	FabricID      string   `json:"fabricId"`
	NVSwitchCount int      `json:"nvswitchCount"`
	ConnectedNodes []string `json:"connectedNodes"`
	TotalBandwidth int     `json:"totalBandwidthGbps"` // e.g., 900 GB/s for NVSwitch 3.0
	AllToAll      bool     `json:"allToAll"` // True if all GPUs can communicate at full bandwidth
}

// RDMAFabric represents the RDMA/InfiniBand fabric
type RDMAFabric struct {
	FabricType   string             `json:"fabricType"` // "infiniband", "roce"
	Version      string             `json:"version"`    // e.g., "HDR", "NDR"
	Bandwidth    int                `json:"bandwidthGbps"`
	Subnets      map[string][]string `json:"subnets"` // subnet -> nodes
}

// =============================================================================
// SCHEDULING REQUEST & RESULT
// =============================================================================

// ScheduleRequest represents a GPU scheduling request
type ScheduleRequest struct {
	// Resource requirements
	GPUCount      int    `json:"gpuCount"`
	GPUsPerNode   int    `json:"gpusPerNode"`
	NodeCount     int    `json:"nodeCount"`
	GPUType       string `json:"gpuType"`
	MemoryPerGPU  int    `json:"memoryPerGpu"`

	// Topology requirements
	RequireNVLink   bool `json:"requireNvlink"`
	RequireNVSwitch bool `json:"requireNvswitch"`
	RequireRDMA     bool `json:"requireRdma"`
	RequireSameRack bool `json:"requireSameRack"`
	PreferColocated bool `json:"preferColocated"`

	// Affinity rules
	NodeAffinity    map[string]string `json:"nodeAffinity"`
	NodeAntiAffinity map[string]string `json:"nodeAntiAffinity"`
	PodAffinity     []string          `json:"podAffinity"`    // Pod names to be close to
	PodAntiAffinity []string          `json:"podAntiAffinity"` // Pod names to avoid

	// Gang scheduling
	IsGangScheduled bool     `json:"isGangScheduled"`
	GangID          string   `json:"gangId"`
	GangSize        int      `json:"gangSize"`
	GangMembers     []string `json:"gangMembers"`

	// Workload info
	WorkloadID   string `json:"workloadId"`
	WorkloadType string `json:"workloadType"` // "training", "inference", "hpc"
	TenantID     string `json:"tenantId"`
	Priority     int    `json:"priority"`
	Preemptible  bool   `json:"preemptible"`

	// Timing
	SubmitTime time.Time `json:"submitTime"`
	Deadline   time.Time `json:"deadline"`
}

// ScheduleResult represents the scheduling decision
type ScheduleResult struct {
	Success       bool              `json:"success"`
	Placements    []*Placement      `json:"placements"`
	Score         float64           `json:"score"`
	TopologyScore float64           `json:"topologyScore"`
	LocalityScore float64           `json:"localityScore"`
	BalanceScore  float64           `json:"balanceScore"`
	Latency       time.Duration     `json:"latency"`
	Reason        string            `json:"reason"`
	Warnings      []string          `json:"warnings"`
	PreemptedJobs []string          `json:"preemptedJobs,omitempty"`
}

// Placement represents a GPU placement decision
type Placement struct {
	NodeName    string   `json:"nodeName"`
	GPUIndices  []int    `json:"gpuIndices"`
	GPUCount    int      `json:"gpuCount"`
	NVLinkGroup bool     `json:"nvlinkGroup"` // True if all GPUs are NVLink-connected
	NVSwitchGroup bool   `json:"nvswitchGroup"`
	RackID      string   `json:"rackId"`
	Score       float64  `json:"score"`
}

// =============================================================================
// TOPOLOGY SCHEDULER IMPLEMENTATION
// =============================================================================

// NewTopologyScheduler creates a new topology-aware scheduler
func NewTopologyScheduler(config *TopologyConfig) *TopologyScheduler {
	if config == nil {
		config = DefaultTopologyConfig()
	}

	return &TopologyScheduler{
		config:    config,
		topology:  &ClusterTopology{
			Nodes:    make(map[string]*NodeTopology),
			Racks:    make(map[string]*RackTopology),
			Switches: make(map[string]*SwitchTopology),
			NVSwitches: make(map[string]*NVSwitchFabric),
		},
		allocator: NewTopologyAllocator(config),
		metrics:   &SchedulerMetrics{},
	}
}

// Schedule performs topology-aware scheduling
func (s *TopologyScheduler) Schedule(ctx context.Context, req *ScheduleRequest) (*ScheduleResult, error) {
	startTime := time.Now()
	defer func() {
		s.metrics.RecordSchedulingLatency(time.Since(startTime))
	}()

	// Validate request
	if err := s.validateRequest(req); err != nil {
		return &ScheduleResult{
			Success: false,
			Reason:  err.Error(),
			Latency: time.Since(startTime),
		}, nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	// Find candidate nodes
	candidates := s.findCandidateNodes(req)
	if len(candidates) == 0 {
		return &ScheduleResult{
			Success: false,
			Reason:  "no suitable nodes found",
			Latency: time.Since(startTime),
		}, nil
	}

	// Score candidates
	scoredCandidates := s.scoreCandidates(req, candidates)

	// Sort by score (highest first)
	sort.Slice(scoredCandidates, func(i, j int) bool {
		return scoredCandidates[i].Score > scoredCandidates[j].Score
	})

	// Select best placement
	var placements []*Placement
	var result *ScheduleResult

	if req.IsGangScheduled {
		placements, result = s.scheduleGang(req, scoredCandidates)
	} else if req.NodeCount > 1 {
		placements, result = s.scheduleMultiNode(req, scoredCandidates)
	} else {
		placements, result = s.scheduleSingleNode(req, scoredCandidates)
	}

	if result != nil {
		result.Latency = time.Since(startTime)
		return result, nil
	}

	// Calculate final scores
	topologyScore := s.calculateTopologyScore(placements)
	localityScore := s.calculateLocalityScore(placements)
	balanceScore := s.calculateBalanceScore(placements)

	totalScore := topologyScore*s.config.TopologyWeight +
		localityScore*s.config.LocalityWeight +
		balanceScore*s.config.LoadBalanceWeight

	return &ScheduleResult{
		Success:       true,
		Placements:    placements,
		Score:         totalScore,
		TopologyScore: topologyScore,
		LocalityScore: localityScore,
		BalanceScore:  balanceScore,
		Latency:       time.Since(startTime),
	}, nil
}

// validateRequest validates the scheduling request
func (s *TopologyScheduler) validateRequest(req *ScheduleRequest) error {
	if req.GPUCount <= 0 {
		return fmt.Errorf("GPU count must be positive")
	}

	if req.GPUsPerNode <= 0 {
		req.GPUsPerNode = req.GPUCount // Default: all GPUs on one node
	}

	if req.NodeCount <= 0 {
		req.NodeCount = (req.GPUCount + req.GPUsPerNode - 1) / req.GPUsPerNode
	}

	// Validate GPU count matches node * GPUs per node
	if req.NodeCount*req.GPUsPerNode < req.GPUCount {
		return fmt.Errorf("NodeCount * GPUsPerNode must be >= GPUCount")
	}

	return nil
}

// findCandidateNodes finds nodes that can satisfy the request
func (s *TopologyScheduler) findCandidateNodes(req *ScheduleRequest) []*NodeTopology {
	var candidates []*NodeTopology

	for _, node := range s.topology.Nodes {
		// Skip unhealthy nodes
		if node.Health != "healthy" && node.Health != "" {
			continue
		}

		// Check available GPUs
		if node.AvailableGPUs < req.GPUsPerNode {
			continue
		}

		// Check NVLink requirement
		if req.RequireNVLink && !hasNVLinkGroup(node, req.GPUsPerNode) {
			continue
		}

		// Check NVSwitch requirement
		if req.RequireNVSwitch && !node.HasNVSwitch {
			continue
		}

		// Check RDMA requirement
		if req.RequireRDMA && !node.RDMAEnabled {
			continue
		}

		// Check node affinity
		if !matchesAffinity(node.Labels, req.NodeAffinity) {
			continue
		}

		// Check node anti-affinity
		if matchesAffinity(node.Labels, req.NodeAntiAffinity) {
			continue
		}

		candidates = append(candidates, node)
	}

	return candidates
}

// scoreCandidates scores candidate nodes
func (s *TopologyScheduler) scoreCandidates(req *ScheduleRequest, candidates []*NodeTopology) []*ScoredNode {
	var scored []*ScoredNode

	for _, node := range candidates {
		score := s.scoreNode(req, node)
		scored = append(scored, &ScoredNode{
			Node:  node,
			Score: score,
		})
	}

	return scored
}

// ScoredNode represents a node with its score
type ScoredNode struct {
	Node  *NodeTopology
	Score float64
}

// scoreNode calculates a score for a node
func (s *TopologyScheduler) scoreNode(req *ScheduleRequest, node *NodeTopology) float64 {
	var score float64

	// Topology score (NVLink connectivity)
	if s.config.PreferNVLink && hasNVLinkGroup(node, req.GPUsPerNode) {
		score += 0.3
	}

	// NVSwitch bonus
	if s.config.PreferNVSwitch && node.HasNVSwitch {
		score += 0.2
	}

	// RDMA bonus
	if s.config.PreferRDMA && node.RDMAEnabled {
		score += 0.15
	}

	// Load balance score (prefer less loaded nodes)
	utilization := 1.0 - (float64(node.AvailableGPUs) / float64(node.TotalGPUs))
	score += (1.0 - utilization) * 0.2

	// Packing score based on strategy
	switch s.config.PackingStrategy {
	case "best-fit":
		// Prefer nodes where GPUs fit exactly
		if node.AvailableGPUs == req.GPUsPerNode {
			score += 0.15
		}
	case "first-fit":
		// No additional scoring
	case "worst-fit":
		// Prefer nodes with most available GPUs
		score += float64(node.AvailableGPUs) / float64(node.TotalGPUs) * 0.15
	}

	return score
}

// scheduleSingleNode schedules on a single node
func (s *TopologyScheduler) scheduleSingleNode(req *ScheduleRequest, candidates []*ScoredNode) ([]*Placement, *ScheduleResult) {
	if len(candidates) == 0 {
		return nil, &ScheduleResult{
			Success: false,
			Reason:  "no suitable nodes found",
		}
	}

	// Select best node
	bestNode := candidates[0].Node

	// Select GPUs with best topology
	gpuIndices := s.selectGPUs(bestNode, req.GPUsPerNode, req.RequireNVLink)

	placement := &Placement{
		NodeName:      bestNode.NodeName,
		GPUIndices:    gpuIndices,
		GPUCount:      len(gpuIndices),
		NVLinkGroup:   isNVLinkGroup(bestNode, gpuIndices),
		NVSwitchGroup: bestNode.HasNVSwitch,
		RackID:        bestNode.RackID,
		Score:         candidates[0].Score,
	}

	return []*Placement{placement}, nil
}

// scheduleMultiNode schedules across multiple nodes
func (s *TopologyScheduler) scheduleMultiNode(req *ScheduleRequest, candidates []*ScoredNode) ([]*Placement, *ScheduleResult) {
	if len(candidates) < req.NodeCount {
		return nil, &ScheduleResult{
			Success: false,
			Reason:  fmt.Sprintf("not enough suitable nodes: need %d, found %d", req.NodeCount, len(candidates)),
		}
	}

	var placements []*Placement
	remainingGPUs := req.GPUCount
	usedNodes := make(map[string]bool)

	// If same rack preferred, group by rack
	if req.RequireSameRack || s.config.PreferSameRack {
		rackCandidates := groupByRack(candidates)
		for rackID, rackNodes := range rackCandidates {
			if len(rackNodes) >= req.NodeCount {
				// Use nodes from this rack
				for i := 0; i < req.NodeCount && remainingGPUs > 0; i++ {
					node := rackNodes[i].Node
					gpuCount := min(req.GPUsPerNode, remainingGPUs)
					gpuIndices := s.selectGPUs(node, gpuCount, req.RequireNVLink)

					placement := &Placement{
						NodeName:      node.NodeName,
						GPUIndices:    gpuIndices,
						GPUCount:      len(gpuIndices),
						NVLinkGroup:   isNVLinkGroup(node, gpuIndices),
						NVSwitchGroup: node.HasNVSwitch,
						RackID:        rackID,
						Score:         rackNodes[i].Score,
					}
					placements = append(placements, placement)
					remainingGPUs -= len(gpuIndices)
					usedNodes[node.NodeName] = true
				}
				break
			}
		}
	}

	// If not enough nodes from same rack, use any available
	for _, candidate := range candidates {
		if remainingGPUs <= 0 {
			break
		}
		if usedNodes[candidate.Node.NodeName] {
			continue
		}

		gpuCount := min(req.GPUsPerNode, remainingGPUs)
		gpuIndices := s.selectGPUs(candidate.Node, gpuCount, req.RequireNVLink)

		placement := &Placement{
			NodeName:      candidate.Node.NodeName,
			GPUIndices:    gpuIndices,
			GPUCount:      len(gpuIndices),
			NVLinkGroup:   isNVLinkGroup(candidate.Node, gpuIndices),
			NVSwitchGroup: candidate.Node.HasNVSwitch,
			RackID:        candidate.Node.RackID,
			Score:         candidate.Score,
		}
		placements = append(placements, placement)
		remainingGPUs -= len(gpuIndices)
		usedNodes[candidate.Node.NodeName] = true
	}

	if remainingGPUs > 0 {
		return nil, &ScheduleResult{
			Success: false,
			Reason:  fmt.Sprintf("could not allocate all GPUs: remaining %d", remainingGPUs),
		}
	}

	return placements, nil
}

// scheduleGang schedules a gang of workloads atomically
func (s *TopologyScheduler) scheduleGang(req *ScheduleRequest, candidates []*ScoredNode) ([]*Placement, *ScheduleResult) {
	// Gang scheduling requires all members to be scheduled together
	// For now, use multi-node scheduling with stricter requirements

	if len(candidates) < req.GangSize {
		return nil, &ScheduleResult{
			Success: false,
			Reason:  fmt.Sprintf("not enough nodes for gang: need %d, found %d", req.GangSize, len(candidates)),
		}
	}

	// Create modified request for gang
	gangReq := *req
	gangReq.NodeCount = req.GangSize

	placements, result := s.scheduleMultiNode(&gangReq, candidates)
	if result != nil && !result.Success {
		return nil, result
	}

	// Verify gang requirements
	if len(placements) < req.GangSize {
		return nil, &ScheduleResult{
			Success: false,
			Reason:  "gang scheduling failed: could not place all members",
		}
	}

	return placements, nil
}

// selectGPUs selects the best GPUs on a node
func (s *TopologyScheduler) selectGPUs(node *NodeTopology, count int, requireNVLink bool) []int {
	var available []int

	// Collect available GPUs
	for _, gpu := range node.GPUs {
		if !gpu.Allocated && gpu.Health == "healthy" {
			available = append(available, gpu.Index)
		}
	}

	if len(available) < count {
		return available // Return what we have
	}

	// If NVLink required, find connected group
	if requireNVLink && count > 1 {
		nvlinkGroup := findNVLinkGroup(node, available, count)
		if len(nvlinkGroup) >= count {
			return nvlinkGroup[:count]
		}
	}

	// Otherwise, prefer GPUs on same NUMA node
	numaGroups := make(map[int][]int)
	for _, gpuIdx := range available {
		numa := node.GPUNUMAMapping[gpuIdx]
		numaGroups[numa] = append(numaGroups[numa], gpuIdx)
	}

	// Find NUMA group with enough GPUs
	for _, group := range numaGroups {
		if len(group) >= count {
			return group[:count]
		}
	}

	// Fall back to any available GPUs
	return available[:count]
}

// findNVLinkGroup finds a group of NVLink-connected GPUs
func findNVLinkGroup(node *NodeTopology, available []int, count int) []int {
	if len(node.NVLinkMatrix) == 0 {
		return nil
	}

	availableSet := make(map[int]bool)
	for _, idx := range available {
		availableSet[idx] = true
	}

	// BFS to find connected group
	for _, startGPU := range available {
		group := []int{startGPU}
		visited := map[int]bool{startGPU: true}
		queue := []int{startGPU}

		for len(queue) > 0 && len(group) < count {
			current := queue[0]
			queue = queue[1:]

			// Find NVLink neighbors
			if current < len(node.NVLinkMatrix) {
				for peer, connected := range node.NVLinkMatrix[current] {
					if connected > 0 && availableSet[peer] && !visited[peer] {
						visited[peer] = true
						group = append(group, peer)
						queue = append(queue, peer)
						if len(group) >= count {
							break
						}
					}
				}
			}
		}

		if len(group) >= count {
			return group
		}
	}

	return nil
}

// =============================================================================
// SCORING FUNCTIONS
// =============================================================================

// calculateTopologyScore calculates the topology quality score
func (s *TopologyScheduler) calculateTopologyScore(placements []*Placement) float64 {
	if len(placements) == 0 {
		return 0
	}

	var score float64
	nvlinkCount := 0
	nvswitchCount := 0

	for _, p := range placements {
		if p.NVLinkGroup {
			nvlinkCount++
		}
		if p.NVSwitchGroup {
			nvswitchCount++
		}
	}

	// Score based on NVLink coverage
	score += float64(nvlinkCount) / float64(len(placements)) * 0.5

	// Score based on NVSwitch coverage
	score += float64(nvswitchCount) / float64(len(placements)) * 0.5

	return score
}

// calculateLocalityScore calculates the locality score
func (s *TopologyScheduler) calculateLocalityScore(placements []*Placement) float64 {
	if len(placements) <= 1 {
		return 1.0 // Single node is perfect locality
	}

	// Count unique racks
	racks := make(map[string]bool)
	for _, p := range placements {
		racks[p.RackID] = true
	}

	// Score based on rack concentration
	rackScore := 1.0 / float64(len(racks))

	return rackScore
}

// calculateBalanceScore calculates the load balance score
func (s *TopologyScheduler) calculateBalanceScore(placements []*Placement) float64 {
	if len(placements) == 0 {
		return 0
	}

	// Calculate variance in GPU counts
	var sum, sumSq float64
	for _, p := range placements {
		sum += float64(p.GPUCount)
		sumSq += float64(p.GPUCount * p.GPUCount)
	}

	mean := sum / float64(len(placements))
	variance := (sumSq / float64(len(placements))) - (mean * mean)

	// Lower variance = better balance
	if variance < 0.01 {
		return 1.0
	}
	return 1.0 / (1.0 + math.Sqrt(variance))
}

// =============================================================================
// TOPOLOGY ALLOCATOR
// =============================================================================

// TopologyAllocator handles GPU allocation with topology awareness
type TopologyAllocator struct {
	config *TopologyConfig
	mu     sync.Mutex
}

// NewTopologyAllocator creates a new topology allocator
func NewTopologyAllocator(config *TopologyConfig) *TopologyAllocator {
	return &TopologyAllocator{config: config}
}

// =============================================================================
// SCHEDULER METRICS
// =============================================================================

// SchedulerMetrics tracks scheduling performance
type SchedulerMetrics struct {
	TotalRequests     int64
	SuccessfulSchedules int64
	FailedSchedules   int64
	Latencies         []time.Duration
	P50Latency        time.Duration
	P99Latency        time.Duration
	mu                sync.Mutex
}

// RecordSchedulingLatency records a scheduling latency
func (m *SchedulerMetrics) RecordSchedulingLatency(latency time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.TotalRequests++
	m.Latencies = append(m.Latencies, latency)

	// Keep only last 1000 samples
	if len(m.Latencies) > 1000 {
		m.Latencies = m.Latencies[len(m.Latencies)-1000:]
	}

	// Calculate percentiles
	if len(m.Latencies) > 0 {
		sorted := make([]time.Duration, len(m.Latencies))
		copy(sorted, m.Latencies)
		sort.Slice(sorted, func(i, j int) bool {
			return sorted[i] < sorted[j]
		})

		p50Index := len(sorted) / 2
		p99Index := int(float64(len(sorted)) * 0.99)

		m.P50Latency = sorted[p50Index]
		if p99Index < len(sorted) {
			m.P99Latency = sorted[p99Index]
		}
	}
}

// GetMetrics returns current metrics
func (m *SchedulerMetrics) GetMetrics() map[string]interface{} {
	m.mu.Lock()
	defer m.mu.Unlock()

	return map[string]interface{}{
		"total_requests":       m.TotalRequests,
		"successful_schedules": m.SuccessfulSchedules,
		"failed_schedules":     m.FailedSchedules,
		"p50_latency_ms":       m.P50Latency.Milliseconds(),
		"p99_latency_ms":       m.P99Latency.Milliseconds(),
	}
}

// =============================================================================
// TOPOLOGY MANAGEMENT
// =============================================================================

// UpdateTopology updates the cluster topology
func (s *TopologyScheduler) UpdateTopology(topology *ClusterTopology) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.topology = topology
	s.topology.LastUpdated = time.Now()
}

// UpdateNodeTopology updates a single node's topology
func (s *TopologyScheduler) UpdateNodeTopology(node *NodeTopology) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.topology.Nodes[node.NodeName] = node

	// Update rack totals
	if rack, exists := s.topology.Racks[node.RackID]; exists {
		s.recalculateRackTotals(rack)
	}

	s.topology.LastUpdated = time.Now()
}

// recalculateRackTotals recalculates GPU totals for a rack
func (s *TopologyScheduler) recalculateRackTotals(rack *RackTopology) {
	rack.TotalGPUs = 0
	rack.AvailableGPUs = 0

	for _, nodeName := range rack.Nodes {
		if node, exists := s.topology.Nodes[nodeName]; exists {
			rack.TotalGPUs += node.TotalGPUs
			rack.AvailableGPUs += node.AvailableGPUs
		}
	}
}

// MarkGPUAllocated marks a GPU as allocated
func (s *TopologyScheduler) MarkGPUAllocated(nodeName string, gpuIndex int, allocationID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	node, exists := s.topology.Nodes[nodeName]
	if !exists {
		return fmt.Errorf("node not found: %s", nodeName)
	}

	for _, gpu := range node.GPUs {
		if gpu.Index == gpuIndex {
			gpu.Allocated = true
			gpu.AllocationID = allocationID
			node.AvailableGPUs--
			return nil
		}
	}

	return fmt.Errorf("GPU not found: %s/%d", nodeName, gpuIndex)
}

// MarkGPUReleased marks a GPU as released
func (s *TopologyScheduler) MarkGPUReleased(nodeName string, gpuIndex int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	node, exists := s.topology.Nodes[nodeName]
	if !exists {
		return fmt.Errorf("node not found: %s", nodeName)
	}

	for _, gpu := range node.GPUs {
		if gpu.Index == gpuIndex {
			gpu.Allocated = false
			gpu.AllocationID = ""
			node.AvailableGPUs++
			return nil
		}
	}

	return fmt.Errorf("GPU not found: %s/%d", nodeName, gpuIndex)
}

// =============================================================================
// HELPER FUNCTIONS
// =============================================================================

func hasNVLinkGroup(node *NodeTopology, count int) bool {
	if len(node.NVLinkMatrix) == 0 {
		return false
	}

	// Check if node has at least 'count' GPUs with NVLink connections
	connectedGPUs := 0
	for i := range node.NVLinkMatrix {
		hasConnection := false
		for _, connected := range node.NVLinkMatrix[i] {
			if connected > 0 {
				hasConnection = true
				break
			}
		}
		if hasConnection {
			connectedGPUs++
		}
	}

	return connectedGPUs >= count
}

func isNVLinkGroup(node *NodeTopology, indices []int) bool {
	if len(indices) <= 1 {
		return true
	}

	if len(node.NVLinkMatrix) == 0 {
		return false
	}

	// Check if all GPUs in the group are NVLink-connected
	for i := 0; i < len(indices); i++ {
		for j := i + 1; j < len(indices); j++ {
			gpu1, gpu2 := indices[i], indices[j]
			if gpu1 >= len(node.NVLinkMatrix) || gpu2 >= len(node.NVLinkMatrix[gpu1]) {
				return false
			}
			if node.NVLinkMatrix[gpu1][gpu2] == 0 {
				return false
			}
		}
	}

	return true
}

func matchesAffinity(labels, selector map[string]string) bool {
	if len(selector) == 0 {
		return true
	}

	for key, value := range selector {
		if labels[key] != value {
			return false
		}
	}

	return true
}

func groupByRack(candidates []*ScoredNode) map[string][]*ScoredNode {
	racks := make(map[string][]*ScoredNode)
	for _, c := range candidates {
		racks[c.Node.RackID] = append(racks[c.Node.RackID], c)
	}
	return racks
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
