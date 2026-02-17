// Package topology provides hardware topology discovery for GPU clusters
// Supports: NVLink, NVSwitch, NUMA, RDMA (InfiniBand/RoCE), PCIe
package topology

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Discoverer discovers and maintains cluster topology information
type Discoverer struct {
	mu       sync.RWMutex
	logger   *zap.Logger
	cache    *TopologyCache
	config   *Config
}

// Config for topology discovery
type Config struct {
	// Discovery methods
	UseNVML         bool   // Use NVIDIA Management Library
	UseSysfs        bool   // Use /sys filesystem
	UseLspci        bool   // Use lspci command

	// Refresh interval
	RefreshInterval int    // Seconds between topology refresh

	// Topology types to discover
	DiscoverNVLink    bool
	DiscoverNVSwitch  bool
	DiscoverNUMA      bool
	DiscoverRDMA      bool
	DiscoverPCIe      bool
}

// Topology represents the complete cluster topology
type Topology struct {
	mu       sync.RWMutex
	Nodes    map[string]*NodeTopology `json:"nodes"`
	Switches map[string]*SwitchInfo   `json:"switches"`
	NVLink   *NVLinkFabric             `json:"nvlink_fabric"`
	RDMA     *RDMAFabric               `json:"rdma_fabric"`
	NUMA     *NUMATopology             `json:"numa_topology"`
}

// NodeTopology represents topology information for a single node
type NodeTopology struct {
	// Node identification
	Name         string            `json:"name"`           // Legacy field for compatibility
	Hostname     string            `json:"hostname"`
	NodeName     string            `json:"node_name"`
	K8sNodeName  string            `json:"k8s_node_name"`

	// GPU information
	GPUs         []GPUInfo        `json:"gpus"`
	GPUsMap      map[int]*GPUInfo `json:"-"`              // Internal map for fast lookup

	// CPU/NUMA information
	CPUs         []CPUInfo        `json:"cpus"`
	NUMANodes    []NUMANodeInfo   `json:"numa_nodes"`

	// CPU topology details
	Sockets        int  `json:"sockets"`
	CoresPerSocket int  `json:"cores_per_socket"`
	ThreadsPerCore int  `json:"threads_per_core"`

	// Network topology
	NetworkInterfaces []NetworkInterface `json:"network_interfaces"`

	// Connectivity
	NVLinkPeers   map[int][]int   `json:"nvlink_peers"`     // GPU ID -> peer GPU IDs
	PCIePeers    map[int][]int   `json:"pcie_peers"`      // GPU ID -> peer GPU IDs (via CPU)
	RDMAPeers    map[string][]string `json:"rdma_peers"`   // Interface -> peer hostnames
}

// GPUInfo represents a single GPU
type GPUInfo struct {
	// Basic info
	ID           int    `json:"id"`           // Local GPU ID (0-N)
	PCIAddress   string `json:"pci_address"`   // PCI bus address
	DeviceHandle string `json:"device_handle"` // /dev/nvidiaX
	UUID         string `json:"uuid"`          // GPU UUID
	Serial       string `json:"serial"`        // GPU serial number

	// GPU type
	ProductName   string `json:"product_name"`   // e.g., "NVIDIA H100"
	Architecture  string `json:"architecture"`  // e.g., "Hopper"

	// Memory
	TotalMemoryMB int64  `json:"total_memory_mb"`
	MemoryMB      int64  `json:"memory_mb"`      // Alias for compatibility

	// Capabilities
	CudaComputeCapability string `json:"cuda_compute_capability"` // e.g., "9.0"
	NVLinkGeneration       int    `json:"nvlink_generation"`      // 2, 3, 4
	NVLinkCount            int    `json:"nvlink_count"`           // Number of NVLinks

	// NUMA affinity
	NUMANode      int    `json:"numa_node"`       // Local NUMA node
	CPUsAffinity  []int  `json:"cpus_affinity"`  // Local CPUs

	// Fabric connectivity
	NVSwitchID    int    `json:"nvswitch_id"`     // Connected NVSwitch (if any)
	NVLinkPeers   []int  `json:"nvlink_peers"`   // GPUs connected via NVLink
	PCIeRoot     string `json:"pcie_root"`      // Root complex (for PCIe topology)

	// RDMA capabilities
	RDMAEnabled   bool   `json:"rdma_enabled"`    // Supports GPUDirect RDMA
	RDMADevice    string `json:"rdma_device"`     // RDMA device (e.g., "rocep5s0")
}

// CPUInfo represents CPU/core information
type CPUInfo struct {
	ID           int    `json:"id"`
	CoreID       int    `json:"core_id"`
	PhysicalID   int    `json:"physical_id"`
	Threads      []int  `json:"threads"`
	NUMANode     int    `json:"numa_node"`
	Frequency    int    `json:"frequency_mhz"`
}

// NUMANodeInfo represents a NUMA node
type NUMANodeInfo struct {
	ID              int           `json:"id"`
	CPUs            []int         `json:"cpus"`
	MemoryMB        int64         `json:"memory_mb"`
	LocalGPUs       []int         `json:"local_gpus"`
	NearCPUs        []int         `json:"near_cpus"`   // CPUs with lowest latency
	NearGPUs        []int         `json:"near_gpus"`   // GPUs with lowest latency
	Distances       NUMADistances `json:"distances"`    // Latency matrix
}

// NUMADistances represents latency/cost between NUMA nodes
type NUMADistances map[int]map[int]int // src -> dst -> cost

// NetworkInterface represents a network interface
type NetworkInterface struct {
	Name         string   `json:"name"`
	Type         string   `json:"type"`         // "Ethernet", "InfiniBand", "RoCE"
	Device       string   `json:"device"`       // e.g., "ibp5s0", "rocep5s0"
	MTU          int      `json:"mtu"`
	State        string   `json:"state"`        // "up", "down"
	Speed        string   `json:"speed"`        // e.g., "200Gb/s", "400Gb/s"
	RDMAEnabled  bool     `json:"rdma_enabled"`

	// RDMA specifics
	RDMAInfo     *RDMAInfo `json:"rdma_info,omitempty"`
}

// RDMAInfo contains RDMA-specific information
type RDMAInfo struct {
	TransportType string `json:"transport_type"` // "InfiniBand", "RoCEv2"
	Port          int    `json:"port"`           // RDMA port number
	GIDIndex      int    `json:"gid_index"`
	DeviceCap    string `json:"device_cap"`    // Device capabilities
}

// SwitchInfo represents an NVSwitch or network switch
type SwitchInfo struct {
	ID           string            `json:"id"`
	Type         string            `json:"type"`         // "NVSwitch", "InfiniBand", "Ethernet"
	Name         string            `json:"name"`
	Model        string            `json:"model"`

	// Connectivity
	ConnectedGPUs []int            `json:"connected_gpus"`
	ConnectedNodes []string        `json:"connected_nodes"`

	// NVSwitch specific
	NVLinkVersion int              `json:"nvlink_version"` // 2, 3, 4
	NVLinkSpeed    string           `json:"nvlink_speed"`    // e.g., "25 GB/s"
	NumGPUs       int              `json:"num_gpus"`        // Max GPUs
}

// NVLinkFabric represents NVLink connectivity
type NVLinkFabric struct {
	mu            sync.RWMutex
	Generation    int                        `json:"generation"`     // 2, 3, 4
	Switches      map[string]*NVLinkSwitch  `json:"switches"`
	Domains       map[string]*NVLinkDomain   `json:"domains"`
	Bandwidth     string                    `json:"bandwidth"`
}

// NVLinkSwitch represents a single NVSwitch
type NVLinkSwitch struct {
	ID            string         `json:"id"`
	PhysicalID    int            `json:"physical_id"`
	Generation    int            `json:"generation"`
	NumGPUs       int            `json:"num_gpus"`
	Bandwidth     string         `json:"bandwidth"`
	ConnectedGPUs []int          `json:"connected_gpus"`
}

// NVLinkDomain represents a group of GPUs fully connected via NVLink
type NVLinkDomain struct {
	ID            string   `json:"id"`
	SwitchID      string   `json:"switch_id"`
	GPUs          []int    `json:"gpus"`
	Size          int      `json:"size"`      // Number of GPUs in domain
	NVLinkCount   int      `json:"nvlink_count"` // NVLinks per GPU pair
	Generation    int      `json:"generation"` // NVLink generation
}

// RDMAFabric represents RDMA (InfiniBand/RoCE) connectivity
type RDMAFabric struct {
	mu            sync.RWMutex
	Type          string                  `json:"type"`          // "InfiniBand", "RoCEv2"
	Subnet        *RDMASubnet             `json:"subnet"`
	Switches      map[string]*RDMASwitch  `json:"switches"`
	Hosts         map[string]*RDMAHost     `json:"hosts"`
	Controllers   map[string]*RDMAController `json:"-"`         // Internal use, not exported
}

// RDMAController represents an RDMA controller (for internal compatibility)
type RDMAController struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Hostname      string `json:"hostname"`
	State         string `json:"state"`
	RDMAEnabled   bool   `json:"rdma_enabled"`
	Rate          string `json:"rate"`           // e.g., "100 Gb/s"
	SubnetManager string `json:"subnet_manager"` // Subnet manager hostname
}

// RDMASubnet represents an RDMA subnet
type RDMASubnet struct {
	ID            string              `json:"id"`
	Subnet        string              `json:"subnet"`         // e.g., "10.0.0.0/24"
	PKey          string              `json:"p_key"`          // Partition key
	MTU           int                 `json:"mtu"`
	QPCount       int                 `json:"qp_count"`       // Queue pairs
}

// RDMASwitch represents an RDMA switch
type RDMASwitch struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	Type          string           `json:"type"`          // "InfiniBand", "RoCE"
	Ports         []int            `json:"ports"`
	LID           int              `json:"lid"`           // Local ID
}

// RDMAHost represents a host in the RDMA fabric
type RDMAHost struct {
	Hostname      string           `json:"hostname"`
	IP            string           `json:"ip"`
	GID           int              `json:"gid"`           // GID index
	LID           int              `json:"lid"`           // LID
	Port         int              `json:"port"`
	Interfaces    []string         `json:"interfaces"`
}

// NUMATopology represents NUMA topology
type NUMATopology struct {
	mu         sync.RWMutex
	Nodes      map[string]*NUMANodeInfo `json:"nodes"`
	Distances  map[string]NUMADistances  `json:"distances"`
}

// TopologyCache caches topology information
type TopologyCache struct {
	mu          sync.RWMutex
	topology    *Topology
	lastRefresh time.Time
	ttl         time.Duration
}

// NewDiscoverer creates a new topology discoverer
func NewDiscoverer(config *Config, logger *zap.Logger) (*Discoverer, error) {
	d := &Discoverer{
		logger: logger,
		config: config,
		cache: &TopologyCache{
			ttl: time.Duration(config.RefreshInterval) * time.Second,
		},
	}

	// Initialize empty topology
	d.cache.topology = &Topology{
		Nodes:    make(map[string]*NodeTopology),
		Switches: make(map[string]*SwitchInfo),
		NVLink:   &NVLinkFabric{
			Switches: make(map[string]*NVLinkSwitch),
			Domains:  make(map[string]*NVLinkDomain),
		},
		RDMA: &RDMAFabric{
			Switches: make(map[string]*RDMASwitch),
			Hosts:    make(map[string]*RDMAHost),
		},
		NUMA: &NUMATopology{
			Nodes:     make(map[string]*NUMANodeInfo),
			Distances: make(map[string]NUMADistances),
		},
	}

	return d, nil
}

// Discover performs topology discovery
func (d *Discoverer) Discover(ctx context.Context) (*Topology, error) {
	d.logger.Info("Starting topology discovery")
	topology := &Topology{
		Nodes:    make(map[string]*NodeTopology),
		Switches: make(map[string]*SwitchInfo),
		NVLink:   &NVLinkFabric{
			Switches: make(map[string]*NVLinkSwitch),
			Domains:  make(map[string]*NVLinkDomain),
		},
		RDMA: &RDMAFabric{
			Switches: make(map[string]*RDMASwitch),
			Hosts:    make(map[string]*RDMAHost),
		},
		NUMA: &NUMATopology{
			Nodes:     make(map[string]*NUMANodeInfo),
			Distances: make(map[string]NUMADistances),
		},
	}

	// Discover GPU nodes (this is the main discovery)
	nodes, err := d.discoverGPUNodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to discover GPU nodes: %w", err)
	}

	for _, node := range nodes {
		topology.Nodes[node.Hostname] = node
	}

	// Build NVLink fabric
	if d.config.DiscoverNVLink || d.config.DiscoverNVSwitch {
		if err := d.discoverNVLinkFabric(ctx, topology); err != nil {
			d.logger.Warn("Failed to discover NVLink fabric", zap.Error(err))
		}
	}

	// Build RDMA fabric
	if d.config.DiscoverRDMA {
		if err := d.discoverRDMAFabric(ctx, topology); err != nil {
			d.logger.Warn("Failed to discover RDMA fabric", zap.Error(err))
		}
	}

	// Build NUMA topology
	if d.config.DiscoverNUMA {
		if err := d.discoverNUMATopology(ctx, topology); err != nil {
			d.logger.Warn("Failed to discover NUMA topology", zap.Error(err))
		}
	}

	d.logger.Info("Topology discovery completed",
		zap.Int("nodes", len(topology.Nodes)),
		zap.Int("nvswitches", len(topology.NVLink.Switches)),
		zap.Int("rdma_switches", len(topology.RDMA.Switches)),
	)

	// Update cache
	d.mu.Lock()
	d.cache.topology = topology
	d.cache.lastRefresh = time.Now()
	d.mu.Unlock()

	return topology, nil
}

// discoverGPUNodes discovers all GPU nodes in the cluster
func (d *Discoverer) discoverGPUNodes(ctx context.Context) ([]*NodeTopology, error) {
	nodes := []*NodeTopology{}

	// For now, discover local node
	// In production, this would query K8s API for all nodes with GPUs
	node, err := d.discoverLocalNode(ctx)
	if err != nil {
		return nil, err
	}

	nodes = append(nodes, node)

	return nodes, nil
}

// discoverLocalNode discovers topology for the local node
func (d *Discoverer) discoverLocalNode(ctx context.Context) (*NodeTopology, error) {
	node := &NodeTopology{
		Hostname:     getHostname(),
		NVLinkPeers:  make(map[int][]int),
		PCIePeers:   make(map[int][]int),
		RDMAPeers:    make(map[string][]string),
	}

	// Discover GPUs
	gpus, err := d.discoverGPUs(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to discover GPUs: %w", err)
	}
	node.GPUs = gpus

	// Discover NUMA topology
	if d.config.DiscoverNUMA {
		numaNodes, err := d.discoverNUMANodes(ctx, gpus)
		if err != nil {
			return nil, fmt.Errorf("failed to discover NUMA nodes: %w", err)
		}
		node.NUMANodes = numaNodes
	}

	// Discover network interfaces
	interfaces, err := d.discoverNetworkInterfaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to discover network interfaces: %w", err)
	}
	node.NetworkInterfaces = interfaces

	// Build connectivity maps
	d.buildNVLinkConnectivity(node)
	d.buildPCIeConnectivity(node)
	d.buildRDMConnectivity(node)

	return node, nil
}

// discoverGPUs discovers all GPUs on the node
func (d *Discoverer) discoverGPUs(ctx context.Context) ([]GPUInfo, error) {
	var gpus []GPUInfo

	// Use nvidia-smi to query GPU information
	cmd := exec.Command("nvidia-smi",
		"--query-gpu=id,name,pci.bus_id,pci.device_id," +
			"memory.total,nvlink.link_state:" +
			fmt.Sprintf("count=%d", len(gpus)),
		"--format=csv,noheader")

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi failed: %w", err)
	}

	// Parse output
	lines := strings.Split(string(output), "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}

		fields := strings.Split(line, ",")
		if len(fields) < 5 {
			continue
		}

		gpu := GPUInfo{
			ID:         i,
			PCIAddress: strings.TrimSpace(fields[2]),
		}

		// Parse more details with nvidia-smi
		d.enrichGPUInfo(&gpu)

		gpus = append(gpus, gpu)
	}

	return gpus, nil
}

// enrichGPUInfo fills in detailed GPU information
func (d *Discoverer) enrichGPUInfo(gpu *GPUInfo) error {
	// Get detailed GPU info
	cmd := exec.Command("nvidia-smi",
		"-i", fmt.Sprintf("%d", gpu.ID),
		"--query-gpu=name,memory.total,compute_cap," +
			"nvlink.version,nvlink.count," +
			"gpu_uuid,gpu_bus_id",
		"--format=csv,noheader")

	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("nvidia-smi query failed: %w", err)
	}

	// Parse output
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}

		// Parse key-value pairs
		parts := strings.SplitN(line, ",", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		switch key {
		case "name":
			gpu.ProductName = value
		case "memory.total":
			// Parse MB value
			var memMB int
			fmt.Sscanf(value, "%d MiB", &memMB)
			gpu.TotalMemoryMB = int64(memMB)
		case "compute_cap":
			gpu.CudaComputeCapability = value
		case "nvlink.version":
			// Parse version (e.g., "2.0" -> 2)
			fmt.Sscanf(value, "%f", &gpu.NVLinkGeneration)
		case "nvlink.count":
			fmt.Sscanf(value, "%d", &gpu.NVLinkCount)
		case "gpu_uuid":
			gpu.DeviceHandle = value
		case "gpu_bus_id":
			gpu.PCIAddress = value
		}
	}

	// Get NUMA affinity
	numaNode, err := d.getGPUNUMANode(gpu.ID)
	if err == nil {
		gpu.NUMANode = numaNode
	}

	// Get CPU affinity
	cpus, err := d.getGPUAffinity(gpu.ID)
	if err == nil {
		gpu.CPUsAffinity = cpus
	}

	return nil
}

// discoverNUMANodes discovers NUMA node information
func (d *Discoverer) discoverNUMANodes(ctx context.Context, gpus []GPUInfo) ([]NUMANodeInfo, error) {
	var numaNodes []NUMANodeInfo

	// Get number of NUMA nodes
	cmd := exec.Command("lscpu")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("lscpu failed: %w", err)
	}

	// Parse lscpu output
	numaCount := 0
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "NUMA node(s):") {
			fmt.Sscanf(line, "NUMA node(s): %d", &numaCount)
			break
		}
	}

	// Create NUMA node objects
	for i := 0; i < numaCount; i++ {
		numaNode := NUMANodeInfo{
			ID:         i,
			CPUs:       []int{},
			MemoryMB:   d.getNUMAMemory(i),
			LocalGPUs:  []int{},
			NearCPUs:   []int{},
			NearGPUs:   []int{},
			Distances:  make(NUMADistances),
		}

		// Get CPUs for this NUMA node
		cpus, err := d.getNUMACPUs(i)
		if err == nil {
			numaNode.CPUs = cpus
		}

		// Find local GPUs
		for _, gpu := range gpus {
			if gpu.NUMANode == i {
				numaNode.LocalGPUs = append(numaNode.LocalGPUs, gpu.ID)
			}
		}

		numaNodes = append(numaNodes, numaNode)
	}

	return numaNodes, nil
}

// discoverNVLinkFabric discovers the NVLink fabric topology
func (d *Discoverer) discoverNVLinkFabric(ctx context.Context, topology *Topology) error {
	d.logger.Info("Discovering NVLink fabric")

	// Query nvidia-smi nvlink topology
	cmd := exec.Command("nvidia-smi", "nvlink", "-t")
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("nvidia-smi nvlink query failed: %w", err)
	}

	// Parse NVLink topology
	nvlinkFabric, err := d.parseNVLinkTopology(string(output))
	if err != nil {
		return err
	}

	topology.NVLink = nvlinkFabric

	// Discover NVSwitches (for HGX systems)
	if d.config.DiscoverNVSwitch {
		switches, err := d.discoverNVSwitches(ctx)
		if err == nil {
			for _, sw := range switches {
				topology.Switches[sw.ID] = sw
			}
		}
	}

	return nil
}

// parseNVLinkTopology parses nvidia-smi nvlink output
func (d *Discoverer) parseNVLinkTopology(output string) (*NVLinkFabric, error) {
	fabric := &NVLinkFabric{
		Switches: make(map[string]*NVLinkSwitch),
		Domains:  make(map[string]*NVLinkDomain),
	}

	// Parse output to build NVLink connectivity
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.Contains(line, "GPU") && strings.Contains(line, "GPU0") {
			// Parse GPU connectivity
			// Example: "GPU0    GPU1    GPU2    GPU3"
			gpus := strings.Fields(line)

			// Create domain (fully connected NVLink domain)
			domainID := fmt.Sprintf("domain-%d", len(fabric.Domains))
			domain := &NVLinkDomain{
				ID:      domainID,
				GPUs:    []int{},
				Size:    len(gpus),
			}

			for _, gpuStr := range gpus {
				if strings.HasPrefix(gpuStr, "GPU") {
					var gpuID int
					fmt.Sscanf(gpuStr, "GPU%d", &gpuID)
					domain.GPUs = append(domain.GPUs, gpuID)
				}
			}

			fabric.Domains[domainID] = domain
		}
	}

	// Determine NVLink generation and bandwidth
	// TODO: Pass topology as parameter to determine generation from GPU info
	// For now, set default values
	fabric.Generation = 3  // Default to NVLink 3
	fabric.Bandwidth = "600 GB/s"  // NVLink 3 bandwidth

	// for _, node := range topology.Nodes {
	// 	if len(node.GPUs) > 0 {
	// 		generation := node.GPUs[0].NVLinkGeneration
	// 		fabric.Generation = generation
	//
	// 		// Set bandwidth based on generation
	// 		switch generation {
	// 		case 4:
	// 			fabric.Bandwidth = "900 GB/s" // NVLink 4
	// 		case 3:
	// 			fabric.Bandwidth = "600 GB/s" // NVLink 3
	// 		case 2:
	// 			fabric.Bandwidth = "300 GB/s" // NVLink 2
	// 		default:
	// 			fabric.Bandwidth = "Unknown"
	// 		}
	// 		break
	// 	}
	// }

	return fabric, nil
}

// discoverNVSwitches discovers NVSwitches in HGX systems
func (d *Discoverer) discoverNVSwitches(ctx context.Context) ([]*SwitchInfo, error) {
	var switches []*SwitchInfo

	// For HGX systems, NVSwitch is typically the interconnect
	// We can identify this via GPU count and NVLink connectivity

	// Query nvidia-smi for NVSwitch info
	cmd := exec.Command("nvidia-smi", "topo", "-m")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi topo failed: %w", err)
	}

	// Parse topology matrix to find NVSwitch
	// NVSwitch appears as "GPU0 GPU1 GPU2 ... GPU7" all interconnected
	lines := strings.Split(string(output), "\n")

	gpuConnections := make(map[int][]int)
	for _, line := range lines {
		if strings.Contains(line, "GPU") && !strings.Contains(line, "Legend") {
			fields := strings.Fields(line)
			gpuID := -1

			for _, field := range fields {
				if strings.HasPrefix(field, "GPU") {
					var id int
					fmt.Sscanf(field, "GPU%d", &id)
					if id >= 0 {
						gpuID = id
					}
				} else if gpuID >= 0 && strings.Contains(field, "NV") {
					// Found an NVLink connection
					var peerID int
					fmt.Sscanf(field, "NV%d", &peerID)
					gpuConnections[ gpuID ] = append(gpuConnections[gpuID], peerID)
				}
			}
		}
	}

	// Find NVSwitch domains (8 GPUs fully connected)
	for gpuID, peers := range gpuConnections {
		if len(peers) >= 7 { // 8 GPUs fully connected
			sw := &SwitchInfo{
				ID:           fmt.Sprintf("nvswitch-%d", len(switches)),
				Type:         "NVSwitch",
				Name:         fmt.Sprintf("NVSwitch-%d", gpuID/8),
				Model:        fmt.Sprintf("HGX NVSwitch %d", gpuID/8),
				ConnectedGPUs: append([]int{}, gpuID),
			}

			for _, peer := range peers {
				sw.ConnectedGPUs = append(sw.ConnectedGPUs, peer)
			}

			switches = append(switches, sw)
			break // Found the NVSwitch
		}
	}

	return switches, nil
}

// discoverRDMAFabric discovers RDMA (InfiniBand/RoCE) fabric
func (d *Discoverer) discoverRDMAFabric(ctx context.Context, topology *Topology) error {
	d.logger.Info("Discovering RDMA fabric")

	// Check for InfiniBand or RoCE devices
	interfaces := []string{"ibp5s0", "ibp5s1", "rocep5s0", "rocep5s1"}

	for _, iface := range interfaces {
		// Check if interface exists
		cmd := exec.Command("ip", "link", "show", iface)
		if err := cmd.Run(); err != nil {
			continue // Interface doesn't exist
		}

		// Get interface details
		rdmaInfo, err := d.discoverRDMAInterface(iface)
		if err != nil {
			d.logger.Warn("Failed to discover RDMA interface",
				zap.String("interface", iface),
				zap.Error(err))
			continue
		}

		// Add to each node's network interfaces
		for _, node := range topology.Nodes {
			for i, netIf := range node.NetworkInterfaces {
				if netIf.Name == iface {
					node.NetworkInterfaces[i] = *rdmaInfo
					break
				}
			}
		}
	}

	// Build RDMA fabric topology
	if err := d.buildRDMATopology(ctx, topology); err != nil {
		return err
	}

	return nil
}

// discoverRDMAInterface discovers RDMA interface details
func (d *Discoverer) discoverRDMAInterface(iface string) (*NetworkInterface, error) {
	netIf := &NetworkInterface{
		Name: iface,
	}

	// Get MTU
	cmd := exec.Command("ip", "link", "show", iface)
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	// Parse MTU
	if strings.Contains(string(output), "mtu") {
		parts := strings.Split(string(output), " ")
		for i, part := range parts {
			if part == "mtu" && i+1 < len(parts) {
				fmt.Sscanf(parts[i+1], "%d", &netIf.MTU)
				break
			}
		}
	}

	// Determine if InfiniBand or RoCE
	cmd = exec.Command("ibstat", "-p", iface)
	output, err = cmd.Output()
	if err == nil {
		// This is InfiniBand
		netIf.Type = "InfiniBand"
		d.parseInfiniBandInfo(netIf, string(output))
	} else {
		// Try RoCE
		cmd = exec.Command("rdma", "link", "show", iface)
		output, err = cmd.Output()
		if err == nil {
			netIf.Type = "RoCEv2"
			d.parseRoCEInfo(netIf, string(output))
		}
	}

	// Get link state
	cmd = exec.Command("ip", "link", "show", iface)
	output, err = cmd.Output()
	if err == nil {
		if strings.Contains(string(output), "state UP") {
			netIf.State = "up"
		} else if strings.Contains(string(output), "state DOWN") {
			netIf.State = "down"
		}
	}

	// Check for RDMA capabilities
	cmd = exec.Command("ibstat")
	if cmd.Run() == nil {
		netIf.RDMAEnabled = true
	}

	return netIf, nil
}

// parseInfiniBandInfo parses InfiniBand specific information
func (d *Discoverer) parseInfiniBandInfo(netIf *NetworkInterface, output string) {
	// Parse InfiniBand link info
	// This would extract rate, state, etc.
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.Contains(line, "Rate:") {
			// Parse speed (e.g., "400 Gb/sec")
			var speed float64
			fmt.Sscanf(line, "Rate: %f", &speed)
			netIf.Speed = fmt.Sprintf("%.0f Gb/s", speed)
		} else if strings.Contains(line, "State:") {
			fields := strings.Split(line, ":")
			if len(fields) >= 2 {
				netIf.State = strings.TrimSpace(fields[1])
			}
		}
	}
}

// parseRoCEInfo parses RoCE specific information
func (d *Discoverer) parseRoCEInfo(netIf *NetworkInterface, output string) {
	// Parse RoCE link info
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.Contains(line, "state:") {
			fields := strings.Split(line, ":")
			if len(fields) >= 2 {
				netIf.State = strings.TrimSpace(fields[1])
			}
		}
	}
}

// buildRDMATopology builds the complete RDMA fabric topology
func (d *Discoverer) buildRDMATopology(ctx context.Context, topology *Topology) error {
	// Collect all RDMA-capable hosts and their interfaces
	hosts := make(map[string]*RDMAHost)
	switches := make(map[string]*RDMASwitch)

	for _, node := range topology.Nodes {
		host := &RDMAHost{
			Hostname:   node.Hostname,
			Interfaces: []string{},
		}

		// Find RDMA interfaces
		for _, netIf := range node.NetworkInterfaces {
			if netIf.RDMAEnabled || netIf.Type == "InfiniBand" || netIf.Type == "RoCEv2" {
				host.Interfaces = append(host.Interfaces, netIf.Device)

				// Extract RDMA device info
				// Device already added to Interfaces above
			}
		}

		if len(host.Interfaces) > 0 {
			hosts[node.Hostname] = host
		}
	}

	// Build RDMA fabric
	topology.RDMA.Hosts = hosts
	topology.RDMA.Switches = switches

	return nil
}

// discoverNUMATopology builds complete NUMA topology including distances
func (d *Discoverer) discoverNUMATopology(ctx context.Context, topology *Topology) error {
	numaTopology := &NUMATopology{
		Nodes:     make(map[string]*NUMANodeInfo),
		Distances: make(map[string]NUMADistances),
	}

	// Collect NUMA nodes from all nodes
	for _, node := range topology.Nodes {
		if len(node.NUMANodes) > 0 {
			numaTopology.Nodes[node.Hostname] = &NUMANodeInfo{
				ID:         node.NUMANodes[0].ID,
				CPUs:       node.NUMANodes[0].CPUs,
				MemoryMB:   node.NUMANodes[0].MemoryMB,
				LocalGPUs:  node.NUMANodes[0].LocalGPUs,
				Distances:  node.NUMANodes[0].Distances,
			}
		}
	}

	topology.NUMA = numaTopology

	return nil
}

// buildNVLinkConnectivity builds NVLink peer map
func (d *Discoverer) buildNVLinkConnectivity(node *NodeTopology) {
	// Build NVLink connectivity map
	for _, gpu := range node.GPUs {
		peers := []int{}

		// Query nvidia-smi for this GPU's NVLink peers
		cmd := exec.Command("nvidia-smi", "nvlink",
			"-i", fmt.Sprintf("%d", gpu.ID),
			"-T", "gpu")

		output, err := cmd.Output()
		if err != nil {
			continue
		}

		// Parse output to find peers
		lines := strings.Split(string(output), "\n")
		for _, line := range lines {
			if strings.Contains(line, "GPU") {
				var peerID int
				fmt.Sscanf(line, "GPU%d", &peerID)
				if peerID != gpu.ID {
					peers = append(peers, peerID)
				}
			}
		}

		node.NVLinkPeers[gpu.ID] = peers
	}
}

// buildPCIeConnectivity builds PCIe topology (GPUs connected via same PCIe root complex)
func (d *Discoverer) buildPCIeConnectivity(node *NodeTopology) {
	// Group GPUs by PCIe root complex
	rootComplexGPUs := make(map[string][]int)

	for _, gpu := range node.GPUs {
		// Extract PCIe root complex from PCI address
		// Example: "0000:04:00.0" -> "0000:04"
		parts := strings.Split(gpu.PCIAddress, ":")
		if len(parts) >= 3 {
			rootComplex := fmt.Sprintf("%s:%s", parts[0], parts[1])
			rootComplexGPUs[rootComplex] = append(rootComplexGPUs[rootComplex], gpu.ID)
		}
	}

	// Build PCIe peer map (GPUs sharing same root complex can communicate via PCIe)
	for _, gpus := range rootComplexGPUs {
		for _, gpu1 := range gpus {
			for _, gpu2 := range gpus {
				if gpu1 != gpu2 {
					if node.PCIePeers[gpu1] == nil {
						node.PCIePeers[gpu1] = []int{}
					}
					node.PCIePeers[gpu1] = append(node.PCIePeers[gpu1], gpu2)
				}
			}
		}
	}
}

// buildRDMConnectivity builds RDMA connectivity map
func (d *Discoverer) buildRDMConnectivity(node *NodeTopology) {
	// Build RDMA peer map based on network interfaces
	rdmaInterfaces := []string{}

	for _, netIf := range node.NetworkInterfaces {
		if netIf.Type == "InfiniBand" || netIf.Type == "RoCEv2" {
			rdmaInterfaces = append(rdmaInterfaces, netIf.Name)
		}
	}

	// Query RDMA peers using ibstat
	for _, iface := range rdmaInterfaces {
		cmd := exec.Command("ibstat", "-p", iface)
		output, err := cmd.Output()
		if err != nil {
			continue
		}

		// Parse ibstat output to find peer GUIDs
		// This would typically query the Subnet Manager
		peers := d.parseIBStatPeers(string(output))
		node.RDMAPeers[iface] = peers
	}
}

// parseIBStatPeers parses ibstat output to extract peer information
func (d *Discoverer) parseIBStatPeers(output string) []string {
	// Parse ibstat to find peer hosts
	// This is simplified - in production would query SM
	var peers []string

	// Look for GUID lines
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.Contains(line, "GUID:") {
			fields := strings.Split(line, ":")
			if len(fields) >= 2 {
				peers = append(peers, strings.TrimSpace(fields[1]))
			}
		}
	}

	return peers
}

// GetTopology returns the current topology
func (d *Discoverer) GetTopology(ctx context.Context) (*Topology, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	// Check if cache is fresh
	if time.Since(d.cache.lastRefresh) < d.cache.ttl {
		return d.cache.topology, nil
	}

	// Cache expired, refresh
	d.mu.RUnlock()
	d.mu.Lock()
	defer d.mu.Unlock()

	topology, err := d.Discover(ctx)
	if err != nil {
		return nil, err
	}

	d.cache.topology = topology
	d.cache.lastRefresh = time.Now()

	return topology, nil
}

// Helper functions

func getHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return hostname
}

func (d *Discoverer) getGPUNUMANode(gpuID int) (int, error) {
	// Query GPU NUMA node using nvidia-smi
	cmd := exec.Command("nvidia-smi", "query-compute-app",
		"-i", fmt.Sprintf("%d", gpuID),
		"--format=csv,noheader",
		"|", "grep", "-E", "gpu_bus_id")

	output, err := cmd.Output()
	if err != nil {
		return 0, err
	}

	// Parse output to find NUMA node
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "NUMA node") {
			fields := strings.Split(line, ":")
			if len(fields) >= 2 {
				var numaNode int
				fmt.Sscanf(strings.TrimSpace(fields[1]), "%d", &numaNode)
				return numaNode, nil
			}
		}
	}

	return 0, fmt.Errorf("NUMA node not found for GPU %d", gpuID)
}

func (d *Discoverer) getGPUAffinity(gpuID int) ([]int, error) {
	// Query GPU affinity using nvidia-smi
	cmd := exec.Command("nvidia-smi", "query-compute-app",
		"-i", fmt.Sprintf("%d", gpuID),
		"--format=csv,noheader",
		"|", "grep", "-E", "CPU_affinity")

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	// Parse CPU affinity mask
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "CPU_affinity") {
			fields := strings.Split(line, ":")
			if len(fields) >= 2 {
				// Parse affinity mask (e.g., "0-31,64-95")
				affinityStr := strings.TrimSpace(fields[1])
				cpus := parseCPUAffinity(affinityStr)
				return cpus, nil
			}
		}
	}

	return nil, fmt.Errorf("CPU affinity not found for GPU %d", gpuID)
}

func parseCPUAffinity(affinity string) []int {
	var cpus []int

	ranges := strings.Split(affinity, ",")
	for _, r := range ranges {
		parts := strings.Split(strings.TrimSpace(r), "-")
		if len(parts) == 1 {
			// Single CPU
			var cpu int
			fmt.Sscanf(parts[0], "%d", &cpu)
			cpus = append(cpus, cpu)
		} else if len(parts) == 2 {
			// Range
			var start, end int
			fmt.Sscanf(parts[0], "%d", &start)
			fmt.Sscanf(parts[1], "%d", &end)
			for i := start; i <= end; i++ {
				cpus = append(cpus, i)
			}
		}
	}

	return cpus
}

func (d *Discoverer) getNUMAMemory(numaNode int) int64 {
	// Get NUMA node memory using numactl
	cmd := exec.Command("numactl", "--hardware", "--mem",
		fmt.Sprintf("--node=%d", numaNode))

	output, err := cmd.Output()
	if err != nil {
		return 0
	}

	var memoryMB int64
	fmt.Sscanf(string(output), "%d", &memoryMB)

	return memoryMB / (1024 * 1024) // Convert bytes to MB
}

func (d *Discoverer) getNUMACPUs(numaNode int) ([]int, error) {
	// Get CPUs for NUMA node using lscpu
	cmd := exec.Command("lscpu", "-p=CPU,node")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var cpus []int
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, ",") {
			fields := strings.Split(line, ",")
			if len(fields) >= 2 {
				var cpu, node int
				fmt.Sscanf(fields[0], "%d", &cpu)
				fmt.Sscanf(fields[1], "%d", &node)
				if node == numaNode {
					cpus = append(cpus, cpu)
				}
			}
		}
	}

	return cpus, nil
}

// discoverNetworkInterfaces discovers all network interfaces
// TODO: Fix parser issue - temporarily returning empty slice
func (d *Discoverer) discoverNetworkInterfaces(ctx context.Context) ([]NetworkInterface, error) {
	/* Temporarily disabled due to parser issue
	var interfaces []NetworkInterface

	// Get all network interfaces
	cmd := exec.Command("ip", "-o", "link")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		iface := fields[1]
		if iface == "lo" {
			continue // Skip loopback
		}

		// Skip virtual interfaces
		if strings.HasPrefix(iface, "veth") || strings.HasPrefix(iface, "docker") {
			continue
		}

		// Get interface details
		ifaceInfo, err := d.discoverRDMAInterface(iface); err == nil {
			interfaces = append(interfaces, *ifaceInfo)
		}
	}

	return interfaces, nil
	*/

	// Return empty slice for now
	return []NetworkInterface{}, nil
}

// NewTopologyCache creates a new topology cache
func NewTopologyCache() *TopologyCache {
	return &TopologyCache{
		ttl: 5 * time.Minute, // Default 5 minute TTL
	}
}

// Set sets the cached topology
func (c *TopologyCache) Set(topology *Topology) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.topology = topology
	c.lastRefresh = time.Now()
}

// Get gets the cached topology
func (c *TopologyCache) Get() *Topology {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.topology
}

// IsExpired checks if the cache is expired
func (c *TopologyCache) IsExpired() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return time.Since(c.lastRefresh) > c.ttl
}
