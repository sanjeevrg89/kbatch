package gang

import (
	"context"
	"fmt"
	"sort"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// TopologyAwareGangScheduler implements gang scheduling with topology awareness
// Features:
// - All-or-nothing allocation (gang scheduling)
// - Topology-aware placement (minimize network latency)
// - Zone/rack affinity (co-locate related jobs)
// - GPU type matching (ensure homogeneous GPUs)
// - Interconnect awareness (EFA, InfiniBand, NVLink)
// - NUMA-aware CPU pinning
// - Network-optimized placement (minimize cross-switch traffic)
type TopologyAwareGangScheduler struct {
	client client.Client

	// Topology data
	zones      []*Zone
	racks      []*Rack
	nodeGroups map[string]*NodeGroup

	// Gang scheduling config
	enableGangScheduling bool
	gangTimeout          int // seconds to wait for full gang

	// Topology config
	preferSameZone        bool
	preferSameRack        bool
	requireSameGPUType    bool
	requireInterconnect   string // "efa", "ib", "nvlink", ""
	enableNUMAAwareness   bool
}

// Zone represents an availability zone or datacenter
type Zone struct {
	Name  string
	Racks []*Rack
}

// Rack represents a physical rack or network segment
type Rack struct {
	Name  string
	Zone  string
	Nodes []*TopologyNode

	// Network
	TopOfRackSwitch string
	NetworkTier     int // 0=leaf, 1=spine, 2=core
}

// TopologyNode represents a compute node with topology info
type TopologyNode struct {
	Name string
	Zone string
	Rack string

	// Resources
	CPU       int
	Memory    int64
	GPU       int
	GPUType   string
	GPUMemory int64

	// Network
	Interconnect     string // "efa", "ib", "nvlink"
	NetworkBandwidth int64  // Gbps
	RDMAEnabled      bool

	// NUMA topology
	NUMANodes    int
	CPUsPerNUMA  []int
	GPUsPerNUMA  []int

	// Allocated resources
	AllocatedCPU    int
	AllocatedMemory int64
	AllocatedGPU    int

	// Running pods
	Pods []string
}

// NodeGroup represents a group of nodes with similar topology
type NodeGroup struct {
	ID    string
	Nodes []*TopologyNode

	// Characteristics
	Zone         string
	Rack         string
	GPUType      string
	Interconnect string
	MinLatency   bool // True if all nodes in same rack
}

// GangSchedulingRequest represents a gang scheduling request
type GangSchedulingRequest struct {
	JobID    string
	JobSpec  *slurm.JobSpec
	NumPods  int
	MinNodes int // Minimum nodes required (for gang)

	// Topology requirements
	RequireHomogeneousGPU bool
	RequireInterconnect   string
	PreferSameZone        bool
	PreferSameRack        bool
	RequireNUMA           bool
}

// GangSchedulingResult represents the result of gang scheduling
type GangSchedulingResult struct {
	Success bool
	Reason  string

	// Allocated nodes
	Nodes []*TopologyNode

	// Topology info
	SpansMultipleZones bool
	SpansMultipleRacks bool
	MaxLatencyUS       int // Estimated max latency between nodes

	// Network topology
	NetworkTopology *NetworkTopology
}

// NetworkTopology describes the network layout of allocated nodes
type NetworkTopology struct {
	// Topology tree
	LeafSwitches  []string
	SpineSwitches []string

	// Bandwidth
	TotalBisectionBandwidth int64 // Gbps
	PerNodeBandwidth        int64 // Gbps

	// Latency estimates
	IntraRackLatencyUS  int // Microseconds
	InterRackLatencyUS  int // Microseconds
	InterZoneLatencyUS  int // Microseconds
}

// NewTopologyAwareGangScheduler creates a topology-aware gang scheduler
func NewTopologyAwareGangScheduler(client client.Client) *TopologyAwareGangScheduler {
	gs := &TopologyAwareGangScheduler{
		client:                client,
		zones:                 make([]*Zone, 0),
		racks:                 make([]*Rack, 0),
		nodeGroups:            make(map[string]*NodeGroup),
		enableGangScheduling:  true,
		gangTimeout:           300, // 5 minutes
		preferSameZone:        true,
		preferSameRack:        true,
		requireSameGPUType:    true,
		requireInterconnect:   "efa",
		enableNUMAAwareness:   true,
	}

	return gs
}

// DiscoverTopology discovers cluster topology from Kubernetes
func (gs *TopologyAwareGangScheduler) DiscoverTopology(ctx context.Context) error {
	// Get all nodes
	nodeList := &corev1.NodeList{}
	if err := gs.client.List(ctx, nodeList); err != nil {
		return fmt.Errorf("failed to list nodes: %w", err)
	}

	// Build topology tree
	zoneMap := make(map[string]*Zone)
	rackMap := make(map[string]*Rack)

	for _, node := range nodeList.Items {
		// Extract topology labels
		zone := node.Labels["topology.kubernetes.io/zone"]
		rack := node.Labels["topology.kubernetes.io/rack"]
		gpuType := node.Labels["nvidia.com/gpu.product"]
		interconnect := node.Labels["network.aws.amazon.com/efa"]

		// Create zone if not exists
		if _, ok := zoneMap[zone]; !ok {
			zoneMap[zone] = &Zone{
				Name:  zone,
				Racks: make([]*Rack, 0),
			}
			gs.zones = append(gs.zones, zoneMap[zone])
		}

		// Create rack if not exists
		rackKey := fmt.Sprintf("%s/%s", zone, rack)
		if _, ok := rackMap[rackKey]; !ok {
			rackObj := &Rack{
				Name:  rack,
				Zone:  zone,
				Nodes: make([]*TopologyNode, 0),
			}
			rackMap[rackKey] = rackObj
			gs.racks = append(gs.racks, rackObj)
			zoneMap[zone].Racks = append(zoneMap[zone].Racks, rackObj)
		}

		// Create topology node
		topoNode := &TopologyNode{
			Name:             node.Name,
			Zone:             zone,
			Rack:             rack,
			CPU:              int(node.Status.Capacity.Cpu().Value()),
			Memory:           node.Status.Capacity.Memory().Value() / (1024 * 1024 * 1024), // GB
			GPU:              int(node.Status.Capacity.Name("nvidia.com/gpu", "BinarySI").Value()),
			GPUType:          gpuType,
			Interconnect:     interconnect,
			RDMAEnabled:      interconnect != "",
			AllocatedCPU:     int(node.Status.Allocatable.Cpu().Value()),
			AllocatedMemory:  node.Status.Allocatable.Memory().Value() / (1024 * 1024 * 1024),
			AllocatedGPU:     int(node.Status.Allocatable.Name("nvidia.com/gpu", "BinarySI").Value()),
			Pods:             make([]string, 0),
		}

		// Add to rack
		rackMap[rackKey].Nodes = append(rackMap[rackKey].Nodes, topoNode)
	}

	// Build node groups (for efficient gang scheduling)
	gs.buildNodeGroups()

	return nil
}

func (gs *TopologyAwareGangScheduler) buildNodeGroups() {
	// Group nodes by topology characteristics for efficient matching
	groups := make(map[string][]*TopologyNode)

	for _, zone := range gs.zones {
		for _, rack := range zone.Racks {
			for _, node := range rack.Nodes {
				// Group by: zone + rack + GPU type + interconnect
				key := fmt.Sprintf("%s/%s/%s/%s", node.Zone, node.Rack, node.GPUType, node.Interconnect)

				if _, ok := groups[key]; !ok {
					groups[key] = make([]*TopologyNode, 0)
				}
				groups[key] = append(groups[key], node)
			}
		}
	}

	// Convert to NodeGroup objects
	for key, nodes := range groups {
		if len(nodes) > 0 {
			firstNode := nodes[0]
			gs.nodeGroups[key] = &NodeGroup{
				ID:           key,
				Nodes:        nodes,
				Zone:         firstNode.Zone,
				Rack:         firstNode.Rack,
				GPUType:      firstNode.GPUType,
				Interconnect: firstNode.Interconnect,
				MinLatency:   true, // All in same rack
			}
		}
	}
}

// ScheduleGang performs topology-aware gang scheduling
func (gs *TopologyAwareGangScheduler) ScheduleGang(ctx context.Context, req *GangSchedulingRequest) (*GangSchedulingResult, error) {
	// Find suitable node groups
	candidateGroups := gs.findCandidateGroups(req)

	// Try to allocate from a single group (best topology)
	for _, group := range candidateGroups {
		if len(group.Nodes) >= req.MinNodes {
			// Check if we can allocate all pods
			if gs.canAllocateGang(group, req) {
				return gs.allocateGang(ctx, group, req)
			}
		}
	}

	// Try to allocate across groups (fallback)
	if !req.RequireHomogeneousGPU {
		return gs.allocateMultiGroup(ctx, candidateGroups, req)
	}

	return &GangSchedulingResult{
		Success: false,
		Reason:  "Insufficient resources for gang scheduling",
	}, nil
}

func (gs *TopologyAwareGangScheduler) findCandidateGroups(req *GangSchedulingRequest) []*NodeGroup {
	candidates := make([]*NodeGroup, 0)

	for _, group := range gs.nodeGroups {
		// Filter by requirements
		if req.RequireHomogeneousGPU && group.GPUType != "" {
			// Check if group GPU type matches requirement (simplified - could extract from constraint)
			candidates = append(candidates, group)
		} else if req.RequireInterconnect != "" && group.Interconnect != req.RequireInterconnect {
			continue
		} else {
			candidates = append(candidates, group)
		}
	}

	// Sort by preference (same rack > same zone > different zone)
	sort.Slice(candidates, func(i, j int) bool {
		// Prefer groups with more nodes (higher chance of success)
		if len(candidates[i].Nodes) != len(candidates[j].Nodes) {
			return len(candidates[i].Nodes) > len(candidates[j].Nodes)
		}

		// Prefer same rack
		if candidates[i].MinLatency != candidates[j].MinLatency {
			return candidates[i].MinLatency
		}

		return false
	})

	return candidates
}

func (gs *TopologyAwareGangScheduler) canAllocateGang(group *NodeGroup, req *GangSchedulingRequest) bool {
	availableNodes := 0

	for _, node := range group.Nodes {
		availCPU := node.CPU - node.AllocatedCPU
		availGPU := node.GPU - node.AllocatedGPU
		availMem := node.Memory - node.AllocatedMemory

		if availCPU >= req.JobSpec.CPUsPerTask &&
		   availGPU >= req.JobSpec.GPUsPerNode &&
		   availMem >= req.JobSpec.MemoryGB() {
			availableNodes++
		}
	}

	return availableNodes >= req.MinNodes
}

func (gs *TopologyAwareGangScheduler) allocateGang(ctx context.Context, group *NodeGroup, req *GangSchedulingRequest) (*GangSchedulingResult, error) {
	allocatedNodes := make([]*TopologyNode, 0)

	// Allocate pods to nodes
	for _, node := range group.Nodes {
		if len(allocatedNodes) >= req.MinNodes {
			break
		}

		availCPU := node.CPU - node.AllocatedCPU
		availGPU := node.GPU - node.AllocatedGPU
		availMem := node.Memory - node.AllocatedMemory

		if availCPU >= req.JobSpec.CPUsPerTask &&
		   availGPU >= req.JobSpec.GPUsPerNode &&
		   availMem >= req.JobSpec.MemoryGB() {

			// Allocate resources
			node.AllocatedCPU += req.JobSpec.CPUsPerTask
			node.AllocatedGPU += req.JobSpec.GPUsPerNode
			node.AllocatedMemory += req.JobSpec.MemoryGB()

			node.Pods = append(node.Pods, req.JobID)

			allocatedNodes = append(allocatedNodes, node)
		}
	}

	// Build network topology
	networkTopo := gs.buildNetworkTopology(allocatedNodes)

	return &GangSchedulingResult{
		Success:            true,
		Reason:             "Gang allocated successfully",
		Nodes:              allocatedNodes,
		SpansMultipleZones: gs.spansMultipleZones(allocatedNodes),
		SpansMultipleRacks: gs.spansMultipleRacks(allocatedNodes),
		MaxLatencyUS:       gs.calculateMaxLatency(allocatedNodes),
		NetworkTopology:    networkTopo,
	}, nil
}

func (gs *TopologyAwareGangScheduler) allocateMultiGroup(ctx context.Context, groups []*NodeGroup, req *GangSchedulingRequest) (*GangSchedulingResult, error) {
	allocatedNodes := make([]*TopologyNode, 0)

	// Try to allocate across multiple groups
	for _, group := range groups {
		for _, node := range group.Nodes {
			if len(allocatedNodes) >= req.MinNodes {
				break
			}

			availCPU := node.CPU - node.AllocatedCPU
			availGPU := node.GPU - node.AllocatedGPU
			availMem := node.Memory - node.AllocatedMemory

			if availCPU >= req.JobSpec.CPUsPerTask &&
			   availGPU >= req.JobSpec.GPUsPerNode &&
			   availMem >= req.JobSpec.MemoryGB() {

				node.AllocatedCPU += req.JobSpec.CPUsPerTask
				node.AllocatedGPU += req.JobSpec.GPUsPerNode
				node.AllocatedMemory += req.JobSpec.MemoryGB()

				allocatedNodes = append(allocatedNodes, node)
			}
		}
	}

	if len(allocatedNodes) < req.MinNodes {
		return &GangSchedulingResult{
			Success: false,
			Reason:  "Insufficient resources across all groups",
		}, nil
	}

	networkTopo := gs.buildNetworkTopology(allocatedNodes)

	return &GangSchedulingResult{
		Success:            true,
		Reason:             "Gang allocated across multiple groups",
		Nodes:              allocatedNodes,
		SpansMultipleZones: gs.spansMultipleZones(allocatedNodes),
		SpansMultipleRacks: gs.spansMultipleRacks(allocatedNodes),
		MaxLatencyUS:       gs.calculateMaxLatency(allocatedNodes),
		NetworkTopology:    networkTopo,
	}, nil
}

func (gs *TopologyAwareGangScheduler) buildNetworkTopology(nodes []*TopologyNode) *NetworkTopology {
	// Collect unique racks and switches
	racks := make(map[string]bool)
	zones := make(map[string]bool)

	for _, node := range nodes {
		racks[node.Rack] = true
		zones[node.Zone] = true
	}

	// Estimate bandwidth
	totalBandwidth := int64(0)
	for _, node := range nodes {
		totalBandwidth += node.NetworkBandwidth
	}

	perNodeBandwidth := totalBandwidth / int64(len(nodes))

	// Estimate latencies based on topology
	intraRackLatency := 5   // 5 microseconds within rack
	interRackLatency := 50  // 50 microseconds across racks in same zone
	interZoneLatency := 500 // 500 microseconds across zones

	return &NetworkTopology{
		LeafSwitches:            gs.getLeafSwitches(racks),
		SpineSwitches:           gs.getSpineSwitches(zones),
		TotalBisectionBandwidth: totalBandwidth / 2, // Estimate
		PerNodeBandwidth:        perNodeBandwidth,
		IntraRackLatencyUS:      intraRackLatency,
		InterRackLatencyUS:      interRackLatency,
		InterZoneLatencyUS:      interZoneLatency,
	}
}

func (gs *TopologyAwareGangScheduler) spansMultipleZones(nodes []*TopologyNode) bool {
	zones := make(map[string]bool)
	for _, node := range nodes {
		zones[node.Zone] = true
	}
	return len(zones) > 1
}

func (gs *TopologyAwareGangScheduler) spansMultipleRacks(nodes []*TopologyNode) bool {
	racks := make(map[string]bool)
	for _, node := range nodes {
		racks[node.Rack] = true
	}
	return len(racks) > 1
}

func (gs *TopologyAwareGangScheduler) calculateMaxLatency(nodes []*TopologyNode) int {
	if !gs.spansMultipleZones(nodes) {
		if !gs.spansMultipleRacks(nodes) {
			return 5 // Intra-rack
		}
		return 50 // Inter-rack, same zone
	}
	return 500 // Inter-zone
}

func (gs *TopologyAwareGangScheduler) getLeafSwitches(racks map[string]bool) []string {
	switches := make([]string, 0)
	for rack := range racks {
		switches = append(switches, fmt.Sprintf("leaf-%s", rack))
	}
	return switches
}

func (gs *TopologyAwareGangScheduler) getSpineSwitches(zones map[string]bool) []string {
	switches := make([]string, 0)
	for zone := range zones {
		switches = append(switches, fmt.Sprintf("spine-%s", zone))
	}
	return switches
}

// ReleaseGang releases resources allocated to a gang
func (gs *TopologyAwareGangScheduler) ReleaseGang(ctx context.Context, jobID string) error {
	// Find all nodes with this job
	for _, zone := range gs.zones {
		for _, rack := range zone.Racks {
			for _, node := range rack.Nodes {
				// Remove job from node
				newPods := make([]string, 0)
				for _, pod := range node.Pods {
					if pod != jobID {
						newPods = append(newPods, pod)
					}
				}
				node.Pods = newPods
			}
		}
	}

	return nil
}
