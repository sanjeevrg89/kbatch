// Package gpu provides GPU sharing capabilities including MIG and DRA.
// Enables 3-4x better GPU utilization by splitting GPUs for inference workloads.
package gpu

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// SharingMode represents the GPU sharing mode
type SharingMode string

const (
	// SharingNone - exclusive GPU access (training default)
	SharingNone SharingMode = "none"

	// SharingMIG - Multi-Instance GPU (A100/H100 hardware partitioning)
	SharingMIG SharingMode = "mig"

	// SharingTimeSlice - Time-slicing (software sharing)
	SharingTimeSlice SharingMode = "time-slice"

	// SharingMPS - Multi-Process Service (CUDA MPS)
	SharingMPS SharingMode = "mps"

	// SharingDRA - Dynamic Resource Allocation (K8s 1.30+)
	SharingDRA SharingMode = "dra"
)

// MIGProfile represents a MIG partition profile
type MIGProfile string

const (
	// A100 MIG Profiles (40GB)
	MIG1g5gb  MIGProfile = "1g.5gb"  // 1/7 GPU, 5GB
	MIG1g10gb MIGProfile = "1g.10gb" // 1/7 GPU, 10GB
	MIG2g10gb MIGProfile = "2g.10gb" // 2/7 GPU, 10GB
	MIG3g20gb MIGProfile = "3g.20gb" // 3/7 GPU, 20GB
	MIG4g20gb MIGProfile = "4g.20gb" // 4/7 GPU, 20GB
	MIG7g40gb MIGProfile = "7g.40gb" // Full GPU, 40GB

	// A100 MIG Profiles (80GB)
	MIG1g10gb80 MIGProfile = "1g.10gb" // 1/7 GPU, 10GB
	MIG1g20gb80 MIGProfile = "1g.20gb" // 1/7 GPU, 20GB
	MIG2g20gb80 MIGProfile = "2g.20gb" // 2/7 GPU, 20GB
	MIG3g40gb80 MIGProfile = "3g.40gb" // 3/7 GPU, 40GB
	MIG4g40gb80 MIGProfile = "4g.40gb" // 4/7 GPU, 40GB
	MIG7g80gb   MIGProfile = "7g.80gb" // Full GPU, 80GB

	// H100 MIG Profiles (80GB)
	MIG1g10gbH100 MIGProfile = "1g.10gb"
	MIG1g20gbH100 MIGProfile = "1g.20gb"
	MIG2g20gbH100 MIGProfile = "2g.20gb"
	MIG3g40gbH100 MIGProfile = "3g.40gb"
	MIG7g80gbH100 MIGProfile = "7g.80gb"
)

// MIGInstance represents a MIG instance
type MIGInstance struct {
	ID            string     `json:"id"`
	ParentGPU     string     `json:"parent_gpu"`      // Parent GPU UUID
	Profile       MIGProfile `json:"profile"`
	ComputeUnits  int        `json:"compute_units"`   // GPU compute slices (1-7)
	MemoryGB      int        `json:"memory_gb"`
	Available     bool       `json:"available"`
	JobID         string     `json:"job_id,omitempty"`
	NodeName      string     `json:"node_name"`
	DeviceIndex   int        `json:"device_index"`    // CUDA device index
	GIIndex       int        `json:"gi_index"`        // GPU Instance index
	CIIndex       int        `json:"ci_index"`        // Compute Instance index
	CreatedAt     time.Time  `json:"created_at"`
}

// GPUSharingConfig configures GPU sharing for a workload
type GPUSharingConfig struct {
	Mode           SharingMode `json:"mode"`
	MIGProfile     MIGProfile  `json:"mig_profile,omitempty"`
	TimeSliceMS    int         `json:"time_slice_ms,omitempty"`    // For time-slicing
	MaxProcesses   int         `json:"max_processes,omitempty"`    // For MPS
	MemoryLimitMB  int         `json:"memory_limit_mb,omitempty"`  // Per-process memory limit
	Priority       int         `json:"priority,omitempty"`         // Sharing priority
}

// DRAResourceClaim represents a DRA resource claim for GPUs
type DRAResourceClaim struct {
	Name           string            `json:"name"`
	Namespace      string            `json:"namespace"`
	ResourceClass  string            `json:"resource_class"`
	GPUCount       int               `json:"gpu_count"`
	GPUType        string            `json:"gpu_type,omitempty"`
	SharingMode    SharingMode       `json:"sharing_mode"`
	MIGProfile     MIGProfile        `json:"mig_profile,omitempty"`
	Constraints    map[string]string `json:"constraints,omitempty"`
	Status         string            `json:"status"`
	AllocatedGPUs  []string          `json:"allocated_gpus,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
}

// GPUSharingManager manages GPU sharing across the cluster
type GPUSharingManager struct {
	mu sync.RWMutex

	// MIG instances by node
	migInstances map[string][]*MIGInstance // nodeName -> instances

	// DRA claims
	draClaims map[string]*DRAResourceClaim // claimName -> claim

	// Time-slice allocations
	timeSliceAllocs map[string]*TimeSliceAllocation

	// MPS contexts
	mpsContexts map[string]*MPSContext

	// Configuration
	config *SharingManagerConfig
}

// SharingManagerConfig configures the sharing manager
type SharingManagerConfig struct {
	EnableMIG          bool          `json:"enable_mig"`
	EnableDRA          bool          `json:"enable_dra"`
	EnableTimeSlice    bool          `json:"enable_time_slice"`
	EnableMPS          bool          `json:"enable_mps"`
	DefaultTimeSliceMS int           `json:"default_time_slice_ms"`
	MIGReconfigTimeout time.Duration `json:"mig_reconfig_timeout"`
}

// TimeSliceAllocation represents a time-slice GPU allocation
type TimeSliceAllocation struct {
	GPUUUID      string    `json:"gpu_uuid"`
	NodeName     string    `json:"node_name"`
	Jobs         []string  `json:"jobs"`
	MaxJobs      int       `json:"max_jobs"`
	TimeSliceMS  int       `json:"time_slice_ms"`
	Utilization  float64   `json:"utilization"`
	CreatedAt    time.Time `json:"created_at"`
}

// MPSContext represents an MPS server context
type MPSContext struct {
	GPUUUID        string    `json:"gpu_uuid"`
	NodeName       string    `json:"node_name"`
	ServerPID      int       `json:"server_pid"`
	ActiveClients  int       `json:"active_clients"`
	MaxClients     int       `json:"max_clients"`
	MemoryLimitMB  int       `json:"memory_limit_mb"`
	ThreadPercent  int       `json:"thread_percent"`  // Default 100
	CreatedAt      time.Time `json:"created_at"`
}

// NewGPUSharingManager creates a new GPU sharing manager
func NewGPUSharingManager(config *SharingManagerConfig) *GPUSharingManager {
	if config == nil {
		config = &SharingManagerConfig{
			EnableMIG:          true,
			EnableDRA:          true,
			EnableTimeSlice:    true,
			EnableMPS:          true,
			DefaultTimeSliceMS: 100,
			MIGReconfigTimeout: 5 * time.Minute,
		}
	}

	return &GPUSharingManager{
		migInstances:    make(map[string][]*MIGInstance),
		draClaims:       make(map[string]*DRAResourceClaim),
		timeSliceAllocs: make(map[string]*TimeSliceAllocation),
		mpsContexts:     make(map[string]*MPSContext),
		config:          config,
	}
}

// RecommendSharingMode recommends the best sharing mode for a workload
func (m *GPUSharingManager) RecommendSharingMode(ctx context.Context, workload *WorkloadRequirements) *SharingRecommendation {
	rec := &SharingRecommendation{
		WorkloadType: workload.Type,
	}

	switch workload.Type {
	case "training":
		// Training typically needs exclusive access
		if workload.GPUCount >= 8 || workload.RequiresNVLink {
			rec.Mode = SharingNone
			rec.Reason = "Large-scale training requires exclusive GPU access for optimal NCCL performance"
		} else if workload.GPUMemoryGB <= 10 && !workload.RequiresNVLink {
			rec.Mode = SharingMIG
			rec.MIGProfile = MIG1g10gb
			rec.Reason = "Small training job can use MIG partition"
		} else {
			rec.Mode = SharingNone
			rec.Reason = "Training workloads benefit from exclusive GPU access"
		}

	case "inference":
		// Inference is ideal for sharing
		if workload.GPUMemoryGB <= 5 {
			rec.Mode = SharingMIG
			rec.MIGProfile = MIG1g5gb
			rec.Reason = "Small model fits in 1g.5gb MIG partition (7 instances per GPU)"
			rec.UtilizationGain = 7.0
		} else if workload.GPUMemoryGB <= 10 {
			rec.Mode = SharingMIG
			rec.MIGProfile = MIG1g10gb
			rec.Reason = "Model fits in 1g.10gb MIG partition"
			rec.UtilizationGain = 7.0
		} else if workload.GPUMemoryGB <= 20 {
			rec.Mode = SharingMIG
			rec.MIGProfile = MIG2g20gb80
			rec.Reason = "Model fits in 2g.20gb MIG partition"
			rec.UtilizationGain = 3.0
		} else if workload.LatencySensitive {
			rec.Mode = SharingMPS
			rec.Reason = "MPS provides lowest latency for inference"
			rec.UtilizationGain = 2.0
		} else {
			rec.Mode = SharingTimeSlice
			rec.TimeSliceMS = 50
			rec.Reason = "Time-slicing for large inference workloads"
			rec.UtilizationGain = 1.5
		}

	case "batch-inference":
		// Batch inference can use time-slicing
		rec.Mode = SharingTimeSlice
		rec.TimeSliceMS = 100
		rec.Reason = "Batch inference tolerates time-slicing latency"
		rec.UtilizationGain = 2.0

	case "notebook":
		// Interactive notebooks benefit from MIG
		rec.Mode = SharingMIG
		if workload.GPUMemoryGB <= 10 {
			rec.MIGProfile = MIG1g10gb
		} else {
			rec.MIGProfile = MIG2g20gb80
		}
		rec.Reason = "Notebooks typically have bursty GPU usage"
		rec.UtilizationGain = 3.0

	default:
		rec.Mode = SharingNone
		rec.Reason = "Unknown workload type defaults to exclusive access"
	}

	// Calculate cost savings
	if rec.UtilizationGain > 1.0 {
		rec.CostSavingsPercent = (1.0 - 1.0/rec.UtilizationGain) * 100
	}

	return rec
}

// WorkloadRequirements describes workload GPU requirements
type WorkloadRequirements struct {
	Type             string  `json:"type"` // training, inference, batch-inference, notebook
	GPUCount         int     `json:"gpu_count"`
	GPUMemoryGB      int     `json:"gpu_memory_gb"`
	RequiresNVLink   bool    `json:"requires_nvlink"`
	LatencySensitive bool    `json:"latency_sensitive"`
	BatchSize        int     `json:"batch_size"`
}

// SharingRecommendation contains a GPU sharing recommendation
type SharingRecommendation struct {
	WorkloadType       string      `json:"workload_type"`
	Mode               SharingMode `json:"mode"`
	MIGProfile         MIGProfile  `json:"mig_profile,omitempty"`
	TimeSliceMS        int         `json:"time_slice_ms,omitempty"`
	Reason             string      `json:"reason"`
	UtilizationGain    float64     `json:"utilization_gain"`
	CostSavingsPercent float64     `json:"cost_savings_percent"`
}

// CreateMIGInstances creates MIG instances on a GPU
func (m *GPUSharingManager) CreateMIGInstances(ctx context.Context, nodeName, gpuUUID string, profile MIGProfile, count int) ([]*MIGInstance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.config.EnableMIG {
		return nil, fmt.Errorf("MIG is not enabled")
	}

	instances := make([]*MIGInstance, count)
	profileInfo := getMIGProfileInfo(profile)

	for i := 0; i < count; i++ {
		instance := &MIGInstance{
			ID:           fmt.Sprintf("mig-%s-%d", gpuUUID[:8], i),
			ParentGPU:    gpuUUID,
			Profile:      profile,
			ComputeUnits: profileInfo.ComputeUnits,
			MemoryGB:     profileInfo.MemoryGB,
			Available:    true,
			NodeName:     nodeName,
			DeviceIndex:  i,
			GIIndex:      i,
			CIIndex:      0,
			CreatedAt:    time.Now(),
		}
		instances[i] = instance
	}

	m.migInstances[nodeName] = append(m.migInstances[nodeName], instances...)

	return instances, nil
}

// AllocateMIGInstance allocates a MIG instance to a job
func (m *GPUSharingManager) AllocateMIGInstance(ctx context.Context, nodeName string, profile MIGProfile, jobID string) (*MIGInstance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	instances := m.migInstances[nodeName]
	for _, inst := range instances {
		if inst.Profile == profile && inst.Available {
			inst.Available = false
			inst.JobID = jobID
			return inst, nil
		}
	}

	return nil, fmt.Errorf("no available MIG instance with profile %s on node %s", profile, nodeName)
}

// ReleaseMIGInstance releases a MIG instance
func (m *GPUSharingManager) ReleaseMIGInstance(ctx context.Context, instanceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, instances := range m.migInstances {
		for _, inst := range instances {
			if inst.ID == instanceID {
				inst.Available = true
				inst.JobID = ""
				return nil
			}
		}
	}

	return fmt.Errorf("MIG instance not found: %s", instanceID)
}

// CreateDRAResourceClaim creates a DRA resource claim
func (m *GPUSharingManager) CreateDRAResourceClaim(ctx context.Context, claim *DRAResourceClaim) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.config.EnableDRA {
		return fmt.Errorf("DRA is not enabled")
	}

	claim.Status = "pending"
	claim.CreatedAt = time.Now()
	m.draClaims[claim.Name] = claim

	return nil
}

// GetDRAResourceClaim retrieves a DRA claim
func (m *GPUSharingManager) GetDRAResourceClaim(name string) (*DRAResourceClaim, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	claim, exists := m.draClaims[name]
	if !exists {
		return nil, fmt.Errorf("DRA claim not found: %s", name)
	}

	return claim, nil
}

// AllocateTimeSlice allocates a time-slice on a GPU
func (m *GPUSharingManager) AllocateTimeSlice(ctx context.Context, nodeName, gpuUUID, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.config.EnableTimeSlice {
		return fmt.Errorf("time-slicing is not enabled")
	}

	key := fmt.Sprintf("%s/%s", nodeName, gpuUUID)
	alloc, exists := m.timeSliceAllocs[key]

	if !exists {
		alloc = &TimeSliceAllocation{
			GPUUUID:     gpuUUID,
			NodeName:    nodeName,
			Jobs:        make([]string, 0),
			MaxJobs:     4, // Default max 4 jobs per GPU
			TimeSliceMS: m.config.DefaultTimeSliceMS,
			CreatedAt:   time.Now(),
		}
		m.timeSliceAllocs[key] = alloc
	}

	if len(alloc.Jobs) >= alloc.MaxJobs {
		return fmt.Errorf("GPU %s has reached max time-slice jobs (%d)", gpuUUID, alloc.MaxJobs)
	}

	alloc.Jobs = append(alloc.Jobs, jobID)
	alloc.Utilization = float64(len(alloc.Jobs)) / float64(alloc.MaxJobs)

	return nil
}

// ReleaseTimeSlice releases a time-slice allocation
func (m *GPUSharingManager) ReleaseTimeSlice(ctx context.Context, nodeName, gpuUUID, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := fmt.Sprintf("%s/%s", nodeName, gpuUUID)
	alloc, exists := m.timeSliceAllocs[key]

	if !exists {
		return fmt.Errorf("no time-slice allocation for GPU %s", gpuUUID)
	}

	// Remove job from allocation
	newJobs := make([]string, 0)
	for _, j := range alloc.Jobs {
		if j != jobID {
			newJobs = append(newJobs, j)
		}
	}
	alloc.Jobs = newJobs
	alloc.Utilization = float64(len(alloc.Jobs)) / float64(alloc.MaxJobs)

	return nil
}

// StartMPSServer starts an MPS server on a GPU
func (m *GPUSharingManager) StartMPSServer(ctx context.Context, nodeName, gpuUUID string, maxClients int) (*MPSContext, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.config.EnableMPS {
		return nil, fmt.Errorf("MPS is not enabled")
	}

	key := fmt.Sprintf("%s/%s", nodeName, gpuUUID)
	if _, exists := m.mpsContexts[key]; exists {
		return nil, fmt.Errorf("MPS server already running on GPU %s", gpuUUID)
	}

	mpsCtx := &MPSContext{
		GPUUUID:       gpuUUID,
		NodeName:      nodeName,
		ServerPID:     0, // Would be set by actual MPS server
		ActiveClients: 0,
		MaxClients:    maxClients,
		ThreadPercent: 100,
		CreatedAt:     time.Now(),
	}

	m.mpsContexts[key] = mpsCtx

	return mpsCtx, nil
}

// GetMPSContext retrieves MPS context for a GPU
func (m *GPUSharingManager) GetMPSContext(nodeName, gpuUUID string) (*MPSContext, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	key := fmt.Sprintf("%s/%s", nodeName, gpuUUID)
	ctx, exists := m.mpsContexts[key]
	if !exists {
		return nil, fmt.Errorf("no MPS server on GPU %s", gpuUUID)
	}

	return ctx, nil
}

// GetClusterGPUUtilization returns GPU utilization stats
func (m *GPUSharingManager) GetClusterGPUUtilization(ctx context.Context) *GPUUtilizationStats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats := &GPUUtilizationStats{
		MIGInstances:       0,
		MIGInstancesInUse:  0,
		TimeSlicedGPUs:     len(m.timeSliceAllocs),
		MPSEnabledGPUs:     len(m.mpsContexts),
		DRAClaims:          len(m.draClaims),
	}

	for _, instances := range m.migInstances {
		for _, inst := range instances {
			stats.MIGInstances++
			if !inst.Available {
				stats.MIGInstancesInUse++
			}
		}
	}

	if stats.MIGInstances > 0 {
		stats.MIGUtilization = float64(stats.MIGInstancesInUse) / float64(stats.MIGInstances)
	}

	return stats
}

// GPUUtilizationStats contains GPU utilization statistics
type GPUUtilizationStats struct {
	MIGInstances      int     `json:"mig_instances"`
	MIGInstancesInUse int     `json:"mig_instances_in_use"`
	MIGUtilization    float64 `json:"mig_utilization"`
	TimeSlicedGPUs    int     `json:"time_sliced_gpus"`
	MPSEnabledGPUs    int     `json:"mps_enabled_gpus"`
	DRAClaims         int     `json:"dra_claims"`
}

// MIGProfileInfo contains MIG profile information
type MIGProfileInfo struct {
	Profile      MIGProfile
	ComputeUnits int
	MemoryGB     int
	MaxInstances int // Max instances per GPU
}

func getMIGProfileInfo(profile MIGProfile) MIGProfileInfo {
	profiles := map[MIGProfile]MIGProfileInfo{
		MIG1g5gb:   {Profile: MIG1g5gb, ComputeUnits: 1, MemoryGB: 5, MaxInstances: 7},
		MIG1g10gb:  {Profile: MIG1g10gb, ComputeUnits: 1, MemoryGB: 10, MaxInstances: 7},
		MIG2g10gb:  {Profile: MIG2g10gb, ComputeUnits: 2, MemoryGB: 10, MaxInstances: 3},
		MIG3g20gb:  {Profile: MIG3g20gb, ComputeUnits: 3, MemoryGB: 20, MaxInstances: 2},
		MIG4g20gb:  {Profile: MIG4g20gb, ComputeUnits: 4, MemoryGB: 20, MaxInstances: 1},
		MIG7g40gb:  {Profile: MIG7g40gb, ComputeUnits: 7, MemoryGB: 40, MaxInstances: 1},
		MIG2g20gb80: {Profile: MIG2g20gb80, ComputeUnits: 2, MemoryGB: 20, MaxInstances: 3},
		MIG3g40gb80: {Profile: MIG3g40gb80, ComputeUnits: 3, MemoryGB: 40, MaxInstances: 2},
		MIG7g80gb:   {Profile: MIG7g80gb, ComputeUnits: 7, MemoryGB: 80, MaxInstances: 1},
	}

	if info, ok := profiles[profile]; ok {
		return info
	}

	return MIGProfileInfo{Profile: profile, ComputeUnits: 7, MemoryGB: 80, MaxInstances: 1}
}

// GenerateDRAResourceClass generates a DRA ResourceClass for GPU sharing
func GenerateDRAResourceClass(name string, sharingMode SharingMode, migProfile MIGProfile) map[string]interface{} {
	resourceClass := map[string]interface{}{
		"apiVersion": "resource.k8s.io/v1alpha2",
		"kind":       "ResourceClass",
		"metadata": map[string]interface{}{
			"name": name,
		},
		"driverName": "gpu.quantum.dev",
		"parametersRef": map[string]interface{}{
			"apiGroup": "gpu.quantum.dev",
			"kind":     "GPUSharingParameters",
			"name":     fmt.Sprintf("%s-params", name),
		},
	}

	return resourceClass
}

// GenerateGPUSharingParameters generates DRA parameters for GPU sharing
func GenerateGPUSharingParameters(name string, sharingMode SharingMode, migProfile MIGProfile) map[string]interface{} {
	params := map[string]interface{}{
		"apiVersion": "gpu.quantum.dev/v1alpha1",
		"kind":       "GPUSharingParameters",
		"metadata": map[string]interface{}{
			"name": name,
		},
		"spec": map[string]interface{}{
			"sharingMode": string(sharingMode),
		},
	}

	if sharingMode == SharingMIG && migProfile != "" {
		params["spec"].(map[string]interface{})["migProfile"] = string(migProfile)
	}

	return params
}
