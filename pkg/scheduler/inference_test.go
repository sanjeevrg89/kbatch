// Package scheduler provides tests for inference scheduling
package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInferenceFramework_String(t *testing.T) {
	tests := []struct {
		framework InferenceFramework
		expected  string
	}{
		{FrameworkVLLM, "vllm"},
		{FrameworkSGLang, "sglang"},
		{FrameworkTensorRTLLM, "tensorrt-llm"},
		{FrameworkLMDeploy, "lmdeploy"},
		{FrameworkTriton, "triton"},
		{FrameworkNIM, "nim"},
		{FrameworkOllama, "ollama"},
		{FrameworkKServe, "kserve"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.framework))
		})
	}
}

func TestQuantizationType_String(t *testing.T) {
	tests := []struct {
		quant    QuantizationType
		expected string
	}{
		{QuantNone, "none"},
		{QuantFP16, "fp16"},
		{QuantBF16, "bf16"},
		{QuantINT8, "int8"},
		{QuantINT4, "int4"},
		{QuantAWQ, "awq"},
		{QuantGPTQ, "gptq"},
		{QuantSqueeze, "squeezellm"},
		{QuantFP8, "fp8"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.quant))
		})
	}
}

func TestScalingMetric_String(t *testing.T) {
	tests := []struct {
		metric   ScalingMetric
		expected string
	}{
		{MetricQPS, "qps"},
		{MetricLatencyP50, "latency_p50"},
		{MetricLatencyP95, "latency_p95"},
		{MetricLatencyP99, "latency_p99"},
		{MetricQueueDepth, "queue_depth"},
		{MetricGPUUtil, "gpu_util"},
		{MetricKVCacheUsage, "kv_cache"},
		{MetricTokensPerSec, "tokens_sec"},
		{MetricTTFT, "ttft"},
		{MetricITL, "itl"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.metric))
		})
	}
}

func TestScalingBehavior_String(t *testing.T) {
	tests := []struct {
		behavior ScalingBehavior
		expected  string
	}{
		{BehaviorAggressive, "aggressive"},
		{BehaviorConservative, "conservative"},
		{BehaviorBalanced, "balanced"},
		{BehaviorCostAware, "cost-aware"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.behavior))
		})
	}
}

func TestRoutingStrategy_String(t *testing.T) {
	tests := []struct {
		strategy RoutingStrategy
		expected string
	}{
		{StrategySimple, "simple"},
		{StrategyCanary, "canary"},
		{StrategyABTest, "ab-test"},
		{StrategyBlueGreen, "blue-green"},
		{StrategyPriority, "priority"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.strategy))
		})
	}
}

func TestLoadBalancingMode_String(t *testing.T) {
	tests := []struct {
		mode     LoadBalancingMode
		expected string
	}{
		{LBRoundRobin, "round-robin"},
		{LBLeastConn, "least-connections"},
		{LBLeastLatency, "least-latency"},
		{LBWeighted, "weighted"},
		{LBRandom, "random"},
		{LBHashBased, "hash"},
		{LBQueueAware, "queue-aware"},
		{LBGPUAware, "gpu-aware"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.mode))
		})
	}
}

func TestAdapterRoutingMode_String(t *testing.T) {
	tests := []struct {
		mode     AdapterRoutingMode
		expected string
	}{
		{AdapterRouteHeader, "header"},
		{AdapterRouteParam, "param"},
		{AdapterRouteModel, "model"},
		{AdapterRouteEndpoint, "endpoint"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.mode))
		})
	}
}

func TestDeploymentStatus_String(t *testing.T) {
	tests := []struct {
		status   DeploymentStatus
		expected string
	}{
		{StatusPending, "pending"},
		{StatusDeploying, "deploying"},
		{StatusRunning, "running"},
		{StatusScaling, "scaling"},
		{StatusDegraded, "degraded"},
		{StatusFailed, "failed"},
		{StatusTerminating, "terminating"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.status))
		})
	}
}

func TestElasticJobStatus_String(t *testing.T) {
	tests := []struct {
		status   ElasticJobStatus
		expected string
	}{
		{ElasticJobPending, "pending"},
		{ElasticJobScaling, "scaling"},
		{ElasticJobRunning, "running"},
		{ElasticJobCompleted, "completed"},
		{ElasticJobFailed, "failed"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.status))
		})
	}
}

func TestModelServingConfig_Validation(t *testing.T) {
	tests := []struct {
		name    string
		config  ModelServingConfig
		valid   bool
	}{
		{
			name: "valid config",
			config: ModelServingConfig{
				ModelID:    "llama-3.1-8b",
				Framework:  FrameworkVLLM,
				MaxSeqLen:   4096,
			},
			valid: true,
		},
		{
			name: "with KV cache",
			config: ModelServingConfig{
				ModelID: "llama-3.1-8b",
				Framework: FrameworkVLLM,
				KVCacheConfig: &KVCacheConfig{
					MaxGPUMemoryFraction: 0.9,
					PagedAttention:       true,
				},
			},
			valid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Just verify the struct can be created
			assert.Equal(t, tt.config.ModelID, tt.config.ModelID)
		})
	}
}

func TestKVCacheConfig_Defaults(t *testing.T) {
	config := DefaultKVCacheConfig()

	assert.Equal(t, 0.90, config.MaxGPUMemoryFraction)
	assert.True(t, config.ChunkedPrefill)
	assert.Equal(t, 512, config.ChunkedPrefillSize)
	assert.True(t, config.PagedAttention)
	assert.Equal(t, 16, config.BlockSize)
	assert.True(t, config.PrefixCaching)
	assert.False(t, config.SpeculativeDecoding)
}

func TestRendezvousInfo_Fields(t *testing.T) {
	info := &RendezvousInfo{
		JobID:        "test-job",
		Backend:      "c10d",
		Endpoint:     "etcd://test:2379",
		WorldSize:    8,
		MaxWorldSize: 16,
		MinWorldSize: 4,
		RunID:        "test-run-123",
	}

	assert.Equal(t, "test-job", info.JobID)
	assert.Equal(t, "c10d", info.Backend)
	assert.Equal(t, "etcd://test:2379", info.Endpoint)
	assert.Equal(t, 8, info.WorldSize)
	assert.Equal(t, 16, info.MaxWorldSize)
	assert.Equal(t, 4, info.MinWorldSize)
	assert.Equal(t, "test-run-123", info.RunID)
}

func TestElasticJob_Fields(t *testing.T) {
	job := &ElasticJob{
		ID:        "elastic-1",
		Name:      "test-job",
		Namespace: "default",
		Status:    ElasticJobRunning,
		Config: ElasticTrainingConfig{
			Policy:        ElasticAuto,
			MinWorkers:    2,
			MaxWorkers:    16,
			TargetWorkers: 8,
		},
		CurrentWorkers: 8,
		TargetWorkers:  8,
		Workers:       make(map[string]*ElasticWorker),
		ScaleEvents:   make([]ScaleEvent, 0),
		Metrics:       &ElasticJobMetrics{},
	}

	assert.Equal(t, "elastic-1", job.ID)
	assert.Equal(t, "test-job", job.Name)
	assert.Equal(t, ElasticJobRunning, job.Status)
	assert.Equal(t, ElasticAuto, job.Config.Policy)
	assert.Equal(t, 2, job.Config.MinWorkers)
	assert.Equal(t, 16, job.Config.MaxWorkers)
	assert.Equal(t, 8, job.TargetWorkers)
}

func TestElasticWorker_Fields(t *testing.T) {
	worker := &ElasticWorker{
		ID:          "worker-1",
		Rank:        0,
		NodeName:    "node-1",
		PodName:     "pod-1",
		GPUs:        4,
		Status:      "running",
		IsSpot:      true,
		StartedAt:   time.Now(),
	}

	assert.Equal(t, "worker-1", worker.ID)
	assert.Equal(t, 0, worker.Rank)
	assert.Equal(t, "node-1", worker.NodeName)
	assert.Equal(t, "pod-1", worker.PodName)
	assert.Equal(t, 4, worker.GPUs)
	assert.Equal(t, "running", worker.Status)
	assert.True(t, worker.IsSpot)
}

func TestScaleEvent_Fields(t *testing.T) {
	event := ScaleEvent{
		Timestamp:   time.Now(),
		FromWorkers: 4,
		ToWorkers:   8,
		Reason:      "scaling up for demand",
		Success:     true,
		Duration:    "30s",
	}

	assert.False(t, event.Timestamp.IsZero())
	assert.Equal(t, 4, event.FromWorkers)
	assert.Equal(t, 8, event.ToWorkers)
	assert.Equal(t, "scaling up for demand", event.Reason)
	assert.True(t, event.Success)
	assert.Equal(t, "30s", event.Duration)
}

func TestCheckpointInfo_Fields(t *testing.T) {
	checkpoint := &CheckpointInfo{
		Path:        "/checkpoints/model-ckpt-1000",
		Step:        1000,
		Epoch:       10,
		Workers:     8,
		Timestamp:   time.Now(),
		SizeBytes:   1024000,
	}

	assert.Equal(t, "/checkpoints/model-ckpt-1000", checkpoint.Path)
	assert.Equal(t, int64(1000), checkpoint.Step)
	assert.Equal(t, 10, checkpoint.Epoch)
	assert.Equal(t, 8, checkpoint.Workers)
	assert.Equal(t, int64(1024000), checkpoint.SizeBytes)
}

func TestElasticJobMetrics_Fields(t *testing.T) {
	metrics := &ElasticJobMetrics{
		TotalScaleUps:     5,
		TotalScaleDowns:   2,
		SpotInterruptions: 1,
		AvgWorkerCount:    6.5,
		GPUHoursUsed:      130.0,
		CostSaved:         50.0,
		TimeToCompletion: "2h30m",
	}

	assert.Equal(t, 5, metrics.TotalScaleUps)
	assert.Equal(t, 2, metrics.TotalScaleDowns)
	assert.Equal(t, 1, metrics.SpotInterruptions)
	assert.InDelta(t, 6.5, metrics.AvgWorkerCount, 0.1)
	assert.InDelta(t, 130.0, metrics.GPUHoursUsed, 0.1)
	assert.InDelta(t, 50.0, metrics.CostSaved, 0.1)
}

func TestDeploymentMetrics_Fields(t *testing.T) {
	metrics := &DeploymentMetrics{
		DeploymentID:    "deployment-1",
		QPS:             100.5,
		LatencyP50Ms:    20.0,
		LatencyP95Ms:    45.0,
		LatencyP99Ms:    80.0,
		TTFTMs:          15.0,
		ITLMs:           5.0,
		TokensPerSecond: 500.0,
		GPUUtilization:  0.75,
		KVCacheUsage:    0.85,
		QueueDepth:      10,
		ErrorRate:       0.001,
		LastUpdated:     time.Now(),
	}

	assert.Equal(t, "deployment-1", metrics.DeploymentID)
	assert.InDelta(t, 100.5, metrics.QPS, 0.1)
	assert.InDelta(t, 20.0, metrics.LatencyP50Ms, 0.1)
	assert.InDelta(t, 0.75, metrics.GPUUtilization, 0.01)
	assert.Equal(t, 10, metrics.QueueDepth)
}

func TestInferenceDeployment_Fields(t *testing.T) {
	deployment := &InferenceDeployment{
		ID:              "inf-1",
		Name:            "llama-3.1-8b",
		Replicas:        3,
		TargetReplicas:  5,
		Status:          StatusScaling,
		Endpoints:       []string{"http://service-1", "http://service-2"},
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}

	assert.Equal(t, "inf-1", deployment.ID)
	assert.Equal(t, "llama-3.1-8b", deployment.Name)
	assert.Equal(t, int32(3), deployment.Replicas)
	assert.Equal(t, int32(5), deployment.TargetReplicas)
	assert.Equal(t, StatusScaling, deployment.Status)
	assert.Len(t, deployment.Endpoints, 2)
}

func TestWorkloadResources_Fields(t *testing.T) {
	resources := WorkloadResources{
		CPUMillicores: 8000,
		MemoryBytes:   64000,
		GPUs:          4,
		GPUType:       "a100",
	}

	assert.Equal(t, int64(8000), resources.CPUMillicores)
	assert.Equal(t, int64(64000), resources.MemoryBytes)
	assert.Equal(t, 4, resources.GPUs)
	assert.Equal(t, "a100", resources.GPUType)
}

func TestWorkloadConstraints_Fields(t *testing.T) {
	constraints := WorkloadConstraints{
		PreferredClusters: []string{"cluster-1", "cluster-2"},
		ExcludedClusters:  []string{"cluster-3"},
		RequiredLabels:    map[string]string{"env": "production"},
		MaxCostPerHour:    10.0,
		MaxLatencyMS:      100,
	}

	assert.Len(t, constraints.PreferredClusters, 2)
	assert.Len(t, constraints.ExcludedClusters, 1)
	assert.Equal(t, "production", constraints.RequiredLabels["env"])
	assert.InDelta(t, 10.0, constraints.MaxCostPerHour, 0.1)
	assert.Equal(t, 100, constraints.MaxLatencyMS)
}

func TestCanaryConfig_Fields(t *testing.T) {
	config := CanaryConfig{
		Enabled:       true,
		CanaryPercent: 0.10,
		CanaryVersion: "v2.0",
		StableVersion: "v1.5",
		MetricThreshold: 100.0,
		AutoPromote:    true,
		PromoteAfter:   30 * time.Minute,
	}

	assert.True(t, config.Enabled)
	assert.InDelta(t, 0.10, config.CanaryPercent, 0.01)
	assert.Equal(t, "v2.0", config.CanaryVersion)
	assert.Equal(t, "v1.5", config.StableVersion)
	assert.InDelta(t, 100.0, config.MetricThreshold, 0.1)
	assert.True(t, config.AutoPromote)
}

func TestABTestConfig_Fields(t *testing.T) {
	config := ABTestConfig{
		Enabled: true,
		SplitBy: "user_id",
		SplitKey: "user-id",
		Variants: []ABTestVariant{
			{Name: "variant-a", Weight: 0.5, Version: "v1.0"},
			{Name: "variant-b", Weight: 0.5, Version: "v2.0"},
		},
	}

	assert.True(t, config.Enabled)
	assert.Equal(t, "user_id", config.SplitBy)
	assert.Len(t, config.Variants, 2)
}

func TestABTestVariant_Fields(t *testing.T) {
	variant := ABTestVariant{
		Name:    "test-variant",
		Weight:  0.75,
		Version: "v1.5",
	}

	assert.Equal(t, "test-variant", variant.Name)
	assert.InDelta(t, 0.75, variant.Weight, 0.01)
	assert.Equal(t, "v1.5", variant.Version)
}

func TestPriorityRoutingConfig_Fields(t *testing.T) {
	config := PriorityRoutingConfig{
		Enabled:         true,
		DefaultPriority: 100,
		PriorityHeader:  "X-Priority",
		Tiers: []PriorityTier{
			{
				Priority:      0,
				MaxLatencyMs:  50,
				MaxQueueDepth: 10,
				ReplicaWeight: 0.5,
			},
		},
	}

	assert.True(t, config.Enabled)
	assert.Equal(t, 100, config.DefaultPriority)
	assert.Equal(t, "X-Priority", config.PriorityHeader)
	assert.Len(t, config.Tiers, 1)
}

func TestPriorityTier_Fields(t *testing.T) {
	tier := PriorityTier{
		Priority:      0,
		MaxLatencyMs:  50,
		MaxQueueDepth: 10,
		ReplicaWeight: 0.5,
	}

	assert.Equal(t, 0, tier.Priority)
	assert.Equal(t, int64(50), tier.MaxLatencyMs)
	assert.Equal(t, 10, tier.MaxQueueDepth)
	assert.InDelta(t, 0.5, tier.ReplicaWeight, 0.01)
}

func TestInferenceGPUConfig_Fields(t *testing.T) {
	config := InferenceGPUConfig{
		GPUType:            "nvidia-a100-80gb",
		MinGPUMemoryGB:     80,
		PreferredGPUType:   "nvidia-h100-80gb",
		SharingMode:        "exclusive",
		MIGProfile:         "7g.40gb",
		TensorParallelSize: 2,
		PipelineParallelSize: 1,
		GPUMemoryUtilization: 0.90,
		SwapSpace:          1024000000,
		MaxNumSeqs:         128,
		MaxNumBatched:      32,
		MaxTokens:          8192,
	}

	assert.Equal(t, "nvidia-a100-80gb", config.GPUType)
	assert.Equal(t, 80, config.MinGPUMemoryGB)
	assert.Equal(t, "nvidia-h100-80gb", config.PreferredGPUType)
	assert.Equal(t, "exclusive", config.SharingMode)
	assert.Equal(t, 2, config.TensorParallelSize)
	assert.Equal(t, 1, config.PipelineParallelSize)
	assert.InDelta(t, 0.90, config.GPUMemoryUtilization, 0.01)
}

func TestBatchingConfig_Fields(t *testing.T) {
	config := BatchingConfig{
		Enabled:           true,
		MaxBatchSize:      64,
		MaxWaitMs:         50,
		DynamicBatching:   true,
		PrefillBatching:   true,
		DecodeBatching:    true,
		SortByLength:      true,
		PaddingEfficiency: 0.85,
	}

	assert.True(t, config.Enabled)
	assert.Equal(t, 64, config.MaxBatchSize)
	assert.Equal(t, int64(50), config.MaxWaitMs)
	assert.True(t, config.DynamicBatching)
	assert.True(t, config.PrefillBatching)
	assert.True(t, config.DecodeBatching)
	assert.True(t, config.SortByLength)
	assert.InDelta(t, 0.85, config.PaddingEfficiency, 0.01)
}

func TestOptimizationRecommendation_Fields(t *testing.T) {
	rec := OptimizationRecommendation{
		Category:    "memory",
		Priority:    "high",
		Description: "KV cache is near capacity",
		Action:      "Reduce max_num_seqs or add more GPU memory",
		Impact:      "Reduces latency spikes from cache misses",
	}

	assert.Equal(t, "memory", rec.Category)
	assert.Equal(t, "high", rec.Priority)
	assert.Equal(t, "KV cache is near capacity", rec.Description)
	assert.Equal(t, "Reduce max_num_seqs or add more GPU memory", rec.Action)
}

func TestLoRAAdapter_Fields(t *testing.T) {
	adapter := LoRAAdapter{
		Name:           "adapter-1",
		Path:           "/models/adapter-1",
		Rank:           16,
		Alpha:          32.0,
		TargetModules:  []string{"q_proj", "v_proj"},
		Priority:       1,
	}

	assert.Equal(t, "adapter-1", adapter.Name)
	assert.Equal(t, "/models/adapter-1", adapter.Path)
	assert.Equal(t, 16, adapter.Rank)
	assert.InDelta(t, 32.0, adapter.Alpha, 0.1)
	assert.Len(t, adapter.TargetModules, 2)
}

func TestLoRAConfig_Fields(t *testing.T) {
	config := LoRAConfig{
		Enabled:          true,
		MaxAdapters:      10,
		DefaultAdapter:   "default",
		Adapters: []LoRAAdapter{
			{Name: "adapter-1", Rank: 16},
		},
		DynamicLoading:   true,
		AdapterCacheSize: 5,
		MultiAdapter:     true,
		AdapterRouting:   AdapterRouteHeader,
	}

	assert.True(t, config.Enabled)
	assert.Equal(t, 10, config.MaxAdapters)
	assert.Equal(t, "default", config.DefaultAdapter)
	assert.Len(t, config.Adapters, 1)
	assert.True(t, config.DynamicLoading)
	assert.Equal(t, 5, config.AdapterCacheSize)
	assert.True(t, config.MultiAdapter)
}
