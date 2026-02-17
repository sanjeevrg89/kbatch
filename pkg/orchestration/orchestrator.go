// Package orchestration provides a unified orchestrator that integrates all
// Quantum components: GPU sharing, elastic training, topology-aware scheduling,
// multi-accelerator selection, inference optimization, and multi-cluster dispatch.
package orchestration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/autoscaling"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/pricing"
	"github.com/lifeiscrazy/quantumhpc/pkg/gpu"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler/meta"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ElasticConfig for elastic training manager initialization
type ElasticConfig struct {
	DefaultPolicy     scheduler.ElasticPolicy
	EnableSpotAware   bool
	MinReplicas       int
	MaxReplicas       int
	ScaleUpCooldown   time.Duration
	ScaleDownCooldown time.Duration
}

// ElasticRequest for configuring elastic training
type ElasticRequest struct {
	Framework    string
	MinWorkers   int
	MaxWorkers   int
	TargetGPUs   int
	SpotEnabled  bool
}

// ElasticResult from elastic configuration
type ElasticResult struct {
	MinWorkers int
	MaxWorkers int
	SpotAware  bool
}

// TopologyRequest for topology manager
type TopologyRequest struct {
	GPUCount       int
	GPUsPerNode    int
	RequireNVLink  bool
	RequireNVSwitch bool
	PreferSameRack bool
}

// TopologyScoreResult from topology scoring
type TopologyScoreResult struct {
	Score  float64
	Reason string
}

// =============================================================================
// Unified Orchestrator - Wires All Components Together
// =============================================================================

// Orchestrator is the unified entry point that integrates all Quantum capabilities
type Orchestrator struct {
	// Core schedulers
	metaScheduler   *meta.UnifiedScheduler
	multiKueue      *scheduler.MultiKueueManager
	topologyMgr     *scheduler.TopologyManager
	elasticMgr      *scheduler.ElasticTrainingManager
	inferenceMgr    *scheduler.InferenceOrchestrator
	gpuSharingMgr   *gpu.GPUSharingManager

	// Dynamic pricing service (API-based, real-time)
	pricingService  *pricing.PricingService

	// KEDA autoscaling manager
	kedaManager     *autoscaling.KEDAManager

	// Configuration
	config *OrchestratorConfig

	// State
	initialized bool
}

// OrchestratorConfig configures the unified orchestrator
type OrchestratorConfig struct {
	// Enable/disable features
	EnableMultiKueue      bool `json:"enableMultiKueue"`
	EnableTopologyAware   bool `json:"enableTopologyAware"`
	EnableElasticTraining bool `json:"enableElasticTraining"`
	EnableGPUSharing      bool `json:"enableGPUSharing"`
	EnableInferenceOpt    bool `json:"enableInferenceOpt"`
	EnableMultiAccelerator bool `json:"enableMultiAccelerator"`
	EnableVolcano         bool `json:"enableVolcano"` // Enable Volcano scheduler backend

	// Default settings
	DefaultCloud          string   `json:"defaultCloud"`
	AllowedClouds         []string `json:"allowedClouds"`
	PreferredAccelerator  string   `json:"preferredAccelerator"`
	SpotInstancesEnabled  bool     `json:"spotInstancesEnabled"`

	// Kubernetes namespace for workloads
	Namespace string `json:"namespace"`
}

// DefaultOrchestratorConfig returns sensible defaults
func DefaultOrchestratorConfig() *OrchestratorConfig {
	return &OrchestratorConfig{
		EnableMultiKueue:       true,
		EnableTopologyAware:    true,
		EnableElasticTraining:  true,
		EnableGPUSharing:       true,
		EnableInferenceOpt:     true,
		EnableMultiAccelerator: true,
		EnableVolcano:          true, // Volcano enabled by default for gang scheduling
		DefaultCloud:           "aws",
		AllowedClouds:          []string{"aws", "gcp", "azure", "coreweave", "lambda"},
		SpotInstancesEnabled:   true,
		Namespace:              "default",
	}
}

// NewOrchestrator creates a fully wired orchestrator
func NewOrchestrator(config *OrchestratorConfig) (*Orchestrator, error) {
	if config == nil {
		config = DefaultOrchestratorConfig()
	}

	o := &Orchestrator{
		config:      config,
		initialized: true,
	}

	// Initialize meta-scheduler
	metaSched, err := meta.NewUnifiedScheduler(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create meta-scheduler: %w", err)
	}
	o.metaScheduler = metaSched

	// Initialize MultiKueue manager
	if config.EnableMultiKueue {
		o.multiKueue = scheduler.NewMultiKueueManager(&scheduler.MultiKueueConfig{
			Enabled:          true,
			DispatchStrategy: scheduler.StrategyCostOptimized,
		})
	}

	// Initialize Topology manager
	if config.EnableTopologyAware {
		o.topologyMgr = scheduler.NewTopologyManager(nil) // Uses defaults
	}

	// Initialize Elastic training manager
	if config.EnableElasticTraining {
		o.elasticMgr = scheduler.NewElasticTrainingManager(&scheduler.ElasticManagerConfig{
			DefaultMinWorkers:        1,
			DefaultMaxWorkers:        64,
			DefaultScaleUpCooldown:   2 * time.Minute,
			DefaultScaleDownCooldown: 5 * time.Minute,
			EnableSpotAwareness:      config.SpotInstancesEnabled,
		})
	}

	// Initialize Inference orchestrator
	if config.EnableInferenceOpt {
		o.inferenceMgr = scheduler.NewInferenceOrchestrator()
	}

	// Initialize GPU sharing manager
	if config.EnableGPUSharing {
		o.gpuSharingMgr = gpu.NewGPUSharingManager(nil)
	}

	// Initialize dynamic pricing service (API-based, real-time)
	o.pricingService = pricing.NewPricingService(pricing.DefaultPricingConfig())

	// Initialize KEDA autoscaling manager
	o.kedaManager = autoscaling.NewKEDAManager(&autoscaling.KEDAConfig{
		Namespace:       "default",
		DefaultMax:      10,
		CooldownSeconds: 300,
		PollInterval:    30,
	})

	return o, nil
}

// RegisterVolcanoBackend registers the Volcano scheduler backend with a K8s client
// This should be called after the orchestrator is created if Volcano is available
func (o *Orchestrator) RegisterVolcanoBackend(ctx context.Context, k8sClient client.Client) error {
	if o.metaScheduler == nil {
		return fmt.Errorf("meta-scheduler not initialized")
	}

	namespace := o.config.Namespace
	if namespace == "" {
		namespace = "default"
	}

	// Create Volcano driver using the sigs.k8s.io/controller-runtime client
	volcanoDriver := meta.NewVolcanoDriver(k8sClient, namespace)

	// Register with meta-scheduler
	return o.metaScheduler.RegisterBackend(ctx, meta.BackendVolcano, volcanoDriver)
}

// InitializeVolcano sets up Volcano backend without a K8s client (dry-run mode)
// Useful for CLI validation and testing without cluster access
func (o *Orchestrator) InitializeVolcano(ctx context.Context, namespace string) error {
	if o.metaScheduler == nil {
		return fmt.Errorf("meta-scheduler not initialized")
	}

	if namespace == "" {
		namespace = "default"
	}

	// Create Volcano driver - passing nil client will work in dry-run mode
	// Real K8s client should be injected for production use
	volcanoDriver := meta.NewVolcanoDriver(nil, namespace)

	// Register with meta-scheduler
	return o.metaScheduler.RegisterBackend(ctx, meta.BackendVolcano, volcanoDriver)
}

// GetMetaScheduler returns the meta-scheduler for direct backend registration
func (o *Orchestrator) GetMetaScheduler() *meta.UnifiedScheduler {
	return o.metaScheduler
}

// =============================================================================
// Orchestration Decision - Full Analysis Result
// =============================================================================

// OrchestrationDecision contains the complete analysis and recommendations
type OrchestrationDecision struct {
	// Workload classification
	WorkloadClass     meta.WorkloadClass `json:"workloadClass"`
	WorkloadType      string             `json:"workloadType"`

	// Backend routing
	Backend           meta.SchedulerBackend `json:"backend"`
	BackendReason     string                `json:"backendReason"`

	// Cluster selection (MultiKueue)
	TargetCluster     string `json:"targetCluster,omitempty"`
	ClusterReason     string `json:"clusterReason,omitempty"`

	// Accelerator selection
	Accelerator       cloud.AcceleratorType `json:"accelerator"`
	AcceleratorCount  int                   `json:"acceleratorCount"`
	AcceleratorReason string                `json:"acceleratorReason"`
	K8sResourceName   string                `json:"k8sResourceName"`

	// GPU sharing recommendation
	GPUSharingMode    gpu.SharingMode `json:"gpuSharingMode,omitempty"`
	MIGProfile        string          `json:"migProfile,omitempty"`
	GPUSharingReason  string          `json:"gpuSharingReason,omitempty"`

	// Topology placement
	TopologyScore     float64  `json:"topologyScore,omitempty"`
	PlacementHints    []string `json:"placementHints,omitempty"`
	TopologyReason    string   `json:"topologyReason,omitempty"`

	// Elastic training config
	ElasticEnabled    bool   `json:"elasticEnabled"`
	ElasticMinWorkers int    `json:"elasticMinWorkers,omitempty"`
	ElasticMaxWorkers int    `json:"elasticMaxWorkers,omitempty"`
	ElasticReason     string `json:"elasticReason,omitempty"`

	// Inference optimization
	InferenceConfig   *InferenceOptConfig `json:"inferenceConfig,omitempty"`

	// Cost estimation
	EstimatedCostPerHour float64 `json:"estimatedCostPerHour"`
	RecommendedCloud     string  `json:"recommendedCloud"`

	// Generated K8s annotations/labels
	Annotations map[string]string `json:"annotations"`
	Labels      map[string]string `json:"labels"`
}

// InferenceOptConfig contains inference-specific optimizations
type InferenceOptConfig struct {
	Framework         string  `json:"framework"`
	EnableKVCache     bool    `json:"enableKvCache"`
	EnablePrefixCache bool    `json:"enablePrefixCache"`
	ChunkedPrefill    bool    `json:"chunkedPrefill"`
	TensorParallel    int     `json:"tensorParallel"`
	MaxBatchSize      int     `json:"maxBatchSize"`
	AutoscalingTarget float64 `json:"autoscalingTarget"`

	// KEDA-specific autoscaling (preferred over HPA)
	UseKEDA             bool   `json:"useKeda"`
	KEDAScaleToZero     bool   `json:"kedaScaleToZero"`
	KEDAMinReplicas     *int32 `json:"kedaMinReplicas,omitempty"`
	KEDAMaxReplicas     int32  `json:"kedaMaxReplicas"`
	KEDAQueueThreshold  int    `json:"kedaQueueThreshold"`
	KEDALatencyTarget   int    `json:"kedaLatencyTargetMs"`
	KEDACooldownSeconds int32  `json:"kedaCooldownSeconds"`
}

// =============================================================================
// Main Orchestration Flow
// =============================================================================

// Orchestrate analyzes a job spec and returns complete orchestration decision
func (o *Orchestrator) Orchestrate(ctx context.Context, spec *slurm.JobSpec, workloadType slurm.WorkloadType) (*OrchestrationDecision, error) {
	decision := &OrchestrationDecision{
		WorkloadType: workloadType.String(),
		Annotations:  make(map[string]string),
		Labels:       make(map[string]string),
	}

	// Step 1: Build workload characteristics
	chars := o.buildWorkloadCharacteristics(spec, workloadType)
	decision.WorkloadClass = chars.Class

	// Step 2: Meta-scheduler routing decision
	routingDecision, err := o.metaScheduler.ClassifyWorkload(ctx, chars)
	if err != nil {
		return nil, fmt.Errorf("meta-scheduler failed: %w", err)
	}
	decision.Backend = routingDecision.Backend
	decision.BackendReason = routingDecision.Reason

	// Step 3: Multi-accelerator selection
	o.selectAccelerator(spec, workloadType, decision)

	// Step 4: GPU sharing analysis (for inference or small workloads)
	if o.gpuSharingMgr != nil && o.config.EnableGPUSharing {
		o.analyzeGPUSharing(spec, workloadType, decision)
	}

	// Step 5: Topology-aware placement (for training)
	if o.topologyMgr != nil && o.config.EnableTopologyAware {
		o.analyzeTopology(spec, decision)
	}

	// Step 6: Elastic training configuration
	if o.elasticMgr != nil && o.config.EnableElasticTraining {
		o.configureElastic(spec, workloadType, decision)
	}

	// Step 7: MultiKueue cluster selection
	if o.multiKueue != nil && o.config.EnableMultiKueue {
		o.selectCluster(ctx, spec, decision)
	}

	// Step 8: Inference optimization (for inference workloads)
	if o.inferenceMgr != nil && o.config.EnableInferenceOpt {
		o.optimizeInference(spec, workloadType, decision)
	}

	// Step 9: Cost estimation (dynamic API-based pricing)
	o.estimateCost(ctx, spec, decision)

	// Step 10: Generate K8s annotations and labels
	o.generateMetadata(spec, decision)

	return decision, nil
}

// =============================================================================
// Step Implementations
// =============================================================================

func (o *Orchestrator) buildWorkloadCharacteristics(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *meta.WorkloadCharacteristics {
	totalGPUs := spec.TotalGPUs()

	chars := &meta.WorkloadCharacteristics{
		GPUCount:          totalGPUs,
		CPUCores:          spec.TotalCPUs(),
		NodeCount:         spec.Nodes,
		EstimatedDuration: spec.TimeLimit,
		Framework:         strings.ToLower(workloadType.String()),
		QueueName:         spec.Partition,
	}

	// Classify workload
	switch workloadType {
	case slurm.WorkloadTypevLLM, slurm.WorkloadTypeKServe, slurm.WorkloadTypeTriton,
		slurm.WorkloadTypeRayServe:
		chars.Class = meta.ClassRealtimeInference

	case slurm.WorkloadTypePyTorch, slurm.WorkloadTypeTensorFlow, slurm.WorkloadTypeJAX:
		if totalGPUs >= 64 {
			chars.Class = meta.ClassLargeTraining
			chars.RequiresGangScheduling = true
			chars.RequiresTopologyAware = true
		} else if totalGPUs >= 8 {
			chars.Class = meta.ClassMediumTraining
			chars.RequiresGangScheduling = true
		} else {
			chars.Class = meta.ClassSmallTraining
		}

	case slurm.WorkloadTypeMPI, slurm.WorkloadTypeOpenFOAM, slurm.WorkloadTypeGROMACS:
		chars.Class = meta.ClassMediumTraining
		chars.RequiresGangScheduling = true
		chars.RequiresTopologyAware = totalGPUs >= 16

	case slurm.WorkloadTypeRay, slurm.WorkloadTypeSpark, slurm.WorkloadTypeDask:
		chars.Class = meta.ClassETL

	default:
		chars.Class = meta.ClassGenericBatch
	}

	// NVLink requirement
	if spec.GPUsPerNode >= 8 {
		chars.NVLinkRequired = true
	}

	return chars
}

func (o *Orchestrator) selectAccelerator(spec *slurm.JobSpec, workloadType slurm.WorkloadType, decision *OrchestrationDecision) {
	totalGPUs := spec.TotalGPUs()

	// Parse GRES if available
	if spec.GRES != "" {
		accelType, count, err := cloud.ParseSlurmGRES(spec.GRES)
		if err == nil {
			decision.Accelerator = accelType
			// GRES count is per-node, so multiply by number of nodes
			decision.AcceleratorCount = count * spec.Nodes
			decision.K8sResourceName = cloud.GetK8sResourceName(accelType)
			decision.AcceleratorReason = fmt.Sprintf("Parsed from GRES: %s (%d per node × %d nodes)", spec.GRES, count, spec.Nodes)
			return
		}
	}

	// Auto-select based on workload
	var accelType cloud.AcceleratorType
	var reason string

	switch {
	case isInferenceWorkload(workloadType):
		if totalGPUs <= 1 {
			accelType = cloud.AccelNVIDIA_L4
			reason = "L4 optimal for single-GPU inference (cost-effective)"
		} else if totalGPUs <= 4 {
			accelType = cloud.AccelNVIDIA_L40S
			reason = "L40S for multi-GPU inference"
		} else {
			accelType = cloud.AccelNVIDIA_H100
			reason = "H100 for high-throughput inference"
		}

	case totalGPUs >= 64:
		accelType = cloud.AccelNVIDIA_H100_SXM
		reason = "H100 SXM with NVSwitch for large-scale training"

	case totalGPUs >= 8:
		accelType = cloud.AccelNVIDIA_H100
		reason = "H100 for medium-scale training"

	default:
		accelType = cloud.AccelNVIDIA_A100
		reason = "A100 for general training workloads"
	}

	decision.Accelerator = accelType
	decision.AcceleratorCount = totalGPUs
	decision.K8sResourceName = cloud.GetK8sResourceName(accelType)
	decision.AcceleratorReason = reason
}

func (o *Orchestrator) analyzeGPUSharing(spec *slurm.JobSpec, workloadType slurm.WorkloadType, decision *OrchestrationDecision) {
	totalGPUs := spec.TotalGPUs()

	// Only recommend GPU sharing for small inference workloads
	if !isInferenceWorkload(workloadType) || totalGPUs > 1 {
		decision.GPUSharingMode = gpu.SharingNone
		decision.GPUSharingReason = "GPU sharing not applicable for training or multi-GPU workloads"
		return
	}

	// Estimate memory requirement
	memoryGB := estimateGPUMemory(spec)

	// Get sharing recommendation using correct types
	ctx := context.Background()
	workloadReq := &gpu.WorkloadRequirements{
		Type:         "inference",
		GPUCount:     totalGPUs,
		GPUMemoryGB:  memoryGB,
		RequiresNVLink: false,
		LatencySensitive: true,
	}

	recommendation := o.gpuSharingMgr.RecommendSharingMode(ctx, workloadReq)

	decision.GPUSharingMode = recommendation.Mode
	decision.GPUSharingReason = recommendation.Reason

	if recommendation.Mode == gpu.SharingMIG {
		decision.MIGProfile = string(recommendation.MIGProfile)
	}

	// Add annotation for GPU sharing
	if recommendation.Mode != gpu.SharingNone {
		decision.Annotations["quantum.io/gpu-sharing"] = string(recommendation.Mode)
		if recommendation.MIGProfile != "" {
			decision.Annotations["quantum.io/mig-profile"] = string(recommendation.MIGProfile)
		}
	}
}

func (o *Orchestrator) analyzeTopology(spec *slurm.JobSpec, decision *OrchestrationDecision) {
	totalGPUs := spec.TotalGPUs()

	// Only apply topology awareness for multi-GPU training
	if totalGPUs < 8 || decision.WorkloadClass == meta.ClassRealtimeInference {
		decision.TopologyReason = "Topology optimization not needed for small workloads"
		return
	}

	// Build topology constraints
	requireNVLink := spec.GPUsPerNode >= 8
	requireNVSwitch := totalGPUs >= 64
	preferSameRack := true

	// Use topology manager to find optimal placement
	ctx := context.Background()
	placementReq := &scheduler.PlacementRequest{
		GPUCount:       int32(totalGPUs),
		PreferNVLink:   requireNVLink,
		PreferSameRack: preferSameRack,
		RequireRDMA:    totalGPUs >= 16, // RDMA for larger jobs
	}

	// Find optimal placement and get score
	placement, err := o.topologyMgr.FindOptimalPlacement(ctx, placementReq)
	if err != nil {
		decision.TopologyReason = fmt.Sprintf("Topology analysis failed: %v", err)
		return
	}

	if placement != nil && placement.Score != nil {
		decision.TopologyScore = placement.Score.Score
		decision.TopologyReason = placement.Strategy
	}

	// Add placement hints
	hints := []string{}
	if requireNVSwitch {
		hints = append(hints, "Requires NVSwitch interconnect")
	}
	if requireNVLink {
		hints = append(hints, "Requires NVLink within nodes")
	}
	if preferSameRack {
		hints = append(hints, "Prefer same-rack placement")
	}
	decision.PlacementHints = hints

	// Add topology annotations
	decision.Annotations["quantum.io/topology-aware"] = "true"
	if requireNVLink {
		decision.Annotations["quantum.io/require-nvlink"] = "true"
	}
	if requireNVSwitch {
		decision.Annotations["quantum.io/require-nvswitch"] = "true"
	}
}

func (o *Orchestrator) configureElastic(spec *slurm.JobSpec, workloadType slurm.WorkloadType, decision *OrchestrationDecision) {
	// Elastic training only for training workloads
	if isInferenceWorkload(workloadType) {
		decision.ElasticEnabled = false
		decision.ElasticReason = "Elastic training not applicable for inference"
		return
	}

	// Only enable for supported frameworks
	switch workloadType {
	case slurm.WorkloadTypePyTorch, slurm.WorkloadTypeTensorFlow, slurm.WorkloadTypeJAX:
		// Supported
	default:
		decision.ElasticEnabled = false
		decision.ElasticReason = fmt.Sprintf("Elastic training not supported for %s", workloadType)
		return
	}

	totalGPUs := spec.TotalGPUs()

	// Configure elastic scaling using ElasticTrainingConfig
	minWorkers := maxInt(1, totalGPUs/4)
	maxWorkers := totalGPUs * 2
	spotAware := o.config.SpotInstancesEnabled

	// Create elastic job config
	elasticConfig := &scheduler.ElasticTrainingConfig{
		Enabled:            true,
		Policy:             scheduler.ElasticAuto,
		MinWorkers:         minWorkers,
		MaxWorkers:         maxWorkers,
		TargetWorkers:      totalGPUs,
		ScaleUpCooldown:    2 * time.Minute,
		ScaleDownCooldown:  5 * time.Minute,
		SpotTolerance:      0.3, // Tolerate 30% spot interruptions
		FallbackToOnDemand: true,
		CheckpointOnScale:  true,
		Framework:          strings.ToLower(workloadType.String()),
		RendezvousBackend:  "c10d", // PyTorch default
	}

	// For PyTorch, use torchelastic rendezvous
	if workloadType == slurm.WorkloadTypePyTorch {
		elasticConfig.RendezvousBackend = "c10d"
	}

	decision.ElasticEnabled = true
	decision.ElasticMinWorkers = elasticConfig.MinWorkers
	decision.ElasticMaxWorkers = elasticConfig.MaxWorkers
	decision.ElasticReason = fmt.Sprintf("Elastic training enabled: %d-%d workers, spot-aware=%v, rendezvous=%s",
		minWorkers, maxWorkers, spotAware, elasticConfig.RendezvousBackend)

	// Add elastic annotations
	decision.Annotations["quantum.io/elastic-training"] = "true"
	decision.Annotations["quantum.io/elastic-min-workers"] = fmt.Sprintf("%d", minWorkers)
	decision.Annotations["quantum.io/elastic-max-workers"] = fmt.Sprintf("%d", maxWorkers)
	decision.Annotations["quantum.io/elastic-rendezvous"] = elasticConfig.RendezvousBackend
	if spotAware {
		decision.Annotations["quantum.io/spot-aware"] = "true"
	}
}

func (o *Orchestrator) selectCluster(ctx context.Context, spec *slurm.JobSpec, decision *OrchestrationDecision) {
	// Build workload for MultiKueue
	workload := &scheduler.QueuedWorkload{
		Name:      spec.Name,
		Namespace: "default",
		Priority:  0,
		Resources: scheduler.WorkloadResources{
			GPUs:          spec.TotalGPUs(),
			CPUMillicores: int64(spec.TotalCPUs() * 1000),
			MemoryBytes:   parseMemoryBytes(spec.Memory),
		},
	}

	// Get cluster selection
	cluster, err := o.multiKueue.DispatchWorkload(ctx, workload)
	if err != nil {
		decision.ClusterReason = fmt.Sprintf("MultiKueue dispatch failed: %v", err)
		return
	}

	if cluster != nil {
		decision.TargetCluster = cluster.ClusterName
		decision.ClusterReason = fmt.Sprintf("Selected cluster %s (region: %s, strategy: %s)",
			cluster.ClusterName, cluster.ClusterRegion, cluster.Strategy)

		// Add cluster annotation
		decision.Annotations["quantum.io/target-cluster"] = cluster.ClusterName
		decision.Labels["kueue.x-k8s.io/managed-by"] = "multikueue"
	}
}

func (o *Orchestrator) optimizeInference(spec *slurm.JobSpec, workloadType slurm.WorkloadType, decision *OrchestrationDecision) {
	if !isInferenceWorkload(workloadType) {
		return
	}

	totalGPUs := spec.TotalGPUs()

	// Determine inference framework (2026 frameworks)
	framework := "vllm" // Default to vLLM
	switch workloadType {
	case slurm.WorkloadTypevLLM:
		framework = "vllm"
	case slurm.WorkloadTypeTriton:
		framework = "triton"
	case slurm.WorkloadTypeKServe:
		framework = "kserve"
	}

	decision.InferenceConfig = &InferenceOptConfig{
		Framework:         framework,
		EnableKVCache:     true,
		EnablePrefixCache: true,
		ChunkedPrefill:    true,
		TensorParallel:    totalGPUs,
		MaxBatchSize:      64,
		AutoscalingTarget: 0.8, // 80% GPU utilization target

		// KEDA autoscaling (preferred over HPA for inference)
		UseKEDA:             true,
		KEDAScaleToZero:     true, // Scale to zero when no traffic
		KEDAMinReplicas:     nil,  // nil enables scale to zero
		KEDAMaxReplicas:     10,
		KEDAQueueThreshold:  10,   // Scale when queue > 10 requests
		KEDALatencyTarget:   500,  // Scale when p99 latency > 500ms
		KEDACooldownSeconds: 300,  // 5 minute cooldown
	}

	// Add inference annotations
	decision.Annotations["quantum.io/inference-framework"] = framework
	decision.Annotations["quantum.io/tensor-parallel"] = fmt.Sprintf("%d", totalGPUs)
	decision.Annotations["quantum.io/enable-kv-cache"] = "true"
	decision.Annotations["quantum.io/enable-prefix-cache"] = "true"

	// KEDA annotations
	decision.Annotations["quantum.io/autoscaler"] = "keda"
	decision.Annotations["quantum.io/keda-scale-to-zero"] = "true"
	decision.Annotations["quantum.io/keda-max-replicas"] = "10"
	decision.Annotations["quantum.io/keda-queue-threshold"] = "10"
	decision.Annotations["quantum.io/keda-latency-target-ms"] = "500"
	decision.Labels["keda.sh/autoscaling"] = "enabled"
}

func (o *Orchestrator) estimateCost(ctx context.Context, spec *slurm.JobSpec, decision *OrchestrationDecision) {
	// Use dynamic pricing service (real-time API-based pricing)
	if o.pricingService != nil {
		cheapestPrice, err := o.pricingService.FindCheapest(ctx, string(decision.Accelerator), decision.AcceleratorCount)
		if err == nil && cheapestPrice != nil {
			decision.EstimatedCostPerHour = cheapestPrice.PricePerHour
			decision.RecommendedCloud = string(cheapestPrice.Provider)

			decision.Annotations["quantum.io/estimated-cost-per-hour"] = fmt.Sprintf("%.2f", decision.EstimatedCostPerHour)
			decision.Annotations["quantum.io/recommended-cloud"] = decision.RecommendedCloud
			decision.Annotations["quantum.io/pricing-type"] = string(cheapestPrice.PricingType)
			decision.Annotations["quantum.io/pricing-region"] = cheapestPrice.Region
			decision.Annotations["quantum.io/pricing-instance"] = cheapestPrice.InstanceType
			decision.Annotations["quantum.io/pricing-updated"] = cheapestPrice.LastUpdated.Format(time.RFC3339)

			// Check for spot pricing option
			spotPrices, err := o.pricingService.GetSpotPrices(ctx, &pricing.PriceQuery{
				AcceleratorType: string(decision.Accelerator),
				GPUCount:        decision.AcceleratorCount,
			})
			if err == nil && spotPrices.CheapestOption != nil {
				spotSavings := (1.0 - spotPrices.CheapestOption.PricePerHour/decision.EstimatedCostPerHour) * 100
				if spotSavings > 0 {
					decision.Annotations["quantum.io/spot-price"] = fmt.Sprintf("%.2f", spotPrices.CheapestOption.PricePerHour)
					decision.Annotations["quantum.io/spot-savings"] = fmt.Sprintf("%.0f%%", spotSavings)
				}
			}
			return
		}
	}

	// Fallback to static pricing if dynamic pricing fails
	cheapestCloud, hourlyPrice := cloud.FindCheapestCloud(decision.Accelerator)
	if hourlyPrice > 0 {
		decision.EstimatedCostPerHour = hourlyPrice * float64(decision.AcceleratorCount)
		decision.RecommendedCloud = cheapestCloud

		decision.Annotations["quantum.io/estimated-cost-per-hour"] = fmt.Sprintf("%.2f", decision.EstimatedCostPerHour)
		decision.Annotations["quantum.io/recommended-cloud"] = cheapestCloud
		decision.Annotations["quantum.io/pricing-source"] = "fallback-static"
	}
}

func (o *Orchestrator) generateMetadata(spec *slurm.JobSpec, decision *OrchestrationDecision) {
	// Standard labels
	decision.Labels["quantum.io/workload-class"] = string(decision.WorkloadClass)
	decision.Labels["quantum.io/backend"] = string(decision.Backend)
	decision.Labels["quantum.io/accelerator"] = string(decision.Accelerator)

	// Annotations already added by each step
	decision.Annotations["quantum.io/orchestrator-version"] = "1.0.0"
	decision.Annotations["quantum.io/orchestration-time"] = time.Now().UTC().Format(time.RFC3339)
}

// =============================================================================
// Helper Functions
// =============================================================================

func isInferenceWorkload(wt slurm.WorkloadType) bool {
	switch wt {
	case slurm.WorkloadTypevLLM, slurm.WorkloadTypeKServe, slurm.WorkloadTypeTriton,
		slurm.WorkloadTypeRayServe:
		return true
	default:
		return false
	}
}

func estimateGPUMemory(spec *slurm.JobSpec) int {
	// Rough estimation based on memory request
	memStr := spec.Memory
	if memStr == "" {
		return 16 // Default 16GB
	}

	var value int
	var unit string
	fmt.Sscanf(memStr, "%d%s", &value, &unit)

	switch unit {
	case "G", "GB":
		return value
	case "T", "TB":
		return value * 1024
	default:
		return 16
	}
}

func parseMemoryBytes(memStr string) int64 {
	if memStr == "" {
		return 0
	}

	var value int64
	var unit string
	fmt.Sscanf(memStr, "%d%s", &value, &unit)

	switch unit {
	case "G", "GB", "Gi":
		return value * 1024 * 1024 * 1024
	case "M", "MB", "Mi":
		return value * 1024 * 1024
	case "T", "TB", "Ti":
		return value * 1024 * 1024 * 1024 * 1024
	default:
		return value
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// =============================================================================
// Apply Decision to K8s Resource
// =============================================================================

// ApplyToResource applies the orchestration decision to a K8s resource
func (o *Orchestrator) ApplyToResource(resource map[string]interface{}, decision *OrchestrationDecision) error {
	// Get or create metadata
	metadata, ok := resource["metadata"].(map[string]interface{})
	if !ok {
		metadata = make(map[string]interface{})
		resource["metadata"] = metadata
	}

	// Merge annotations
	annotations, ok := metadata["annotations"].(map[string]interface{})
	if !ok {
		annotations = make(map[string]interface{})
	}
	for k, v := range decision.Annotations {
		annotations[k] = v
	}
	metadata["annotations"] = annotations

	// Merge labels
	labels, ok := metadata["labels"].(map[string]interface{})
	if !ok {
		labels = make(map[string]interface{})
	}
	for k, v := range decision.Labels {
		labels[k] = v
	}
	metadata["labels"] = labels

	// Update GPU resource name if different
	if decision.K8sResourceName != "nvidia.com/gpu" {
		// Would need to traverse spec.template.spec.containers[].resources
		// This is framework-specific and handled by translators
	}

	return nil
}

// =============================================================================
// Print Decision Summary
// =============================================================================

// PrintSummary prints a human-readable summary of the decision
func (decision *OrchestrationDecision) PrintSummary() {
	fmt.Println("\n🎯 Orchestration Decision:")
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	fmt.Printf("   Workload:     %s (%s)\n", decision.WorkloadType, decision.WorkloadClass)
	fmt.Printf("   Backend:      %s\n", decision.Backend)
	fmt.Printf("   Reason:       %s\n", decision.BackendReason)

	fmt.Println("\n⚡ Accelerator:")
	fmt.Printf("   Type:         %s × %d\n", decision.Accelerator, decision.AcceleratorCount)
	fmt.Printf("   K8s Resource: %s\n", decision.K8sResourceName)
	fmt.Printf("   Reason:       %s\n", decision.AcceleratorReason)

	if decision.GPUSharingMode != "" && decision.GPUSharingMode != gpu.SharingNone {
		fmt.Println("\n🔀 GPU Sharing:")
		fmt.Printf("   Mode:         %s\n", decision.GPUSharingMode)
		if decision.MIGProfile != "" {
			fmt.Printf("   MIG Profile:  %s\n", decision.MIGProfile)
		}
		fmt.Printf("   Reason:       %s\n", decision.GPUSharingReason)
	}

	if decision.TopologyScore > 0 {
		fmt.Println("\n🌐 Topology:")
		fmt.Printf("   Score:        %.2f\n", decision.TopologyScore)
		fmt.Printf("   Reason:       %s\n", decision.TopologyReason)
		if len(decision.PlacementHints) > 0 {
			fmt.Printf("   Hints:        %s\n", strings.Join(decision.PlacementHints, ", "))
		}
	}

	if decision.ElasticEnabled {
		fmt.Println("\n📈 Elastic Training:")
		fmt.Printf("   Workers:      %d - %d\n", decision.ElasticMinWorkers, decision.ElasticMaxWorkers)
		fmt.Printf("   Reason:       %s\n", decision.ElasticReason)
	}

	if decision.TargetCluster != "" {
		fmt.Println("\n🌍 Multi-Cluster:")
		fmt.Printf("   Cluster:      %s\n", decision.TargetCluster)
		fmt.Printf("   Reason:       %s\n", decision.ClusterReason)
	}

	if decision.InferenceConfig != nil {
		fmt.Println("\n🚀 Inference Optimization:")
		fmt.Printf("   Framework:    %s\n", decision.InferenceConfig.Framework)
		fmt.Printf("   TP Size:      %d\n", decision.InferenceConfig.TensorParallel)
		fmt.Printf("   KV Cache:     %v\n", decision.InferenceConfig.EnableKVCache)
		fmt.Printf("   Prefix Cache: %v\n", decision.InferenceConfig.EnablePrefixCache)
	}

	if decision.EstimatedCostPerHour > 0 {
		fmt.Println("\n💰 Cost Estimation:")
		fmt.Printf("   $/hour:       $%.2f\n", decision.EstimatedCostPerHour)
		fmt.Printf("   Best Cloud:   %s\n", decision.RecommendedCloud)
	}

	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
}
