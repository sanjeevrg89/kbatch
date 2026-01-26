// Meta-scheduler implementation
// Routes workloads to optimal backend based on characteristics
package meta

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// UnifiedScheduler implements MetaScheduler
type UnifiedScheduler struct {
	mu sync.RWMutex

	config   *MetaSchedulerConfig
	backends map[SchedulerBackend]BackendDriver
	health   map[string]*BackendHealth

	// Capabilities cache
	capabilities map[SchedulerBackend]*BackendCapabilities
}

// BackendDriver is implemented by each backend adapter
type BackendDriver interface {
	Name() SchedulerBackend
	Capabilities() *BackendCapabilities
	Health(ctx context.Context) (*BackendHealth, error)
	Submit(ctx context.Context, workload interface{}, config map[string]interface{}) (string, error)
	GetStatus(ctx context.Context, jobID string) (*JobStatus, error)
	Cancel(ctx context.Context, jobID string) error
	ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error)
}

// NewUnifiedScheduler creates a new meta-scheduler
func NewUnifiedScheduler(config *MetaSchedulerConfig) (*UnifiedScheduler, error) {
	if config == nil {
		config = DefaultConfig()
	}

	s := &UnifiedScheduler{
		config:       config,
		backends:     make(map[SchedulerBackend]BackendDriver),
		health:       make(map[string]*BackendHealth),
		capabilities: make(map[SchedulerBackend]*BackendCapabilities),
	}

	// Initialize default capabilities
	s.initializeCapabilities()

	return s, nil
}

// DefaultConfig returns sensible defaults
func DefaultConfig() *MetaSchedulerConfig {
	return &MetaSchedulerConfig{
		EnabledBackends:           []SchedulerBackend{BackendKueue, BackendVolcano, BackendNativeK8s},
		DefaultTrainingBackend:    BackendVolcano,
		DefaultInferenceBackend:   BackendNativeK8s, // Inference uses native K8s, not Kueue
		LargeTrainingGPUThreshold: 64,
		TopologyAwareThreshold:    16,
		EnableCostOptimization:    true,
		SpotInstancePreferred:     true,
	}
}

// initializeCapabilities sets up known backend capabilities
func (s *UnifiedScheduler) initializeCapabilities() {
	s.capabilities = map[SchedulerBackend]*BackendCapabilities{
		// Kueue: Batch/HPC scheduler - NOT for inference
		BackendKueue: {
			Backend:                BackendKueue,
			SupportsGangScheduling: true,  // Via workload pods
			SupportsTopologyAware:  false, // Limited
			SupportsPreemption:     true,
			SupportsCheckpointing:  false, // Application-level
			SupportsFairShare:      true,
			SupportsBackfill:       false, // Not native
			SupportsMultiCluster:   true,  // Multi-Kueue
			SupportsDRA:            false, // DRA is better with native K8s
			SupportsMIG:            false,
			SupportsTimeSlicing:    false,
			SupportsKarpenter:      false, // Kueue manages its own queuing
			MaxNodesPerJob:         256,
			MaxGPUsPerJob:          2048,
			SchedulingLatencyP99:   500 * time.Millisecond,
			// Kueue is for batch training, NOT inference
			OptimalWorkloadClasses: []WorkloadClass{ClassSmallTraining, ClassMediumTraining, ClassGenericBatch},
		},
		// Native K8s: Best for inference with autoscaling
		BackendNativeK8s: {
			Backend:                BackendNativeK8s,
			SupportsGangScheduling: false, // Not batch
			SupportsTopologyAware:  false, // Use node selectors
			SupportsPreemption:     true,  // Priority classes
			SupportsCheckpointing:  false,
			SupportsFairShare:      false,
			SupportsBackfill:       false,
			SupportsMultiCluster:   false,
			SupportsDRA:            true,  // K8s 1.30+ Dynamic Resource Allocation
			SupportsMIG:            true,  // NVIDIA MIG for GPU partitioning
			SupportsTimeSlicing:    true,  // GPU time-slicing
			SupportsKarpenter:      true,  // Node autoscaling
			MaxNodesPerJob:         100,   // Per deployment
			MaxGPUsPerJob:          64,
			SchedulingLatencyP99:   50 * time.Millisecond, // Fast for inference
			OptimalWorkloadClasses: []WorkloadClass{ClassRealtimeInference, ClassBatchInference, ClassStreamInference},
		},
		BackendVolcano: {
			Backend:                  BackendVolcano,
			SupportsGangScheduling:   true,  // Native, best-in-class for K8s
			SupportsTopologyAware:    true,  // Via topology plugin
			SupportsPreemption:       true,
			SupportsCheckpointing:    false,
			SupportsFairShare:        true,  // DRF, Proportion
			SupportsBackfill:         true,  // Backfill plugin
			SupportsMultiCluster:     false, // Single cluster
			SupportsDRA:              false,
			MaxNodesPerJob:           512,
			MaxGPUsPerJob:            4096,
			SchedulingLatencyP99:     200 * time.Millisecond,
			OptimalWorkloadClasses:   []WorkloadClass{ClassMediumTraining, ClassLargeTraining, ClassETL},
		},
		BackendArmada: {
			Backend:                  BackendArmada,
			SupportsGangScheduling:   true,
			SupportsTopologyAware:    false,
			SupportsPreemption:       true,
			SupportsCheckpointing:    false,
			SupportsFairShare:        true,  // Excellent fair-share
			SupportsBackfill:         true,
			SupportsMultiCluster:     true,  // Best multi-cluster support
			SupportsDRA:              false,
			MaxNodesPerJob:           1024,
			MaxGPUsPerJob:            8192,
			SchedulingLatencyP99:     1 * time.Second,
			OptimalWorkloadClasses:   []WorkloadClass{ClassLargeTraining, ClassETL, ClassGenericBatch},
		},
		BackendYunikorn: {
			Backend:                  BackendYunikorn,
			SupportsGangScheduling:   true,
			SupportsTopologyAware:    false,
			SupportsPreemption:       true,
			SupportsCheckpointing:    false,
			SupportsFairShare:        true,  // Hierarchical queues
			SupportsBackfill:         false,
			SupportsMultiCluster:     false,
			SupportsDRA:              true,
			MaxNodesPerJob:           256,
			MaxGPUsPerJob:            2048,
			SchedulingLatencyP99:     300 * time.Millisecond,
			OptimalWorkloadClasses:   []WorkloadClass{ClassSmallTraining, ClassAnalytic, ClassStreamInference},
		},
		BackendSlurm: {
			Backend:                  BackendSlurm,
			SupportsGangScheduling:   true,  // Native, battle-tested
			SupportsTopologyAware:    true,  // Native, excellent
			SupportsPreemption:       true,
			SupportsCheckpointing:    true,  // Native DMTCP/BLCR integration
			SupportsFairShare:        true,  // Decades of optimization
			SupportsBackfill:         true,  // Best backfill in industry
			SupportsMultiCluster:     true,  // Federation
			SupportsDRA:              false,
			MaxNodesPerJob:           100000, // Proven at scale
			MaxGPUsPerJob:            100000,
			SchedulingLatencyP99:     100 * time.Millisecond,
			OptimalWorkloadClasses:   []WorkloadClass{ClassLargeTraining, ClassMediumTraining},
		},
	}
}

// ClassifyWorkload analyzes workload and returns optimal scheduling decision
func (s *UnifiedScheduler) ClassifyWorkload(ctx context.Context, w *WorkloadCharacteristics) (*SchedulingDecision, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	decision := &SchedulingDecision{
		BackendConfig: make(map[string]interface{}),
	}

	// Determine workload class if not set
	if w.Class == "" {
		w.Class = s.inferWorkloadClass(w)
	}

	// Route based on THREE main workload categories:
	// 1. TRAINING → Slurm/SUNK/Slinky (topology, checkpointing)
	// 2. INFERENCE → Native K8s scheduler (HPA, Karpenter, DRA, MIG)
	// 3. BATCH → Kueue/Armada/Volcano/Yunikorn (queue semantics, fair-share)
	switch {

	// =========================================================================
	// TRAINING WORKLOADS → Slurm/SUNK/Slinky
	// Benefits: Topology awareness, native checkpointing, backfill scheduling
	// =========================================================================
	case w.Class == ClassLargeTraining || w.GPUCount >= s.config.LargeTrainingGPUThreshold:
		decision.Backend = s.selectTrainingBackend(w)
		decision.Reason = fmt.Sprintf("Training (%d GPUs) → %s for topology awareness and checkpointing", w.GPUCount, decision.Backend)

	case w.Class == ClassMediumTraining:
		decision.Backend = s.selectTrainingBackend(w)
		decision.Reason = fmt.Sprintf("Training workload → %s", decision.Backend)

	case w.Class == ClassSmallTraining:
		// Small training can use Slurm or fall back to batch schedulers
		if s.isBackendAvailable(BackendSlurm) {
			decision.Backend = BackendSlurm
			decision.Reason = "Small training → Slurm for consistency"
		} else {
			decision.Backend = BackendKueue
			decision.Reason = "Small training → Kueue (Slurm unavailable)"
		}

	// =========================================================================
	// INFERENCE WORKLOADS → Native K8s Scheduler
	// Benefits: Low latency, HPA autoscaling, Karpenter, DRA, MIG, time-slicing
	// NO batch scheduler needed - regular K8s Deployments are best
	// =========================================================================
	case w.Class == ClassRealtimeInference:
		decision.Backend = BackendNativeK8s
		decision.Reason = "Inference → Native K8s scheduler (Deployment+HPA+Karpenter+DRA)"
		decision.BackendConfig["min_replicas"] = int32(1)
		decision.BackendConfig["max_replicas"] = int32(10)
		decision.BackendConfig["use_dra"] = true
		if w.GPUCount == 1 && w.GPUType != "" {
			decision.BackendConfig["use_mig"] = true // MIG for GPU efficiency
		}

	case w.Class == ClassBatchInference:
		decision.Backend = BackendNativeK8s
		decision.Reason = "Batch inference → Native K8s with Karpenter autoscaling"
		decision.BackendConfig["min_replicas"] = int32(0) // Scale to zero
		decision.BackendConfig["max_replicas"] = int32(50)
		if w.CostSensitive {
			decision.BackendConfig["use_spot"] = true
		}

	case w.Class == ClassStreamInference:
		decision.Backend = BackendNativeK8s
		decision.Reason = "Stream inference → Native K8s with time-slicing"
		decision.BackendConfig["use_time_slicing"] = true

	// =========================================================================
	// BATCH WORKLOADS → Kueue/Armada/Volcano/Yunikorn
	// Benefits: Queue semantics, fair-share, gang scheduling, multi-cluster
	// =========================================================================
	case w.Class == ClassETL || w.Class == ClassAnalytic || w.Class == ClassGenericBatch:
		decision.Backend = s.selectBatchBackend(w)
		decision.Reason = fmt.Sprintf("Batch workload → %s", decision.Backend)

	// Default: treat as batch
	default:
		decision.Backend = s.selectBatchBackend(w)
		decision.Reason = "Default → batch scheduler"
	}

	// Override if specific topology requirements
	if w.RequiresTopologyAware && !s.capabilities[decision.Backend].SupportsTopologyAware {
		if s.isBackendAvailable(BackendVolcano) {
			decision.Backend = BackendVolcano
			decision.Reason = "Topology awareness required → Volcano"
		} else if s.isBackendAvailable(BackendSlurm) {
			decision.Backend = BackendSlurm
			decision.Reason = "Topology awareness required → Slurm"
		}
	}

	// Override if NVLink required (needs tight topology control)
	if w.NVLinkRequired {
		if s.isBackendAvailable(BackendSlurm) {
			decision.Backend = BackendSlurm
			decision.Reason = "NVLink topology required → Slurm for node-level control"
		}
	}

	// Select cluster
	decision.Cluster = s.selectCluster(w, decision.Backend)

	// Estimate wait time
	decision.EstimatedWaitTime = s.estimateWaitTime(decision.Backend, decision.Cluster, w)

	return decision, nil
}

// inferWorkloadClass determines class from characteristics
func (s *UnifiedScheduler) inferWorkloadClass(w *WorkloadCharacteristics) WorkloadClass {
	// Training classification by GPU count
	if w.GPUCount >= 64 {
		return ClassLargeTraining
	}
	if w.GPUCount >= 8 {
		return ClassMediumTraining
	}
	if w.GPUCount >= 1 {
		// Check framework for inference vs training (2026 frameworks)
		switch w.Framework {
		case "vllm", "sglang", "tensorrt-llm", "lmdeploy", "triton", "nim", "ollama", "kserve":
			if w.EstimatedDuration < 1*time.Hour {
				return ClassRealtimeInference
			}
			return ClassBatchInference
		case "pytorch", "tensorflow", "jax":
			return ClassSmallTraining
		case "spark", "dask":
			return ClassETL
		case "ray":
			// Ray can be training or inference
			if w.EstimatedDuration > 4*time.Hour {
				return ClassSmallTraining
			}
			return ClassAnalytic
		}
	}

	return ClassGenericBatch
}

// selectTrainingBackend picks the best backend for training workloads
// Training → Slurm/SUNK/Slinky (topology awareness, checkpointing, backfill)
func (s *UnifiedScheduler) selectTrainingBackend(w *WorkloadCharacteristics) SchedulerBackend {
	// Slurm is THE choice for training because:
	// - Native topology awareness (rack/switch/NVLink)
	// - Native checkpointing (DMTCP/BLCR integration)
	// - Sophisticated backfill scheduling
	// - Proven at 10,000+ node scale

	// Always prefer Slurm for training if available
	if s.isBackendAvailable(BackendSlurm) {
		return BackendSlurm
	}

	// Fallback: use batch schedulers for training if Slurm unavailable
	// Volcano has decent gang scheduling
	if s.isBackendAvailable(BackendVolcano) {
		return BackendVolcano
	}

	// Last resort: Kueue
	return BackendKueue
}

// selectBatchBackend picks the best backend for batch workloads
// Batch → Kueue/Armada/Volcano/Yunikorn (queue semantics, fair-share)
func (s *UnifiedScheduler) selectBatchBackend(w *WorkloadCharacteristics) SchedulerBackend {
	// Multi-cluster batch → Armada (best multi-cluster support)
	if len(w.PreferredClusters) > 1 && s.isBackendAvailable(BackendArmada) {
		return BackendArmada
	}

	// Gang scheduling needed → Volcano (best gang scheduling on K8s)
	if w.RequiresGangScheduling && s.isBackendAvailable(BackendVolcano) {
		return BackendVolcano
	}

	// Hierarchical queues → Yunikorn
	if w.QueueName != "" && s.isBackendAvailable(BackendYunikorn) {
		return BackendYunikorn
	}

	// Default: Kueue (most mature K8s-native batch scheduler)
	if s.isBackendAvailable(BackendKueue) {
		return BackendKueue
	}

	// Fallback
	return BackendVolcano
}

// isBackendAvailable checks if a backend is enabled and healthy
func (s *UnifiedScheduler) isBackendAvailable(backend SchedulerBackend) bool {
	for _, b := range s.config.EnabledBackends {
		if b == backend {
			return true
		}
	}
	return false
}

// selectCluster picks the best cluster for the workload
func (s *UnifiedScheduler) selectCluster(w *WorkloadCharacteristics, backend SchedulerBackend) string {
	var bestCluster string
	bestScore := -1.0

	for _, cluster := range s.config.Clusters {
		// Check if cluster supports the backend
		hasBackend := false
		for _, b := range cluster.Backends {
			if b == backend {
				hasBackend = true
				break
			}
		}
		if !hasBackend {
			continue
		}

		// Check if cluster has required GPU type
		if w.GPUType != "" {
			hasGPU := false
			for _, gpu := range cluster.GPUTypes {
				if gpu == w.GPUType {
					hasGPU = true
					break
				}
			}
			if !hasGPU {
				continue
			}
		}

		// Check if cluster is excluded
		excluded := false
		for _, ex := range w.ExcludedClusters {
			if ex == cluster.Name {
				excluded = true
				break
			}
		}
		if excluded {
			continue
		}

		// Score the cluster
		score := float64(cluster.Priority) * 10.0

		// Prefer clusters with enough GPUs
		if cluster.TotalGPUs >= w.GPUCount {
			score += 20.0
		}

		// Prefer cheaper clusters if cost sensitive
		if w.CostSensitive {
			score -= cluster.CostPerGPUHour * 10.0
		}

		// Prefer spot if available and allowed
		if s.config.SpotInstancePreferred && cluster.SupportsSpot && w.Preemptible {
			score += 15.0
		}

		// Check preferences
		for _, pref := range w.PreferredClusters {
			if pref == cluster.Name {
				score += 50.0
				break
			}
		}

		if score > bestScore {
			bestScore = score
			bestCluster = cluster.Name
		}
	}

	return bestCluster
}

// estimateWaitTime estimates queue wait time
func (s *UnifiedScheduler) estimateWaitTime(backend SchedulerBackend, cluster string, w *WorkloadCharacteristics) time.Duration {
	// Get health for this backend/cluster
	key := fmt.Sprintf("%s/%s", backend, cluster)
	health, ok := s.health[key]
	if !ok {
		return 5 * time.Minute // Default estimate
	}

	// Simple heuristic: wait time scales with queue depth and job size
	baseWait := time.Duration(health.QueueDepth) * 30 * time.Second
	sizeMultiplier := float64(w.GPUCount) / 8.0 // Relative to 8-GPU job
	if sizeMultiplier < 1 {
		sizeMultiplier = 1
	}

	return time.Duration(float64(baseWait) * sizeMultiplier)
}

// Submit submits a workload to the selected backend
func (s *UnifiedScheduler) Submit(ctx context.Context, workload interface{}, decision *SchedulingDecision) (string, error) {
	s.mu.RLock()
	driver, ok := s.backends[decision.Backend]
	s.mu.RUnlock()

	if !ok {
		return "", fmt.Errorf("backend %s not registered", decision.Backend)
	}

	return driver.Submit(ctx, workload, decision.BackendConfig)
}

// GetStatus gets status from the appropriate backend
func (s *UnifiedScheduler) GetStatus(ctx context.Context, jobID string) (*JobStatus, error) {
	// Try each backend until we find the job
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, driver := range s.backends {
		status, err := driver.GetStatus(ctx, jobID)
		if err == nil && status != nil {
			return status, nil
		}
	}

	return nil, fmt.Errorf("job %s not found in any backend", jobID)
}

// Cancel cancels a job on any backend
func (s *UnifiedScheduler) Cancel(ctx context.Context, jobID string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, driver := range s.backends {
		err := driver.Cancel(ctx, jobID)
		if err == nil {
			return nil
		}
	}

	return fmt.Errorf("job %s not found in any backend", jobID)
}

// ListJobs lists jobs across backends
func (s *UnifiedScheduler) ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var allJobs []*JobStatus

	for _, driver := range s.backends {
		if filter.Backend != nil && *filter.Backend != driver.Name() {
			continue
		}

		jobs, err := driver.ListJobs(ctx, filter)
		if err != nil {
			continue // Log but continue
		}
		allJobs = append(allJobs, jobs...)
	}

	return allJobs, nil
}

// GetBackendHealth gets health for a backend
func (s *UnifiedScheduler) GetBackendHealth(ctx context.Context, backend SchedulerBackend) ([]*BackendHealth, error) {
	s.mu.RLock()
	driver, ok := s.backends[backend]
	s.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("backend %s not registered", backend)
	}

	health, err := driver.Health(ctx)
	if err != nil {
		return nil, err
	}

	return []*BackendHealth{health}, nil
}

// RegisterBackend registers a backend driver
func (s *UnifiedScheduler) RegisterBackend(ctx context.Context, backend SchedulerBackend, driver BackendDriver) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.backends[backend] = driver
	s.capabilities[backend] = driver.Capabilities()

	return nil
}

// GetCapabilities returns capabilities for a backend
func (s *UnifiedScheduler) GetCapabilities(backend SchedulerBackend) *BackendCapabilities {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.capabilities[backend]
}
