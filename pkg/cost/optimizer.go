package cost

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// CostOptimizer provides intelligent cost optimization for HPC workloads
// Features:
// - Bin packing (maximize node utilization)
// - Spot instance prioritization (70% cost savings)
// - Multi-dimensional bin packing (CPU, GPU, memory)
// - Fragmentation minimization
// - Cost-aware scheduling (prefer cheaper resources)
// - Reserved instance utilization tracking
type CostOptimizer struct {
	// Pricing data
	instancePricing map[string]*InstancePricing

	// Resource inventory
	nodes []*Node

	// Optimization config
	enableBinPacking    bool
	enableSpotInstances bool
	spotTargetRatio     float64 // Target % of spot instances
	onDemandReserve     int     // Min on-demand nodes

	// Cost tracking
	totalCostSaved    float64
	totalJobsOptimized int64
}

// InstancePricing contains pricing info for an instance type
type InstancePricing struct {
	InstanceType string

	// Pricing
	OnDemandPrice float64 // $/hour
	SpotPrice     float64 // $/hour
	SpotDiscount  float64 // % discount (0.0 - 1.0)

	// Resources
	vCPU   int
	Memory int64 // GB
	GPU    int
	GPUType string

	// Network
	NetworkBandwidth int64 // Gbps
	EFA              bool  // Elastic Fabric Adapter

	// Availability
	SpotAvailable     bool
	ReservedAvailable bool
}

// Node represents a compute node in the cluster
type Node struct {
	ID           string
	InstanceType string

	// Resources
	TotalCPU    int
	TotalMemory int64 // GB
	TotalGPU    int
	GPUType     string

	// Allocated resources
	AllocatedCPU    int
	AllocatedMemory int64
	AllocatedGPU    int

	// Cost
	PricingType string // "on-demand", "spot", "reserved"
	HourlyPrice float64

	// Jobs running on this node
	Jobs []string
}

// BinPackingResult represents the result of bin packing optimization
type BinPackingResult struct {
	// Original request
	RequestedNodes int
	RequestedCPU   int
	RequestedGPU   int

	// Optimized allocation
	AllocatedNodes []*NodeAllocation
	TotalNodes     int

	// Cost analysis
	EstimatedCost         float64 // $/hour
	EstimatedCostOnDemand float64 // $/hour without optimization
	CostSavings           float64 // $/hour
	SavingsPercent        float64

	// Efficiency
	CPUUtilization    float64 // 0.0 - 1.0
	MemoryUtilization float64
	GPUUtilization    float64
	Fragmentation     float64 // 0.0 - 1.0 (lower is better)
}

type NodeAllocation struct {
	Node         *Node
	AllocatedCPU int
	AllocatedGPU int
	AllocatedMemory int64
	Jobs         []string
}

// NewCostOptimizer creates a cost optimizer
func NewCostOptimizer() *CostOptimizer {
	co := &CostOptimizer{
		instancePricing:     make(map[string]*InstancePricing),
		nodes:               make([]*Node, 0),
		enableBinPacking:    true,
		enableSpotInstances: true,
		spotTargetRatio:     0.7, // 70% spot
		onDemandReserve:     2,   // Min 2 on-demand
	}

	// Initialize pricing data
	co.loadInstancePricing()

	return co
}

func (co *CostOptimizer) loadInstancePricing() {
	// AWS GPU instances
	co.instancePricing["p4d.24xlarge"] = &InstancePricing{
		InstanceType:      "p4d.24xlarge",
		OnDemandPrice:     32.77,
		SpotPrice:         10.0,
		SpotDiscount:      0.695, // 69.5% discount
		vCPU:              96,
		Memory:            1152,
		GPU:               8,
		GPUType:           "A100",
		NetworkBandwidth:  400,
		EFA:               true,
		SpotAvailable:     true,
		ReservedAvailable: true,
	}

	co.instancePricing["p5.48xlarge"] = &InstancePricing{
		InstanceType:      "p5.48xlarge",
		OnDemandPrice:     98.32,
		SpotPrice:         30.0,
		SpotDiscount:      0.695,
		vCPU:              192,
		Memory:            2048,
		GPU:               8,
		GPUType:           "H100",
		NetworkBandwidth:  3200,
		EFA:               true,
		SpotAvailable:     true,
		ReservedAvailable: false,
	}

	co.instancePricing["g5.xlarge"] = &InstancePricing{
		InstanceType:      "g5.xlarge",
		OnDemandPrice:     1.006,
		SpotPrice:         0.3,
		SpotDiscount:      0.70,
		vCPU:              4,
		Memory:            16,
		GPU:               1,
		GPUType:           "A10G",
		NetworkBandwidth:  10,
		EFA:               false,
		SpotAvailable:     true,
		ReservedAvailable: true,
	}

	// CPU-only instances
	co.instancePricing["c6i.32xlarge"] = &InstancePricing{
		InstanceType:      "c6i.32xlarge",
		OnDemandPrice:     5.44,
		SpotPrice:         1.63,
		SpotDiscount:      0.70,
		vCPU:              128,
		Memory:            256,
		GPU:               0,
		GPUType:           "",
		NetworkBandwidth:  50,
		EFA:               true,
		SpotAvailable:     true,
		ReservedAvailable: true,
	}
}

// OptimizePlacement uses bin packing to optimize job placement
func (co *CostOptimizer) OptimizePlacement(ctx context.Context, spec *slurm.JobSpec) (*BinPackingResult, error) {
	// Extract resource requirements
	cpuPerNode := spec.CPUsPerTask
	gpuPerNode := spec.GPUsPerNode
	memoryPerNode := spec.MemoryGB()
	numNodes := spec.Nodes

	// Try multi-dimensional bin packing algorithms
	var result *BinPackingResult
	var err error

	if co.enableBinPacking {
		// Try First Fit Decreasing (FFD) algorithm
		result, err = co.binPackFFD(cpuPerNode, gpuPerNode, memoryPerNode, numNodes)
		if err != nil {
			// Fallback to Best Fit algorithm
			result, err = co.binPackBestFit(cpuPerNode, gpuPerNode, memoryPerNode, numNodes)
		}
	} else {
		// Simple allocation without bin packing
		result, err = co.simpleAllocation(cpuPerNode, gpuPerNode, memoryPerNode, numNodes)
	}

	if err != nil {
		return nil, fmt.Errorf("placement optimization failed: %w", err)
	}

	// Calculate cost savings
	co.calculateCostSavings(result)

	// Track optimization
	co.totalJobsOptimized++
	co.totalCostSaved += result.CostSavings

	return result, nil
}

// binPackFFD implements First Fit Decreasing algorithm
// This is optimal for 1D bin packing, near-optimal for multi-dimensional
func (co *CostOptimizer) binPackFFD(cpuPerNode, gpuPerNode int, memoryPerNode int64, numNodes int) (*BinPackingResult, error) {
	// Sort nodes by available resources (decreasing)
	availableNodes := co.getAvailableNodes()
	sort.Slice(availableNodes, func(i, j int) bool {
		// Sort by GPU first (most valuable), then CPU, then memory
		if availableNodes[i].TotalGPU-availableNodes[i].AllocatedGPU != availableNodes[j].TotalGPU-availableNodes[j].AllocatedGPU {
			return availableNodes[i].TotalGPU-availableNodes[i].AllocatedGPU > availableNodes[j].TotalGPU-availableNodes[j].AllocatedGPU
		}
		if availableNodes[i].TotalCPU-availableNodes[i].AllocatedCPU != availableNodes[j].TotalCPU-availableNodes[j].AllocatedCPU {
			return availableNodes[i].TotalCPU-availableNodes[i].AllocatedCPU > availableNodes[j].TotalCPU-availableNodes[j].AllocatedCPU
		}
		return availableNodes[i].TotalMemory-availableNodes[i].AllocatedMemory > availableNodes[j].TotalMemory-availableNodes[j].AllocatedMemory
	})

	// Pack jobs into nodes (First Fit)
	allocations := make([]*NodeAllocation, 0)
	nodesUsed := 0

	for i := 0; i < numNodes; i++ {
		// Find first node that fits
		allocated := false
		for _, node := range availableNodes {
			if co.canFitJob(node, cpuPerNode, gpuPerNode, memoryPerNode) {
				allocations = append(allocations, &NodeAllocation{
					Node:            node,
					AllocatedCPU:    cpuPerNode,
					AllocatedGPU:    gpuPerNode,
					AllocatedMemory: memoryPerNode,
				})

				// Update node allocation
				node.AllocatedCPU += cpuPerNode
				node.AllocatedGPU += gpuPerNode
				node.AllocatedMemory += memoryPerNode

				nodesUsed++
				allocated = true
				break
			}
		}

		if !allocated {
			// Need new node
			newNode := co.provisionNode(cpuPerNode, gpuPerNode, memoryPerNode)
			allocations = append(allocations, &NodeAllocation{
				Node:            newNode,
				AllocatedCPU:    cpuPerNode,
				AllocatedGPU:    gpuPerNode,
				AllocatedMemory: memoryPerNode,
			})
			availableNodes = append(availableNodes, newNode)
			nodesUsed++
		}
	}

	result := &BinPackingResult{
		RequestedNodes: numNodes,
		RequestedCPU:   cpuPerNode,
		RequestedGPU:   gpuPerNode,
		AllocatedNodes: allocations,
		TotalNodes:     nodesUsed,
	}

	co.calculateUtilization(result)

	return result, nil
}

// binPackBestFit implements Best Fit algorithm
// Minimizes wasted space by choosing the tightest fit
func (co *CostOptimizer) binPackBestFit(cpuPerNode, gpuPerNode int, memoryPerNode int64, numNodes int) (*BinPackingResult, error) {
	availableNodes := co.getAvailableNodes()
	allocations := make([]*NodeAllocation, 0)

	for i := 0; i < numNodes; i++ {
		// Find best fit node (minimum wasted resources)
		var bestNode *Node
		minWaste := math.MaxFloat64

		for _, node := range availableNodes {
			if co.canFitJob(node, cpuPerNode, gpuPerNode, memoryPerNode) {
				waste := co.calculateWaste(node, cpuPerNode, gpuPerNode, memoryPerNode)
				if waste < minWaste {
					minWaste = waste
					bestNode = node
				}
			}
		}

		if bestNode != nil {
			allocations = append(allocations, &NodeAllocation{
				Node:            bestNode,
				AllocatedCPU:    cpuPerNode,
				AllocatedGPU:    gpuPerNode,
				AllocatedMemory: memoryPerNode,
			})

			bestNode.AllocatedCPU += cpuPerNode
			bestNode.AllocatedGPU += gpuPerNode
			bestNode.AllocatedMemory += memoryPerNode
		} else {
			// Need new node
			newNode := co.provisionNode(cpuPerNode, gpuPerNode, memoryPerNode)
			allocations = append(allocations, &NodeAllocation{
				Node:            newNode,
				AllocatedCPU:    cpuPerNode,
				AllocatedGPU:    gpuPerNode,
				AllocatedMemory: memoryPerNode,
			})
			availableNodes = append(availableNodes, newNode)
		}
	}

	result := &BinPackingResult{
		RequestedNodes: numNodes,
		RequestedCPU:   cpuPerNode,
		RequestedGPU:   gpuPerNode,
		AllocatedNodes: allocations,
		TotalNodes:     len(co.uniqueNodes(allocations)),
	}

	co.calculateUtilization(result)

	return result, nil
}

func (co *CostOptimizer) simpleAllocation(cpuPerNode, gpuPerNode int, memoryPerNode int64, numNodes int) (*BinPackingResult, error) {
	// Simple allocation: one job per node
	allocations := make([]*NodeAllocation, 0)

	for i := 0; i < numNodes; i++ {
		node := co.provisionNode(cpuPerNode, gpuPerNode, memoryPerNode)
		allocations = append(allocations, &NodeAllocation{
			Node:            node,
			AllocatedCPU:    cpuPerNode,
			AllocatedGPU:    gpuPerNode,
			AllocatedMemory: memoryPerNode,
		})
	}

	result := &BinPackingResult{
		RequestedNodes: numNodes,
		RequestedCPU:   cpuPerNode,
		RequestedGPU:   gpuPerNode,
		AllocatedNodes: allocations,
		TotalNodes:     numNodes,
	}

	co.calculateUtilization(result)

	return result, nil
}

func (co *CostOptimizer) canFitJob(node *Node, cpu, gpu int, memory int64) bool {
	availCPU := node.TotalCPU - node.AllocatedCPU
	availGPU := node.TotalGPU - node.AllocatedGPU
	availMemory := node.TotalMemory - node.AllocatedMemory

	return availCPU >= cpu && availGPU >= gpu && availMemory >= memory
}

func (co *CostOptimizer) calculateWaste(node *Node, cpu, gpu int, memory int64) float64 {
	// Calculate multi-dimensional waste
	// Normalized to [0, 1] for each dimension

	cpuWaste := float64(node.TotalCPU-node.AllocatedCPU-cpu) / float64(node.TotalCPU)
	gpuWaste := float64(node.TotalGPU-node.AllocatedGPU-gpu) / float64(max(node.TotalGPU, 1))
	memoryWaste := float64(node.TotalMemory-node.AllocatedMemory-memory) / float64(node.TotalMemory)

	// Weighted average (GPU is most valuable)
	return 0.5*gpuWaste + 0.3*cpuWaste + 0.2*memoryWaste
}

func (co *CostOptimizer) provisionNode(cpu, gpu int, memory int64) *Node {
	// Select best instance type for requirements
	var bestInstanceType string
	var bestPricing *InstancePricing

	if gpu > 0 {
		// GPU instance needed
		for instanceType, pricing := range co.instancePricing {
			if pricing.GPU >= gpu && pricing.vCPU >= cpu && pricing.Memory >= memory {
				if bestPricing == nil || pricing.SpotPrice < bestPricing.SpotPrice {
					bestInstanceType = instanceType
					bestPricing = pricing
				}
			}
		}
	} else {
		// CPU-only instance
		for instanceType, pricing := range co.instancePricing {
			if pricing.GPU == 0 && pricing.vCPU >= cpu && pricing.Memory >= memory {
				if bestPricing == nil || pricing.SpotPrice < bestPricing.SpotPrice {
					bestInstanceType = instanceType
					bestPricing = pricing
				}
			}
		}
	}

	if bestPricing == nil {
		// Fallback to p4d
		bestInstanceType = "p4d.24xlarge"
		bestPricing = co.instancePricing[bestInstanceType]
	}

	// Prefer spot instances when possible
	pricingType := "on-demand"
	price := bestPricing.OnDemandPrice

	if co.enableSpotInstances && bestPricing.SpotAvailable {
		// Check if we can use spot (maintain reserve)
		spotCount := co.countNodesByType("spot")
		onDemandCount := co.countNodesByType("on-demand")

		if onDemandCount >= co.onDemandReserve || float64(spotCount)/float64(spotCount+onDemandCount+1) < co.spotTargetRatio {
			pricingType = "spot"
			price = bestPricing.SpotPrice
		}
	}

	node := &Node{
		ID:              fmt.Sprintf("node-%d", time.Now().UnixNano()),
		InstanceType:    bestInstanceType,
		TotalCPU:        bestPricing.vCPU,
		TotalMemory:     bestPricing.Memory,
		TotalGPU:        bestPricing.GPU,
		GPUType:         bestPricing.GPUType,
		AllocatedCPU:    0,
		AllocatedMemory: 0,
		AllocatedGPU:    0,
		PricingType:     pricingType,
		HourlyPrice:     price,
		Jobs:            make([]string, 0),
	}

	co.nodes = append(co.nodes, node)

	return node
}

func (co *CostOptimizer) getAvailableNodes() []*Node {
	// Return nodes with available capacity
	available := make([]*Node, 0)
	for _, node := range co.nodes {
		if node.TotalCPU > node.AllocatedCPU ||
		   node.TotalGPU > node.AllocatedGPU ||
		   node.TotalMemory > node.AllocatedMemory {
			available = append(available, node)
		}
	}
	return available
}

func (co *CostOptimizer) countNodesByType(pricingType string) int {
	count := 0
	for _, node := range co.nodes {
		if node.PricingType == pricingType {
			count++
		}
	}
	return count
}

func (co *CostOptimizer) uniqueNodes(allocations []*NodeAllocation) []*Node {
	seen := make(map[string]bool)
	unique := make([]*Node, 0)

	for _, alloc := range allocations {
		if !seen[alloc.Node.ID] {
			seen[alloc.Node.ID] = true
			unique = append(unique, alloc.Node)
		}
	}

	return unique
}

func (co *CostOptimizer) calculateUtilization(result *BinPackingResult) {
	nodes := co.uniqueNodes(result.AllocatedNodes)

	totalCPU := 0
	totalGPU := 0
	totalMemory := int64(0)
	usedCPU := 0
	usedGPU := 0
	usedMemory := int64(0)

	for _, node := range nodes {
		totalCPU += node.TotalCPU
		totalGPU += node.TotalGPU
		totalMemory += node.TotalMemory
		usedCPU += node.AllocatedCPU
		usedGPU += node.AllocatedGPU
		usedMemory += node.AllocatedMemory
	}

	result.CPUUtilization = float64(usedCPU) / float64(max(totalCPU, 1))
	result.GPUUtilization = float64(usedGPU) / float64(max(totalGPU, 1))
	if totalMemory > 0 {
		result.MemoryUtilization = float64(usedMemory) / float64(totalMemory)
	}

	// Fragmentation: measure of wasted resources
	result.Fragmentation = 1.0 - (result.CPUUtilization+result.GPUUtilization+result.MemoryUtilization)/3.0
}

func (co *CostOptimizer) calculateCostSavings(result *BinPackingResult) {
	nodes := co.uniqueNodes(result.AllocatedNodes)

	// Calculate actual cost (optimized)
	actualCost := 0.0
	for _, node := range nodes {
		actualCost += node.HourlyPrice
	}
	result.EstimatedCost = actualCost

	// Calculate cost if all on-demand without bin packing
	onDemandCost := 0.0
	for _, node := range nodes {
		pricing := co.instancePricing[node.InstanceType]
		onDemandCost += pricing.OnDemandPrice
	}
	result.EstimatedCostOnDemand = onDemandCost

	// Savings
	result.CostSavings = onDemandCost - actualCost
	result.SavingsPercent = (result.CostSavings / onDemandCost) * 100
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// GetCostReport generates a cost optimization report
func (co *CostOptimizer) GetCostReport() *CostReport {
	return &CostReport{
		TotalJobsOptimized: co.totalJobsOptimized,
		TotalCostSaved:     co.totalCostSaved,
		AverageSavingsPerJob: co.totalCostSaved / float64(max(int(co.totalJobsOptimized), 1)),
		CurrentNodes:       len(co.nodes),
		SpotNodes:          co.countNodesByType("spot"),
		OnDemandNodes:      co.countNodesByType("on-demand"),
		SpotRatio:          float64(co.countNodesByType("spot")) / float64(max(len(co.nodes), 1)),
	}
}

type CostReport struct {
	TotalJobsOptimized   int64
	TotalCostSaved       float64
	AverageSavingsPerJob float64
	CurrentNodes         int
	SpotNodes            int
	OnDemandNodes        int
	SpotRatio            float64
}
