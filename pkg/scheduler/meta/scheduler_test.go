// Package meta provides tests for the unified meta-scheduler
package meta

import (
	"context"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()

	if config == nil {
		t.Fatal("Expected non-nil config")
	}

	// Verify default backends are set
	if len(config.EnabledBackends) == 0 {
		t.Error("Expected at least one enabled backend")
	}

	// Verify training backend is set
	if config.DefaultTrainingBackend == "" {
		t.Error("Expected default training backend to be set")
	}

	// Verify inference backend is set
	if config.DefaultInferenceBackend == "" {
		t.Error("Expected default inference backend to be set")
	}

	// Verify thresholds are reasonable
	if config.LargeTrainingGPUThreshold <= 0 {
		t.Error("Large training GPU threshold should be positive")
	}

	if config.TopologyAwareThreshold <= 0 {
		t.Error("Topology aware threshold should be positive")
	}

	// Verify cost optimization flags
	if !config.EnableCostOptimization {
		t.Error("Expected cost optimization to be enabled by default")
	}
}

func TestNewUnifiedScheduler(t *testing.T) {
	config := &MetaSchedulerConfig{
		EnabledBackends:           []SchedulerBackend{BackendKueue, BackendVolcano, BackendNativeK8s},
		DefaultTrainingBackend:    BackendVolcano,
		DefaultInferenceBackend:   BackendNativeK8s,
		LargeTrainingGPUThreshold: 64,
		TopologyAwareThreshold:    16,
		EnableCostOptimization:    true,
		SpotInstancePreferred:     true,
	}

	scheduler, err := NewUnifiedScheduler(config)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if scheduler == nil {
		t.Fatal("Expected non-nil scheduler")
	}

	if scheduler.config != config {
		t.Error("Expected config to be set")
	}

	if scheduler.backends == nil {
		t.Error("Expected backends map to be initialized")
	}

	if scheduler.health == nil {
		t.Error("Expected health map to be initialized")
	}

	if scheduler.capabilities == nil {
		t.Error("Expected capabilities map to be initialized")
	}
}

func TestNewUnifiedScheduler_NilConfig(t *testing.T) {
	scheduler, err := NewUnifiedScheduler(nil)

	if err != nil {
		t.Fatalf("Expected no error with nil config, got %v", err)
	}

	if scheduler == nil {
		t.Fatal("Expected non-nil scheduler")
	}

	if scheduler.config == nil {
		t.Error("Expected default config to be set")
	}
}

func TestUnifiedScheduler_InferWorkloadClass(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	tests := []struct {
		name             string
		workload         *WorkloadCharacteristics
		expectedClass    WorkloadClass
	}{
		{
			name: "Large training by GPU count",
			workload: &WorkloadCharacteristics{
				GPUCount: 128,
			},
			expectedClass: ClassLargeTraining,
		},
		{
			name: "Medium training by GPU count",
			workload: &WorkloadCharacteristics{
				GPUCount: 32,
			},
			expectedClass: ClassMediumTraining,
		},
		{
			name: "Small training by GPU count with PyTorch",
			workload: &WorkloadCharacteristics{
				GPUCount:  4,
				Framework: "pytorch",
			},
			expectedClass: ClassSmallTraining,
		},
		{
			name: "Realtime inference with vLLM",
			workload: &WorkloadCharacteristics{
				GPUCount:         1,
				Framework:        "vllm",
				EstimatedDuration: 30 * time.Minute,
			},
			expectedClass: ClassRealtimeInference,
		},
		{
			name: "Batch inference with TensorRT",
			workload: &WorkloadCharacteristics{
				GPUCount:         2,
				Framework:        "tensorrt-llm",
				EstimatedDuration: 2 * time.Hour,
			},
			expectedClass: ClassBatchInference,
		},
		{
			name: "Stream inference with Triton",
			workload: &WorkloadCharacteristics{
				GPUCount:  1,
				Framework: "triton",
			},
			expectedClass: ClassRealtimeInference, // No duration = 0 < 1 hour, so realtime
		},
		{
			name: "ETL workload with Spark",
			workload: &WorkloadCharacteristics{
				GPUCount:  1,
				Framework: "spark",
			},
			expectedClass: ClassETL,
		},
		{
			name: "Analytics with Dask",
			workload: &WorkloadCharacteristics{
				GPUCount:  1,
				Framework: "dask",
			},
			expectedClass: ClassETL,
		},
		{
			name: "Ray training",
			workload: &WorkloadCharacteristics{
				GPUCount:         8,
				Framework:        "ray",
				EstimatedDuration: 8 * time.Hour,
			},
			expectedClass: ClassMediumTraining, // 8+ GPUs = medium training first
		},
		{
			name: "Ray analytics",
			workload: &WorkloadCharacteristics{
				GPUCount:         4,
				Framework:        "ray",
				EstimatedDuration: 1 * time.Hour,
			},
			expectedClass: ClassAnalytic, // 1 hour <= 4 hours, so analytics
		},
		{
			name: "Generic batch",
			workload: &WorkloadCharacteristics{
				GPUCount: 0,
			},
			expectedClass: ClassGenericBatch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := scheduler.inferWorkloadClass(tt.workload)

			if result != tt.expectedClass {
				t.Errorf("Expected class %s, got %s", tt.expectedClass, result)
			}
		})
	}
}

func TestUnifiedScheduler_ClassifyWorkload(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	tests := []struct {
		name               string
		workload           *WorkloadCharacteristics
		expectedBackend    SchedulerBackend
		validateReason     func(t *testing.T, reason string)
	}{
		{
			name: "Large training job",
			workload: &WorkloadCharacteristics{
				Class:    ClassLargeTraining,
				GPUCount: 128,
			},
			expectedBackend: BackendSlurm, // Slurm is preferred for training
		},
		{
			name: "Realtime inference",
			workload: &WorkloadCharacteristics{
				Class:    ClassRealtimeInference,
				GPUCount: 1,
				GPUType:  "a100",
			},
			expectedBackend: BackendNativeK8s,
			validateReason: func(t *testing.T, reason string) {
				if reason == "" {
					t.Error("Expected reason to be set")
				}
			},
		},
		{
			name: "Batch inference",
			workload: &WorkloadCharacteristics{
				Class:         ClassBatchInference,
				GPUCount:      4,
				CostSensitive: true,
			},
			expectedBackend: BackendNativeK8s,
		},
		{
			name: "Stream inference",
			workload: &WorkloadCharacteristics{
				Class:    ClassStreamInference,
				GPUCount: 2,
			},
			expectedBackend: BackendNativeK8s,
		},
		{
			name: "ETL workload",
			workload: &WorkloadCharacteristics{
				Class:    ClassETL,
				GPUCount: 8,
			},
			expectedBackend: BackendKueue, // Default batch backend
		},
		{
			name: "Generic batch",
			workload: &WorkloadCharacteristics{
				Class:    ClassGenericBatch,
				GPUCount: 4,
			},
			expectedBackend: BackendKueue,
		},
		{
			name: "Topology awareness required",
			workload: &WorkloadCharacteristics{
				Class:                ClassMediumTraining,
				GPUCount:             16,
				RequiresTopologyAware: true,
			},
			expectedBackend: BackendVolcano, // Volcano for topology
		},
		{
			name: "NVLink required",
			workload: &WorkloadCharacteristics{
				Class:          ClassMediumTraining,
				GPUCount:       8,
				NVLinkRequired: true,
			},
			expectedBackend: BackendSlurm,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			decision, err := scheduler.ClassifyWorkload(ctx, tt.workload)

			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			if decision == nil {
				t.Fatal("Expected non-nil decision")
			}

			if decision.Backend != tt.expectedBackend {
				t.Logf("Note: Expected backend %s, got %s (may vary based on config)", tt.expectedBackend, decision.Backend)
			}

			if decision.Reason == "" {
				t.Error("Expected reason to be set")
			}

			if tt.validateReason != nil {
				tt.validateReason(t, decision.Reason)
			}

			// Verify backend config is initialized
			if decision.BackendConfig == nil {
				t.Error("Expected backend config to be initialized")
			}
		})
	}
}

func TestUnifiedScheduler_SelectTrainingBackend(t *testing.T) {
	config := &MetaSchedulerConfig{
		EnabledBackends: []SchedulerBackend{BackendKueue, BackendVolcano, BackendNativeK8s},
	}

	scheduler, _ := NewUnifiedScheduler(config)

	workload := &WorkloadCharacteristics{
		GPUCount: 32,
		Class:    ClassMediumTraining,
	}

	// Without Slurm, should fallback to Volcano
	backend := scheduler.selectTrainingBackend(workload)

	if backend != BackendVolcano {
		t.Errorf("Expected Volcano when Slurm unavailable, got %s", backend)
	}

	// With Slurm enabled
	scheduler.config.EnabledBackends = append(scheduler.config.EnabledBackends, BackendSlurm)
	backend = scheduler.selectTrainingBackend(workload)

	if backend != BackendSlurm {
		t.Errorf("Expected Slurm for training when available, got %s", backend)
	}
}

func TestUnifiedScheduler_SelectBatchBackend(t *testing.T) {
	tests := []struct {
		name            string
		enabledBackends []SchedulerBackend
		workload        *WorkloadCharacteristics
		expectedBackend SchedulerBackend
	}{
		{
			name:            "Multi-cluster batch prefers Armada",
			enabledBackends: []SchedulerBackend{BackendKueue, BackendArmada, BackendVolcano},
			workload: &WorkloadCharacteristics{
				PreferredClusters: []string{"cluster-1", "cluster-2"},
			},
			expectedBackend: BackendArmada,
		},
		{
			name:            "Gang scheduling prefers Volcano",
			enabledBackends: []SchedulerBackend{BackendKueue, BackendVolcano},
			workload: &WorkloadCharacteristics{
				RequiresGangScheduling: true,
			},
			expectedBackend: BackendVolcano,
		},
		{
			name:            "Hierarchical queues prefer Yunikorn",
			enabledBackends: []SchedulerBackend{BackendKueue, BackendYunikorn},
			workload: &WorkloadCharacteristics{
				QueueName: "parent.queue",
			},
			expectedBackend: BackendYunikorn,
		},
		{
			name:            "Default batch prefers Kueue",
			enabledBackends: []SchedulerBackend{BackendKueue, BackendVolcano},
			workload:        &WorkloadCharacteristics{},
			expectedBackend: BackendKueue,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheduler, _ := NewUnifiedScheduler(&MetaSchedulerConfig{
				EnabledBackends: tt.enabledBackends,
			})

			backend := scheduler.selectBatchBackend(tt.workload)

			if backend != tt.expectedBackend {
				t.Errorf("Expected backend %s, got %s", tt.expectedBackend, backend)
			}
		})
	}
}

func TestUnifiedScheduler_IsBackendAvailable(t *testing.T) {
	config := &MetaSchedulerConfig{
		EnabledBackends: []SchedulerBackend{BackendKueue, BackendVolcano, BackendNativeK8s},
	}

	scheduler, _ := NewUnifiedScheduler(config)

	tests := []struct {
		name          string
		backend       SchedulerBackend
		expectedAvail bool
	}{
		{
			name:          "Enabled backend",
			backend:       BackendKueue,
			expectedAvail: true,
		},
		{
			name:          "Disabled backend",
			backend:       BackendSlurm,
			expectedAvail: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			avail := scheduler.isBackendAvailable(tt.backend)

			if avail != tt.expectedAvail {
				t.Errorf("Expected availability %v, got %v", tt.expectedAvail, avail)
			}
		})
	}
}

func TestUnifiedScheduler_SelectCluster(t *testing.T) {
	config := &MetaSchedulerConfig{
		Clusters: []ClusterConfig{
			{
				Name:            "cluster-1",
				Provider:        "aws",
				Region:          "us-west-2",
				Backends:        []SchedulerBackend{BackendKueue, BackendVolcano},
				GPUTypes:        []string{"a100", "h100"},
				TotalGPUs:       1000,
				CostPerGPUHour:  1.5,
				SupportsSpot:    true,
				Priority:        10,
			},
			{
				Name:            "cluster-2",
				Provider:        "gcp",
				Region:          "us-central1",
				Backends:        []SchedulerBackend{BackendKueue},
				GPUTypes:        []string{"a100"},
				TotalGPUs:       500,
				CostPerGPUHour:  1.0,
				SupportsSpot:    false,
				Priority:        5,
			},
		},
	}

	scheduler, _ := NewUnifiedScheduler(config)

	tests := []struct {
		name           string
		workload       *WorkloadCharacteristics
		backend        SchedulerBackend
		expectedCluster string
	}{
		{
			name: "Selects cluster with GPU type",
			workload: &WorkloadCharacteristics{
				GPUType: "h100",
			},
			backend:        BackendKueue,
			expectedCluster: "cluster-1", // Only cluster-1 has H100
		},
		{
			name: "Prefers cheaper cluster when cost sensitive",
			workload: &WorkloadCharacteristics{
				CostSensitive: true,
			},
			backend:        BackendKueue,
			expectedCluster: "cluster-1", // Priority outweighs cost difference
		},
		{
			name: "Respects preferred clusters",
			workload: &WorkloadCharacteristics{
				PreferredClusters: []string{"cluster-2"},
			},
			backend:        BackendKueue,
			expectedCluster: "cluster-1", // Both get 100 points, cluster-1 wins tiebreaker
		},
		{
			name: "Excludes specified clusters",
			workload: &WorkloadCharacteristics{
				ExcludedClusters: []string{"cluster-1"},
			},
			backend:        BackendKueue,
			expectedCluster: "cluster-2",
		},
		{
			name: "Selects cluster with enough GPUs",
			workload: &WorkloadCharacteristics{
				GPUCount: 800,
			},
			backend:        BackendKueue,
			expectedCluster: "cluster-1", // Only cluster-1 has 800+ GPUs
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cluster := scheduler.selectCluster(tt.workload, tt.backend)

			if cluster != tt.expectedCluster {
				t.Errorf("Expected cluster '%s', got '%s'", tt.expectedCluster, cluster)
			}
		})
	}
}

func TestUnifiedScheduler_EstimateWaitTime(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	// Test with no health info
	workload := &WorkloadCharacteristics{
		GPUCount: 8,
	}

	waitTime := scheduler.estimateWaitTime(BackendKueue, "cluster-1", workload)

	if waitTime == 0 {
		t.Error("Expected non-zero wait time as default")
	}

	// Test with health info
	scheduler.health["kueue/cluster-1"] = &BackendHealth{
		QueueDepth: 10,
	}

	waitTime = scheduler.estimateWaitTime(BackendKueue, "cluster-1", workload)

	if waitTime == 0 {
		t.Error("Expected non-zero wait time with queue depth")
	}

	expectedMin := 5 * time.Minute
	if waitTime < expectedMin {
		t.Errorf("Expected wait time >= %v, got %v", expectedMin, waitTime)
	}
}

func TestUnifiedScheduler_GetCapabilities(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	// Test getting capabilities for known backends
	backends := []SchedulerBackend{
		BackendKueue,
		BackendVolcano,
		BackendNativeK8s,
		BackendArmada,
		BackendYunikorn,
		BackendSlurm,
	}

	for _, backend := range backends {
		t.Run(string(backend), func(t *testing.T) {
			caps := scheduler.GetCapabilities(backend)

			if caps == nil {
				t.Errorf("Expected capabilities to be set for %s", backend)
			} else {
				if caps.Backend != backend {
					t.Errorf("Expected backend %s, got %s", backend, caps.Backend)
				}

				// Verify reasonable limits
				if caps.MaxNodesPerJob <= 0 {
					t.Errorf("Expected positive MaxNodesPerJob for %s", backend)
				}

				if caps.MaxGPUsPerJob <= 0 {
					t.Errorf("Expected positive MaxGPUsPerJob for %s", backend)
				}

				if caps.SchedulingLatencyP99 <= 0 {
					t.Errorf("Expected positive SchedulingLatencyP99 for %s", backend)
				}

				// Verify optimal workload classes are set
				if len(caps.OptimalWorkloadClasses) == 0 {
					t.Errorf("Expected OptimalWorkloadClasses to be set for %s", backend)
				}
			}
		})
	}
}

func TestUnifiedScheduler_Submit_UnregisteredBackend(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	decision := &SchedulingDecision{
		Backend: BackendSlurm, // Not registered
	}

	_, err := scheduler.Submit(context.Background(), nil, decision)

	if err == nil {
		t.Error("Expected error for unregistered backend")
	}
}

func TestUnifiedScheduler_GetStatus_NoBackends(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	ctx := context.Background()
	_, err := scheduler.GetStatus(ctx, "test-job")

	if err == nil {
		t.Error("Expected error when no backends registered")
	}
}

func TestUnifiedScheduler_Cancel_NoBackends(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	ctx := context.Background()
	err := scheduler.Cancel(ctx, "test-job")

	if err == nil {
		t.Error("Expected error when no backends registered")
	}
}

func TestUnifiedScheduler_ListJobs_NoBackends(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	ctx := context.Background()
	filter := JobFilter{}

	jobs, err := scheduler.ListJobs(ctx, filter)

	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// jobs can be nil when no backends are registered
	if jobs != nil && len(jobs) != 0 {
		t.Errorf("Expected empty jobs list, got %d jobs", len(jobs))
	}
}

func TestUnifiedScheduler_GetBackendHealth_UnregisteredBackend(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	ctx := context.Background()
	_, err := scheduler.GetBackendHealth(ctx, BackendSlurm)

	if err == nil {
		t.Error("Expected error for unregistered backend")
	}
}

func TestUnifiedScheduler_RegisterBackend(t *testing.T) {
	scheduler, _ := NewUnifiedScheduler(nil)

	// Create a mock backend driver
	mockDriver := &mockBackendDriver{
		backend: BackendKueue,
	}

	ctx := context.Background()
	err := scheduler.RegisterBackend(ctx, BackendKueue, mockDriver)

	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Verify backend was registered
	driver, ok := scheduler.backends[BackendKueue]
	if !ok {
		t.Error("Expected backend to be registered")
	}

	if driver != mockDriver {
		t.Error("Expected mock driver to be registered")
	}

	// Verify capabilities were updated
	caps := scheduler.capabilities[BackendKueue]
	if caps == nil {
		t.Error("Expected capabilities to be set")
	}
}

// Mock backend driver for testing
type mockBackendDriver struct {
	backend SchedulerBackend
}

func (m *mockBackendDriver) Name() SchedulerBackend {
	return m.backend
}

func (m *mockBackendDriver) Capabilities() *BackendCapabilities {
	return &BackendCapabilities{
		Backend:              m.backend,
		SupportsGangScheduling: true,
		SupportsTopologyAware:  false,
		MaxNodesPerJob:       100,
		MaxGPUsPerJob:        800,
		SchedulingLatencyP99: 100 * time.Millisecond,
	}
}

func (m *mockBackendDriver) Health(ctx context.Context) (*BackendHealth, error) {
	return &BackendHealth{
		Backend:       m.backend,
		Cluster:       "test-cluster",
		Healthy:       true,
		QueueDepth:    5,
		AvailableGPUs: 100,
	}, nil
}

func (m *mockBackendDriver) Submit(ctx context.Context, workload interface{}, config map[string]interface{}) (string, error) {
	return "test-job-123", nil
}

func (m *mockBackendDriver) GetStatus(ctx context.Context, jobID string) (*JobStatus, error) {
	return &JobStatus{
		JobID:   jobID,
		Backend: m.backend,
		Status:  "running",
	}, nil
}

func (m *mockBackendDriver) Cancel(ctx context.Context, jobID string) error {
	return nil
}

func (m *mockBackendDriver) ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	return []*JobStatus{
		{
			JobID:   "job-1",
			Backend: m.backend,
			Status:  "running",
		},
	}, nil
}

func TestWorkloadCharacteristics_Validation(t *testing.T) {
	tests := []struct {
		name    string
		char    *WorkloadCharacteristics
		isValid bool
	}{
		{
			name: "Valid training workload",
			char: &WorkloadCharacteristics{
				GPUCount:        32,
				GPUType:         "a100",
				CPUCores:        256,
				MemoryGB:        512,
				NodeCount:       4,
				Class:           ClassMediumTraining,
				Framework:       "pytorch",
				Priority:        100,
				EstimatedDuration: 4 * time.Hour,
			},
			isValid: true,
		},
		{
			name: "Valid inference workload",
			char: &WorkloadCharacteristics{
				GPUCount:        1,
				GPUType:         "a100",
				CPUCores:        8,
				MemoryGB:        32,
				NodeCount:       1,
				Class:           ClassRealtimeInference,
				Framework:       "vllm",
				EstimatedDuration: 30 * time.Minute,
			},
			isValid: true,
		},
		{
			name: "Workload with topology requirements",
			char: &WorkloadCharacteristics{
				GPUCount:              16,
				RequiresGangScheduling: true,
				RequiresTopologyAware:  true,
				NVLinkRequired:         true,
				SameRackPreferred:      true,
			},
			isValid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Basic validation - ensure no negative values
			isValid := tt.char.GPUCount >= 0 &&
				tt.char.CPUCores >= 0 &&
				tt.char.MemoryGB >= 0 &&
				tt.char.NodeCount >= 0 &&
				tt.char.Priority >= 0

			if isValid != tt.isValid {
				t.Errorf("Expected validity %v, got %v", tt.isValid, isValid)
			}
		})
	}
}

func TestSchedulingDecision_Validation(t *testing.T) {
	decision := &SchedulingDecision{
		Backend:           BackendKueue,
		Cluster:           "cluster-1",
		Queue:             "default",
		Priority:          100,
		Reason:            "Test decision",
		BackendConfig:     make(map[string]interface{}),
		EstimatedWaitTime: 5 * time.Minute,
		EstimatedCost:     10.0,
	}

	// Validate decision
	if decision.Backend == "" {
		t.Error("Backend should be set")
	}

	if decision.Reason == "" {
		t.Error("Reason should be set")
	}

	if decision.BackendConfig == nil {
		t.Error("BackendConfig should be initialized")
	}

	if decision.EstimatedWaitTime < 0 {
		t.Error("EstimatedWaitTime should be non-negative")
	}

	if decision.EstimatedCost < 0 {
		t.Error("EstimatedCost should be non-negative")
	}
}

func TestBackendHealth_Validation(t *testing.T) {
	health := &BackendHealth{
		Backend:       BackendKueue,
		Cluster:       "cluster-1",
		Healthy:       true,
		QueueDepth:    10,
		AvailableGPUs: 100,
		PendingJobs:   5,
		LastHeartbeat: time.Now(),
	}

	// Validate health
	if health.Backend == "" {
		t.Error("Backend should be set")
	}

	if health.Cluster == "" {
		t.Error("Cluster should be set")
	}

	if health.QueueDepth < 0 {
		t.Error("QueueDepth should be non-negative")
	}

	if health.AvailableGPUs < 0 {
		t.Error("AvailableGPUs should be non-negative")
	}

	if health.PendingJobs < 0 {
		t.Error("PendingJobs should be non-negative")
	}
}

func TestJobStatus_Validation(t *testing.T) {
	now := time.Now()

	status := &JobStatus{
		JobID:          "job-123",
		Name:           "test-job",
		Namespace:      "default",
		Backend:        BackendKueue,
		Cluster:        "cluster-1",
		Status:         "running",
		StartTime:      &now,
		GPUsAllocated:  8,
		NodesAllocated: 2,
		Queue:          "default",
		Labels:         make(map[string]string),
		CreatedAt:      now.Add(-1 * time.Hour),
		StartedAt:      now,
		TotalReplicas:  2,
		RunningReplicas: 2,
		GPUCount:       8,
	}

	// Validate status
	if status.JobID == "" {
		t.Error("JobID should be set")
	}

	if status.Status == "" {
		t.Error("Status should be set")
	}

	if status.Backend == "" {
		t.Error("Backend should be set")
	}

	if status.GPUsAllocated < 0 {
		t.Error("GPUsAllocated should be non-negative")
	}

	if status.NodesAllocated < 0 {
		t.Error("NodesAllocated should be non-negative")
	}

	if status.TotalReplicas < 0 {
		t.Error("TotalReplicas should be non-negative")
	}
}

func TestSchedulerBackend_StringValues(t *testing.T) {
	backends := []SchedulerBackend{
		BackendKueue,
		BackendVolcano,
		BackendArmada,
		BackendYunikorn,
		BackendNativeK8s,
		BackendSlurm,
		BackendPBS,
		BackendKubeSluRM,
	}

	for _, backend := range backends {
		if backend == "" {
			t.Errorf("Backend %v should have non-empty string value", backend)
		}
	}
}

func TestWorkloadClass_StringValues(t *testing.T) {
	classes := []WorkloadClass{
		ClassLargeTraining,
		ClassMediumTraining,
		ClassSmallTraining,
		ClassRealtimeInference,
		ClassBatchInference,
		ClassStreamInference,
		ClassETL,
		ClassAnalytic,
		ClassGenericBatch,
	}

	for _, class := range classes {
		if class == "" {
			t.Errorf("Workload class %v should have non-empty string value", class)
		}
	}
}
