// Package topology provides actual hardware topology discovery execution
// This executes the shell commands to detect NVLink, NVSwitch, NUMA, RDMA, InfiniBand
package topology

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// ExecDiscoverer actually executes commands to discover topology
type ExecDiscoverer struct {
	mu             sync.RWMutex
	logger         *zap.Logger
	config         *Config
	cache          *TopologyCache
	refreshMutex   sync.Mutex
	cmdExecutor    CommandExecutor
}

// CommandExecutor executes shell commands
type CommandExecutor interface {
	RunCommand(ctx context.Context, name string, args ...string) ([]byte, error)
	RunCommandWithTimeout(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error)
}

// ShellCommandExecutor executes commands using os/exec
type ShellCommandExecutor struct{}

func (e *ShellCommandExecutor) RunCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Output()
}

func (e *ShellCommandExecutor) RunCommandWithTimeout(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Output()
}

// NewExecDiscoverer creates a new executor-based discoverer
func NewExecDiscoverer(config *Config, logger *zap.Logger) (*ExecDiscoverer, error) {
	if config == nil {
		config = &Config{}
	}

	return &ExecDiscoverer{
		config:      config,
		logger:      logger.Named("exec_discoverer"),
		cache:       NewTopologyCache(),
		cmdExecutor: &ShellCommandExecutor{},
	}, nil
}

// DiscoverClusterTopology discovers the complete cluster topology
func (d *ExecDiscoverer) DiscoverClusterTopology(ctx context.Context) (*Topology, error) {
	d.refreshMutex.Lock()
	defer d.refreshMutex.Unlock()

	d.logger.Info("Starting cluster topology discovery")

	topology := &Topology{
		Nodes:    make(map[string]*NodeTopology),
		Switches: make(map[string]*SwitchInfo),
		NVLink:   &NVLinkFabric{Domains: make(map[string]*NVLinkDomain)},
		RDMA:     &RDMAFabric{Switches: make(map[string]*RDMASwitch), Hosts: make(map[string]*RDMAHost)},
		NUMA:     &NUMATopology{Nodes: make(map[string]*NUMANodeInfo)},
	}

	// Discover all nodes
	nodes, err := d.discoverNodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to discover nodes: %w", err)
	}

	for _, node := range nodes {
		topology.Nodes[node.Hostname] = node
	}

	// Discover GPU topology for each node
	for nodeName := range topology.Nodes {
		nodeTopology, err := d.discoverNodeTopology(ctx, nodeName)
		if err != nil {
			d.logger.Warn("Failed to discover node topology",
				zap.String("node", nodeName),
				zap.Error(err),
			)
			continue
		}
		topology.Nodes[nodeName] = nodeTopology
	}

	// Discover NVLink fabric
	nvlinkFabric, err := d.discoverNVLinkFabric(ctx, topology)
	if err != nil {
		d.logger.Warn("Failed to discover NVLink fabric", zap.Error(err))
	} else {
		topology.NVLink = nvlinkFabric
	}

	// Discover RDMA fabric
	rdmaFabric, err := d.discoverRDMAFabric(ctx)
	if err != nil {
		d.logger.Warn("Failed to discover RDMA fabric", zap.Error(err))
	} else {
		topology.RDMA = rdmaFabric
	}

	// Discover NUMA topology
	numaTopology, err := d.discoverNUMATopology(ctx)
	if err != nil {
		d.logger.Warn("Failed to discover NUMA topology", zap.Error(err))
	} else {
		topology.NUMA = numaTopology
	}

	// Update cache
	d.cache.Set(topology)

	d.logger.Info("Cluster topology discovery completed",
		zap.Int("nodes", len(topology.Nodes)),
		zap.Int("nvlink_domains", len(topology.NVLink.Domains)),
	)

	return topology, nil
}

// discoverNodes discovers all nodes in the cluster
func (d *ExecDiscoverer) discoverNodes(ctx context.Context) (map[string]*NodeTopology, error) {
	nodes := make(map[string]*NodeTopology)

	// Get hostname
	hostname, err := d.execCommand(ctx, "hostname")
	if err != nil {
		return nil, err
	}

	// For local discovery, we discover this node
	node := &NodeTopology{
		Name:     strings.TrimSpace(string(hostname)),
		Hostname: strings.TrimSpace(string(hostname)),
		GPUs:     []GPUInfo{},
		GPUsMap:  make(map[int]*GPUInfo),
	}

	nodes[node.Hostname] = node

	return nodes, nil
}

// discoverNodeTopology discovers topology for a specific node
func (d *ExecDiscoverer) discoverNodeTopology(ctx context.Context, nodeName string) (*NodeTopology, error) {
	node := &NodeTopology{
		Name:    nodeName,
		GPUs:    []GPUInfo{},
		GPUsMap: make(map[int]*GPUInfo),
	}

	// Discover GPUs
	gpus, err := d.discoverGPUs(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to discover GPUs: %w", err)
	}

	for _, gpu := range gpus {
		node.GPUs = append(node.GPUs, *gpu)
		node.GPUsMap[gpu.ID] = gpu
	}

	// Discover CPU topology
	cpuTopology, err := d.discoverCPUTopology(ctx)
	if err == nil {
		node.Sockets = cpuTopology.Sockets
		node.CoresPerSocket = cpuTopology.CoresPerSocket
		node.ThreadsPerCore = cpuTopology.ThreadsPerCore
	}

	return node, nil
}

// discoverGPUs discovers all GPUs on the node
func (d *ExecDiscoverer) discoverGPUs(ctx context.Context) (map[int]*GPUInfo, error) {
	gpus := make(map[int]*GPUInfo)

	// Run nvidia-smi to query GPUs
	output, err := d.execCommand(ctx, "nvidia-smi", "--query-gpu=index,name,pci.bus_id,uuid serial,memory.total", "--format=csv,noheader")
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi failed: %w", err)
	}

	// Parse GPU information
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		fields := strings.Split(line, ",")
		if len(fields) < 5 {
			continue
		}

		gpuID, err := strconv.Atoi(strings.TrimSpace(fields[0]))
		if err != nil {
			continue
		}

		gpu := &GPUInfo{
			ID:         gpuID,
			ProductName: strings.TrimSpace(fields[1]),
			PCIAddress: strings.TrimSpace(fields[2]),
			UUID:       strings.TrimSpace(fields[3]),
			Serial:     strings.TrimSpace(fields[4]),
		}

		// Parse memory
		if len(fields) > 5 {
			memStr := strings.TrimSpace(fields[5])
			memStr = strings.TrimSuffix(memStr, " MiB")
			if memMB, err := strconv.Atoi(memStr); err == nil {
				gpu.MemoryMB = int64(memMB)
			}
		}

		gpus[gpuID] = gpu
	}

	// Enhance with NVLink information
	d.enrichGPUsWithNVLink(ctx, gpus)

	// Enhance with NUMA information
	d.enrichGPUsWithNUMA(ctx, gpus)

	// Enhance with NVSwitch information
	d.enrichGPUsWithNVSwitch(ctx, gpus)

	return gpus, nil
}

// enrichGPUsWithNVLink adds NVLink connection information
func (d *ExecDiscoverer) enrichGPUsWithNVLink(ctx context.Context, gpus map[int]*GPUInfo) {
	// Query NVLink topology
	output, err := d.execCommand(ctx, "nvidia-smi", "topo", "-m")
	if err != nil {
		d.logger.Debug("Failed to query NVLink topology", zap.Error(err))
		return
	}

	// Parse NVLink topology
	// Example output format:
	// GPU0    GPU1    GPU2    GPU3    GPU4    GPU5    GPU6    GPU7
	// Legend:  X=NVLink, P=PCIe

	for gpuID := range gpus {
		gpus[gpuID].NVLinkPeers = make([]int, 0)
	}

	// Parse output to find NVLink connections
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "GPU") && strings.Contains(line, "NVLink") {
			// Extract GPU IDs and NVLink connections
			d.parseNVLinkLine(line, gpus)
		}
	}

	// Also query NVLink version
	if output, err := d.execCommand(ctx, "nvidia-smi", "nvlink", "--status"); err == nil {
		if strings.Contains(string(output), "NVLink Version: 4") {
			for _, gpu := range gpus {
				gpu.NVLinkGeneration = 4
			}
		} else if strings.Contains(string(output), "NVLink Version: 3") {
			for _, gpu := range gpus {
				gpu.NVLinkGeneration = 3
			}
		} else if strings.Contains(string(output), "NVLink Version: 2") {
			for _, gpu := range gpus {
				gpu.NVLinkGeneration = 2
			}
		}
	}
}

// parseNVLinkLine parses a line from nvidia-smi topo -m output
func (d *ExecDiscoverer) parseNVLinkLine(line string, gpus map[int]*GPUInfo) {
	// Parse GPU ID from line
	re := regexp.MustCompile(`GPU(\d+)`)
	matches := re.FindAllStringSubmatch(line, -1)

	if len(matches) < 2 {
		return
	}

	srcGPUID, err := strconv.Atoi(matches[0][1])
	if err != nil {
		return
	}

	// Check for NVLink connections (X)
	fields := strings.Fields(line)
	for i, field := range fields {
		if i == 0 { // Skip source GPU
			continue
		}

		if field == "X" || strings.Contains(field, "NVLink") {
			// Found NVLink connection
			if i-1 < len(matches) {
				dstGPUID, err := strconv.Atoi(matches[i-1][1])
				if err == nil {
					if srcGPU, ok := gpus[srcGPUID]; ok {
						srcGPU.NVLinkPeers = append(srcGPU.NVLinkPeers, dstGPUID)
						srcGPU.NVLinkCount++
					}
				}
			}
		}
	}
}

// enrichGPUsWithNUMA adds NUMA node information
func (d *ExecDiscoverer) enrichGPUsWithNUMA(ctx context.Context, gpus map[int]*GPUInfo) {
	// Query NUMA information
	output, err := d.execCommand(ctx, "nvidia-smi", "topo", "-m")
	if err != nil {
		return
	}

	// Parse NUMA information from output
	// Look for NUMA affinity lines
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "NUMA") {
			d.parseNUMALine(line, gpus)
		}
	}

	// Also query via numactl
	if output, err := d.execCommand(ctx, "numactl", "-H"); err == nil {
		d.parseNumactlOutput(string(output), gpus)
	}
}

// parseNUMALine parses NUMA information from nvidia-smi output
func (d *ExecDiscoverer) parseNUMALine(line string, gpus map[int]*GPUInfo) {
	re := regexp.MustCompile(`GPU(\d+)`)
	matches := re.FindStringSubmatch(line)

	if len(matches) < 2 {
		return
	}

	gpuID, err := strconv.Atoi(matches[1])
	if err != nil {
		return
	}

	// Extract NUMA node
	numaRe := regexp.MustCompile(`NUMA\s+(\d+)`)
	numaMatches := numaRe.FindStringSubmatch(line)

	if len(numaMatches) >= 2 {
		numaNode, err := strconv.Atoi(numaMatches[1])
		if err == nil {
			if gpu, ok := gpus[gpuID]; ok {
				gpu.NUMANode = numaNode
			}
		}
	}
}

// parseNumactlOutput parses numactl output
func (d *ExecDiscoverer) parseNumactlOutput(output string, gpus map[int]*GPUInfo) {
	// Parse NUMA node distances
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.Contains(line, "node") && strings.Contains(line, "cpus:") {
			d.parseNumactlNodeLine(line, gpus)
		}
	}
}

// parseNumactlNodeLine parses a node line from numactl output
func (d *ExecDiscoverer) parseNumactlNodeLine(line string, gpus map[int]*GPUInfo) {
	// Example: "node 0 cpus: 0 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15"
	fields := strings.Fields(line)

	for i, field := range fields {
		if field == "node" && i+1 < len(fields) {
			// Found node number
			_, err := strconv.Atoi(fields[i+1])
			if err != nil {
				continue
			}

			// Look for CPUs
			if i+2 < len(fields) && fields[i+2] == "cpus:" {
				// Parse CPU list
				cpuStart := i + 3
				for cpuStart < len(fields) {
					if strings.HasPrefix(fields[cpuStart], "-") {
						break
					}

					// Associate GPUs with this NUMA node based on CPU affinity
					// This is a simplified approach
					cpuStart++
				}
			}
		}
	}
}

// enrichGPUsWithNVSwitch adds NVSwitch information
func (d *ExecDiscoverer) enrichGPUsWithNVSwitch(ctx context.Context, gpus map[int]*GPUInfo) {
	// Check if NVSwitch is present
	output, err := d.execCommand(ctx, "nvidia-smi", "nvswitch", "--status")
	if err != nil {
		return
	}

	// Parse NVSwitch information
	if strings.Contains(string(output), "NVSwitch") {
		// Extract NVSwitch ID
		re := regexp.MustCompile(`NVSwitch\s+(\d+)`)
		matches := re.FindStringSubmatch(string(output))

		if len(matches) >= 2 {
			switchID, err := strconv.Atoi(matches[1])
			if err == nil {
				for _, gpu := range gpus {
					gpu.NVSwitchID = switchID
				}
			}
		}

		// Mark RDMA as enabled (NVSwitch implies RDMA)
		for _, gpu := range gpus {
			gpu.RDMAEnabled = true
		}
	}
}

// discoverNVLinkFabric discovers the NVLink fabric topology
func (d *ExecDiscoverer) discoverNVLinkFabric(ctx context.Context, topology *Topology) (*NVLinkFabric, error) {
	fabric := &NVLinkFabric{
		Domains: make(map[string]*NVLinkDomain),
	}

	// Group GPUs by NVLink domains
	for _, node := range topology.Nodes {
		for _, gpu := range node.GPUs {
			if gpu.NVLinkCount > 0 {
				// Create domain key
				domainKey := fmt.Sprintf("%s-domain-%d", node.Name, gpu.NVSwitchID)

				domain, exists := fabric.Domains[domainKey]
				if !exists {
					domain = &NVLinkDomain{
						ID:       domainKey,
						SwitchID: fmt.Sprintf("%d", gpu.NVSwitchID),
						Generation: gpu.NVLinkGeneration,
						GPUs:     make([]int, 0),
					}
					fabric.Domains[domainKey] = domain
				}

				domain.GPUs = append(domain.GPUs, gpu.ID)
			}
		}
	}

	return fabric, nil
}

// discoverRDMAFabric discovers RDMA/InfiniBand fabric
func (d *ExecDiscoverer) discoverRDMAFabric(ctx context.Context) (*RDMAFabric, error) {
	fabric := &RDMAFabric{
		Type:        "Unknown",
		Subnet:      nil,
		Switches:    make(map[string]*RDMASwitch),
		Hosts:       make(map[string]*RDMAHost),
		Controllers: make(map[string]*RDMAController),
	}

	// Check for InfiniBand
	output, err := d.execCommand(ctx, "ibstat")
	if err != nil {
		// No InfiniBand
		return fabric, nil
	}

	// Parse ibstat output
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "CA '") {
			d.parseIBStatCA(line, fabric)
		}
		if strings.Contains(line, "State:") {
			d.parseIBStatState(line, fabric)
		}
		if strings.Contains(line, "Rate:") {
			d.parseIBStatRate(line, fabric)
		}
	}

	// Get subnet manager info
	if output, err := d.execCommand(ctx, "ibstat"); err == nil {
		d.parseSubnetManager(string(output), fabric)
	}

	return fabric, nil
}

// parseIBStatCA parses CA information from ibstat
func (d *ExecDiscoverer) parseIBStatCA(line string, fabric *RDMAFabric) {
	re := regexp.MustCompile(`CA\s+'([^']+)'`)
	matches := re.FindStringSubmatch(line)

	if len(matches) >= 2 {
		caName := matches[1]

		if _, exists := fabric.Controllers[caName]; !exists {
			fabric.Controllers[caName] = &RDMAController{
				ID:   caName,
				Type: "InfiniBand",
			}
		}
	}
}

// parseIBStatState parses port state from ibstat
func (d *ExecDiscoverer) parseIBStatState(line string, fabric *RDMAFabric) {
	for _, controller := range fabric.Controllers {
		controller.State = strings.TrimSpace(strings.TrimPrefix(line, "State:"))
		controller.RDMAEnabled = controller.State == "Active"
	}
}

// parseIBStatRate parses port rate from ibstat
func (d *ExecDiscoverer) parseIBStatRate(line string, fabric *RDMAFabric) {
	rateStr := strings.TrimSpace(strings.TrimPrefix(line, "Rate:"))
	for _, controller := range fabric.Controllers {
		controller.Rate = rateStr
	}
}

// parseSubnetManager parses subnet manager information
func (d *ExecDiscoverer) parseSubnetManager(output string, fabric *RDMAFabric) {
	// Look for subnet manager information
	if strings.Contains(output, "SM") {
		for _, controller := range fabric.Controllers {
			controller.SubnetManager = "active"
		}
	}
}

// discoverNUMATopology discovers NUMA topology
func (d *ExecDiscoverer) discoverNUMATopology(ctx context.Context) (*NUMATopology, error) {
	topology := &NUMATopology{
		Nodes: make(map[string]*NUMANodeInfo),
	}

	// Query NUMA topology
	output, err := d.execCommand(ctx, "numactl", "-H")
	if err != nil {
		return nil, fmt.Errorf("numactl failed: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "node") && strings.Contains(line, "cpus:") {
			node, err := d.parseNumactlNodeLineV2(line)
			if err == nil {
				// Convert int ID to string key for the map
				topology.Nodes[fmt.Sprintf("%d", node.ID)] = node
			}
		}
	}

	return topology, nil
}

// parseNumactlNodeLine parses a node line from numactl
func (d *ExecDiscoverer) parseNumactlNodeLineV2(line string) (*NUMANodeInfo, error) {
	// Example: "node 0 cpus: 0 1 2 3 4 5 6 7 size: 128 MB"
	fields := strings.Fields(line)

	if len(fields) < 4 {
		return nil, fmt.Errorf("invalid numactl line")
	}

	if fields[0] != "node" {
		return nil, fmt.Errorf("not a node line")
	}

	nodeID, err := strconv.Atoi(fields[1])
	if err != nil {
		return nil, err
	}

	node := &NUMANodeInfo{
		ID:   nodeID,
		CPUs: make([]int, 0),
	}

	// Parse CPUs
	if fields[2] == "cpus:" {
		for i := 3; i < len(fields); i++ {
			if fields[i] == "size:" {
				break
			}

			cpu, err := strconv.Atoi(fields[i])
			if err == nil {
				node.CPUs = append(node.CPUs, cpu)
			}
		}
	}

	// Parse memory size
	for i := 3; i < len(fields); i++ {
		if fields[i] == "size:" && i+1 < len(fields) {
			memStr := fields[i+1]
			memStr = strings.TrimSuffix(memStr, "MB")
			memStr = strings.TrimSpace(memStr)
			if memMB, err := strconv.Atoi(memStr); err == nil {
				node.MemoryMB = int64(memMB)
			}
			break
		}
	}

	return node, nil
}

// discoverCPUTopology discovers CPU topology
func (d *ExecDiscoverer) discoverCPUTopology(ctx context.Context) (*CPUTopology, error) {
	topology := &CPUTopology{}

	// Query CPU info using lscpu
	output, err := d.execCommand(ctx, "lscpu")
	if err != nil {
		return nil, fmt.Errorf("lscpu failed: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "Socket(s):") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if sockets, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
					topology.Sockets = sockets
				}
			}
		}
		if strings.Contains(line, "Core(s) per socket:") {
			fields := strings.Fields(line)
			if len(fields) >= 4 {
				if cores, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
					topology.CoresPerSocket = cores
				}
			}
		}
		if strings.Contains(line, "Thread(s) per core:") {
			fields := strings.Fields(line)
			if len(fields) >= 4 {
				if threads, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
					topology.ThreadsPerCore = threads
				}
			}
		}
	}

	return topology, nil
}

// execCommand executes a command and returns output
func (d *ExecDiscoverer) execCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	d.logger.Debug("Executing command",
		zap.String("cmd", name),
		zap.Strings("args", args),
	)

	output, err := d.cmdExecutor.RunCommandWithTimeout(ctx, 10*time.Second, name, args...)
	if err != nil {
		d.logger.Warn("Command failed",
			zap.String("cmd", name),
			zap.Strings("args", args),
			zap.Error(err),
		)
		return nil, fmt.Errorf("command %s failed: %w", name, err)
	}

	return output, nil
}

// CPUTopology represents CPU topology
type CPUTopology struct {
	Sockets        int
	CoresPerSocket int
	ThreadsPerCore  int
}
