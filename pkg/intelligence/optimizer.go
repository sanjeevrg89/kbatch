// Package intelligence provides ML-powered optimization for HPC workloads
package intelligence

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// Framework represents an ML/HPC framework
type Framework string

const (
	FrameworkPyTorch    Framework = "pytorch"
	FrameworkTensorFlow Framework = "tensorflow"
	FrameworkJAX        Framework = "jax"
	FrameworkDeepSpeed  Framework = "deepspeed"
	FrameworkMegatron   Framework = "megatron"
	FrameworkRay        Framework = "ray"
	FrameworkHorovod    Framework = "horovod"
	FrameworkMPI        Framework = "mpi"
	FrameworkDask       Framework = "dask"
	FrameworkSpark      Framework = "spark"
	FrameworkCustom     Framework = "custom"
)

// ParallelStrategy represents a distributed training strategy
type ParallelStrategy string

const (
	StrategyDataParallel    ParallelStrategy = "data_parallel"
	StrategyDDP             ParallelStrategy = "ddp"
	StrategyFSDP            ParallelStrategy = "fsdp"
	StrategyModelParallel   ParallelStrategy = "model_parallel"
	StrategyTensorParallel  ParallelStrategy = "tensor_parallel"
	StrategyPipelineParallel ParallelStrategy = "pipeline_parallel"
	StrategyZeRO1           ParallelStrategy = "zero1"
	StrategyZeRO2           ParallelStrategy = "zero2"
	StrategyZeRO3           ParallelStrategy = "zero3"
	StrategyMixed           ParallelStrategy = "mixed"
	StrategyHybrid          ParallelStrategy = "hybrid"
)

// GPUType represents different GPU models
type GPUType string

const (
	GPUA100_40GB  GPUType = "a100-40gb"
	GPUA100_80GB  GPUType = "a100-80gb"
	GPUH100_80GB  GPUType = "h100-80gb"
	GPUH100_141GB GPUType = "h100-nvl"
	GPUL40S       GPUType = "l40s"
	GPUA10G       GPUType = "a10g"
	GPUMi250      GPUType = "mi250"
	GPUMi300X     GPUType = "mi300x"
)

// WorkloadProfile describes the characteristics of a workload
type WorkloadProfile struct {
	Framework         Framework
	DetectedFramework bool
	ModelSize         ModelSize
	BatchSize         int
	GradientAccum     int
	MixedPrecision    bool
	GradientCheckpoint bool
	CurrentStrategy   ParallelStrategy
	NumGPUs           int
	GPUType           GPUType
	MemoryPerGPU      int64 // bytes
	ComputeIntensity  float64
	CommunicationRatio float64
	DatasetSize       int64 // bytes
	EpochsPlanned     int
	EstimatedFLOPs    float64
}

// ModelSize represents model scale categories
type ModelSize string

const (
	ModelTiny   ModelSize = "tiny"   // < 100M params
	ModelSmall  ModelSize = "small"  // 100M - 1B params
	ModelMedium ModelSize = "medium" // 1B - 10B params
	ModelLarge  ModelSize = "large"  // 10B - 100B params
	ModelHuge   ModelSize = "huge"   // > 100B params
)

// OptimizationRecommendation contains optimization suggestions
type OptimizationRecommendation struct {
	Category         string
	Priority         int // 1 = highest
	CurrentSetting   string
	RecommendedSetting string
	ExpectedImprovement string
	Reasoning        string
	CodeSnippet      string
	Confidence       float64
	AutoApplicable   bool
}

// OptimizationPlan contains all optimizations for a workload
type OptimizationPlan struct {
	WorkloadID       string
	Profile          WorkloadProfile
	Recommendations  []OptimizationRecommendation
	RecommendedGPUs  int
	RecommendedGPUType GPUType
	RecommendedStrategy ParallelStrategy
	EstimatedSpeedup float64
	EstimatedCostSaving float64
	NetworkConfig    NetworkOptimization
	MemoryConfig     MemoryOptimization
	DataConfig       DataOptimization
}

// NetworkOptimization contains network-related optimizations
type NetworkOptimization struct {
	UseNVLink       bool
	UseRDMA         bool
	BucketSize      int64  // bytes, for gradient bucketing
	AllReduceAlgo   string // ring, tree, etc.
	GradCompression bool
	AsyncAllReduce  bool
}

// MemoryOptimization contains memory-related optimizations
type MemoryOptimization struct {
	GradientCheckpointing bool
	ActivationRecomputation bool
	CPUOffload           bool
	NVMeOffload          bool
	MemoryFragmentationFix bool
	CacheClear           bool
	OptimalBatchSize     int
}

// DataOptimization contains data loading optimizations
type DataOptimization struct {
	NumWorkers       int
	PrefetchFactor   int
	PinMemory        bool
	PersistentWorkers bool
	DropLast         bool
	ShuffleStrategy  string
	CacheDataset     bool
}

// FrameworkOptimizer provides framework-aware optimizations
type FrameworkOptimizer struct {
	mu sync.RWMutex

	// GPU specifications
	gpuSpecs map[GPUType]GPUSpec

	// Framework-specific knowledge
	frameworkKnowledge map[Framework]*FrameworkKnowledge

	// Historical performance data
	performanceHistory map[string][]PerformanceRecord

	// Configuration
	config OptimizerConfig
}

// GPUSpec contains specifications for a GPU type
type GPUSpec struct {
	Type           GPUType
	MemoryGB       int
	MemoryBandwidth float64 // GB/s
	TFLOPsFP32     float64
	TFLOPsFP16     float64
	TFLOPsBF16     float64
	TFLOPsFP8      float64
	NVLinkBandwidth float64 // GB/s, 0 if not available
	PCIeBandwidth   float64 // GB/s
	TDP            int     // watts
	Architecture   string
}

// FrameworkKnowledge contains framework-specific optimization rules
type FrameworkKnowledge struct {
	Framework           Framework
	OptimalBatchMultiple int
	SupportsDP          bool
	SupportsDDP         bool
	SupportsFSDP        bool
	SupportsDeepSpeed   bool
	SupportsCompile     bool
	SupportsFlashAttn   bool
	MaxGPUsEfficient    int
	MinGPUsEfficient    int
	MemoryOverhead      float64 // multiplier
	CommunicationPattern string
	BestPractices       []string
}

// PerformanceRecord stores historical performance data
type PerformanceRecord struct {
	Timestamp       time.Time
	WorkloadHash    string
	Framework       Framework
	Strategy        ParallelStrategy
	GPUType         GPUType
	NumGPUs         int
	BatchSize       int
	ThroughputSPS   float64 // samples per second
	GPUUtilization  float64
	MemoryUsed      int64
	CommunicationTime float64
	ComputeTime     float64
}

// OptimizerConfig configures the framework optimizer
type OptimizerConfig struct {
	EnableAutoTuning     bool
	EnableCompiler       bool
	TargetGPUUtilization float64
	TargetMemoryUsage    float64
	MaxTrials            int
	TrialTimeout         time.Duration
}

// NewFrameworkOptimizer creates a new framework-aware optimizer
func NewFrameworkOptimizer(config OptimizerConfig) *FrameworkOptimizer {
	opt := &FrameworkOptimizer{
		gpuSpecs:           initGPUSpecs(),
		frameworkKnowledge: initFrameworkKnowledge(),
		performanceHistory: make(map[string][]PerformanceRecord),
		config:             config,
	}
	return opt
}

func initGPUSpecs() map[GPUType]GPUSpec {
	return map[GPUType]GPUSpec{
		GPUA100_40GB: {
			Type:            GPUA100_40GB,
			MemoryGB:        40,
			MemoryBandwidth: 1555,
			TFLOPsFP32:      19.5,
			TFLOPsFP16:      312,
			TFLOPsBF16:      312,
			NVLinkBandwidth: 600,
			PCIeBandwidth:   64,
			TDP:             400,
			Architecture:    "Ampere",
		},
		GPUA100_80GB: {
			Type:            GPUA100_80GB,
			MemoryGB:        80,
			MemoryBandwidth: 2039,
			TFLOPsFP32:      19.5,
			TFLOPsFP16:      312,
			TFLOPsBF16:      312,
			NVLinkBandwidth: 600,
			PCIeBandwidth:   64,
			TDP:             400,
			Architecture:    "Ampere",
		},
		GPUH100_80GB: {
			Type:            GPUH100_80GB,
			MemoryGB:        80,
			MemoryBandwidth: 3350,
			TFLOPsFP32:      67,
			TFLOPsFP16:      1979,
			TFLOPsBF16:      1979,
			TFLOPsFP8:       3958,
			NVLinkBandwidth: 900,
			PCIeBandwidth:   128,
			TDP:             700,
			Architecture:    "Hopper",
		},
		GPUH100_141GB: {
			Type:            GPUH100_141GB,
			MemoryGB:        141,
			MemoryBandwidth: 3900,
			TFLOPsFP32:      67,
			TFLOPsFP16:      1979,
			TFLOPsBF16:      1979,
			TFLOPsFP8:       3958,
			NVLinkBandwidth: 1800,
			PCIeBandwidth:   128,
			TDP:             700,
			Architecture:    "Hopper",
		},
		GPUL40S: {
			Type:            GPUL40S,
			MemoryGB:        48,
			MemoryBandwidth: 864,
			TFLOPsFP32:      91.6,
			TFLOPsFP16:      183,
			TFLOPsBF16:      183,
			NVLinkBandwidth: 0,
			PCIeBandwidth:   64,
			TDP:             350,
			Architecture:    "Ada Lovelace",
		},
		GPUA10G: {
			Type:            GPUA10G,
			MemoryGB:        24,
			MemoryBandwidth: 600,
			TFLOPsFP32:      31.2,
			TFLOPsFP16:      125,
			TFLOPsBF16:      125,
			NVLinkBandwidth: 0,
			PCIeBandwidth:   64,
			TDP:             150,
			Architecture:    "Ampere",
		},
		GPUMi250: {
			Type:            GPUMi250,
			MemoryGB:        128,
			MemoryBandwidth: 3200,
			TFLOPsFP32:      45.3,
			TFLOPsFP16:      362,
			TFLOPsBF16:      362,
			NVLinkBandwidth: 0,
			PCIeBandwidth:   64,
			TDP:             500,
			Architecture:    "CDNA2",
		},
		GPUMi300X: {
			Type:            GPUMi300X,
			MemoryGB:        192,
			MemoryBandwidth: 5300,
			TFLOPsFP32:      163,
			TFLOPsFP16:      1307,
			TFLOPsBF16:      1307,
			TFLOPsFP8:       2600,
			NVLinkBandwidth: 0,
			PCIeBandwidth:   128,
			TDP:             750,
			Architecture:    "CDNA3",
		},
	}
}

func initFrameworkKnowledge() map[Framework]*FrameworkKnowledge {
	return map[Framework]*FrameworkKnowledge{
		FrameworkPyTorch: {
			Framework:           FrameworkPyTorch,
			OptimalBatchMultiple: 8,
			SupportsDP:          true,
			SupportsDDP:         true,
			SupportsFSDP:        true,
			SupportsDeepSpeed:   true,
			SupportsCompile:     true,
			SupportsFlashAttn:   true,
			MaxGPUsEfficient:    4096,
			MinGPUsEfficient:    1,
			MemoryOverhead:      1.2,
			CommunicationPattern: "all-reduce",
			BestPractices: []string{
				"Use torch.compile() for 10-30% speedup",
				"Enable TF32 for A100/H100",
				"Use Flash Attention 2 for transformers",
				"Prefer BF16 over FP16 for stability",
				"Use gradient checkpointing for large models",
			},
		},
		FrameworkTensorFlow: {
			Framework:           FrameworkTensorFlow,
			OptimalBatchMultiple: 8,
			SupportsDP:          true,
			SupportsDDP:         true,
			SupportsFSDP:        false,
			SupportsDeepSpeed:   false,
			SupportsCompile:     true,
			SupportsFlashAttn:   false,
			MaxGPUsEfficient:    512,
			MinGPUsEfficient:    1,
			MemoryOverhead:      1.3,
			CommunicationPattern: "all-reduce",
			BestPractices: []string{
				"Use tf.function for graph compilation",
				"Enable XLA for fusion optimizations",
				"Use MirroredStrategy for multi-GPU",
				"Enable mixed precision with policy",
			},
		},
		FrameworkJAX: {
			Framework:           FrameworkJAX,
			OptimalBatchMultiple: 8,
			SupportsDP:          true,
			SupportsDDP:         true,
			SupportsFSDP:        true,
			SupportsDeepSpeed:   false,
			SupportsCompile:     true,
			SupportsFlashAttn:   true,
			MaxGPUsEfficient:    2048,
			MinGPUsEfficient:    1,
			MemoryOverhead:      1.15,
			CommunicationPattern: "all-reduce",
			BestPractices: []string{
				"Use pjit for automatic parallelism",
				"Enable donation for memory efficiency",
				"Use scan instead of Python loops",
				"Prefer BF16 on TPUs and H100s",
			},
		},
		FrameworkDeepSpeed: {
			Framework:           FrameworkDeepSpeed,
			OptimalBatchMultiple: 8,
			SupportsDP:          true,
			SupportsDDP:         true,
			SupportsFSDP:        false,
			SupportsDeepSpeed:   true,
			SupportsCompile:     false,
			SupportsFlashAttn:   true,
			MaxGPUsEfficient:    4096,
			MinGPUsEfficient:    1,
			MemoryOverhead:      1.1,
			CommunicationPattern: "all-reduce",
			BestPractices: []string{
				"Use ZeRO-3 for models > 10B parameters",
				"Enable CPU offload for memory savings",
				"Use activation checkpointing with ZeRO",
				"Enable gradient accumulation",
			},
		},
		FrameworkRay: {
			Framework:           FrameworkRay,
			OptimalBatchMultiple: 1,
			SupportsDP:          true,
			SupportsDDP:         false,
			SupportsFSDP:        false,
			SupportsDeepSpeed:   true,
			SupportsCompile:     false,
			SupportsFlashAttn:   false,
			MaxGPUsEfficient:    1000,
			MinGPUsEfficient:    1,
			MemoryOverhead:      1.25,
			CommunicationPattern: "point-to-point",
			BestPractices: []string{
				"Use Ray Train for distributed training",
				"Configure object store size appropriately",
				"Use placement groups for GPU locality",
				"Enable tensor parallelism for large models",
			},
		},
		FrameworkHorovod: {
			Framework:           FrameworkHorovod,
			OptimalBatchMultiple: 8,
			SupportsDP:          true,
			SupportsDDP:         true,
			SupportsFSDP:        false,
			SupportsDeepSpeed:   false,
			SupportsCompile:     false,
			SupportsFlashAttn:   false,
			MaxGPUsEfficient:    2048,
			MinGPUsEfficient:    2,
			MemoryOverhead:      1.2,
			CommunicationPattern: "all-reduce",
			BestPractices: []string{
				"Use NCCL backend for best performance",
				"Enable tensor fusion for small gradients",
				"Use Horovod Timeline for profiling",
				"Scale learning rate with batch size",
			},
		},
		FrameworkMPI: {
			Framework:           FrameworkMPI,
			OptimalBatchMultiple: 1,
			SupportsDP:          false,
			SupportsDDP:         false,
			SupportsFSDP:        false,
			SupportsDeepSpeed:   false,
			SupportsCompile:     false,
			SupportsFlashAttn:   false,
			MaxGPUsEfficient:    10000,
			MinGPUsEfficient:    2,
			MemoryOverhead:      1.1,
			CommunicationPattern: "mixed",
			BestPractices: []string{
				"Use non-blocking collectives",
				"Overlap computation and communication",
				"Use derived datatypes for efficiency",
				"Pin memory for CUDA-aware MPI",
			},
		},
	}
}

// AnalyzeWorkload analyzes a workload and returns optimization recommendations
func (o *FrameworkOptimizer) AnalyzeWorkload(ctx context.Context, profile WorkloadProfile) (*OptimizationPlan, error) {
	plan := &OptimizationPlan{
		Profile: profile,
	}

	// Detect framework if not specified
	if !profile.DetectedFramework {
		profile.Framework = o.detectFramework(profile)
	}

	// Get framework knowledge
	knowledge := o.frameworkKnowledge[profile.Framework]
	if knowledge == nil {
		knowledge = o.frameworkKnowledge[FrameworkCustom]
	}

	// Analyze and recommend parallel strategy
	plan.RecommendedStrategy = o.recommendParallelStrategy(profile, knowledge)
	plan.Recommendations = append(plan.Recommendations, o.buildStrategyRecommendation(profile, plan.RecommendedStrategy))

	// Analyze GPU configuration
	gpuRecs := o.analyzeGPUConfiguration(profile, knowledge)
	plan.Recommendations = append(plan.Recommendations, gpuRecs...)
	plan.RecommendedGPUs = o.calculateOptimalGPUs(profile)
	plan.RecommendedGPUType = o.recommendGPUType(profile)

	// Memory optimizations
	plan.MemoryConfig = o.analyzeMemory(profile, knowledge)
	plan.Recommendations = append(plan.Recommendations, o.buildMemoryRecommendations(profile, plan.MemoryConfig)...)

	// Network optimizations
	plan.NetworkConfig = o.analyzeNetwork(profile, knowledge)
	plan.Recommendations = append(plan.Recommendations, o.buildNetworkRecommendations(profile, plan.NetworkConfig)...)

	// Data loading optimizations
	plan.DataConfig = o.analyzeDataLoading(profile)
	plan.Recommendations = append(plan.Recommendations, o.buildDataRecommendations(profile, plan.DataConfig)...)

	// Framework-specific optimizations
	fwRecs := o.getFrameworkSpecificOptimizations(profile, knowledge)
	plan.Recommendations = append(plan.Recommendations, fwRecs...)

	// Sort recommendations by priority
	sort.Slice(plan.Recommendations, func(i, j int) bool {
		return plan.Recommendations[i].Priority < plan.Recommendations[j].Priority
	})

	// Calculate expected improvements
	plan.EstimatedSpeedup = o.estimateSpeedup(plan)
	plan.EstimatedCostSaving = o.estimateCostSaving(plan)

	return plan, nil
}

func (o *FrameworkOptimizer) detectFramework(profile WorkloadProfile) Framework {
	// Would analyze job script/config in real implementation
	return FrameworkPyTorch
}

func (o *FrameworkOptimizer) recommendParallelStrategy(profile WorkloadProfile, knowledge *FrameworkKnowledge) ParallelStrategy {
	gpuSpec := o.gpuSpecs[profile.GPUType]
	modelMemory := estimateModelMemory(profile.ModelSize)

	// Small models: use DDP
	if profile.ModelSize == ModelTiny || profile.ModelSize == ModelSmall {
		if knowledge.SupportsDDP {
			return StrategyDDP
		}
		return StrategyDataParallel
	}

	// Medium models: depends on GPU memory
	if profile.ModelSize == ModelMedium {
		gpuMemBytes := int64(gpuSpec.MemoryGB) * 1024 * 1024 * 1024
		if modelMemory < int64(float64(gpuMemBytes)*0.7) {
			return StrategyDDP
		}
		if knowledge.SupportsFSDP {
			return StrategyFSDP
		}
		if knowledge.SupportsDeepSpeed {
			return StrategyZeRO2
		}
	}

	// Large models: need sharding
	if profile.ModelSize == ModelLarge {
		if knowledge.SupportsDeepSpeed {
			return StrategyZeRO3
		}
		if knowledge.SupportsFSDP {
			return StrategyFSDP
		}
		return StrategyModelParallel
	}

	// Huge models: need tensor + pipeline parallelism
	if profile.ModelSize == ModelHuge {
		return StrategyHybrid
	}

	return StrategyDDP
}

func estimateModelMemory(size ModelSize) int64 {
	switch size {
	case ModelTiny:
		return 500 * 1024 * 1024 // 500MB
	case ModelSmall:
		return 2 * 1024 * 1024 * 1024 // 2GB
	case ModelMedium:
		return 10 * 1024 * 1024 * 1024 // 10GB
	case ModelLarge:
		return 50 * 1024 * 1024 * 1024 // 50GB
	case ModelHuge:
		return 200 * 1024 * 1024 * 1024 // 200GB
	default:
		return 5 * 1024 * 1024 * 1024 // 5GB default
	}
}

func (o *FrameworkOptimizer) buildStrategyRecommendation(profile WorkloadProfile, recommended ParallelStrategy) OptimizationRecommendation {
	rec := OptimizationRecommendation{
		Category:           "Parallel Strategy",
		Priority:           1,
		CurrentSetting:     string(profile.CurrentStrategy),
		RecommendedSetting: string(recommended),
		Confidence:         0.85,
		AutoApplicable:     true,
	}

	switch recommended {
	case StrategyDDP:
		rec.ExpectedImprovement = "Near-linear scaling up to 8 GPUs"
		rec.Reasoning = "DDP is optimal for models that fit in GPU memory"
		rec.CodeSnippet = `
# PyTorch DDP setup
import torch.distributed as dist
from torch.nn.parallel import DistributedDataParallel as DDP

dist.init_process_group(backend='nccl')
model = DDP(model, device_ids=[local_rank])`

	case StrategyFSDP:
		rec.ExpectedImprovement = "3-4x memory savings, train larger models"
		rec.Reasoning = "FSDP shards model across GPUs, enabling larger models"
		rec.CodeSnippet = `
# PyTorch FSDP setup
from torch.distributed.fsdp import FullyShardedDataParallel as FSDP

model = FSDP(model,
    sharding_strategy=ShardingStrategy.FULL_SHARD,
    mixed_precision=MixedPrecision(param_dtype=torch.bfloat16))`

	case StrategyZeRO2:
		rec.ExpectedImprovement = "2-3x memory savings, same throughput"
		rec.Reasoning = "ZeRO-2 partitions gradients and optimizer states"
		rec.CodeSnippet = `
# DeepSpeed ZeRO-2 config
{
    "zero_optimization": {
        "stage": 2,
        "offload_optimizer": {"device": "cpu"},
        "contiguous_gradients": true
    }
}`

	case StrategyZeRO3:
		rec.ExpectedImprovement = "8-10x memory savings for large models"
		rec.Reasoning = "ZeRO-3 partitions parameters, gradients, and optimizer states"
		rec.CodeSnippet = `
# DeepSpeed ZeRO-3 config
{
    "zero_optimization": {
        "stage": 3,
        "offload_param": {"device": "cpu"},
        "offload_optimizer": {"device": "cpu"},
        "sub_group_size": 1e9
    }
}`

	case StrategyHybrid:
		rec.ExpectedImprovement = "Train 100B+ parameter models"
		rec.Reasoning = "Hybrid parallelism combines tensor, pipeline, and data parallelism"
		rec.CodeSnippet = `
# Megatron-LM hybrid parallelism
# Tensor parallel across 8 GPUs per node
# Pipeline parallel across 4 nodes
# Data parallel for remaining GPUs`
	}

	return rec
}

func (o *FrameworkOptimizer) analyzeGPUConfiguration(profile WorkloadProfile, knowledge *FrameworkKnowledge) []OptimizationRecommendation {
	var recs []OptimizationRecommendation
	gpuSpec := o.gpuSpecs[profile.GPUType]

	// Check for mixed precision
	if !profile.MixedPrecision && gpuSpec.TFLOPsBF16 > 0 {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Mixed Precision",
			Priority:           2,
			CurrentSetting:     "FP32",
			RecommendedSetting: "BF16",
			ExpectedImprovement: fmt.Sprintf("2x throughput, %.0fx TFLOPS", gpuSpec.TFLOPsBF16/gpuSpec.TFLOPsFP32),
			Reasoning:         "BF16 provides FP32 range with FP16 performance on modern GPUs",
			Confidence:        0.95,
			AutoApplicable:    true,
			CodeSnippet: `
# Enable BF16 mixed precision
from torch.cuda.amp import autocast, GradScaler
scaler = GradScaler()

with autocast(dtype=torch.bfloat16):
    outputs = model(inputs)
    loss = criterion(outputs, targets)`,
		})
	}

	// Check GPU utilization patterns
	if profile.ComputeIntensity < 0.7 {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Batch Size",
			Priority:           2,
			CurrentSetting:     fmt.Sprintf("Batch: %d", profile.BatchSize),
			RecommendedSetting: fmt.Sprintf("Batch: %d", profile.BatchSize*2),
			ExpectedImprovement: "Better GPU utilization, 30-50% faster",
			Reasoning:         "Current batch size underutilizes GPU compute",
			Confidence:        0.8,
			AutoApplicable:    false,
		})
	}

	// Flash Attention recommendation
	if knowledge.SupportsFlashAttn && gpuSpec.Architecture == "Hopper" || gpuSpec.Architecture == "Ampere" {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Attention Optimization",
			Priority:           2,
			CurrentSetting:     "Standard attention",
			RecommendedSetting: "Flash Attention 2",
			ExpectedImprovement: "2-4x faster attention, 5-20x memory savings",
			Reasoning:         "Flash Attention uses IO-aware algorithms optimized for GPU memory hierarchy",
			Confidence:        0.9,
			AutoApplicable:    true,
			CodeSnippet: `
# Enable Flash Attention 2
model = AutoModel.from_pretrained(
    model_name,
    attn_implementation="flash_attention_2",
    torch_dtype=torch.bfloat16
)`,
		})
	}

	// torch.compile recommendation for PyTorch
	if profile.Framework == FrameworkPyTorch && knowledge.SupportsCompile {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Compilation",
			Priority:           3,
			CurrentSetting:     "Eager mode",
			RecommendedSetting: "torch.compile()",
			ExpectedImprovement: "10-40% speedup on modern GPUs",
			Reasoning:         "torch.compile fuses operations and generates optimized kernels",
			Confidence:        0.85,
			AutoApplicable:    true,
			CodeSnippet: `
# Compile the model
model = torch.compile(model, mode="reduce-overhead")
# Or for maximum performance:
model = torch.compile(model, mode="max-autotune")`,
		})
	}

	return recs
}

func (o *FrameworkOptimizer) calculateOptimalGPUs(profile WorkloadProfile) int {
	// Based on model size and strategy
	modelMem := estimateModelMemory(profile.ModelSize)
	gpuSpec := o.gpuSpecs[profile.GPUType]
	gpuMem := int64(gpuSpec.MemoryGB) * 1024 * 1024 * 1024

	switch profile.CurrentStrategy {
	case StrategyDDP:
		// Model must fit in each GPU
		if modelMem*2 > gpuMem { // 2x for gradients
			return 8 // Minimum for this model size
		}
		// Scale based on throughput needs
		return profile.NumGPUs

	case StrategyFSDP, StrategyZeRO3:
		// Can shard across GPUs
		minGPUs := int(math.Ceil(float64(modelMem*4) / float64(gpuMem)))
		return max(minGPUs, 4)

	case StrategyHybrid:
		// Large models need many GPUs
		return max(profile.NumGPUs, 32)

	default:
		return profile.NumGPUs
	}
}

func (o *FrameworkOptimizer) recommendGPUType(profile WorkloadProfile) GPUType {
	// For large models, prefer high-memory GPUs
	if profile.ModelSize == ModelLarge || profile.ModelSize == ModelHuge {
		if _, ok := o.gpuSpecs[GPUH100_80GB]; ok {
			return GPUH100_80GB
		}
		return GPUA100_80GB
	}

	// For medium models, balance cost and performance
	if profile.ModelSize == ModelMedium {
		return GPUA100_40GB
	}

	// For small models, cost-effective GPUs
	return GPUL40S
}

func (o *FrameworkOptimizer) analyzeMemory(profile WorkloadProfile, knowledge *FrameworkKnowledge) MemoryOptimization {
	config := MemoryOptimization{}

	gpuSpec := o.gpuSpecs[profile.GPUType]
	modelMem := estimateModelMemory(profile.ModelSize)
	gpuMem := int64(gpuSpec.MemoryGB) * 1024 * 1024 * 1024

	// Recommend gradient checkpointing for large models
	if modelMem > gpuMem/2 {
		config.GradientCheckpointing = true
		config.ActivationRecomputation = true
	}

	// CPU offload for very large models
	if modelMem > gpuMem*2 && profile.NumGPUs < 8 {
		config.CPUOffload = true
	}

	// Calculate optimal batch size
	availableMem := int64(float64(gpuMem) * 0.8) // 80% usable
	activationMem := modelMem / 4                // Rough estimate
	batchMem := availableMem - modelMem - activationMem
	config.OptimalBatchSize = int(batchMem / (1024 * 1024 * int64(profile.NumGPUs))) // Rough estimate

	if config.OptimalBatchSize < profile.BatchSize {
		config.CacheClear = true
	}

	return config
}

func (o *FrameworkOptimizer) buildMemoryRecommendations(profile WorkloadProfile, config MemoryOptimization) []OptimizationRecommendation {
	var recs []OptimizationRecommendation

	if config.GradientCheckpointing && !profile.GradientCheckpoint {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Memory Optimization",
			Priority:           3,
			CurrentSetting:     "No checkpointing",
			RecommendedSetting: "Gradient checkpointing",
			ExpectedImprovement: "60-70% memory reduction",
			Reasoning:         "Trade compute for memory by recomputing activations during backward pass",
			Confidence:        0.9,
			AutoApplicable:    true,
			CodeSnippet: `
# Enable gradient checkpointing
model.gradient_checkpointing_enable()
# Or for specific layers:
from torch.utils.checkpoint import checkpoint
output = checkpoint(layer, input)`,
		})
	}

	if config.CPUOffload {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Memory Optimization",
			Priority:           4,
			CurrentSetting:     "GPU-only",
			RecommendedSetting: "CPU offload",
			ExpectedImprovement: "Train 2-3x larger models",
			Reasoning:         "Offload optimizer states and parameters to CPU memory",
			Confidence:        0.75,
			AutoApplicable:    true,
			CodeSnippet: `
# DeepSpeed CPU offload config
{
    "zero_optimization": {
        "stage": 3,
        "offload_param": {"device": "cpu", "pin_memory": true},
        "offload_optimizer": {"device": "cpu", "pin_memory": true}
    }
}`,
		})
	}

	return recs
}

func (o *FrameworkOptimizer) analyzeNetwork(profile WorkloadProfile, knowledge *FrameworkKnowledge) NetworkOptimization {
	config := NetworkOptimization{}
	gpuSpec := o.gpuSpecs[profile.GPUType]

	// Use NVLink if available
	if gpuSpec.NVLinkBandwidth > 0 {
		config.UseNVLink = true
	}

	// Use RDMA for multi-node
	if profile.NumGPUs > 8 {
		config.UseRDMA = true
	}

	// Gradient compression for large scale
	if profile.NumGPUs > 64 {
		config.GradCompression = true
	}

	// Bucket size based on model size
	switch profile.ModelSize {
	case ModelTiny, ModelSmall:
		config.BucketSize = 25 * 1024 * 1024 // 25MB
	case ModelMedium:
		config.BucketSize = 50 * 1024 * 1024 // 50MB
	default:
		config.BucketSize = 100 * 1024 * 1024 // 100MB
	}

	// All-reduce algorithm
	if profile.NumGPUs <= 8 {
		config.AllReduceAlgo = "ring"
	} else {
		config.AllReduceAlgo = "tree"
	}

	return config
}

func (o *FrameworkOptimizer) buildNetworkRecommendations(profile WorkloadProfile, config NetworkOptimization) []OptimizationRecommendation {
	var recs []OptimizationRecommendation

	if config.UseRDMA {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Network",
			Priority:           3,
			CurrentSetting:     "TCP/IP",
			RecommendedSetting: "RDMA/InfiniBand",
			ExpectedImprovement: "5-10x lower latency for collectives",
			Reasoning:         "RDMA enables direct memory access between nodes",
			Confidence:        0.9,
			AutoApplicable:    false,
			CodeSnippet: `
# Set NCCL to use InfiniBand
export NCCL_IB_DISABLE=0
export NCCL_NET_GDR_LEVEL=5
export NCCL_ALGO=Tree`,
		})
	}

	if config.GradCompression {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Communication",
			Priority:           4,
			CurrentSetting:     "Uncompressed gradients",
			RecommendedSetting: "Gradient compression",
			ExpectedImprovement: "2-4x reduction in communication volume",
			Reasoning:         "Compress gradients to reduce all-reduce overhead at scale",
			Confidence:        0.7,
			AutoApplicable:    true,
		})
	}

	return recs
}

func (o *FrameworkOptimizer) analyzeDataLoading(profile WorkloadProfile) DataOptimization {
	gpuSpec := o.gpuSpecs[profile.GPUType]

	// Workers per GPU
	numWorkers := 4
	if gpuSpec.TFLOPsFP32 > 50 { // Fast GPU needs more workers
		numWorkers = 8
	}

	return DataOptimization{
		NumWorkers:        numWorkers * profile.NumGPUs,
		PrefetchFactor:    2,
		PinMemory:         true,
		PersistentWorkers: true,
		DropLast:          true,
		ShuffleStrategy:   "per_epoch",
		CacheDataset:      profile.DatasetSize < 10*1024*1024*1024, // Cache if < 10GB
	}
}

func (o *FrameworkOptimizer) buildDataRecommendations(profile WorkloadProfile, config DataOptimization) []OptimizationRecommendation {
	var recs []OptimizationRecommendation

	if config.PinMemory {
		recs = append(recs, OptimizationRecommendation{
			Category:           "Data Loading",
			Priority:           5,
			CurrentSetting:     "Default data loader",
			RecommendedSetting: "Optimized data loader",
			ExpectedImprovement: "Eliminate data loading bottleneck",
			Reasoning:         "Pin memory and use persistent workers for faster data transfer",
			Confidence:        0.9,
			AutoApplicable:    true,
			CodeSnippet: fmt.Sprintf(`
# Optimized DataLoader
train_loader = DataLoader(
    dataset,
    batch_size=%d,
    num_workers=%d,
    pin_memory=True,
    persistent_workers=True,
    prefetch_factor=%d,
    drop_last=True
)`, profile.BatchSize, config.NumWorkers, config.PrefetchFactor),
		})
	}

	return recs
}

func (o *FrameworkOptimizer) getFrameworkSpecificOptimizations(profile WorkloadProfile, knowledge *FrameworkKnowledge) []OptimizationRecommendation {
	var recs []OptimizationRecommendation

	// Add best practices as recommendations
	for i, practice := range knowledge.BestPractices {
		if i >= 3 { // Limit to top 3
			break
		}
		recs = append(recs, OptimizationRecommendation{
			Category:           "Best Practice",
			Priority:           5 + i,
			RecommendedSetting: practice,
			Confidence:         0.7,
			AutoApplicable:     false,
		})
	}

	return recs
}

func (o *FrameworkOptimizer) estimateSpeedup(plan *OptimizationPlan) float64 {
	speedup := 1.0

	for _, rec := range plan.Recommendations {
		switch rec.Category {
		case "Mixed Precision":
			speedup *= 1.8
		case "Compilation":
			speedup *= 1.25
		case "Attention Optimization":
			speedup *= 1.3
		case "Parallel Strategy":
			if strings.Contains(rec.ExpectedImprovement, "linear scaling") {
				speedup *= 1.1
			}
		}
	}

	return speedup
}

func (o *FrameworkOptimizer) estimateCostSaving(plan *OptimizationPlan) float64 {
	// Cost saving comes from:
	// 1. Faster training (less GPU hours)
	// 2. Fewer GPUs needed
	// 3. Better GPU utilization

	speedup := plan.EstimatedSpeedup
	timeSaving := 1.0 - (1.0 / speedup)

	gpuSaving := 0.0
	if plan.RecommendedGPUs < plan.Profile.NumGPUs {
		gpuSaving = float64(plan.Profile.NumGPUs-plan.RecommendedGPUs) / float64(plan.Profile.NumGPUs)
	}

	return (timeSaving + gpuSaving) * 0.5 // Average
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
