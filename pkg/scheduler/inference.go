// Package scheduler provides inference orchestration optimizations.
// This is complementary to Forecaster (100% AI inference) - focuses on
// Kubernetes-level orchestration, autoscaling policies, and model management.
package scheduler

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// =============================================================================
// Inference Autoscaling Policies
// =============================================================================

// ScalingMetric defines what metric drives autoscaling
type ScalingMetric string

const (
	MetricQPS          ScalingMetric = "qps"           // Queries per second
	MetricLatencyP50   ScalingMetric = "latency_p50"   // 50th percentile latency
	MetricLatencyP95   ScalingMetric = "latency_p95"   // 95th percentile latency
	MetricLatencyP99   ScalingMetric = "latency_p99"   // 99th percentile latency
	MetricQueueDepth   ScalingMetric = "queue_depth"   // Pending requests in queue
	MetricGPUUtil      ScalingMetric = "gpu_util"      // GPU utilization %
	MetricKVCacheUsage ScalingMetric = "kv_cache"      // KV cache memory usage %
	MetricTokensPerSec ScalingMetric = "tokens_sec"    // Output tokens per second
	MetricTTFT         ScalingMetric = "ttft"          // Time to first token
	MetricITL          ScalingMetric = "itl"           // Inter-token latency
)

// AutoscalerConfig configures the inference autoscaler
type AutoscalerConfig struct {
	Enabled           bool             `json:"enabled"`
	MinReplicas       int32            `json:"minReplicas"`
	MaxReplicas       int32            `json:"maxReplicas"`
	Metrics           []MetricTarget   `json:"metrics"`
	ScaleUpCooldown   time.Duration    `json:"scaleUpCooldown"`
	ScaleDownCooldown time.Duration    `json:"scaleDownCooldown"`
	ScaleUpRate       float64          `json:"scaleUpRate"`   // Max % increase per scale event
	ScaleDownRate     float64          `json:"scaleDownRate"` // Max % decrease per scale event
	Behavior          ScalingBehavior  `json:"behavior"`
}

// MetricTarget defines a scaling target for a specific metric
type MetricTarget struct {
	Metric    ScalingMetric `json:"metric"`
	Target    float64       `json:"target"`    // Target value
	Tolerance float64       `json:"tolerance"` // Acceptable deviation (0.1 = 10%)
}

// ScalingBehavior controls how scaling happens
type ScalingBehavior string

const (
	BehaviorAggressive   ScalingBehavior = "aggressive"   // Scale up fast, scale down slow
	BehaviorConservative ScalingBehavior = "conservative" // Scale up slow, scale down slow
	BehaviorBalanced     ScalingBehavior = "balanced"     // Balanced approach
	BehaviorCostAware    ScalingBehavior = "cost-aware"   // Minimize cost, tolerate latency
)

// DefaultInferenceAutoscaler returns a sensible default configuration
func DefaultInferenceAutoscaler() *AutoscalerConfig {
	return &AutoscalerConfig{
		Enabled:     true,
		MinReplicas: 1,
		MaxReplicas: 10,
		Metrics: []MetricTarget{
			{Metric: MetricLatencyP95, Target: 500, Tolerance: 0.1},  // 500ms p95
			{Metric: MetricQueueDepth, Target: 10, Tolerance: 0.2},   // 10 pending requests
			{Metric: MetricGPUUtil, Target: 80, Tolerance: 0.1},      // 80% GPU util
		},
		ScaleUpCooldown:   30 * time.Second,
		ScaleDownCooldown: 5 * time.Minute,
		ScaleUpRate:       1.0,  // Can double replicas
		ScaleDownRate:     0.25, // Can reduce by 25%
		Behavior:          BehaviorBalanced,
	}
}

// =============================================================================
// Model Serving Configuration
// =============================================================================

// ModelServingConfig defines how a model should be served
type ModelServingConfig struct {
	ModelID          string                 `json:"modelId"`
	ModelPath        string                 `json:"modelPath"`
	Framework        InferenceFramework     `json:"framework"`
	Quantization     QuantizationType       `json:"quantization,omitempty"`
	TensorParallel   int                    `json:"tensorParallel,omitempty"`
	PipelineParallel int                    `json:"pipelineParallel,omitempty"`
	MaxBatchSize     int                    `json:"maxBatchSize,omitempty"`
	MaxSeqLen        int                    `json:"maxSeqLen,omitempty"`
	KVCacheConfig    *KVCacheConfig         `json:"kvCache,omitempty"`
	LoRAConfig       *LoRAConfig            `json:"lora,omitempty"`
	RoutingConfig    *RoutingConfig         `json:"routing,omitempty"`
	GPUConfig        *InferenceGPUConfig    `json:"gpu,omitempty"`
}

// InferenceFramework defines the inference engine (2026)
type InferenceFramework string

const (
	// Production Inference Engines (2026)
	FrameworkVLLM       InferenceFramework = "vllm"        // PagedAttention, continuous batching
	FrameworkSGLang     InferenceFramework = "sglang"      // RadixAttention, structured generation
	FrameworkTensorRTLLM InferenceFramework = "tensorrt-llm" // NVIDIA optimized
	FrameworkLMDeploy   InferenceFramework = "lmdeploy"    // TurboMind backend
	FrameworkTriton     InferenceFramework = "triton"      // NVIDIA Triton Server
	FrameworkNIM        InferenceFramework = "nim"         // NVIDIA NIM microservices
	FrameworkOllama     InferenceFramework = "ollama"      // llama.cpp backend
	FrameworkKServe     InferenceFramework = "kserve"      // KServe/ModelMesh
)

// QuantizationType defines model quantization
type QuantizationType string

const (
	QuantNone    QuantizationType = "none"
	QuantFP16    QuantizationType = "fp16"
	QuantBF16    QuantizationType = "bf16"
	QuantINT8    QuantizationType = "int8"
	QuantINT4    QuantizationType = "int4"
	QuantAWQ     QuantizationType = "awq"
	QuantGPTQ    QuantizationType = "gptq"
	QuantSqueeze QuantizationType = "squeezellm"
	QuantFP8     QuantizationType = "fp8"
)

// =============================================================================
// KV Cache Orchestration (not implementation - that's in inference engine)
// =============================================================================

// KVCacheConfig configures KV cache at orchestration level
type KVCacheConfig struct {
	// Memory allocation strategy
	MaxGPUMemoryFraction float64 `json:"maxGpuMemoryFraction"` // 0.9 = 90% for KV cache

	// Prefill/chunked prefill settings (orchestration hints)
	ChunkedPrefill      bool `json:"chunkedPrefill"`
	ChunkedPrefillSize  int  `json:"chunkedPrefillSize,omitempty"`

	// PagedAttention configuration
	PagedAttention bool `json:"pagedAttention"`
	BlockSize      int  `json:"blockSize,omitempty"` // 16 or 32 typically

	// Prefix caching (for common system prompts)
	PrefixCaching bool `json:"prefixCaching"`

	// Speculative decoding
	SpeculativeDecoding   bool   `json:"speculativeDecoding"`
	DraftModel            string `json:"draftModel,omitempty"`
	NumSpeculativeTokens  int    `json:"numSpeculativeTokens,omitempty"`
}

// DefaultKVCacheConfig returns optimized KV cache settings
func DefaultKVCacheConfig() *KVCacheConfig {
	return &KVCacheConfig{
		MaxGPUMemoryFraction: 0.90,
		ChunkedPrefill:       true,
		ChunkedPrefillSize:   512,
		PagedAttention:       true,
		BlockSize:            16,
		PrefixCaching:        true,
		SpeculativeDecoding:  false, // Enable when draft model available
	}
}

// =============================================================================
// LoRA Adapter Management
// =============================================================================

// LoRAConfig configures LoRA adapter serving
type LoRAConfig struct {
	Enabled           bool              `json:"enabled"`
	MaxAdapters       int               `json:"maxAdapters"`       // Max adapters to keep loaded
	DefaultAdapter    string            `json:"defaultAdapter,omitempty"`
	Adapters          []LoRAAdapter     `json:"adapters,omitempty"`
	DynamicLoading    bool              `json:"dynamicLoading"`    // Load adapters on-demand
	AdapterCacheSize  int               `json:"adapterCacheSize"`  // LRU cache size
	MultiAdapter      bool              `json:"multiAdapter"`      // Serve multiple adapters
	AdapterRouting    AdapterRoutingMode `json:"adapterRouting"`
}

// LoRAAdapter represents a single LoRA adapter
type LoRAAdapter struct {
	Name        string  `json:"name"`
	Path        string  `json:"path"`
	Rank        int     `json:"rank,omitempty"`        // LoRA rank (8, 16, 32, 64)
	Alpha       float64 `json:"alpha,omitempty"`       // Scaling factor
	TargetModules []string `json:"targetModules,omitempty"` // Which layers to adapt
	Priority    int     `json:"priority,omitempty"`    // Loading priority
}

// AdapterRoutingMode defines how requests are routed to adapters
type AdapterRoutingMode string

const (
	AdapterRouteHeader    AdapterRoutingMode = "header"     // X-LoRA-Adapter header
	AdapterRouteParam     AdapterRoutingMode = "param"      // Query parameter
	AdapterRouteModel     AdapterRoutingMode = "model"      // Model name includes adapter
	AdapterRouteEndpoint  AdapterRoutingMode = "endpoint"   // Separate endpoints per adapter
)

// LoRAManager manages LoRA adapters for an inference deployment
type LoRAManager struct {
	mu          sync.RWMutex
	config      *LoRAConfig
	loaded      map[string]*LoRAAdapter
	loadOrder   []string // LRU order
	deployments map[string][]string // deployment -> loaded adapters
}

// NewLoRAManager creates a new LoRA manager
func NewLoRAManager(config *LoRAConfig) *LoRAManager {
	return &LoRAManager{
		config:      config,
		loaded:      make(map[string]*LoRAAdapter),
		loadOrder:   make([]string, 0),
		deployments: make(map[string][]string),
	}
}

// GetAdapterForRequest determines which adapter to use
func (m *LoRAManager) GetAdapterForRequest(headers map[string]string, params map[string]string, modelName string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	switch m.config.AdapterRouting {
	case AdapterRouteHeader:
		if adapter, ok := headers["X-LoRA-Adapter"]; ok {
			return adapter
		}
	case AdapterRouteParam:
		if adapter, ok := params["adapter"]; ok {
			return adapter
		}
		if adapter, ok := params["lora"]; ok {
			return adapter
		}
	case AdapterRouteModel:
		// Parse adapter from model name: "llama-7b:my-adapter"
		return parseAdapterFromModel(modelName)
	}

	return m.config.DefaultAdapter
}

func parseAdapterFromModel(modelName string) string {
	// Model format: "base-model:adapter-name"
	for i := len(modelName) - 1; i >= 0; i-- {
		if modelName[i] == ':' {
			return modelName[i+1:]
		}
	}
	return ""
}

// =============================================================================
// Request Routing
// =============================================================================

// RoutingConfig configures request routing for inference
type RoutingConfig struct {
	Strategy        RoutingStrategy       `json:"strategy"`
	LoadBalancing   LoadBalancingMode     `json:"loadBalancing"`
	StickySession   bool                  `json:"stickySession"`   // Route same user to same replica
	SessionTimeout  time.Duration         `json:"sessionTimeout,omitempty"`
	CanaryConfig    *CanaryConfig         `json:"canary,omitempty"`
	ABTestConfig    *ABTestConfig         `json:"abTest,omitempty"`
	PriorityRouting *PriorityRoutingConfig `json:"priority,omitempty"`
}

// RoutingStrategy defines the overall routing approach
type RoutingStrategy string

const (
	StrategySimple    RoutingStrategy = "simple"     // Basic load balancing
	StrategyCanary    RoutingStrategy = "canary"     // Canary deployment
	StrategyABTest    RoutingStrategy = "ab-test"    // A/B testing
	StrategyBlueGreen RoutingStrategy = "blue-green" // Blue-green deployment
	StrategyPriority  RoutingStrategy = "priority"   // Priority-based routing
)

// LoadBalancingMode defines load balancing algorithm
type LoadBalancingMode string

const (
	LBRoundRobin     LoadBalancingMode = "round-robin"
	LBLeastConn      LoadBalancingMode = "least-connections"
	LBLeastLatency   LoadBalancingMode = "least-latency"
	LBWeighted       LoadBalancingMode = "weighted"
	LBRandom         LoadBalancingMode = "random"
	LBHashBased      LoadBalancingMode = "hash"          // Consistent hashing
	LBQueueAware     LoadBalancingMode = "queue-aware"   // Based on queue depth
	LBGPUAware       LoadBalancingMode = "gpu-aware"     // Based on GPU utilization
)

// CanaryConfig for canary deployments
type CanaryConfig struct {
	Enabled         bool    `json:"enabled"`
	CanaryPercent   float64 `json:"canaryPercent"`   // % of traffic to canary
	CanaryVersion   string  `json:"canaryVersion"`
	StableVersion   string  `json:"stableVersion"`
	MetricThreshold float64 `json:"metricThreshold"` // Latency threshold to rollback
	AutoPromote     bool    `json:"autoPromote"`     // Auto-promote if successful
	PromoteAfter    time.Duration `json:"promoteAfter,omitempty"`
}

// ABTestConfig for A/B testing
type ABTestConfig struct {
	Enabled    bool               `json:"enabled"`
	Variants   []ABTestVariant    `json:"variants"`
	SplitBy    string             `json:"splitBy"` // "random", "user_id", "header"
	SplitKey   string             `json:"splitKey,omitempty"`
}

// ABTestVariant represents a test variant
type ABTestVariant struct {
	Name    string  `json:"name"`
	Weight  float64 `json:"weight"` // 0.0 - 1.0
	Version string  `json:"version"`
}

// PriorityRoutingConfig for priority-based routing
type PriorityRoutingConfig struct {
	Enabled        bool              `json:"enabled"`
	DefaultPriority int              `json:"defaultPriority"`
	PriorityHeader string            `json:"priorityHeader"` // Header to read priority from
	Tiers          []PriorityTier    `json:"tiers"`
}

// PriorityTier defines a priority tier
type PriorityTier struct {
	Priority      int     `json:"priority"`      // 0 = highest
	MaxLatencyMs  int64   `json:"maxLatencyMs"`  // SLA target
	MaxQueueDepth int     `json:"maxQueueDepth"` // Max queue before rejecting
	ReplicaWeight float64 `json:"replicaWeight"` // % of replicas for this tier
}

// =============================================================================
// GPU Configuration for Inference
// =============================================================================

// InferenceGPUConfig configures GPU usage for inference
type InferenceGPUConfig struct {
	// GPU type requirements
	GPUType          string `json:"gpuType,omitempty"`          // e.g., "nvidia-a100-80gb"
	MinGPUMemoryGB   int    `json:"minGpuMemoryGb,omitempty"`   // Minimum VRAM
	PreferredGPUType string `json:"preferredGpuType,omitempty"` // Preferred but not required

	// GPU sharing for inference (MIG, time-slicing)
	SharingMode      string `json:"sharingMode,omitempty"` // "exclusive", "mig", "time-slice"
	MIGProfile       string `json:"migProfile,omitempty"`  // e.g., "3g.40gb"

	// Multi-GPU configuration
	TensorParallelSize   int `json:"tensorParallelSize,omitempty"`
	PipelineParallelSize int `json:"pipelineParallelSize,omitempty"`

	// GPU memory management
	GPUMemoryUtilization float64 `json:"gpuMemoryUtilization,omitempty"` // 0.0 - 1.0
	SwapSpace            int64   `json:"swapSpace,omitempty"`            // CPU memory for swap

	// Continuous batching settings
	MaxNumSeqs      int `json:"maxNumSeqs,omitempty"`      // Max concurrent sequences
	MaxNumBatched   int `json:"maxNumBatched,omitempty"`   // Max batch size
	MaxTokens       int `json:"maxTokens,omitempty"`       // Max tokens per batch
}

// RecommendGPUConfig recommends GPU configuration based on model
func RecommendGPUConfig(modelSizeB float64, quantization QuantizationType, targetLatencyMs int64) *InferenceGPUConfig {
	// Estimate memory requirements
	memoryGB := estimateModelMemory(modelSizeB, quantization)

	config := &InferenceGPUConfig{
		GPUMemoryUtilization: 0.90,
	}

	// GPU selection based on model size
	switch {
	case memoryGB <= 16:
		config.GPUType = "nvidia-l4"
		config.MinGPUMemoryGB = 24
		config.TensorParallelSize = 1
	case memoryGB <= 40:
		config.GPUType = "nvidia-a10g"
		config.PreferredGPUType = "nvidia-a100-40gb"
		config.MinGPUMemoryGB = 40
		config.TensorParallelSize = 1
	case memoryGB <= 80:
		config.GPUType = "nvidia-a100-80gb"
		config.PreferredGPUType = "nvidia-h100-80gb"
		config.MinGPUMemoryGB = 80
		config.TensorParallelSize = 1
	case memoryGB <= 160:
		config.GPUType = "nvidia-h100-80gb"
		config.MinGPUMemoryGB = 80
		config.TensorParallelSize = 2
	default:
		config.GPUType = "nvidia-h100-80gb"
		config.MinGPUMemoryGB = 80
		config.TensorParallelSize = int(memoryGB/80) + 1
	}

	// Latency-based tuning
	if targetLatencyMs < 100 {
		// Ultra-low latency: prefer H100, enable speculative decoding
		config.PreferredGPUType = "nvidia-h100-80gb"
		config.MaxNumBatched = 4 // Smaller batches for lower latency
	} else if targetLatencyMs < 500 {
		// Low latency
		config.MaxNumBatched = 16
	} else {
		// Throughput-optimized
		config.MaxNumBatched = 64
	}

	return config
}

func estimateModelMemory(sizeB float64, quant QuantizationType) float64 {
	// Memory = params * bytes_per_param + overhead
	var bytesPerParam float64
	switch quant {
	case QuantFP16, QuantBF16:
		bytesPerParam = 2
	case QuantINT8:
		bytesPerParam = 1
	case QuantINT4, QuantAWQ, QuantGPTQ:
		bytesPerParam = 0.5
	case QuantFP8:
		bytesPerParam = 1
	default:
		bytesPerParam = 2 // Assume FP16
	}

	// Model memory + KV cache overhead (roughly 20%)
	modelMemory := sizeB * bytesPerParam * 1.2
	return modelMemory
}

// =============================================================================
// Inference Orchestrator
// =============================================================================

// InferenceOrchestrator manages inference deployments
type InferenceOrchestrator struct {
	mu           sync.RWMutex
	deployments  map[string]*InferenceDeployment
	loraManagers map[string]*LoRAManager
	metrics      *InferenceMetrics
}

// InferenceDeployment represents a deployed inference service
type InferenceDeployment struct {
	ID              string                 `json:"id"`
	Name            string                 `json:"name"`
	ModelConfig     *ModelServingConfig    `json:"modelConfig"`
	AutoscalerConfig *AutoscalerConfig     `json:"autoscaler"`
	Replicas        int32                  `json:"replicas"`
	TargetReplicas  int32                  `json:"targetReplicas"`
	Status          DeploymentStatus       `json:"status"`
	Endpoints       []string               `json:"endpoints"`
	CreatedAt       time.Time              `json:"createdAt"`
	UpdatedAt       time.Time              `json:"updatedAt"`
}

// DeploymentStatus indicates deployment health
type DeploymentStatus string

const (
	StatusPending     DeploymentStatus = "pending"
	StatusDeploying   DeploymentStatus = "deploying"
	StatusRunning     DeploymentStatus = "running"
	StatusScaling     DeploymentStatus = "scaling"
	StatusDegraded    DeploymentStatus = "degraded"
	StatusFailed      DeploymentStatus = "failed"
	StatusTerminating DeploymentStatus = "terminating"
)

// InferenceMetrics tracks inference performance
type InferenceMetrics struct {
	mu      sync.RWMutex
	metrics map[string]*DeploymentMetrics
}

// DeploymentMetrics for a single deployment
type DeploymentMetrics struct {
	DeploymentID    string
	QPS             float64
	LatencyP50Ms    float64
	LatencyP95Ms    float64
	LatencyP99Ms    float64
	TTFTMs          float64   // Time to first token
	ITLMs           float64   // Inter-token latency
	TokensPerSecond float64
	GPUUtilization  float64
	KVCacheUsage    float64
	QueueDepth      int
	ErrorRate       float64
	LastUpdated     time.Time
}

// NewInferenceOrchestrator creates a new orchestrator
func NewInferenceOrchestrator() *InferenceOrchestrator {
	return &InferenceOrchestrator{
		deployments:  make(map[string]*InferenceDeployment),
		loraManagers: make(map[string]*LoRAManager),
		metrics: &InferenceMetrics{
			metrics: make(map[string]*DeploymentMetrics),
		},
	}
}

// Deploy creates or updates an inference deployment
func (o *InferenceOrchestrator) Deploy(ctx context.Context, config *ModelServingConfig) (*InferenceDeployment, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	deploymentID := fmt.Sprintf("inf-%s-%d", config.ModelID, time.Now().Unix())

	// Apply defaults
	if config.KVCacheConfig == nil {
		config.KVCacheConfig = DefaultKVCacheConfig()
	}

	autoscaler := DefaultInferenceAutoscaler()

	deployment := &InferenceDeployment{
		ID:               deploymentID,
		Name:             config.ModelID,
		ModelConfig:      config,
		AutoscalerConfig: autoscaler,
		Replicas:         autoscaler.MinReplicas,
		TargetReplicas:   autoscaler.MinReplicas,
		Status:           StatusPending,
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}

	// Setup LoRA manager if enabled
	if config.LoRAConfig != nil && config.LoRAConfig.Enabled {
		o.loraManagers[deploymentID] = NewLoRAManager(config.LoRAConfig)
	}

	o.deployments[deploymentID] = deployment

	return deployment, nil
}

// Scale adjusts the number of replicas
func (o *InferenceOrchestrator) Scale(ctx context.Context, deploymentID string, replicas int32) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	deployment, exists := o.deployments[deploymentID]
	if !exists {
		return fmt.Errorf("deployment not found: %s", deploymentID)
	}

	if replicas < deployment.AutoscalerConfig.MinReplicas {
		replicas = deployment.AutoscalerConfig.MinReplicas
	}
	if replicas > deployment.AutoscalerConfig.MaxReplicas {
		replicas = deployment.AutoscalerConfig.MaxReplicas
	}

	deployment.TargetReplicas = replicas
	deployment.Status = StatusScaling
	deployment.UpdatedAt = time.Now()

	return nil
}

// GetDeployment returns deployment details
func (o *InferenceOrchestrator) GetDeployment(deploymentID string) (*InferenceDeployment, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()

	deployment, exists := o.deployments[deploymentID]
	if !exists {
		return nil, fmt.Errorf("deployment not found: %s", deploymentID)
	}

	return deployment, nil
}

// ListDeployments returns all deployments
func (o *InferenceOrchestrator) ListDeployments() []*InferenceDeployment {
	o.mu.RLock()
	defer o.mu.RUnlock()

	deployments := make([]*InferenceDeployment, 0, len(o.deployments))
	for _, d := range o.deployments {
		deployments = append(deployments, d)
	}

	// Sort by creation time
	sort.Slice(deployments, func(i, j int) bool {
		return deployments[i].CreatedAt.After(deployments[j].CreatedAt)
	})

	return deployments
}

// UpdateMetrics updates metrics for autoscaling decisions
func (o *InferenceOrchestrator) UpdateMetrics(deploymentID string, metrics *DeploymentMetrics) {
	o.metrics.mu.Lock()
	defer o.metrics.mu.Unlock()

	metrics.DeploymentID = deploymentID
	metrics.LastUpdated = time.Now()
	o.metrics.metrics[deploymentID] = metrics
}

// GetRecommendedReplicas calculates optimal replica count based on metrics
func (o *InferenceOrchestrator) GetRecommendedReplicas(deploymentID string) (int32, string) {
	o.mu.RLock()
	deployment, exists := o.deployments[deploymentID]
	o.mu.RUnlock()

	if !exists {
		return 1, "deployment not found"
	}

	o.metrics.mu.RLock()
	metrics, hasMetrics := o.metrics.metrics[deploymentID]
	o.metrics.mu.RUnlock()

	if !hasMetrics {
		return deployment.AutoscalerConfig.MinReplicas, "no metrics available"
	}

	config := deployment.AutoscalerConfig
	currentReplicas := float64(deployment.Replicas)
	recommendedReplicas := currentReplicas
	reason := "stable"

	// Check each metric target
	for _, target := range config.Metrics {
		var currentValue float64
		switch target.Metric {
		case MetricQPS:
			currentValue = metrics.QPS
		case MetricLatencyP50:
			currentValue = metrics.LatencyP50Ms
		case MetricLatencyP95:
			currentValue = metrics.LatencyP95Ms
		case MetricLatencyP99:
			currentValue = metrics.LatencyP99Ms
		case MetricQueueDepth:
			currentValue = float64(metrics.QueueDepth)
		case MetricGPUUtil:
			currentValue = metrics.GPUUtilization
		case MetricKVCacheUsage:
			currentValue = metrics.KVCacheUsage
		case MetricTTFT:
			currentValue = metrics.TTFTMs
		case MetricITL:
			currentValue = metrics.ITLMs
		}

		// Calculate scaling factor
		ratio := currentValue / target.Target

		// Check if outside tolerance
		if ratio > 1+target.Tolerance {
			// Need to scale up
			scaleUp := currentReplicas * ratio
			if scaleUp > recommendedReplicas {
				recommendedReplicas = scaleUp
				reason = fmt.Sprintf("%s above target (%.2f > %.2f)", target.Metric, currentValue, target.Target)
			}
		} else if ratio < 1-target.Tolerance && target.Metric == MetricGPUUtil {
			// Can scale down (only for utilization metrics)
			scaleDown := currentReplicas * ratio
			if scaleDown < recommendedReplicas {
				recommendedReplicas = scaleDown
				reason = fmt.Sprintf("%s below target (%.2f < %.2f)", target.Metric, currentValue, target.Target)
			}
		}
	}

	// Apply rate limits
	maxUp := currentReplicas * (1 + config.ScaleUpRate)
	maxDown := currentReplicas * (1 - config.ScaleDownRate)

	if recommendedReplicas > maxUp {
		recommendedReplicas = maxUp
	}
	if recommendedReplicas < maxDown {
		recommendedReplicas = maxDown
	}

	// Apply bounds
	if recommendedReplicas < float64(config.MinReplicas) {
		recommendedReplicas = float64(config.MinReplicas)
	}
	if recommendedReplicas > float64(config.MaxReplicas) {
		recommendedReplicas = float64(config.MaxReplicas)
	}

	return int32(recommendedReplicas), reason
}

// =============================================================================
// Continuous Batching Awareness
// =============================================================================

// BatchingConfig configures continuous batching at orchestration level
type BatchingConfig struct {
	Enabled           bool    `json:"enabled"`
	MaxBatchSize      int     `json:"maxBatchSize"`
	MaxWaitMs         int64   `json:"maxWaitMs"`         // Max wait time to form batch
	DynamicBatching   bool    `json:"dynamicBatching"`   // Adjust batch size based on load
	PrefillBatching   bool    `json:"prefillBatching"`   // Batch prefill operations
	DecodeBatching    bool    `json:"decodeBatching"`    // Batch decode operations
	SortByLength      bool    `json:"sortByLength"`      // Sort requests by sequence length
	PaddingEfficiency float64 `json:"paddingEfficiency"` // Target padding efficiency
}

// DefaultBatchingConfig returns optimized batching settings
func DefaultBatchingConfig() *BatchingConfig {
	return &BatchingConfig{
		Enabled:           true,
		MaxBatchSize:      64,
		MaxWaitMs:         50,   // 50ms max wait
		DynamicBatching:   true,
		PrefillBatching:   true,
		DecodeBatching:    true,
		SortByLength:      true,
		PaddingEfficiency: 0.8, // 80% efficiency target
	}
}

// =============================================================================
// Inference Workload Optimization Recommendations
// =============================================================================

// OptimizationRecommendation provides actionable optimization suggestions
type OptimizationRecommendation struct {
	Category    string `json:"category"`
	Priority    string `json:"priority"` // "high", "medium", "low"
	Description string `json:"description"`
	Action      string `json:"action"`
	Impact      string `json:"impact"`
}

// AnalyzeAndRecommend analyzes deployment and provides optimization recommendations
func AnalyzeAndRecommend(deployment *InferenceDeployment, metrics *DeploymentMetrics) []OptimizationRecommendation {
	var recommendations []OptimizationRecommendation

	if metrics == nil {
		return recommendations
	}

	// KV Cache utilization
	if metrics.KVCacheUsage > 0.95 {
		recommendations = append(recommendations, OptimizationRecommendation{
			Category:    "memory",
			Priority:    "high",
			Description: "KV cache is near capacity, causing potential evictions",
			Action:      "Reduce max_num_seqs or add more GPU memory",
			Impact:      "Reduces latency spikes from cache misses",
		})
	}

	// GPU utilization
	if metrics.GPUUtilization < 0.5 && metrics.QueueDepth < 5 {
		recommendations = append(recommendations, OptimizationRecommendation{
			Category:    "efficiency",
			Priority:    "medium",
			Description: "GPU underutilized with low queue depth",
			Action:      "Consider MIG partitioning or time-slicing for better utilization",
			Impact:      "Reduces cost per inference request",
		})
	}

	if metrics.GPUUtilization > 0.95 {
		recommendations = append(recommendations, OptimizationRecommendation{
			Category:    "capacity",
			Priority:    "high",
			Description: "GPU at maximum utilization",
			Action:      "Scale up replicas or use larger batch sizes",
			Impact:      "Prevents latency degradation",
		})
	}

	// Latency issues
	if metrics.LatencyP95Ms > 1000 && metrics.QueueDepth > 10 {
		recommendations = append(recommendations, OptimizationRecommendation{
			Category:    "latency",
			Priority:    "high",
			Description: "High latency with significant queue depth",
			Action:      "Scale up replicas to reduce queue wait time",
			Impact:      "Reduces p95 latency",
		})
	}

	if metrics.TTFTMs > 500 {
		recommendations = append(recommendations, OptimizationRecommendation{
			Category:    "latency",
			Priority:    "medium",
			Description: "High time-to-first-token indicates prefill bottleneck",
			Action:      "Enable chunked prefill or reduce max sequence length",
			Impact:      "Improves perceived responsiveness",
		})
	}

	// Error rate
	if metrics.ErrorRate > 0.01 {
		recommendations = append(recommendations, OptimizationRecommendation{
			Category:    "reliability",
			Priority:    "high",
			Description: fmt.Sprintf("Error rate at %.2f%% exceeds threshold", metrics.ErrorRate*100),
			Action:      "Check GPU memory, model loading, and request timeouts",
			Impact:      "Improves service reliability",
		})
	}

	// LoRA optimization
	if deployment.ModelConfig.LoRAConfig != nil && deployment.ModelConfig.LoRAConfig.Enabled {
		if len(deployment.ModelConfig.LoRAConfig.Adapters) > deployment.ModelConfig.LoRAConfig.MaxAdapters {
			recommendations = append(recommendations, OptimizationRecommendation{
				Category:    "lora",
				Priority:    "medium",
				Description: "More adapters defined than max loaded adapters",
				Action:      "Enable dynamic loading or increase max adapters",
				Impact:      "Reduces adapter loading latency",
			})
		}
	}

	return recommendations
}

// =============================================================================
// Generate Kubernetes Manifests for Inference
// =============================================================================

// GenerateInferenceManifests generates K8s manifests for inference deployment
func GenerateInferenceManifests(config *ModelServingConfig, autoscaler *AutoscalerConfig) (string, error) {
	// Generate Deployment + Service + HPA + PodDisruptionBudget
	manifest := fmt.Sprintf(`# Inference Deployment for %s
# Generated by Quantum - Inference Orchestrator
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: %s
  labels:
    app: %s
    quantum.io/workload-type: inference
    quantum.io/framework: %s
spec:
  replicas: %d
  selector:
    matchLabels:
      app: %s
  template:
    metadata:
      labels:
        app: %s
    spec:
      containers:
      - name: inference
        image: %s
        ports:
        - containerPort: 8000
          name: http
        - containerPort: 8001
          name: grpc
        resources:
          requests:
            nvidia.com/gpu: "%d"
          limits:
            nvidia.com/gpu: "%d"
        env:
        - name: TENSOR_PARALLEL_SIZE
          value: "%d"
        - name: MAX_MODEL_LEN
          value: "%d"
        - name: GPU_MEMORY_UTILIZATION
          value: "%.2f"
`,
		config.ModelID,
		config.ModelID,
		config.ModelID,
		config.Framework,
		autoscaler.MinReplicas,
		config.ModelID,
		config.ModelID,
		getInferenceImage(config.Framework),
		config.TensorParallel,
		config.TensorParallel,
		config.TensorParallel,
		config.MaxSeqLen,
		config.GPUConfig.GPUMemoryUtilization,
	)

	// Add KV cache settings
	if config.KVCacheConfig != nil {
		manifest += fmt.Sprintf(`        - name: ENABLE_CHUNKED_PREFILL
          value: "%t"
        - name: ENABLE_PREFIX_CACHING
          value: "%t"
`,
			config.KVCacheConfig.ChunkedPrefill,
			config.KVCacheConfig.PrefixCaching,
		)
	}

	// Add Service
	manifest += fmt.Sprintf(`---
apiVersion: v1
kind: Service
metadata:
  name: %s
spec:
  selector:
    app: %s
  ports:
  - name: http
    port: 80
    targetPort: 8000
  - name: grpc
    port: 8001
    targetPort: 8001
  type: ClusterIP
`, config.ModelID, config.ModelID)

	// Add HPA
	manifest += fmt.Sprintf(`---
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: %s-hpa
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: %s
  minReplicas: %d
  maxReplicas: %d
  metrics:
  - type: Resource
    resource:
      name: nvidia.com/gpu
      target:
        type: Utilization
        averageUtilization: 80
  behavior:
    scaleUp:
      stabilizationWindowSeconds: 30
      policies:
      - type: Percent
        value: 100
        periodSeconds: 30
    scaleDown:
      stabilizationWindowSeconds: 300
      policies:
      - type: Percent
        value: 25
        periodSeconds: 60
`, config.ModelID, config.ModelID, autoscaler.MinReplicas, autoscaler.MaxReplicas)

	// Add PodDisruptionBudget
	manifest += fmt.Sprintf(`---
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: %s-pdb
spec:
  minAvailable: 1
  selector:
    matchLabels:
      app: %s
`, config.ModelID, config.ModelID)

	return manifest, nil
}

func getInferenceImage(framework InferenceFramework) string {
	switch framework {
	case FrameworkVLLM:
		return "vllm/vllm-openai:v0.6.0"
	case FrameworkSGLang:
		return "lmsysorg/sglang:latest"
	case FrameworkTensorRTLLM:
		return "nvcr.io/nvidia/tritonserver:24.10-trtllm-python-py3"
	case FrameworkLMDeploy:
		return "openmmlab/lmdeploy:latest"
	case FrameworkTriton:
		return "nvcr.io/nvidia/tritonserver:24.10-py3"
	case FrameworkNIM:
		return "nvcr.io/nim/meta/llama-3.1-8b-instruct:latest"
	case FrameworkOllama:
		return "ollama/ollama:latest"
	case FrameworkKServe:
		return "kserve/huggingfaceserver:latest"
	default:
		return "vllm/vllm-openai:v0.6.0" // Default to vLLM
	}
}
