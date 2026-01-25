// Package gpu provides GPU health monitoring and DCGM integration
// Implements Jensen's requirements for production GPU orchestration
package gpu

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// HealthMonitor monitors GPU health across the cluster
type HealthMonitor struct {
	mu sync.RWMutex

	// GPU health cache: nodeNname -> []GPUHealth
	healthCache map[string][]GPUHealth

	// Unhealthy GPUs for automatic exclusion
	unhealthyGPUs map[string]bool // UUID -> unhealthy

	// Configuration
	config *HealthConfig

	// Metrics collection interval
	ctx    context.Context
	cancel context.CancelFunc
}

// HealthConfig configures the GPU health monitor
type HealthConfig struct {
	// Collection interval
	CollectionInterval time.Duration

	// Thresholds for marking GPUs unhealthy
	MaxTemperature       int     // Celsius, default 85
	MaxMemoryUtilization float64 // 0-1, default 0.95
	MaxECCErrors         int64   // Default 10
	MinNVLinkBandwidth   float64 // GB/s, default 20

	// Actions
	DrainNodeOnFailure    bool
	AlertOnThreshold      bool
	ExcludeUnhealthyGPUs  bool

	// DCGM configuration
	DCGMEndpoint string // Default: localhost:5555
	UseDCGM      bool
}

// DefaultHealthConfig returns production-ready defaults
func DefaultHealthConfig() *HealthConfig {
	return &HealthConfig{
		CollectionInterval:    30 * time.Second,
		MaxTemperature:        85,
		MaxMemoryUtilization:  0.95,
		MaxECCErrors:          10,
		MinNVLinkBandwidth:    20.0, // GB/s
		DrainNodeOnFailure:    true,
		AlertOnThreshold:      true,
		ExcludeUnhealthyGPUs:  true,
		DCGMEndpoint:          "localhost:5555",
		UseDCGM:               true,
	}
}

// GPUHealth represents the health status of a single GPU
type GPUHealth struct {
	// Identification
	UUID       string `json:"uuid"`
	Index      int    `json:"index"`
	Name       string `json:"name"`        // e.g., "NVIDIA H100 80GB HBM3"
	NodeName   string `json:"node_name"`
	PCIBusID   string `json:"pci_bus_id"`

	// Temperature & Power
	Temperature    int   `json:"temperature_celsius"`
	PowerUsage     int   `json:"power_usage_watts"`
	PowerLimit     int   `json:"power_limit_watts"`
	FanSpeed       int   `json:"fan_speed_percent"`

	// Memory
	MemoryTotal    int64   `json:"memory_total_bytes"`
	MemoryUsed     int64   `json:"memory_used_bytes"`
	MemoryFree     int64   `json:"memory_free_bytes"`
	MemoryUtil     float64 `json:"memory_utilization"` // 0-1

	// Utilization
	GPUUtilization float64 `json:"gpu_utilization"` // 0-1
	SMUtilization  float64 `json:"sm_utilization"`  // Streaming multiprocessor

	// ECC Errors (critical for training)
	ECCSingleBit   int64 `json:"ecc_single_bit_errors"`
	ECCDoubleBit   int64 `json:"ecc_double_bit_errors"`
	ECCVolatile    int64 `json:"ecc_volatile_errors"`
	ECCAggregate   int64 `json:"ecc_aggregate_errors"`

	// NVLink (critical for multi-GPU training)
	NVLinkActive    bool      `json:"nvlink_active"`
	NVLinkBandwidth float64   `json:"nvlink_bandwidth_gbps"`
	NVLinkErrors    int64     `json:"nvlink_errors"`
	NVLinkPeers     []string  `json:"nvlink_peers"` // Connected GPU UUIDs

	// XID Errors (GPU fault codes)
	XIDErrors      []XIDError `json:"xid_errors"`
	LastXIDError   *XIDError  `json:"last_xid_error,omitempty"`

	// PCIe
	PCIeTxThroughput int64 `json:"pcie_tx_bytes_per_sec"`
	PCIeRxThroughput int64 `json:"pcie_rx_bytes_per_sec"`
	PCIeReplayCount  int64 `json:"pcie_replay_count"`

	// Clock speeds
	SMClockMHz     int `json:"sm_clock_mhz"`
	MemoryClockMHz int `json:"memory_clock_mhz"`

	// Throttling
	ThermalThrottle  bool `json:"thermal_throttle"`
	PowerThrottle    bool `json:"power_throttle"`
	SyncBoostThrottle bool `json:"sync_boost_throttle"`

	// Health status
	Healthy      bool      `json:"healthy"`
	HealthScore  float64   `json:"health_score"` // 0-100
	Issues       []string  `json:"issues,omitempty"`
	LastChecked  time.Time `json:"last_checked"`
}

// XIDError represents an NVIDIA XID error
type XIDError struct {
	Code      int       `json:"code"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
	Severity  string    `json:"severity"` // critical, warning, info
}

// Common XID error codes and their meanings
var XIDErrorMessages = map[int]string{
	13:  "Graphics Engine Exception",
	31:  "GPU memory page fault",
	32:  "Invalid or corrupted push buffer stream",
	38:  "Driver firmware error",
	43:  "GPU stopped processing",
	45:  "Preemptive cleanup, due to previous errors",
	48:  "Double Bit ECC Error",
	63:  "ECC page retirement or row remapping recording event",
	64:  "ECC page retirement or row remapper recording failure",
	68:  "NVDEC0 Exception",
	69:  "Graphics Engine Class Error",
	74:  "NVLink Error",
	79:  "GPU has fallen off the bus",
	92:  "High single-bit ECC error rate",
	94:  "Contained ECC error",
	95:  "Uncontained ECC error",
}

// XIDSeverity returns the severity of an XID error
func XIDSeverity(code int) string {
	critical := []int{31, 48, 79, 95} // Memory corruption, fallen off bus, uncontained ECC
	warning := []int{13, 43, 45, 74, 92, 94}

	for _, c := range critical {
		if c == code {
			return "critical"
		}
	}
	for _, c := range warning {
		if c == code {
			return "warning"
		}
	}
	return "info"
}

// NodeGPUHealth represents all GPUs on a node
type NodeGPUHealth struct {
	NodeName     string      `json:"node_name"`
	GPUs         []GPUHealth `json:"gpus"`
	TotalGPUs    int         `json:"total_gpus"`
	HealthyGPUs  int         `json:"healthy_gpus"`
	OverallScore float64     `json:"overall_health_score"`
	NVLinkTopology *NVLinkTopology `json:"nvlink_topology,omitempty"`
	LastUpdated  time.Time   `json:"last_updated"`
}

// NVLinkTopology describes the NVLink connections between GPUs
type NVLinkTopology struct {
	// Adjacency matrix: GPU index -> connected GPU indices
	Connections map[int][]int `json:"connections"`

	// Full mesh: all GPUs connected to all others
	FullMesh bool `json:"full_mesh"`

	// NVSwitch present
	NVSwitchPresent bool `json:"nvswitch_present"`

	// Bandwidth matrix: GPU pair -> bandwidth in GB/s
	Bandwidth map[string]float64 `json:"bandwidth"`
}

// NewHealthMonitor creates a GPU health monitor
func NewHealthMonitor(config *HealthConfig) *HealthMonitor {
	if config == nil {
		config = DefaultHealthConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &HealthMonitor{
		healthCache:   make(map[string][]GPUHealth),
		unhealthyGPUs: make(map[string]bool),
		config:        config,
		ctx:           ctx,
		cancel:        cancel,
	}
}

// Start begins GPU health monitoring
func (m *HealthMonitor) Start() {
	go m.monitorLoop()
}

// Stop stops the monitor
func (m *HealthMonitor) Stop() {
	m.cancel()
}

func (m *HealthMonitor) monitorLoop() {
	ticker := time.NewTicker(m.config.CollectionInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.collectHealthMetrics()
		}
	}
}

func (m *HealthMonitor) collectHealthMetrics() {
	// In production: query DCGM exporter or nvidia-smi
	// This would use the DCGM gRPC API or prometheus metrics

	if m.config.UseDCGM {
		m.collectFromDCGM()
	} else {
		m.collectFromNvidiaSMI()
	}
}

func (m *HealthMonitor) collectFromDCGM() {
	// DCGM (Data Center GPU Manager) provides comprehensive GPU metrics
	// Connect to DCGM at m.config.DCGMEndpoint

	// In production: use DCGM Go bindings or gRPC
	// github.com/NVIDIA/go-dcgm

	// For now, this is a stub
	fmt.Printf("[GPU Health] Would collect from DCGM at %s\n", m.config.DCGMEndpoint)
}

func (m *HealthMonitor) collectFromNvidiaSMI() {
	// Fallback: parse nvidia-smi output
	// nvidia-smi --query-gpu=... --format=csv

	fmt.Println("[GPU Health] Would collect from nvidia-smi")
}

// GetNodeHealth returns GPU health for a specific node
func (m *HealthMonitor) GetNodeHealth(nodeName string) (*NodeGPUHealth, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	gpus, ok := m.healthCache[nodeName]
	if !ok {
		return nil, fmt.Errorf("no GPU data for node %s", nodeName)
	}

	healthyCount := 0
	totalScore := 0.0

	for _, gpu := range gpus {
		if gpu.Healthy {
			healthyCount++
		}
		totalScore += gpu.HealthScore
	}

	avgScore := 0.0
	if len(gpus) > 0 {
		avgScore = totalScore / float64(len(gpus))
	}

	return &NodeGPUHealth{
		NodeName:     nodeName,
		GPUs:         gpus,
		TotalGPUs:    len(gpus),
		HealthyGPUs:  healthyCount,
		OverallScore: avgScore,
		LastUpdated:  time.Now(),
	}, nil
}

// IsGPUHealthy checks if a specific GPU is healthy
func (m *HealthMonitor) IsGPUHealthy(uuid string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return !m.unhealthyGPUs[uuid]
}

// GetUnhealthyGPUs returns all unhealthy GPU UUIDs
func (m *HealthMonitor) GetUnhealthyGPUs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var unhealthy []string
	for uuid := range m.unhealthyGPUs {
		unhealthy = append(unhealthy, uuid)
	}
	return unhealthy
}

// EvaluateGPUHealth determines if a GPU is healthy based on metrics
func (m *HealthMonitor) EvaluateGPUHealth(gpu *GPUHealth) {
	gpu.Issues = nil
	gpu.HealthScore = 100.0
	gpu.Healthy = true

	// Temperature check
	if gpu.Temperature > m.config.MaxTemperature {
		gpu.Issues = append(gpu.Issues, fmt.Sprintf("Temperature %d°C exceeds threshold %d°C",
			gpu.Temperature, m.config.MaxTemperature))
		gpu.HealthScore -= 20
		gpu.Healthy = false
	}

	// ECC errors check
	totalECC := gpu.ECCSingleBit + gpu.ECCDoubleBit
	if totalECC > m.config.MaxECCErrors {
		gpu.Issues = append(gpu.Issues, fmt.Sprintf("ECC errors %d exceed threshold %d",
			totalECC, m.config.MaxECCErrors))
		gpu.HealthScore -= 30
		gpu.Healthy = false
	}

	// Double-bit ECC is critical
	if gpu.ECCDoubleBit > 0 {
		gpu.Issues = append(gpu.Issues, fmt.Sprintf("Critical: %d double-bit ECC errors detected",
			gpu.ECCDoubleBit))
		gpu.HealthScore -= 50
		gpu.Healthy = false
	}

	// NVLink bandwidth check
	if gpu.NVLinkActive && gpu.NVLinkBandwidth < m.config.MinNVLinkBandwidth {
		gpu.Issues = append(gpu.Issues, fmt.Sprintf("NVLink bandwidth %.1f GB/s below threshold %.1f GB/s",
			gpu.NVLinkBandwidth, m.config.MinNVLinkBandwidth))
		gpu.HealthScore -= 15
	}

	// NVLink errors
	if gpu.NVLinkErrors > 0 {
		gpu.Issues = append(gpu.Issues, fmt.Sprintf("%d NVLink errors detected", gpu.NVLinkErrors))
		gpu.HealthScore -= 20
		gpu.Healthy = false
	}

	// XID errors
	for _, xid := range gpu.XIDErrors {
		if xid.Severity == "critical" {
			gpu.Issues = append(gpu.Issues, fmt.Sprintf("Critical XID %d: %s", xid.Code, xid.Message))
			gpu.HealthScore -= 40
			gpu.Healthy = false
		}
	}

	// Throttling
	if gpu.ThermalThrottle {
		gpu.Issues = append(gpu.Issues, "GPU is thermal throttling")
		gpu.HealthScore -= 10
	}
	if gpu.PowerThrottle {
		gpu.Issues = append(gpu.Issues, "GPU is power throttling")
		gpu.HealthScore -= 10
	}

	// Memory utilization
	if gpu.MemoryUtil > m.config.MaxMemoryUtilization {
		gpu.Issues = append(gpu.Issues, fmt.Sprintf("Memory utilization %.1f%% exceeds threshold %.1f%%",
			gpu.MemoryUtil*100, m.config.MaxMemoryUtilization*100))
		gpu.HealthScore -= 5
	}

	// Clamp health score
	if gpu.HealthScore < 0 {
		gpu.HealthScore = 0
	}

	gpu.LastChecked = time.Now()
}

// PreflightCheck performs a GPU health check before job starts
type PreflightCheck struct {
	monitor *HealthMonitor
}

// NewPreflightCheck creates a preflight checker
func NewPreflightCheck(monitor *HealthMonitor) *PreflightCheck {
	return &PreflightCheck{monitor: monitor}
}

// PreflightResult contains the results of a preflight GPU check
type PreflightResult struct {
	Passed       bool              `json:"passed"`
	NodeResults  map[string]bool   `json:"node_results"` // node -> passed
	Issues       []string          `json:"issues"`
	GPUsChecked  int               `json:"gpus_checked"`
	GPUsPassed   int               `json:"gpus_passed"`
	Topology     *NVLinkTopology   `json:"topology,omitempty"`
}

// Check performs a preflight GPU health check for a job
func (p *PreflightCheck) Check(ctx context.Context, nodes []string, requiredGPUs int, requireNVLink bool) (*PreflightResult, error) {
	result := &PreflightResult{
		Passed:      true,
		NodeResults: make(map[string]bool),
	}

	for _, node := range nodes {
		nodeHealth, err := p.monitor.GetNodeHealth(node)
		if err != nil {
			result.Issues = append(result.Issues, fmt.Sprintf("Node %s: %v", node, err))
			result.NodeResults[node] = false
			result.Passed = false
			continue
		}

		result.GPUsChecked += nodeHealth.TotalGPUs
		result.GPUsPassed += nodeHealth.HealthyGPUs

		// Check if node has enough healthy GPUs
		if nodeHealth.HealthyGPUs < requiredGPUs {
			result.Issues = append(result.Issues,
				fmt.Sprintf("Node %s: only %d/%d healthy GPUs (need %d)",
					node, nodeHealth.HealthyGPUs, nodeHealth.TotalGPUs, requiredGPUs))
			result.NodeResults[node] = false
			result.Passed = false
			continue
		}

		// Check NVLink topology if required
		if requireNVLink && nodeHealth.NVLinkTopology != nil {
			if !nodeHealth.NVLinkTopology.FullMesh && !nodeHealth.NVLinkTopology.NVSwitchPresent {
				result.Issues = append(result.Issues,
					fmt.Sprintf("Node %s: NVLink topology is not fully connected", node))
				result.NodeResults[node] = false
				result.Passed = false
				continue
			}
			result.Topology = nodeHealth.NVLinkTopology
		}

		// Check for critical issues on any GPU
		for _, gpu := range nodeHealth.GPUs {
			for _, issue := range gpu.Issues {
				if gpu.ECCDoubleBit > 0 || len(gpu.XIDErrors) > 0 {
					result.Issues = append(result.Issues,
						fmt.Sprintf("Node %s GPU %d: %s", node, gpu.Index, issue))
				}
			}
		}

		result.NodeResults[node] = true
	}

	return result, nil
}

// Alert represents a GPU health alert
type Alert struct {
	Severity  string    `json:"severity"` // critical, warning, info
	GPU       string    `json:"gpu_uuid"`
	Node      string    `json:"node"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
	Metric    string    `json:"metric"`
	Value     float64   `json:"value"`
	Threshold float64   `json:"threshold"`
}

// AlertManager handles GPU health alerts
type AlertManager struct {
	alerts    []Alert
	webhooks  []string
	mu        sync.RWMutex
}

// NewAlertManager creates an alert manager
func NewAlertManager() *AlertManager {
	return &AlertManager{
		alerts: make([]Alert, 0),
	}
}

// AddWebhook adds a webhook endpoint for alerts
func (am *AlertManager) AddWebhook(url string) {
	am.webhooks = append(am.webhooks, url)
}

// SendAlert sends a GPU health alert
func (am *AlertManager) SendAlert(alert Alert) {
	am.mu.Lock()
	am.alerts = append(am.alerts, alert)
	am.mu.Unlock()

	// Send to webhooks
	for _, webhook := range am.webhooks {
		go am.sendToWebhook(webhook, alert)
	}

	// Log alert
	fmt.Printf("[GPU ALERT] %s: %s on %s/%s - %s (value: %.2f, threshold: %.2f)\n",
		alert.Severity, alert.Metric, alert.Node, alert.GPU, alert.Message,
		alert.Value, alert.Threshold)
}

func (am *AlertManager) sendToWebhook(url string, alert Alert) {
	// In production: HTTP POST to webhook
	fmt.Printf("[GPU ALERT] Would send to webhook %s\n", url)
}

// GetRecentAlerts returns recent alerts
func (am *AlertManager) GetRecentAlerts(since time.Time) []Alert {
	am.mu.RLock()
	defer am.mu.RUnlock()

	var recent []Alert
	for _, alert := range am.alerts {
		if alert.Timestamp.After(since) {
			recent = append(recent, alert)
		}
	}
	return recent
}
