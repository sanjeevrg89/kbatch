// Package scheduler provides topology detection for GPU clusters.
package scheduler

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TopologyDetector handles automatic topology detection
type TopologyDetector struct {
	mu              sync.RWMutex
	nodeName        string
	detectionCache  map[string]*NodeTopology
	cacheExpiry     time.Duration
	lastDetection   time.Time
	nvidiaSMIPath   string
	sysFSPath       string
}

// NewTopologyDetector creates a new topology detector
func NewTopologyDetector(nodeName string) *TopologyDetector {
	return &TopologyDetector{
		nodeName:       nodeName,
		detectionCache: make(map[string]*NodeTopology),
		cacheExpiry:    5 * time.Minute,
		sysFSPath:      "/sys/class",
		nvidiaSMIPath:  "nvidia-smi",
	}
}

// DetectLocalTopology detects the topology of the local node
func (d *TopologyDetector) DetectLocalTopology(ctx context.Context) (*NodeTopology, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Check cache
	if !d.lastDetection.IsZero() && time.Since(d.lastDetection) < d.cacheExpiry {
		if cached, ok := d.detectionCache[d.nodeName]; ok {
			return cached, nil
		}
	}

	// Detect GPU information
	gpus, err := d.detectGPUs()
	if err != nil {
		return nil, fmt.Errorf("failed to detect GPUs: %w", err)
	}

	// Detect NVLink topology
	nvlinkPeers, err := d.detectNVLinks(gpus)
	if err != nil {
		// Log but don't fail - NVLink detection is optional
		nvlinkPeers = make(map[string][]string)
	}

	// Detect NVSwitch
	nvswitchID, err := d.detectNVSwitch()
	if err == nil && nvswitchID != "" {
		for _, gpu := range gpus {
			gpu.NVSwitchID = nvswitchID
		}
	}

	// Populate NVLink peers
	for uuid, peers := range nvlinkPeers {
		for _, gpu := range gpus {
			if gpu.GPUUUID == uuid {
				gpu.NVLinkPeers = peers
				break
			}
		}
	}

	// Detect NUMA topology
	numaMap, err := d.detectNUMATopology()
	if err == nil {
		for _, gpu := range gpus {
			if numa, ok := numaMap[gpu.PCIeBus]; ok {
				gpu.NumaNode = numa
			}
		}
	}

	// Detect RDMA capabilities
	infiniBand, efa, gpdirect := d.detectRDMACapabilities()

	topology := &NodeTopology{
		NodeName:     d.nodeName,
		GPUs:         gpus,
		TotalGPUs:    len(gpus),
		InfiniBand:   infiniBand,
		EFAEnabled:   efa,
		GPDirect:     gpdirect,
		NumaNodes:    d.countNUMANodes(numaMap),
		RackID:       d.detectRackID(),
		SwitchID:     d.detectSwitchID(),
		NVLinkDomain: nvswitchID,
	}

	// Cache the result
	d.detectionCache[d.nodeName] = topology
	d.lastDetection = time.Now()

	return topology, nil
}

// detectGPUs detects all GPUs on the node using nvidia-smi
func (d *TopologyDetector) detectGPUs() ([]*GPUTopology, error) {
	// Get GPU count
	countCmd := exec.Command(d.nvidiaSMIPath, "--query-gpu=count", "--format=csv,noheader,nounits")
	countOutput, err := countCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get GPU count: %w", err)
	}

	gpuCount, err := strconv.Atoi(strings.TrimSpace(string(countOutput)))
	if err != nil {
		return nil, fmt.Errorf("failed to parse GPU count: %w", err)
	}

	var gpus []*GPUTopology
	if gpuCount > 0 {
		gpus = make([]*GPUTopology, 0, gpuCount)
	}

	// Query detailed GPU information
	query := "gpu_uuid,name,memory.total,pci.bus_id,pci.device_id"
	queryCmd := exec.Command(d.nvidiaSMIPath,
		"--query-gpu="+query,
		"--format=csv,noheader,nounits")
	queryOutput, err := queryCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to query GPU details: %w", err)
	}

	// Parse GPU information
	scanner := bufio.NewScanner(strings.NewReader(string(queryOutput)))
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, ",")

		if len(parts) < 4 {
			continue
		}

		uuid := strings.TrimSpace(parts[0])
		name := strings.TrimSpace(parts[1])
		memoryStr := strings.TrimSpace(parts[2])
		pciBus := strings.TrimSpace(parts[3])

		// Parse memory (comes in MiB)
		memoryMiB, err := strconv.Atoi(strings.TrimSuffix(memoryStr, " MiB"))
		if err != nil {
			memoryMiB = 0
		}
		memoryGB := memoryMiB / 1024

		// Get GPU index
		indexCmd := exec.Command(d.nvidiaSMIPath,
			"--query-gpu=index",
			"--format=csv,noheader,nounits",
			"--id="+uuid)
		indexOutput, err := indexCmd.Output()
		gpuIndex := 0
		if err == nil {
			gpuIndex, _ = strconv.Atoi(strings.TrimSpace(string(indexOutput)))
		}

		gpu := &GPUTopology{
			GPUUUID:  uuid,
			GPUIndex: gpuIndex,
			NodeName: d.nodeName,
			PCIeBus:  pciBus,
			GPUType:  name,
			MemoryGB: memoryGB,
			NumaNode: -1,
		}

		gpus = append(gpus, gpu)
	}

	return gpus, nil
}

// detectNVLinks detects NVLink connections between GPUs
func (d *TopologyDetector) detectNVLinks(gpus []*GPUTopology) (map[string][]string, error) {
	nvlinkPeers := make(map[string][]string)

	// Method 1: Use nvidia-smi topo -m
	topoCmd := exec.Command(d.nvidiaSMIPath, "topo", "-m")
	topoOutput, err := topoCmd.Output()
	if err != nil {
		// Method 2: Parse sysfs nvlink
		return d.detectNVLinksFromSysFS(gpus)
	}

	// Parse topology matrix
	scanner := bufio.NewScanner(strings.NewReader(string(topoOutput)))

	// Skip header lines
	lineNum := 0
	gpuUUIDs := []string{}

	for scanner.Scan() {
		line := scanner.Text()
		lineNum++

		// First non-empty line after legend contains GPU UUIDs
		if strings.Contains(line, "GPU") && strings.Contains(line, "NVLink") {
			// Extract UUIDs from header
			parts := strings.Fields(line)
			for _, part := range parts {
				if strings.Contains(part, "GPU") && len(part) > 3 {
					uuid := strings.TrimSpace(part)
					if len(uuid) > 10 {
						gpuUUIDs = append(gpuUUIDs, uuid)
					}
				}
			}
			continue
		}

		// Look for UUID pattern (starts with GPU-)
		uuidRegex := regexp.MustCompile(`GPU-[a-f0-9-]+`)
		if uuids := uuidRegex.FindAllString(line, -1); len(uuids) > 0 {
			gpuUUIDs = uuids
			continue
		}

		// Parse matrix rows
		if len(gpuUUIDs) > 0 && strings.Contains(line, "NV") {
			parts := strings.Fields(line)
			if len(parts) < 2 {
				continue
			}

			srcGPU := strings.TrimSpace(parts[0])

			// Check each column for NVLink connection
			for i, part := range parts[1:] {
				if i >= len(gpuUUIDs) {
					break
				}
				if strings.Contains(part, "NV") || strings.Contains(part, "PIX") {
					dstGPU := gpuUUIDs[i]
					if srcGPU != dstGPU {
						nvlinkPeers[srcGPU] = append(nvlinkPeers[srcGPU], dstGPU)
					}
				}
			}
		}
	}

	// Method 3: Check per-GPU NVLink count via sysfs
	if len(nvlinkPeers) == 0 {
		return d.detectNVLinksFromSysFS(gpus)
	}

	return nvlinkPeers, nil
}

// detectNVLinksFromSysFS detects NVLinks from /sys/class/nvlink
func (d *TopologyDetector) detectNVLinksFromSysFS(gpus []*GPUTopology) (map[string][]string, error) {
	nvlinkPeers := make(map[string][]string)

	nvlinkPath := filepath.Join(d.sysFSPath, "nvlink")
	if _, err := os.Stat(nvlinkPath); os.IsNotExist(err) {
		return nvlinkPeers, fmt.Errorf("nvlink sysfs not available")
	}

	// Read each nvlink device
	linkDirs, err := os.ReadDir(nvlinkPath)
	if err != nil {
		return nvlinkPeers, err
	}

	for _, linkDir := range linkDirs {
		if !strings.HasPrefix(linkDir.Name(), "nvlink") {
			continue
		}

		linkPath := filepath.Join(nvlinkPath, linkDir.Name())

		// Read device and device/sublink
		deviceFile := filepath.Join(linkPath, "device")
		deviceData, err := os.ReadFile(deviceFile)
		if err != nil {
			continue
		}

		deviceStr := strings.TrimSpace(string(deviceData))

		// Parse GPU info from device string
		// Format: typically contains GPU index
		for _, gpu := range gpus {
			if strings.Contains(deviceStr, strconv.Itoa(gpu.GPUIndex)) {
				// This link belongs to this GPU
				// Try to find the peer GPU
				sublinkPath := filepath.Join(linkPath, "sublink")
				if sublinkDirs, err := os.ReadDir(sublinkPath); err == nil {
					for _, sublinkDir := range sublinkDirs {
						peerFile := filepath.Join(sublinkPath, sublinkDir.Name(), "device")
						if peerData, err := os.ReadFile(peerFile); err == nil {
							peerStr := strings.TrimSpace(string(peerData))
							for _, peerGPU := range gpus {
								if peerGPU.GPUUUID != gpu.GPUUUID &&
									strings.Contains(peerStr, strconv.Itoa(peerGPU.GPUIndex)) {
									nvlinkPeers[gpu.GPUUUID] = append(nvlinkPeers[gpu.GPUUUID], peerGPU.GPUUUID)
								}
							}
						}
					}
				}
			}
		}
	}

	return nvlinkPeers, nil
}

// detectNVSwitch detects NVSwitch presence
func (d *TopologyDetector) detectNVSwitch() (string, error) {
	// Check for NVSwitch in /sys/class
	nvswitchPath := filepath.Join(d.sysFSPath, "nvswitch")
	if info, err := os.Stat(nvswitchPath); err == nil && info.IsDir() {
		switchDirs, err := os.ReadDir(nvswitchPath)
		if err != nil {
			return "", err
		}

		for _, switchDir := range switchDirs {
			if strings.HasPrefix(switchDir.Name(), "nvswitch") {
				// Found an NVSwitch, use its ID
				return fmt.Sprintf("nvswitch-%s", switchDir.Name()), nil
			}
		}
	}

	// Check using nvidia-smi for DGX systems
	queryCmd := exec.Command(d.nvidiaSMIPath,
		"--query-gpu=nvlink.version",
		"--format=csv,noheader,nounits")
	output, err := queryCmd.Output()
	if err == nil {
		// If we get output, check if all GPUs have NVLink to same switch
		scanner := bufio.NewScanner(strings.NewReader(string(output)))
		nvlinkVersions := []string{}
		for scanner.Scan() {
			version := strings.TrimSpace(scanner.Text())
			if version != "N/A" && version != "" {
				nvlinkVersions = append(nvlinkVersions, version)
			}
		}

		// If we have NVLink on all GPUs, assume NVSwitch (DGX pattern)
		if len(nvlinkVersions) > 0 {
			return "nvswitch-domain-0", nil
		}
	}

	return "", nil
}

// detectNUMATopology detects NUMA node topology for GPUs
func (d *TopologyDetector) detectNUMATopology() (map[string]int, error) {
	numaMap := make(map[string]int)

	// Read NUMA node info from /sys/bus/pci/devices
	pciPath := "/sys/bus/pci/devices"
	devices, err := os.ReadDir(pciPath)
	if err != nil {
		return numaMap, err
	}

	for _, device := range devices {
		// Check if this is an NVIDIA GPU device
		devicePath := filepath.Join(pciPath, device.Name())

		// Read vendor ID
		vendorFile := filepath.Join(devicePath, "vendor")
		vendorData, err := os.ReadFile(vendorFile)
		if err != nil {
			continue
		}

		if !strings.Contains(string(vendorData), "0x10de") { // NVIDIA vendor ID
			continue
		}

		// Read NUMA node
		numaFile := filepath.Join(devicePath, "numa_node")
		numaData, err := os.ReadFile(numaFile)
		if err != nil {
			continue
		}

		numaStr := strings.TrimSpace(string(numaData))
		numaNode, err := strconv.Atoi(numaStr)
		if err != nil {
			numaNode = -1
		}

		// Store mapping from device path to NUMA node
		numaMap[device.Name()] = numaNode
	}

	return numaMap, nil
}

// countNUMANodes counts unique NUMA nodes
func (d *TopologyDetector) countNUMANodes(numaMap map[string]int) int {
	uniqueNuma := make(map[int]bool)
	for _, numa := range numaMap {
		if numa >= 0 {
			uniqueNuma[numa] = true
		}
	}
	return len(uniqueNuma)
}

// detectRDMACapabilities detects RDMA capabilities
func (d *TopologyDetector) detectRDMACapabilities() (infiniband, efa, gpdirect bool) {
	// Check for InfiniBand devices
	ibPath := "/sys/class/infiniband"
	if _, err := os.Stat(ibPath); err == nil {
		if devices, err := os.ReadDir(ibPath); err == nil && len(devices) > 0 {
			infiniband = true
		}
	}

	// Check for AWS EFA
	efaPath := "/sys/class/infiniband"
	if devices, err := os.ReadDir(efaPath); err == nil {
		for _, device := range devices {
			if strings.Contains(strings.ToLower(device.Name()), "efa") {
				efa = true
				break
			}
		}
	}

	// Check for GPUDirect RDMA
	// This requires checking nvidia-peermem module or similar
	gpudirectPath := "/sys/module/nvidia_peermem"
	if _, err := os.Stat(gpudirectPath); err == nil {
		gpdirect = true
	}

	// Also check for nvidia_fs (GPUDirect Storage)
	nvidiaFsPath := "/sys/module/nvidia_fs"
	if _, err := os.Stat(nvidiaFsPath); err == nil {
		gpdirect = true
	}

	return infiniband, efa, gpdirect
}

// detectRackID detects the rack ID from labels or config
func (d *TopologyDetector) detectRackID() string {
	// Try multiple sources for rack ID

	// 1. Environment variable
	if rackID := os.Getenv("QUANTUM_RACK_ID"); rackID != "" {
		return rackID
	}

	// 2. Kubernetes node labels (if running in pod)
	if rackID := os.Getenv("NODE_LABELS_TOPOLOGY_KUBERNETES_IO_RACK"); rackID != "" {
		return rackID
	}

	// 3. Cloud provider metadata
	if rackID := d.detectAWSRack(); rackID != "" {
		return rackID
	}
	if rackID := d.detectGCPRack(); rackID != "" {
		return rackID
	}

	return ""
}

// detectAWSRack detects rack ID from AWS metadata
func (d *TopologyDetector) detectAWSRack() string {
	// Try AWS IMDSv2
	tokenCmd := exec.Command("curl", "-s", "-X", "PUT",
		"-H", "X-aws-ec2-metadata-token-ttl-seconds: 60",
		"http://169.254.169.254/latest/api/token")
	token, err := tokenCmd.Output()
	if err != nil {
		return ""
	}

	// Query availability zone (can be used as rack proxy)
	azCmd := exec.Command("curl", "-s", "-H",
		fmt.Sprintf("X-aws-ec2-metadata-token: %s", token),
		"http://169.254.169.254/latest/meta-data/placement/availability-zone")
	az, err := azCmd.Output()
	if err == nil {
		return strings.TrimSpace(string(az))
	}

	return ""
}

// detectGCPRack detects rack ID from GCP metadata
func (d *TopologyDetector) detectGCPRack() string {
	// Try GCP metadata server
	zoneCmd := exec.Command("curl", "-s",
		"-H", "Metadata-Flavor: Google",
		"http://metadata.google.internal/computeMetadata/v1/instance/zone")
	zone, err := zoneCmd.Output()
	if err == nil {
		zoneStr := strings.TrimSpace(string(zone))
		parts := strings.Split(zoneStr, "/")
		if len(parts) > 0 {
			return parts[len(parts)-1]
		}
	}

	return ""
}

// detectSwitchID detects the network switch ID
func (d *TopologyDetector) detectSwitchID() string {
	// Try environment variable
	if switchID := os.Getenv("QUANTUM_SWITCH_ID"); switchID != "" {
		return switchID
	}

	// Try Kubernetes topology labels
	if switchID := os.Getenv("NODE_LABELS_TOPOLOGY_KUBERNETES_IO_ZONE"); switchID != "" {
		return switchID
	}

	return ""
}

// DetectFromKubernetes detects topology from Kubernetes node info
func (d *TopologyDetector) DetectFromKubernetes(ctx context.Context, nodeName string) (*NodeTopology, error) {
	// This would query Kubernetes API for node labels and annotations
	// For now, return a minimal implementation

	return &NodeTopology{
		NodeName:  nodeName,
		GPUs:      []*GPUTopology{},
		TotalGPUs: 0,
		RackID:    "",
		SwitchID:  "",
	}, nil
}

// ParseNVIDIAJSON parses JSON output from nvidia-smi
func ParseNVIDIAJSON(data []byte) ([]*GPUTopology, error) {
	var smiData struct {
		GPUs []struct {
			UUID        string `json:"uuid"`
			Name        string `json:"name"`
			MemoryTotal struct {
				Value int    `json:"value"`
				Unit  string `json:"unit"`
			} `json:"memory_total"`
			PCI struct {
				BusID string `json:"bus_id"`
			} `json:"pci"`
			Index int `json:"index"`
		} `json:"gpu"`
		NVLink struct {
			GPUs []struct {
				UUID   string   `json:"uuid"`
				Links  []string `json:"links"`
				Peers  []string `json:"peers"`
			} `json:"gpus"`
		} `json:"nvlink"`
	}

	if err := json.Unmarshal(data, &smiData); err != nil {
		return nil, err
	}

	var gpus []*GPUTopology
	gpuMap := make(map[string]*GPUTopology)

	// First pass: create GPU objects
	for _, gpu := range smiData.GPUs {
		topo := &GPUTopology{
			GPUUUID:  gpu.UUID,
			GPUIndex: gpu.Index,
			GPUType:  gpu.Name,
			PCIeBus:  gpu.PCI.BusID,
			MemoryGB: gpu.MemoryTotal.Value / 1024, // Convert MiB to GiB
		}
		gpus = append(gpus, topo)
		gpuMap[gpu.UUID] = topo
	}

	// Second pass: populate NVLink peers
	for _, nvlinkGPU := range smiData.NVLink.GPUs {
		if gpu, ok := gpuMap[nvlinkGPU.UUID]; ok {
			gpu.NVLinkPeers = nvlinkGPU.Peers
		}
	}

	return gpus, nil
}

// UpdateTopologyFromAgent updates topology from agent reports
func (m *TopologyManager) UpdateTopologyFromAgent(ctx context.Context, report *NodeTopology) error {
	return m.RegisterNode(ctx, report)
}

// RefreshTopology triggers a topology refresh for all nodes
func (m *TopologyManager) RefreshTopology(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.topology.UpdatedAt = time.Now()
	return nil
}
