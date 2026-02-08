// Package scheduler provides tests for elastic training functionality
package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewElasticTrainingManager(t *testing.T) {
	config := &ElasticManagerConfig{
		DefaultMinWorkers:       2,
		DefaultMaxWorkers:       32,
		DefaultScaleUpCooldown:  1 * time.Minute,
		DefaultScaleDownCooldown: 3 * time.Minute,
		RendezvousEndpoint:     "etcd://test:2379",
		EnableSpotAwareness:    false,
	}

	manager := NewElasticTrainingManager(config)

	assert.NotNil(t, manager)
	assert.NotNil(t, manager.jobs)
	assert.Equal(t, config, manager.config)
	assert.Equal(t, config.RendezvousEndpoint, manager.rendezvousEndpoint)
}

func TestNewElasticTrainingManager_NilConfig(t *testing.T) {
	manager := NewElasticTrainingManager(nil)

	assert.NotNil(t, manager)
	assert.NotNil(t, manager.config)
	assert.Equal(t, 1, manager.config.DefaultMinWorkers)
	assert.Equal(t, 64, manager.config.DefaultMaxWorkers)
}

func TestElasticTrainingManager_CreateElasticJob(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-elastic-job",
		Namespace: "default",
		Config: ElasticTrainingConfig{
			MinWorkers:        2,
			MaxWorkers:        16,
			TargetWorkers:     4,
			Policy:            ElasticAuto,
			ScaleUpCooldown:   1 * time.Minute,
			ScaleDownCooldown: 5 * time.Minute,
		},
	}

	err := manager.CreateElasticJob(ctx, job)

	assert.NoError(t, err)
	assert.NotEmpty(t, job.ID)
	assert.Equal(t, ElasticJobPending, job.Status)
	assert.NotNil(t, job.Workers)
	assert.NotNil(t, job.Metrics)
	assert.False(t, job.CreatedAt.IsZero())
	assert.Equal(t, job.Config.TargetWorkers, job.TargetWorkers)
	assert.Contains(t, manager.jobs, job.ID)
}

func TestElasticTrainingManager_CreateElasticJob_AppliesDefaults(t *testing.T) {
	config := &ElasticManagerConfig{
		DefaultMinWorkers:     3,
		DefaultMaxWorkers:     48,
		DefaultScaleUpCooldown: 2 * time.Minute,
		DefaultScaleDownCooldown: 6 * time.Minute,
	}
	manager := NewElasticTrainingManager(config)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "job-with-defaults",
		Namespace: "default",
		Config:    ElasticTrainingConfig{},
	}

	err := manager.CreateElasticJob(ctx, job)

	assert.NoError(t, err)
	assert.Equal(t, 3, job.Config.MinWorkers)
	assert.Equal(t, 48, job.Config.MaxWorkers)
	assert.Equal(t, 3, job.TargetWorkers)
	assert.Equal(t, 2*time.Minute, job.Config.ScaleUpCooldown)
	assert.Equal(t, 6*time.Minute, job.Config.ScaleDownCooldown)
}

func TestElasticTrainingManager_GetElasticJob(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
	}
	manager.CreateElasticJob(ctx, job)

	retrieved, err := manager.GetElasticJob(job.ID)

	assert.NoError(t, err)
	assert.Equal(t, job.ID, retrieved.ID)
	assert.Equal(t, job.Name, retrieved.Name)
}

func TestElasticTrainingManager_GetElasticJob_NotFound(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job, err := manager.GetElasticJob("non-existent")

	assert.Error(t, err)
	assert.Nil(t, job)
	assert.Contains(t, err.Error(), "not found")
}

func TestElasticTrainingManager_ScaleJob(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		Config: ElasticTrainingConfig{
			MinWorkers:        2,
			MaxWorkers:        16,
			ScaleUpCooldown:   1 * time.Minute,
			ScaleDownCooldown: 5 * time.Minute,
		},
	}
	manager.CreateElasticJob(ctx, job)

	// Scale up
	err := manager.ScaleJob(ctx, job.ID, 8, "scaling up for demand")

	assert.NoError(t, err)
	assert.Equal(t, 8, job.TargetWorkers)
	assert.Equal(t, ElasticJobScaling, job.Status)
	assert.Len(t, job.ScaleEvents, 1)
	assert.Equal(t, 1, job.Metrics.TotalScaleUps)
}

func TestElasticTrainingManager_ScaleJob_BoundsEnforcement(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		Config: ElasticTrainingConfig{
			MinWorkers: 4,
			MaxWorkers: 16,
		},
	}
	manager.CreateElasticJob(ctx, job)

	// Try to scale below minimum
	err := manager.ScaleJob(ctx, job.ID, 2, "too low")
	assert.NoError(t, err)
	assert.Equal(t, 4, job.TargetWorkers) // Should be clamped to min

	// Try to scale above maximum
	err = manager.ScaleJob(ctx, job.ID, 32, "too high")
	assert.NoError(t, err)
	assert.Equal(t, 16, job.TargetWorkers) // Should be clamped to max
}

func TestElasticTrainingManager_ScaleJob_Cooldown(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		Config: ElasticTrainingConfig{
			MinWorkers:        2,
			MaxWorkers:        16,
			ScaleUpCooldown:   1 * time.Hour,
			ScaleDownCooldown: 1 * time.Hour,
		},
	}
	manager.CreateElasticJob(ctx, job)

	// First scale should succeed
	err := manager.ScaleJob(ctx, job.ID, 8, "initial scale")
	assert.NoError(t, err)

	// Immediate second scale should fail due to cooldown
	err = manager.ScaleJob(ctx, job.ID, 10, "too soon")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cooldown")
}

func TestElasticTrainingManager_HandleSpotInterruption(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		Config: ElasticTrainingConfig{
			MinWorkers:        2,
			MaxWorkers:        16,
			FallbackToOnDemand: true,
		},
		Workers: make(map[string]*ElasticWorker),
	}
	manager.CreateElasticJob(ctx, job)

	worker := &ElasticWorker{
		ID:     "worker-1",
		NodeName: "node-1",
		GPUs:   4,
		Status: "running",
		IsSpot: true,
	}
	manager.AddWorker(ctx, job.ID, worker)

	err := manager.HandleSpotInterruption(ctx, job.ID, worker.ID)

	assert.NoError(t, err)
	assert.Equal(t, "terminated", job.Workers[worker.ID].Status)
	assert.Equal(t, 1, job.Metrics.SpotInterruptions)
	assert.False(t, job.Workers[worker.ID].TerminatedAt.IsZero())
}

func TestElasticTrainingManager_AddWorker(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		Config: ElasticTrainingConfig{
			TargetWorkers: 4,
		},
	}
	manager.CreateElasticJob(ctx, job)

	worker := &ElasticWorker{
		ID:      "worker-1",
		NodeName: "node-1",
		GPUs:    4,
	}

	err := manager.AddWorker(ctx, job.ID, worker)

	assert.NoError(t, err)
	assert.Equal(t, "running", worker.Status)
	assert.Equal(t, 0, worker.Rank)
	assert.False(t, worker.StartedAt.IsZero())
	assert.Equal(t, 1, job.CurrentWorkers)
}

func TestElasticTrainingManager_RemoveWorker(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		Workers:   make(map[string]*ElasticWorker),
	}
	manager.CreateElasticJob(ctx, job)

	worker1 := &ElasticWorker{ID: "worker-1", Rank: 0}
	worker2 := &ElasticWorker{ID: "worker-2", Rank: 1}
	job.Workers["worker-1"] = worker1
	job.Workers["worker-2"] = worker2
	job.CurrentWorkers = 2

	err := manager.RemoveWorker(ctx, job.ID, "worker-1")

	assert.NoError(t, err)
	assert.NotContains(t, job.Workers, "worker-1")
	assert.Equal(t, 1, job.CurrentWorkers)
	// Remaining worker should be re-ranked
	assert.Equal(t, 0, job.Workers["worker-2"].Rank)
}

func TestElasticTrainingManager_RecordCheckpoint(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
	}
	manager.CreateElasticJob(ctx, job)
	job.CurrentWorkers = 8

	checkpoint := &CheckpointInfo{
		Path:    "/checkpoints/step-1000",
		Step:    1000,
		Epoch:   10,
		SizeBytes: 1024000,
	}

	err := manager.RecordCheckpoint(ctx, job.ID, checkpoint)

	assert.NoError(t, err)
	assert.Equal(t, job.LastCheckpoint, checkpoint)
	assert.False(t, checkpoint.Timestamp.IsZero())
	assert.Equal(t, 8, checkpoint.Workers)
}

func TestElasticTrainingManager_GetRendezvousInfo(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		Config: ElasticTrainingConfig{
			MinWorkers: 2,
			MaxWorkers: 16,
			RendezvousBackend: "etcd",
		},
		CurrentWorkers: 8,
	}
	manager.CreateElasticJob(ctx, job)

	info, err := manager.GetRendezvousInfo(ctx, job.ID)

	assert.NoError(t, err)
	assert.Equal(t, job.ID, info.JobID)
	assert.Equal(t, "etcd", info.Backend)
	assert.Equal(t, manager.rendezvousEndpoint, info.Endpoint)
	assert.Equal(t, 8, info.WorldSize)
	assert.Equal(t, 16, info.MaxWorldSize)
	assert.Equal(t, 2, info.MinWorldSize)
	assert.NotEmpty(t, info.RunID)
}

func TestElasticTrainingManager_CalculateOptimalWorkers(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		Config: ElasticTrainingConfig{
			MinWorkers: 2,
			MaxWorkers: 16,
			Policy:     ElasticSpotAware,
			SpotTolerance: 0.5,
		},
	}
	manager.CreateElasticJob(ctx, job)

	tests := []struct {
		name           string
		availableGPUs  int
		spotGPUs       int
		expectedMin    int
		expectedMax    int
	}{
		{
			name:          "only regular GPUs",
			availableGPUs: 8,
			spotGPUs:      0,
			expectedMin:   8,
			expectedMax:   8,
		},
		{
			name:          "spot-aware with tolerance",
			availableGPUs: 4,
			spotGPUs:      8,
			expectedMin:   6, // 4 + (8 * 0.5) = 8
			expectedMax:   8,
		},
		{
			name:          "respects max workers",
			availableGPUs: 32,
			spotGPUs:      0,
			expectedMin:   16,
			expectedMax:   16,
		},
		{
			name:          "respects min workers",
			availableGPUs: 1,
			spotGPUs:      0,
			expectedMin:   2,
			expectedMax:   2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := manager.CalculateOptimalWorkers(ctx, job.ID, tt.availableGPUs, tt.spotGPUs)
			assert.GreaterOrEqual(t, result, tt.expectedMin)
			assert.LessOrEqual(t, result, tt.expectedMax)
		})
	}
}

func TestElasticTrainingManager_ListElasticJobs(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job1 := &ElasticJob{Name: "job-1", Namespace: "default"}
	job2 := &ElasticJob{Name: "job-2", Namespace: "default"}
	manager.CreateElasticJob(ctx, job1)
	manager.CreateElasticJob(ctx, job2)

	jobs := manager.ListElasticJobs(ctx)

	assert.Len(t, jobs, 2)
	assert.Contains(t, jobs, job1)
	assert.Contains(t, jobs, job2)
}

func TestElasticTrainingManager_CompleteJob(t *testing.T) {
	manager := NewElasticTrainingManager(nil)
	ctx := context.Background()

	job := &ElasticJob{
		Name:      "test-job",
		Namespace: "default",
		StartedAt: time.Now().Add(-1 * time.Hour),
	}
	manager.CreateElasticJob(ctx, job)

	err := manager.CompleteJob(ctx, job.ID)

	assert.NoError(t, err)
	assert.Equal(t, ElasticJobCompleted, job.Status)
	assert.NotEmpty(t, job.Metrics.TimeToCompletion)
}

func TestGeneratePyTorchElasticConfig(t *testing.T) {
	job := &ElasticJob{
		Config: ElasticTrainingConfig{
			MinWorkers: 2,
			MaxWorkers: 16,
		},
	}

	rendezvous := &RendezvousInfo{
		Backend:  "c10d",
		Endpoint: "etcd://test:2379",
		RunID:    "test-run-123",
	}

	config := GeneratePyTorchElasticConfig(job, rendezvous)

	assert.Equal(t, "c10d", config["rdzv_backend"])
	assert.Equal(t, "etcd://test:2379", config["rdzv_endpoint"])
	assert.Equal(t, "test-run-123", config["rdzv_id"])
	assert.Equal(t, 2, config["min_nodes"])
	assert.Equal(t, 16, config["max_nodes"])
	assert.Equal(t, 1, config["nproc_per_node"])
	assert.Equal(t, 3, config["max_restarts"])
}

func TestGenerateHorovodElasticConfig(t *testing.T) {
	job := &ElasticJob{
		Config: ElasticTrainingConfig{
			MinWorkers:        4,
			MaxWorkers:        32,
			ScaleUpCooldown:   2 * time.Minute,
			ScaleDownCooldown: 6 * time.Minute,
		},
	}

	config := GenerateHorovodElasticConfig(job)

	assert.Equal(t, 4, config["min_np"])
	assert.Equal(t, 32, config["max_np"])
	assert.Equal(t, "/opt/quantum/discover_hosts.sh", config["discovery_script"])
	assert.Equal(t, 30, config["host_discovery_interval"])
	assert.Equal(t, []int{120, 360}, config["cooldown_range"])
}

func TestDefaultInferenceAutoscaler(t *testing.T) {
	config := DefaultInferenceAutoscaler()

	assert.True(t, config.Enabled)
	assert.Equal(t, int32(1), config.MinReplicas)
	assert.Equal(t, int32(10), config.MaxReplicas)
	assert.Len(t, config.Metrics, 3)
	assert.Equal(t, 30*time.Second, config.ScaleUpCooldown)
	assert.Equal(t, 5*time.Minute, config.ScaleDownCooldown)
	assert.Equal(t, 1.0, config.ScaleUpRate)
	assert.Equal(t, 0.25, config.ScaleDownRate)
	assert.Equal(t, BehaviorBalanced, config.Behavior)
}

func TestDefaultKVCacheConfig(t *testing.T) {
	config := DefaultKVCacheConfig()

	assert.Equal(t, 0.90, config.MaxGPUMemoryFraction)
	assert.True(t, config.ChunkedPrefill)
	assert.Equal(t, 512, config.ChunkedPrefillSize)
	assert.True(t, config.PagedAttention)
	assert.Equal(t, 16, config.BlockSize)
	assert.True(t, config.PrefixCaching)
	assert.False(t, config.SpeculativeDecoding)
}

func TestDefaultBatchingConfig(t *testing.T) {
	config := DefaultBatchingConfig()

	assert.True(t, config.Enabled)
	assert.Equal(t, 64, config.MaxBatchSize)
	assert.Equal(t, int64(50), config.MaxWaitMs)
	assert.True(t, config.DynamicBatching)
	assert.True(t, config.PrefillBatching)
	assert.True(t, config.DecodeBatching)
	assert.True(t, config.SortByLength)
	assert.InDelta(t, 0.8, config.PaddingEfficiency, 0.01)
}

func TestInferenceOrchestrator_New(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()

	assert.NotNil(t, orchestrator)
	assert.NotNil(t, orchestrator.deployments)
	assert.NotNil(t, orchestrator.loraManagers)
	assert.NotNil(t, orchestrator.metrics)
}

func TestInferenceOrchestrator_Deploy(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()
	ctx := context.Background()

	config := &ModelServingConfig{
		ModelID: "llama-3.1-8b",
		Framework: FrameworkVLLM,
		TensorParallel: 1,
		MaxSeqLen: 4096,
	}

	deployment, err := orchestrator.Deploy(ctx, config)

	assert.NoError(t, err)
	assert.NotNil(t, deployment)
	assert.NotEmpty(t, deployment.ID)
	assert.Equal(t, config.ModelID, deployment.Name)
	assert.Equal(t, StatusPending, deployment.Status)
	assert.NotNil(t, deployment.AutoscalerConfig)
	assert.NotNil(t, deployment.ModelConfig)
	assert.NotNil(t, deployment.ModelConfig.KVCacheConfig)
}

func TestInferenceOrchestrator_Scale(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()
	ctx := context.Background()

	config := &ModelServingConfig{ModelID: "test-model"}
	deployment, _ := orchestrator.Deploy(ctx, config)

	err := orchestrator.Scale(ctx, deployment.ID, 5)

	assert.NoError(t, err)
	assert.Equal(t, int32(5), deployment.TargetReplicas)
	assert.Equal(t, StatusScaling, deployment.Status)
}

func TestInferenceOrchestrator_Scale_Bounds(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()
	ctx := context.Background()

	config := &ModelServingConfig{ModelID: "test-model"}
	deployment, _ := orchestrator.Deploy(ctx, config)

	// Scale below min
	err := orchestrator.Scale(ctx, deployment.ID, 0)
	assert.NoError(t, err)
	assert.Equal(t, deployment.AutoscalerConfig.MinReplicas, deployment.TargetReplicas)

	// Scale above max
	err = orchestrator.Scale(ctx, deployment.ID, 100)
	assert.NoError(t, err)
	assert.Equal(t, deployment.AutoscalerConfig.MaxReplicas, deployment.TargetReplicas)
}

func TestInferenceOrchestrator_GetDeployment(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()
	ctx := context.Background()

	config := &ModelServingConfig{ModelID: "test-model"}
	deployment, _ := orchestrator.Deploy(ctx, config)

	retrieved, err := orchestrator.GetDeployment(deployment.ID)

	assert.NoError(t, err)
	assert.Equal(t, deployment.ID, retrieved.ID)
}

func TestInferenceOrchestrator_GetDeployment_NotFound(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()

	deployment, err := orchestrator.GetDeployment("non-existent")

	assert.Error(t, err)
	assert.Nil(t, deployment)
}

func TestInferenceOrchestrator_ListDeployments(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()
	ctx := context.Background()

	config1 := &ModelServingConfig{ModelID: "model-1"}
	config2 := &ModelServingConfig{ModelID: "model-2"}
	orchestrator.Deploy(ctx, config1)
	time.Sleep(10 * time.Millisecond) // Ensure different timestamps
	orchestrator.Deploy(ctx, config2)

	deployments := orchestrator.ListDeployments()

	assert.Len(t, deployments, 2)
	// Should be sorted by creation time (newest first)
	assert.Equal(t, "model-2", deployments[0].Name)
	assert.Equal(t, "model-1", deployments[1].Name)
}

func TestInferenceOrchestrator_UpdateMetrics(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()
	ctx := context.Background()

	config := &ModelServingConfig{ModelID: "test-model"}
	deployment, _ := orchestrator.Deploy(ctx, config)

	metrics := &DeploymentMetrics{
		QPS:             100.5,
		LatencyP95Ms:    45.2,
		GPUUtilization:  0.75,
		QueueDepth:      5,
	}

	orchestrator.UpdateMetrics(deployment.ID, metrics)

	stored := orchestrator.metrics.metrics[deployment.ID]
	assert.Equal(t, deployment.ID, stored.DeploymentID)
	assert.Equal(t, 100.5, stored.QPS)
	assert.False(t, stored.LastUpdated.IsZero())
}

func TestInferenceOrchestrator_GetRecommendedReplicas(t *testing.T) {
	orchestrator := NewInferenceOrchestrator()
	ctx := context.Background()

	config := &ModelServingConfig{
		ModelID: "test-model",
	}
	deployment, _ := orchestrator.Deploy(ctx, config)

	// Test with no metrics
	replicas, reason := orchestrator.GetRecommendedReplicas(deployment.ID)
	assert.Equal(t, deployment.AutoscalerConfig.MinReplicas, replicas)
	assert.Equal(t, "no metrics available", reason)

	// Test with metrics
	metrics := &DeploymentMetrics{
		LatencyP95Ms: 600, // Above target of 500
		QueueDepth:   20,  // Above target of 10
	}
	orchestrator.UpdateMetrics(deployment.ID, metrics)

	replicas, reason = orchestrator.GetRecommendedReplicas(deployment.ID)
	assert.Greater(t, replicas, deployment.AutoscalerConfig.MinReplicas)
	assert.Contains(t, reason, "above target")
}

func TestRecommendGPUConfig(t *testing.T) {
	tests := []struct {
		name                string
		modelSizeB          float64
		quantization        QuantizationType
		targetLatencyMs     int64
		expectedGPUType     string
		expectedTensorParallel int
	}{
		{
			name:                "Small model FP16",
			modelSizeB:          7e9, // 7B params
			quantization:        QuantFP16,
			targetLatencyMs:     100,
			expectedGPUType:     "nvidia-l4",
			expectedTensorParallel: 1,
		},
		{
			name:                "Medium model INT8",
			modelSizeB:          30e9,
			quantization:        QuantINT8,
			targetLatencyMs:     200,
			expectedGPUType:     "nvidia-a100-80gb",
			expectedTensorParallel: 1,
		},
		{
			name:                "Large model FP16",
			modelSizeB:          70e9,
			quantization:        QuantFP16,
			targetLatencyMs:     100,
			expectedGPUType:     "nvidia-h100-80gb",
			expectedTensorParallel: 2,
		},
		{
			name:                "Very large model",
			modelSizeB:          200e9,
			quantization:        QuantFP16,
			targetLatencyMs:     200,
			expectedGPUType:     "nvidia-h100-80gb",
			expectedTensorParallel: 3, // ceil(200/80) + 1
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := RecommendGPUConfig(tt.modelSizeB, tt.quantization, tt.targetLatencyMs)
			assert.Equal(t, tt.expectedGPUType, config.GPUType)
			assert.Equal(t, tt.expectedTensorParallel, config.TensorParallel)
		})
	}
}

func TestEstimateModelMemory(t *testing.T) {
	tests := []struct {
		name         string
		sizeB        float64
		quant        QuantizationType
		minMemoryGB  float64
		maxMemoryGB  float64
	}{
		{
			name:        "FP16 model",
			sizeB:       7e9,
			quant:       QuantFP16,
			minMemoryGB: 7 * 2 * 1.2, // params * bytes * overhead
			maxMemoryGB: 7 * 2 * 1.2 + 1,
		},
		{
			name:        "INT8 model",
			sizeB:       7e9,
			quant:       QuantINT8,
			minMemoryGB: 7 * 1 * 1.2,
			maxMemoryGB: 7 * 1 * 1.2 + 1,
		},
		{
			name:        "INT4 model",
			sizeB:       7e9,
			quant:       QuantINT4,
			minMemoryGB: 7 * 0.5 * 1.2,
			maxMemoryGB: 7 * 0.5 * 1.2 + 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			memory := estimateModelMemory(tt.sizeB, tt.quant)
			assert.GreaterOrEqual(t, memory, tt.minMemoryGB)
			assert.LessOrEqual(t, memory/(1024*1024*1024), tt.maxMemoryGB)
		})
	}
}

func TestAnalyzeAndRecommend(t *testing.T) {
	deployment := &InferenceDeployment{
		Name: "test-deployment",
		ModelConfig: &ModelServingConfig{
			LoRAConfig: &LoRAConfig{
				Enabled:    true,
				MaxAdapters: 5,
				Adapters: []LoRAAdapter{
					{Name: "adapter-1"},
					{Name: "adapter-2"},
					{Name: "adapter-3"},
					{Name: "adapter-4"},
					{Name: "adapter-5"},
					{Name: "adapter-6"}, // More than max
				},
			},
		},
	}

	tests := []struct {
		name           string
		metrics        *DeploymentMetrics
		expectCount    int
		categories     []string
	}{
		{
			name: "High KV cache usage",
			metrics: &DeploymentMetrics{
				KVCacheUsage: 0.98,
			},
			expectCount: 1,
			categories:  []string{"memory"},
		},
		{
			name: "GPU underutilized",
			metrics: &DeploymentMetrics{
				GPUUtilization: 0.4,
				QueueDepth:     3,
			},
			expectCount: 1,
			categories:  []string{"efficiency"},
		},
		{
			name: "High GPU utilization",
			metrics: &DeploymentMetrics{
				GPUUtilization: 0.98,
			},
			expectCount: 1,
			categories:  []string{"capacity"},
		},
		{
			name: "High latency with queue",
			metrics: &DeploymentMetrics{
				LatencyP95Ms: 1200,
				QueueDepth:    15,
			},
			expectCount: 1,
			categories:  []string{"latency"},
		},
		{
			name: "High TTFT",
			metrics: &DeploymentMetrics{
				TTFTMs: 600,
			},
			expectCount: 1,
			categories:  []string{"latency"},
		},
		{
			name: "High error rate",
			metrics: &DeploymentMetrics{
				ErrorRate: 0.02,
			},
			expectCount: 1,
			categories:  []string{"reliability"},
		},
		{
			name: "Too many adapters",
			metrics: &DeploymentMetrics{},
			expectCount: 1,
			categories:  []string{"lora"},
		},
		{
			name: "Nil metrics",
			metrics: nil,
			expectCount: 0,
			categories: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recs := AnalyzeAndRecommend(deployment, tt.metrics)
			assert.Equal(t, tt.expectCount, len(recs))
			for i, rec := range recs {
				if i < len(tt.categories) {
					assert.Equal(t, tt.categories[i], rec.Category)
				}
				assert.NotEmpty(t, rec.Description)
				assert.NotEmpty(t, rec.Action)
				assert.NotEmpty(t, rec.Priority)
			}
		})
	}
}

func TestLoRAManager_New(t *testing.T) {
	config := &LoRAConfig{
		Enabled:     true,
		MaxAdapters: 10,
		AdapterRouting: AdapterRouteHeader,
	}

	manager := NewLoRAManager(config)

	assert.NotNil(t, manager)
	assert.Equal(t, config, manager.config)
	assert.NotNil(t, manager.loaded)
	assert.NotNil(t, manager.deployments)
}

func TestLoRAManager_GetAdapterForRequest(t *testing.T) {
	tests := []struct {
		name        string
		routing     AdapterRoutingMode
		headers     map[string]string
		params      map[string]string
		modelName   string
		defaultAdapter string
		expected    string
	}{
		{
			name:     "header routing",
			routing:  AdapterRouteHeader,
			headers:  map[string]string{"X-LoRA-Adapter": "adapter-a"},
			params:   map[string]string{},
			expected: "adapter-a",
		},
		{
			name:     "param routing with adapter",
			routing:  AdapterRouteParam,
			headers:  map[string]string{},
			params:   map[string]string{"adapter": "adapter-b"},
			expected: "adapter-b",
		},
		{
			name:     "param routing with lora",
			routing:  AdapterRouteParam,
			headers:  map[string]string{},
			params:   map[string]string{"lora": "adapter-c"},
			expected: "adapter-c",
		},
		{
			name:     "model routing",
			routing:  AdapterRouteModel,
			modelName: "llama-3:my-adapter",
			expected: "my-adapter",
		},
		{
			name:     "model routing no adapter",
			routing:  AdapterRouteModel,
			modelName: "llama-3",
			expected: "",
		},
		{
			name:        "default when no match",
			routing:     AdapterRouteHeader,
			headers:     map[string]string{},
			params:      map[string]string{},
			defaultAdapter: "default-adapter",
			expected:    "default-adapter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &LoRAConfig{
				AdapterRouting: tt.routing,
				DefaultAdapter: tt.defaultAdapter,
			}
			manager := NewLoRAManager(config)

			result := manager.GetAdapterForRequest(tt.headers, tt.params, tt.modelName)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetInferenceImage(t *testing.T) {
	tests := []struct {
		framework InferenceFramework
		expected  string
	}{
		{FrameworkVLLM, "vllm/vllm-openai:v0.6.0"},
		{FrameworkSGLang, "lmsysorg/sglang:latest"},
		{FrameworkTensorRTLLM, "nvcr.io/nvidia/tritonserver:24.10-trtllm-python-py3"},
		{FrameworkLMDeploy, "openmmlab/lmdeploy:latest"},
		{FrameworkTriton, "nvcr.io/nvidia/tritonserver:24.10-py3"},
		{FrameworkNIM, "nvcr.io/nim/meta/llama-3.1-8b-instruct:latest"},
		{FrameworkOllama, "ollama/ollama:latest"},
		{FrameworkKServe, "kserve/huggingfaceserver:latest"},
		{"unknown", "vllm/vllm-openai:v0.6.0"},
	}

	for _, tt := range tests {
		t.Run(string(tt.framework), func(t *testing.T) {
			result := getInferenceImage(tt.framework)
			assert.Equal(t, tt.expected, result)
		})
	}
}
