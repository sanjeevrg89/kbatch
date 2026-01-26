// Package isolation provides multi-tenant GPU isolation capabilities
// including MIG partitioning, time-slicing, and namespace-based isolation.
package isolation

import (
	"context"
	"fmt"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// =============================================================================
// GPU ISOLATION MANAGER
// =============================================================================

// GPUIsolationManager manages multi-tenant GPU isolation
type GPUIsolationManager struct {
	// Configuration
	config *IsolationConfig

	// Tenant quotas and usage
	tenantQuotas map[string]*TenantQuota
	tenantUsage  map[string]*TenantUsage

	// Node GPU inventory
	nodeGPUs map[string]*NodeGPUInventory

	// MIG manager
	migManager *MIGManager

	// Time-slice scheduler
	timeSliceScheduler *TimeSliceScheduler

	mu sync.RWMutex
}

// IsolationConfig configures GPU isolation
type IsolationConfig struct {
	// Isolation mode: "dedicated", "mig", "time-slice", "hybrid"
	Mode string `json:"mode"`

	// MIG settings
	EnableMIG           bool     `json:"enableMig"`
	DefaultMIGProfile   string   `json:"defaultMigProfile"`
	AllowedMIGProfiles  []string `json:"allowedMigProfiles"`
	AutoPartitionMIG    bool     `json:"autoPartitionMig"`

	// Time-slicing settings
	EnableTimeSlice     bool          `json:"enableTimeSlice"`
	TimeSliceDuration   time.Duration `json:"timeSliceDuration"`
	MaxTenantsPerGPU    int           `json:"maxTenantsPerGpu"`
	TimeSliceOvercommit float64       `json:"timeSliceOvercommit"`

	// Quota enforcement
	EnableQuotas        bool `json:"enableQuotas"`
	DefaultQuotaGPUs    int  `json:"defaultQuotaGpus"`
	DefaultQuotaMemory  int  `json:"defaultQuotaMemoryGb"`
	EnforceHardLimits   bool `json:"enforceHardLimits"`

	// Preemption settings
	EnablePreemption    bool   `json:"enablePreemption"`
	PreemptionPolicy    string `json:"preemptionPolicy"` // "priority", "fifo", "fair-share"
	GracePeriodSeconds  int    `json:"gracePeriodSeconds"`

	// Security settings
	EnableSeccomp       bool `json:"enableSeccomp"`
	EnableAppArmor      bool `json:"enableAppArmor"`
	RestrictDeviceAccess bool `json:"restrictDeviceAccess"`
}

// DefaultIsolationConfig returns production defaults
func DefaultIsolationConfig() *IsolationConfig {
	return &IsolationConfig{
		Mode:                "hybrid",
		EnableMIG:           true,
		DefaultMIGProfile:   "1g.5gb",
		AllowedMIGProfiles:  []string{"1g.5gb", "2g.10gb", "3g.20gb", "4g.40gb", "7g.80gb"},
		AutoPartitionMIG:    true,
		EnableTimeSlice:     true,
		TimeSliceDuration:   100 * time.Millisecond,
		MaxTenantsPerGPU:    4,
		TimeSliceOvercommit: 1.5,
		EnableQuotas:        true,
		DefaultQuotaGPUs:    8,
		DefaultQuotaMemory:  640, // 8 * 80GB
		EnforceHardLimits:   true,
		EnablePreemption:    true,
		PreemptionPolicy:    "priority",
		GracePeriodSeconds:  30,
		EnableSeccomp:       true,
		EnableAppArmor:      true,
		RestrictDeviceAccess: true,
	}
}

// TenantQuota defines resource quotas for a tenant
type TenantQuota struct {
	TenantID         string    `json:"tenantId"`
	MaxGPUs          int       `json:"maxGpus"`
	MaxGPUMemoryGB   int       `json:"maxGpuMemoryGb"`
	MaxNodes         int       `json:"maxNodes"`
	MaxConcurrentJobs int      `json:"maxConcurrentJobs"`
	Priority         int       `json:"priority"` // 0-1000, higher = more priority
	AllowedGPUTypes  []string  `json:"allowedGpuTypes"`
	AllowedMIGProfiles []string `json:"allowedMigProfiles"`
	AllowPreemption  bool      `json:"allowPreemption"`
	BurstEnabled     bool      `json:"burstEnabled"`
	BurstLimit       float64   `json:"burstLimit"` // e.g., 1.5 = 50% burst
	ValidFrom        time.Time `json:"validFrom"`
	ValidUntil       time.Time `json:"validUntil"`
}

// TenantUsage tracks current resource usage for a tenant
type TenantUsage struct {
	TenantID        string                  `json:"tenantId"`
	GPUsAllocated   int                     `json:"gpusAllocated"`
	GPUMemoryUsedGB int                     `json:"gpuMemoryUsedGb"`
	NodesUsed       int                     `json:"nodesUsed"`
	ActiveJobs      int                     `json:"activeJobs"`
	Allocations     []*GPUAllocation        `json:"allocations"`
	LastUpdated     time.Time               `json:"lastUpdated"`
}

// GPUAllocation represents a GPU allocation to a tenant
type GPUAllocation struct {
	AllocationID  string           `json:"allocationId"`
	TenantID      string           `json:"tenantId"`
	NodeName      string           `json:"nodeName"`
	GPUIndex      int              `json:"gpuIndex"`
	GPUType       string           `json:"gpuType"`
	MIGProfile    string           `json:"migProfile,omitempty"`
	MIGInstance   int              `json:"migInstance,omitempty"`
	MemoryGB      int              `json:"memoryGb"`
	IsolationMode string           `json:"isolationMode"` // "dedicated", "mig", "time-slice"
	PodName       string           `json:"podName"`
	Namespace     string           `json:"namespace"`
	StartTime     time.Time        `json:"startTime"`
	TimeSlice     *TimeSliceConfig `json:"timeSlice,omitempty"`
}

// TimeSliceConfig configures time-slicing for a GPU allocation
type TimeSliceConfig struct {
	Duration     time.Duration `json:"duration"`
	Percentage   float64       `json:"percentage"` // 0.0-1.0
	Priority     int           `json:"priority"`
	Preemptible  bool          `json:"preemptible"`
}

// NodeGPUInventory tracks GPU inventory on a node
type NodeGPUInventory struct {
	NodeName       string                `json:"nodeName"`
	GPUs           []*GPUDevice          `json:"gpus"`
	TotalGPUs      int                   `json:"totalGpus"`
	AvailableGPUs  int                   `json:"availableGpus"`
	TotalMemoryGB  int                   `json:"totalMemoryGb"`
	AvailableMemoryGB int               `json:"availableMemoryGb"`
	MIGEnabled     bool                  `json:"migEnabled"`
	TimeSliceEnabled bool               `json:"timeSliceEnabled"`
	LastUpdated    time.Time             `json:"lastUpdated"`
}

// GPUDevice represents a single GPU device
type GPUDevice struct {
	Index          int            `json:"index"`
	UUID           string         `json:"uuid"`
	Model          string         `json:"model"`
	MemoryGB       int            `json:"memoryGb"`
	MIGCapable     bool           `json:"migCapable"`
	MIGMode        bool           `json:"migMode"`
	MIGInstances   []*MIGInstance `json:"migInstances,omitempty"`
	Allocations    []*GPUAllocation `json:"allocations"`
	Available      bool           `json:"available"`
	Health         string         `json:"health"` // "healthy", "degraded", "failed"
}

// MIGInstance represents a MIG instance on a GPU
type MIGInstance struct {
	InstanceID   int    `json:"instanceId"`
	Profile      string `json:"profile"` // "1g.5gb", "2g.10gb", etc.
	MemoryGB     int    `json:"memoryGb"`
	ComputeSlices int   `json:"computeSlices"`
	Available    bool   `json:"available"`
	AllocationID string `json:"allocationId,omitempty"`
}

// NewGPUIsolationManager creates a new GPU isolation manager
func NewGPUIsolationManager(config *IsolationConfig) *GPUIsolationManager {
	if config == nil {
		config = DefaultIsolationConfig()
	}

	mgr := &GPUIsolationManager{
		config:       config,
		tenantQuotas: make(map[string]*TenantQuota),
		tenantUsage:  make(map[string]*TenantUsage),
		nodeGPUs:     make(map[string]*NodeGPUInventory),
	}

	if config.EnableMIG {
		mgr.migManager = NewMIGManager(config)
	}

	if config.EnableTimeSlice {
		mgr.timeSliceScheduler = NewTimeSliceScheduler(config)
	}

	return mgr
}

// =============================================================================
// QUOTA MANAGEMENT
// =============================================================================

// SetTenantQuota sets the quota for a tenant
func (m *GPUIsolationManager) SetTenantQuota(quota *TenantQuota) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if quota.TenantID == "" {
		return fmt.Errorf("tenant ID is required")
	}

	m.tenantQuotas[quota.TenantID] = quota

	// Initialize usage tracking if not exists
	if _, exists := m.tenantUsage[quota.TenantID]; !exists {
		m.tenantUsage[quota.TenantID] = &TenantUsage{
			TenantID:    quota.TenantID,
			Allocations: make([]*GPUAllocation, 0),
			LastUpdated: time.Now(),
		}
	}

	return nil
}

// GetTenantQuota returns the quota for a tenant
func (m *GPUIsolationManager) GetTenantQuota(tenantID string) (*TenantQuota, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	quota, exists := m.tenantQuotas[tenantID]
	if !exists {
		return nil, fmt.Errorf("quota not found for tenant: %s", tenantID)
	}

	return quota, nil
}

// GetTenantUsage returns current usage for a tenant
func (m *GPUIsolationManager) GetTenantUsage(tenantID string) (*TenantUsage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	usage, exists := m.tenantUsage[tenantID]
	if !exists {
		return nil, fmt.Errorf("usage not found for tenant: %s", tenantID)
	}

	return usage, nil
}

// CheckQuota checks if a tenant can allocate the requested resources
func (m *GPUIsolationManager) CheckQuota(ctx context.Context, req *AllocationRequest) (*QuotaCheckResult, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	quota, exists := m.tenantQuotas[req.TenantID]
	if !exists {
		// Use default quota
		quota = &TenantQuota{
			TenantID:       req.TenantID,
			MaxGPUs:        m.config.DefaultQuotaGPUs,
			MaxGPUMemoryGB: m.config.DefaultQuotaMemory,
			Priority:       500,
		}
	}

	usage := m.tenantUsage[req.TenantID]
	if usage == nil {
		usage = &TenantUsage{TenantID: req.TenantID}
	}

	result := &QuotaCheckResult{
		TenantID: req.TenantID,
		Allowed:  true,
	}

	// Check GPU count
	newGPUTotal := usage.GPUsAllocated + req.GPUCount
	if newGPUTotal > quota.MaxGPUs {
		if quota.BurstEnabled && float64(newGPUTotal) <= float64(quota.MaxGPUs)*quota.BurstLimit {
			result.UsingBurst = true
			result.BurstAmount = newGPUTotal - quota.MaxGPUs
		} else {
			result.Allowed = false
			result.Reason = fmt.Sprintf("GPU quota exceeded: requested %d, current %d, max %d",
				req.GPUCount, usage.GPUsAllocated, quota.MaxGPUs)
		}
	}

	// Check memory
	newMemoryTotal := usage.GPUMemoryUsedGB + req.GPUMemoryGB
	if newMemoryTotal > quota.MaxGPUMemoryGB {
		result.Allowed = false
		result.Reason = fmt.Sprintf("GPU memory quota exceeded: requested %dGB, current %dGB, max %dGB",
			req.GPUMemoryGB, usage.GPUMemoryUsedGB, quota.MaxGPUMemoryGB)
	}

	// Check GPU type restrictions
	if len(quota.AllowedGPUTypes) > 0 && req.GPUType != "" {
		allowed := false
		for _, t := range quota.AllowedGPUTypes {
			if t == req.GPUType {
				allowed = true
				break
			}
		}
		if !allowed {
			result.Allowed = false
			result.Reason = fmt.Sprintf("GPU type '%s' not allowed for tenant", req.GPUType)
		}
	}

	// Check MIG profile restrictions
	if len(quota.AllowedMIGProfiles) > 0 && req.MIGProfile != "" {
		allowed := false
		for _, p := range quota.AllowedMIGProfiles {
			if p == req.MIGProfile {
				allowed = true
				break
			}
		}
		if !allowed {
			result.Allowed = false
			result.Reason = fmt.Sprintf("MIG profile '%s' not allowed for tenant", req.MIGProfile)
		}
	}

	result.CurrentUsage = usage
	result.Quota = quota

	return result, nil
}

// AllocationRequest represents a GPU allocation request
type AllocationRequest struct {
	TenantID     string `json:"tenantId"`
	GPUCount     int    `json:"gpuCount"`
	GPUMemoryGB  int    `json:"gpuMemoryGb"`
	GPUType      string `json:"gpuType"`
	MIGProfile   string `json:"migProfile"`
	IsolationMode string `json:"isolationMode"`
	PodName      string `json:"podName"`
	Namespace    string `json:"namespace"`
	Priority     int    `json:"priority"`
	Preemptible  bool   `json:"preemptible"`
}

// QuotaCheckResult contains the result of a quota check
type QuotaCheckResult struct {
	TenantID     string        `json:"tenantId"`
	Allowed      bool          `json:"allowed"`
	Reason       string        `json:"reason,omitempty"`
	UsingBurst   bool          `json:"usingBurst"`
	BurstAmount  int           `json:"burstAmount"`
	CurrentUsage *TenantUsage  `json:"currentUsage"`
	Quota        *TenantQuota  `json:"quota"`
}

// =============================================================================
// GPU ALLOCATION
// =============================================================================

// AllocateGPU allocates GPU resources for a tenant
func (m *GPUIsolationManager) AllocateGPU(ctx context.Context, req *AllocationRequest) (*GPUAllocation, error) {
	// Check quota first
	quotaResult, err := m.CheckQuota(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("quota check failed: %w", err)
	}
	if !quotaResult.Allowed {
		return nil, fmt.Errorf("quota exceeded: %s", quotaResult.Reason)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Find suitable GPU based on isolation mode
	var allocation *GPUAllocation

	switch req.IsolationMode {
	case "dedicated":
		allocation, err = m.allocateDedicatedGPU(req)
	case "mig":
		allocation, err = m.allocateMIGInstance(req)
	case "time-slice":
		allocation, err = m.allocateTimeSlice(req)
	default:
		// Auto-select based on request
		allocation, err = m.autoAllocate(req)
	}

	if err != nil {
		return nil, err
	}

	// Update tenant usage
	usage := m.tenantUsage[req.TenantID]
	if usage == nil {
		usage = &TenantUsage{
			TenantID:    req.TenantID,
			Allocations: make([]*GPUAllocation, 0),
		}
		m.tenantUsage[req.TenantID] = usage
	}

	usage.GPUsAllocated += 1
	usage.GPUMemoryUsedGB += allocation.MemoryGB
	usage.ActiveJobs++
	usage.Allocations = append(usage.Allocations, allocation)
	usage.LastUpdated = time.Now()

	return allocation, nil
}

// allocateDedicatedGPU allocates an entire GPU exclusively
func (m *GPUIsolationManager) allocateDedicatedGPU(req *AllocationRequest) (*GPUAllocation, error) {
	for nodeName, inventory := range m.nodeGPUs {
		for _, gpu := range inventory.GPUs {
			if gpu.Available && gpu.Health == "healthy" {
				// Check GPU type if specified
				if req.GPUType != "" && !matchesGPUType(gpu.Model, req.GPUType) {
					continue
				}

				// Allocate the GPU
				allocation := &GPUAllocation{
					AllocationID:  generateAllocationID(),
					TenantID:      req.TenantID,
					NodeName:      nodeName,
					GPUIndex:      gpu.Index,
					GPUType:       gpu.Model,
					MemoryGB:      gpu.MemoryGB,
					IsolationMode: "dedicated",
					PodName:       req.PodName,
					Namespace:     req.Namespace,
					StartTime:     time.Now(),
				}

				gpu.Available = false
				gpu.Allocations = append(gpu.Allocations, allocation)
				inventory.AvailableGPUs--

				return allocation, nil
			}
		}
	}

	return nil, fmt.Errorf("no available GPUs for dedicated allocation")
}

// allocateMIGInstance allocates a MIG instance
func (m *GPUIsolationManager) allocateMIGInstance(req *AllocationRequest) (*GPUAllocation, error) {
	if m.migManager == nil {
		return nil, fmt.Errorf("MIG not enabled")
	}

	profile := req.MIGProfile
	if profile == "" {
		profile = m.config.DefaultMIGProfile
	}

	for nodeName, inventory := range m.nodeGPUs {
		if !inventory.MIGEnabled {
			continue
		}

		for _, gpu := range inventory.GPUs {
			if !gpu.MIGCapable || !gpu.MIGMode {
				continue
			}

			// Find available MIG instance with matching profile
			for _, mig := range gpu.MIGInstances {
				if mig.Available && mig.Profile == profile {
					allocation := &GPUAllocation{
						AllocationID:  generateAllocationID(),
						TenantID:      req.TenantID,
						NodeName:      nodeName,
						GPUIndex:      gpu.Index,
						GPUType:       gpu.Model,
						MIGProfile:    profile,
						MIGInstance:   mig.InstanceID,
						MemoryGB:      mig.MemoryGB,
						IsolationMode: "mig",
						PodName:       req.PodName,
						Namespace:     req.Namespace,
						StartTime:     time.Now(),
					}

					mig.Available = false
					mig.AllocationID = allocation.AllocationID
					gpu.Allocations = append(gpu.Allocations, allocation)

					return allocation, nil
				}
			}

			// Auto-partition if enabled and no matching instance
			if m.config.AutoPartitionMIG {
				mig, err := m.migManager.CreateMIGInstance(gpu, profile)
				if err == nil {
					allocation := &GPUAllocation{
						AllocationID:  generateAllocationID(),
						TenantID:      req.TenantID,
						NodeName:      nodeName,
						GPUIndex:      gpu.Index,
						GPUType:       gpu.Model,
						MIGProfile:    profile,
						MIGInstance:   mig.InstanceID,
						MemoryGB:      mig.MemoryGB,
						IsolationMode: "mig",
						PodName:       req.PodName,
						Namespace:     req.Namespace,
						StartTime:     time.Now(),
					}

					mig.Available = false
					mig.AllocationID = allocation.AllocationID
					gpu.MIGInstances = append(gpu.MIGInstances, mig)
					gpu.Allocations = append(gpu.Allocations, allocation)

					return allocation, nil
				}
			}
		}
	}

	return nil, fmt.Errorf("no available MIG instance with profile: %s", profile)
}

// allocateTimeSlice allocates a time-slice on a GPU
func (m *GPUIsolationManager) allocateTimeSlice(req *AllocationRequest) (*GPUAllocation, error) {
	if m.timeSliceScheduler == nil {
		return nil, fmt.Errorf("time-slicing not enabled")
	}

	for nodeName, inventory := range m.nodeGPUs {
		if !inventory.TimeSliceEnabled {
			continue
		}

		for _, gpu := range inventory.GPUs {
			// Check if we can add another time-slice tenant
			currentSlices := len(gpu.Allocations)
			if currentSlices >= m.config.MaxTenantsPerGPU {
				continue
			}

			// Calculate time-slice percentage
			percentage := 1.0 / float64(currentSlices+1)

			allocation := &GPUAllocation{
				AllocationID:  generateAllocationID(),
				TenantID:      req.TenantID,
				NodeName:      nodeName,
				GPUIndex:      gpu.Index,
				GPUType:       gpu.Model,
				MemoryGB:      int(float64(gpu.MemoryGB) * percentage),
				IsolationMode: "time-slice",
				PodName:       req.PodName,
				Namespace:     req.Namespace,
				StartTime:     time.Now(),
				TimeSlice: &TimeSliceConfig{
					Duration:    m.config.TimeSliceDuration,
					Percentage:  percentage,
					Priority:    req.Priority,
					Preemptible: req.Preemptible,
				},
			}

			gpu.Allocations = append(gpu.Allocations, allocation)

			// Rebalance time slices
			m.timeSliceScheduler.Rebalance(gpu)

			return allocation, nil
		}
	}

	return nil, fmt.Errorf("no GPUs available for time-slicing")
}

// autoAllocate automatically selects the best isolation mode
func (m *GPUIsolationManager) autoAllocate(req *AllocationRequest) (*GPUAllocation, error) {
	// Try MIG first for small workloads
	if req.GPUMemoryGB <= 20 && m.config.EnableMIG {
		alloc, err := m.allocateMIGInstance(req)
		if err == nil {
			return alloc, nil
		}
	}

	// Try dedicated GPU
	alloc, err := m.allocateDedicatedGPU(req)
	if err == nil {
		return alloc, nil
	}

	// Fall back to time-slicing
	if m.config.EnableTimeSlice {
		return m.allocateTimeSlice(req)
	}

	return nil, fmt.Errorf("no GPU resources available")
}

// ReleaseGPU releases a GPU allocation
func (m *GPUIsolationManager) ReleaseGPU(ctx context.Context, allocationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Find and remove allocation
	for _, inventory := range m.nodeGPUs {
		for _, gpu := range inventory.GPUs {
			for i, alloc := range gpu.Allocations {
				if alloc.AllocationID == allocationID {
					// Update tenant usage
					if usage, exists := m.tenantUsage[alloc.TenantID]; exists {
						usage.GPUsAllocated--
						usage.GPUMemoryUsedGB -= alloc.MemoryGB
						usage.ActiveJobs--
						// Remove from allocations list
						for j, a := range usage.Allocations {
							if a.AllocationID == allocationID {
								usage.Allocations = append(usage.Allocations[:j], usage.Allocations[j+1:]...)
								break
							}
						}
						usage.LastUpdated = time.Now()
					}

					// Remove from GPU
					gpu.Allocations = append(gpu.Allocations[:i], gpu.Allocations[i+1:]...)

					// Handle MIG instance release
					if alloc.IsolationMode == "mig" {
						for _, mig := range gpu.MIGInstances {
							if mig.AllocationID == allocationID {
								mig.Available = true
								mig.AllocationID = ""
								break
							}
						}
					}

					// Handle dedicated GPU release
					if alloc.IsolationMode == "dedicated" {
						gpu.Available = true
						inventory.AvailableGPUs++
					}

					// Rebalance time slices if needed
					if alloc.IsolationMode == "time-slice" && m.timeSliceScheduler != nil {
						m.timeSliceScheduler.Rebalance(gpu)
					}

					return nil
				}
			}
		}
	}

	return fmt.Errorf("allocation not found: %s", allocationID)
}

// =============================================================================
// NODE INVENTORY MANAGEMENT
// =============================================================================

// RegisterNode registers a node's GPU inventory
func (m *GPUIsolationManager) RegisterNode(inventory *NodeGPUInventory) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	inventory.LastUpdated = time.Now()
	m.nodeGPUs[inventory.NodeName] = inventory

	return nil
}

// UpdateNodeGPUs updates GPU status for a node
func (m *GPUIsolationManager) UpdateNodeGPUs(nodeName string, gpus []*GPUDevice) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	inventory, exists := m.nodeGPUs[nodeName]
	if !exists {
		return fmt.Errorf("node not registered: %s", nodeName)
	}

	inventory.GPUs = gpus
	inventory.TotalGPUs = len(gpus)
	inventory.AvailableGPUs = 0
	inventory.TotalMemoryGB = 0
	inventory.AvailableMemoryGB = 0

	for _, gpu := range gpus {
		inventory.TotalMemoryGB += gpu.MemoryGB
		if gpu.Available {
			inventory.AvailableGPUs++
			inventory.AvailableMemoryGB += gpu.MemoryGB
		}
	}

	inventory.LastUpdated = time.Now()

	return nil
}

// GetNodeInventory returns GPU inventory for a node
func (m *GPUIsolationManager) GetNodeInventory(nodeName string) (*NodeGPUInventory, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	inventory, exists := m.nodeGPUs[nodeName]
	if !exists {
		return nil, fmt.Errorf("node not found: %s", nodeName)
	}

	return inventory, nil
}

// =============================================================================
// PREEMPTION
// =============================================================================

// PreemptionManager handles GPU preemption
type PreemptionManager struct {
	config      *IsolationConfig
	isolationMgr *GPUIsolationManager
}

// FindPreemptionCandidates finds allocations that can be preempted
func (m *GPUIsolationManager) FindPreemptionCandidates(ctx context.Context, req *AllocationRequest) ([]*GPUAllocation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if !m.config.EnablePreemption {
		return nil, fmt.Errorf("preemption not enabled")
	}

	var candidates []*GPUAllocation

	for _, inventory := range m.nodeGPUs {
		for _, gpu := range inventory.GPUs {
			for _, alloc := range gpu.Allocations {
				// Check if allocation is preemptible
				if alloc.TimeSlice != nil && !alloc.TimeSlice.Preemptible {
					continue
				}

				// Check priority (lower priority can be preempted by higher)
				allocPriority := 500 // default
				if alloc.TimeSlice != nil {
					allocPriority = alloc.TimeSlice.Priority
				}

				if req.Priority > allocPriority {
					candidates = append(candidates, alloc)
				}
			}
		}
	}

	// Sort by priority (lowest first) and age (oldest first)
	// In production, use a proper sorting algorithm
	return candidates, nil
}

// Preempt preempts an allocation
func (m *GPUIsolationManager) Preempt(ctx context.Context, allocationID string) error {
	// Send preemption signal
	// Wait for grace period
	// Force release if needed

	// For now, just release
	return m.ReleaseGPU(ctx, allocationID)
}

// =============================================================================
// MIG MANAGER
// =============================================================================

// MIGManager manages MIG partitioning
type MIGManager struct {
	config *IsolationConfig
}

// NewMIGManager creates a new MIG manager
func NewMIGManager(config *IsolationConfig) *MIGManager {
	return &MIGManager{config: config}
}

// MIG profile specifications
var migProfiles = map[string]struct {
	MemoryGB      int
	ComputeSlices int
}{
	"1g.5gb":  {5, 1},
	"2g.10gb": {10, 2},
	"3g.20gb": {20, 3},
	"4g.40gb": {40, 4},
	"7g.80gb": {80, 7},
}

// CreateMIGInstance creates a MIG instance on a GPU
func (m *MIGManager) CreateMIGInstance(gpu *GPUDevice, profile string) (*MIGInstance, error) {
	spec, exists := migProfiles[profile]
	if !exists {
		return nil, fmt.Errorf("unknown MIG profile: %s", profile)
	}

	// Check if GPU has enough free memory
	usedMemory := 0
	for _, mig := range gpu.MIGInstances {
		if !mig.Available {
			usedMemory += mig.MemoryGB
		}
	}

	if usedMemory+spec.MemoryGB > gpu.MemoryGB {
		return nil, fmt.Errorf("not enough GPU memory for MIG profile %s", profile)
	}

	// Create MIG instance (in production, this would call NVIDIA management libraries)
	instance := &MIGInstance{
		InstanceID:    len(gpu.MIGInstances) + 1,
		Profile:       profile,
		MemoryGB:      spec.MemoryGB,
		ComputeSlices: spec.ComputeSlices,
		Available:     true,
	}

	return instance, nil
}

// DestroyMIGInstance destroys a MIG instance
func (m *MIGManager) DestroyMIGInstance(gpu *GPUDevice, instanceID int) error {
	for i, mig := range gpu.MIGInstances {
		if mig.InstanceID == instanceID {
			if !mig.Available {
				return fmt.Errorf("MIG instance %d is still allocated", instanceID)
			}
			gpu.MIGInstances = append(gpu.MIGInstances[:i], gpu.MIGInstances[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("MIG instance not found: %d", instanceID)
}

// =============================================================================
// TIME-SLICE SCHEDULER
// =============================================================================

// TimeSliceScheduler manages GPU time-slicing
type TimeSliceScheduler struct {
	config *IsolationConfig
}

// NewTimeSliceScheduler creates a new time-slice scheduler
func NewTimeSliceScheduler(config *IsolationConfig) *TimeSliceScheduler {
	return &TimeSliceScheduler{config: config}
}

// Rebalance rebalances time slices on a GPU
func (s *TimeSliceScheduler) Rebalance(gpu *GPUDevice) {
	if len(gpu.Allocations) == 0 {
		return
	}

	// Calculate fair share based on priority
	totalPriority := 0
	for _, alloc := range gpu.Allocations {
		if alloc.TimeSlice != nil {
			totalPriority += alloc.TimeSlice.Priority
		} else {
			totalPriority += 500 // default priority
		}
	}

	for _, alloc := range gpu.Allocations {
		if alloc.TimeSlice != nil {
			priority := alloc.TimeSlice.Priority
			if priority == 0 {
				priority = 500
			}
			alloc.TimeSlice.Percentage = float64(priority) / float64(totalPriority)
			alloc.MemoryGB = int(float64(gpu.MemoryGB) * alloc.TimeSlice.Percentage)
		}
	}
}

// =============================================================================
// POD SECURITY CONTEXT
// =============================================================================

// GenerateSecurityContext generates a security context for isolated GPU access
func (m *GPUIsolationManager) GenerateSecurityContext(allocation *GPUAllocation) *corev1.SecurityContext {
	sc := &corev1.SecurityContext{
		Capabilities: &corev1.Capabilities{
			Drop: []corev1.Capability{"ALL"},
		},
		ReadOnlyRootFilesystem: boolPtr(true),
		RunAsNonRoot:           boolPtr(true),
		AllowPrivilegeEscalation: boolPtr(false),
	}

	// Allow specific capabilities for GPU access
	if m.config.RestrictDeviceAccess {
		sc.Capabilities.Add = []corev1.Capability{
			"SYS_RESOURCE", // For GPU memory management
		}
	}

	if m.config.EnableSeccomp {
		sc.SeccompProfile = &corev1.SeccompProfile{
			Type: corev1.SeccompProfileTypeRuntimeDefault,
		}
	}

	return sc
}

// GenerateResourceRequirements generates resource requirements for an allocation
func (m *GPUIsolationManager) GenerateResourceRequirements(allocation *GPUAllocation) corev1.ResourceRequirements {
	resources := corev1.ResourceRequirements{
		Limits:   make(corev1.ResourceList),
		Requests: make(corev1.ResourceList),
	}

	switch allocation.IsolationMode {
	case "dedicated":
		resources.Limits["nvidia.com/gpu"] = resource.MustParse("1")
		resources.Requests["nvidia.com/gpu"] = resource.MustParse("1")
	case "mig":
		resourceName := fmt.Sprintf("nvidia.com/mig-%s", allocation.MIGProfile)
		resources.Limits[corev1.ResourceName(resourceName)] = resource.MustParse("1")
		resources.Requests[corev1.ResourceName(resourceName)] = resource.MustParse("1")
	case "time-slice":
		// Time-slicing still requests full GPU but is managed by time-slice scheduler
		resources.Limits["nvidia.com/gpu"] = resource.MustParse("1")
		resources.Requests["nvidia.com/gpu"] = resource.MustParse("1")
	}

	return resources
}

// =============================================================================
// HELPER FUNCTIONS
// =============================================================================

func generateAllocationID() string {
	return fmt.Sprintf("alloc-%d", time.Now().UnixNano())
}

func matchesGPUType(model, requested string) bool {
	// Simple matching - in production use more sophisticated matching
	return model == requested ||
		(requested == "A100" && (model == "NVIDIA A100-SXM4-80GB" || model == "NVIDIA A100-SXM4-40GB")) ||
		(requested == "H100" && (model == "NVIDIA H100 SXM" || model == "NVIDIA H100 PCIe"))
}

func boolPtr(b bool) *bool {
	return &b
}
