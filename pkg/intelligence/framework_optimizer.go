package intelligence

import (
	"fmt"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// Optimize analyzes a parsed Slurm job spec and workload type, returning an
// OptimizationPlan with recommended distributed training settings.
func Optimize(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *OptimizationPlan {
	totalGPUs := spec.TotalGPUs()
	multiNode := spec.Nodes > 1
	gpuType := inferGPUType(spec)

	plan := &OptimizationPlan{}

	plan.RecommendedStrategy = selectStrategy(totalGPUs, multiNode, workloadType)
	plan.MemoryConfig = buildMemoryConfig(totalGPUs, gpuType, plan.RecommendedStrategy)
	plan.NetworkConfig = buildNetworkConfig(totalGPUs, multiNode, spec.Nodes, gpuType)
	plan.DataConfig = buildDataConfig(spec.CPUsPerTask, totalGPUs)
	plan.EstimatedSpeedup = estimateSpeedup(totalGPUs, plan.RecommendedStrategy, multiNode)
	plan.Recommendations = buildRecommendations(spec, workloadType, plan)

	return plan
}

// selectStrategy picks the best parallel strategy based on scale and framework.
func selectStrategy(totalGPUs int, multiNode bool, wt slurm.WorkloadType) ParallelStrategy {
	// Ray manages its own parallelism.
	if wt == slurm.WorkloadTypeRay || wt == slurm.WorkloadTypeRayTrain || wt == slurm.WorkloadTypeRayServe {
		return StrategyNone
	}

	// MPI workloads use DDP at most; FSDP is not applicable.
	if wt == slurm.WorkloadTypeMPI {
		if totalGPUs <= 1 {
			return StrategyNone
		}
		return StrategyDDP
	}

	// HPC simulation workloads don't use ML parallelism strategies.
	if wt == slurm.WorkloadTypeOpenFOAM || wt == slurm.WorkloadTypeGROMACS || wt == slurm.WorkloadTypeLAMMPS {
		return StrategyNone
	}

	switch {
	case totalGPUs <= 1:
		return StrategyNone
	case totalGPUs <= 8:
		return StrategyDDP
	case totalGPUs <= 32:
		// PyTorch/JAX prefer FSDP; others get ZeRO2.
		if wt == slurm.WorkloadTypePyTorch || wt == slurm.WorkloadTypeJAX {
			return StrategyFSDP
		}
		return StrategyZeRO2
	case totalGPUs <= 128:
		if wt == slurm.WorkloadTypePyTorch || wt == slurm.WorkloadTypeJAX {
			return StrategyFSDP
		}
		return StrategyZeRO3
	default:
		// 128+ GPUs: FSDP + tensor parallel hybrid (reported as FSDP; the
		// tensor-parallel recommendation is added separately).
		return StrategyFSDP
	}
}

// knownGPUs are GPU model identifiers we recognize.
var knownGPUs = []string{"h100", "a100", "v100", "l40s", "a10", "a6000", "l4"}

// inferGPUType extracts the GPU model from the GRES string (e.g. "gpu:h100:4")
// or from the constraint field.
func inferGPUType(spec *slurm.JobSpec) string {
	gres := strings.ToLower(spec.GRES)
	parts := strings.Split(gres, ":")
	// GRES format is "gpu:MODEL:COUNT" or "gpu:COUNT". Check if parts[1] is a
	// known GPU model (not a bare count).
	if len(parts) >= 2 {
		candidate := parts[1]
		for _, gpu := range knownGPUs {
			if candidate == gpu {
				return candidate
			}
		}
	}
	// Check constraint field for GPU hints.
	constraint := strings.ToLower(spec.Constraint)
	for _, gpu := range knownGPUs {
		if strings.Contains(constraint, gpu) {
			return gpu
		}
	}
	return ""
}

// hasNVLink returns true for GPU types known to have NVLink interconnect.
func hasNVLink(gpuType string) bool {
	switch gpuType {
	case "h100", "a100":
		return true
	}
	return false
}

// buildMemoryConfig determines memory optimization settings.
func buildMemoryConfig(totalGPUs int, gpuType string, strategy ParallelStrategy) MemoryConfig {
	mc := MemoryConfig{
		MixedPrecision: selectMixedPrecision(gpuType),
	}

	if totalGPUs > 4 {
		mc.GradientCheckpointing = true
	}
	if totalGPUs > 16 {
		mc.ActivationRecomputation = true
	}
	if totalGPUs > 64 && (strategy == StrategyZeRO3 || strategy == StrategyFSDP) {
		mc.CPUOffload = true
	}

	mc.OptimalBatchSize = computeOptimalBatchSize(totalGPUs)

	return mc
}

// selectMixedPrecision picks the best precision format for the GPU type.
func selectMixedPrecision(gpuType string) string {
	switch gpuType {
	case "a100", "h100":
		return "bf16"
	case "v100":
		return "fp16"
	default:
		// Default to bf16 for modern GPUs, fp16 fallback when unknown.
		return "bf16"
	}
}

// computeOptimalBatchSize returns a batch size scaled linearly with GPU count,
// capped at 4096.
func computeOptimalBatchSize(totalGPUs int) int {
	if totalGPUs <= 0 {
		totalGPUs = 1
	}
	batch := 32 * totalGPUs
	if batch > 4096 {
		batch = 4096
	}
	return batch
}

// buildNetworkConfig determines network optimization settings.
func buildNetworkConfig(totalGPUs int, multiNode bool, nodeCount int, gpuType string) NetworkConfig {
	nc := NetworkConfig{}

	if multiNode {
		nc.UseRDMA = true
		if nodeCount > 8 {
			nc.NCCLAlgorithm = "Tree"
		} else {
			nc.NCCLAlgorithm = "Ring"
		}
	}

	if hasNVLink(gpuType) {
		nc.UseNVLink = true
	}

	if totalGPUs >= 32 {
		nc.GradCompression = true
	}

	return nc
}

// buildDataConfig determines data loading optimization settings.
func buildDataConfig(cpusPerTask, totalGPUs int) DataConfig {
	workers := cpusPerTask
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}

	dc := DataConfig{
		NumWorkers:     workers,
		PrefetchFactor: 2,
		PinMemory:      totalGPUs > 0,
	}

	return dc
}

// estimateSpeedup provides a rough speedup estimate relative to single-GPU.
func estimateSpeedup(totalGPUs int, strategy ParallelStrategy, multiNode bool) float64 {
	if totalGPUs <= 1 || strategy == StrategyNone {
		return 1.0
	}

	// Near-linear scaling for DDP on a single node.
	efficiency := 0.90
	if multiNode {
		efficiency = 0.80
	}

	// FSDP/ZeRO3 have slightly lower compute efficiency but enable larger models.
	switch strategy {
	case StrategyFSDP, StrategyZeRO3:
		efficiency -= 0.05
	case StrategyZeRO2:
		efficiency -= 0.03
	}

	speedup := float64(totalGPUs) * efficiency
	if speedup < 1.0 {
		speedup = 1.0
	}
	return speedup
}

// buildRecommendations generates actionable recommendations based on the full analysis.
func buildRecommendations(spec *slurm.JobSpec, wt slurm.WorkloadType, plan *OptimizationPlan) []Recommendation {
	var recs []Recommendation
	totalGPUs := spec.TotalGPUs()

	// Strategy recommendation.
	if plan.RecommendedStrategy != StrategyNone {
		recs = append(recs, Recommendation{
			Category:           "parallelism",
			Description:        fmt.Sprintf("Use %s for %d GPUs across %d node(s)", plan.RecommendedStrategy, totalGPUs, spec.Nodes),
			RecommendedSetting: string(plan.RecommendedStrategy),
			AutoApplicable:     true,
			Impact:             "high",
		})
	}

	// Tensor parallel hybrid for very large scale.
	if totalGPUs >= 128 {
		recs = append(recs, Recommendation{
			Category:           "parallelism",
			Description:        "Enable tensor parallelism alongside FSDP for 128+ GPU scale",
			RecommendedSetting: string(StrategyTensorParallel),
			AutoApplicable:     false,
			Impact:             "high",
		})
	}

	// Mixed precision.
	recs = append(recs, Recommendation{
		Category:           "memory",
		Description:        fmt.Sprintf("Use %s mixed precision for optimal throughput", plan.MemoryConfig.MixedPrecision),
		RecommendedSetting: plan.MemoryConfig.MixedPrecision,
		AutoApplicable:     true,
		Impact:             "high",
	})

	// Gradient checkpointing.
	if plan.MemoryConfig.GradientCheckpointing {
		recs = append(recs, Recommendation{
			Category:           "memory",
			Description:        "Enable gradient checkpointing to reduce memory footprint",
			RecommendedSetting: "gradient_checkpointing=true",
			AutoApplicable:     true,
			Impact:             "medium",
		})
	}

	// CPU offload.
	if plan.MemoryConfig.CPUOffload {
		recs = append(recs, Recommendation{
			Category:           "memory",
			Description:        "Enable CPU offload for ZeRO3/FSDP at large scale",
			RecommendedSetting: "cpu_offload=true",
			AutoApplicable:     true,
			Impact:             "medium",
		})
	}

	// RDMA.
	if plan.NetworkConfig.UseRDMA {
		recs = append(recs, Recommendation{
			Category:           "network",
			Description:        "Enable RDMA for efficient multi-node communication",
			RecommendedSetting: "NCCL_IB_DISABLE=0",
			AutoApplicable:     true,
			Impact:             "high",
		})
	}

	// NCCL algorithm.
	if plan.NetworkConfig.NCCLAlgorithm != "" {
		recs = append(recs, Recommendation{
			Category:           "network",
			Description:        fmt.Sprintf("Use NCCL %s algorithm for %d node(s)", plan.NetworkConfig.NCCLAlgorithm, spec.Nodes),
			RecommendedSetting: fmt.Sprintf("NCCL_ALGO=%s", plan.NetworkConfig.NCCLAlgorithm),
			AutoApplicable:     true,
			Impact:             "medium",
		})
	}

	// Gradient compression.
	if plan.NetworkConfig.GradCompression {
		recs = append(recs, Recommendation{
			Category:           "network",
			Description:        "Enable gradient compression to reduce communication overhead",
			RecommendedSetting: "gradient_compression=true",
			AutoApplicable:     true,
			Impact:             "medium",
		})
	}

	// Data loading.
	recs = append(recs, Recommendation{
		Category:           "data",
		Description:        fmt.Sprintf("Use %d data workers with prefetch factor %d", plan.DataConfig.NumWorkers, plan.DataConfig.PrefetchFactor),
		RecommendedSetting: fmt.Sprintf("num_workers=%d,prefetch_factor=%d", plan.DataConfig.NumWorkers, plan.DataConfig.PrefetchFactor),
		AutoApplicable:     true,
		Impact:             "low",
	})

	// Batch size.
	recs = append(recs, Recommendation{
		Category:           "data",
		Description:        fmt.Sprintf("Scale batch size to %d (32 x %d GPUs)", plan.MemoryConfig.OptimalBatchSize, totalGPUs),
		RecommendedSetting: fmt.Sprintf("batch_size=%d", plan.MemoryConfig.OptimalBatchSize),
		AutoApplicable:     false,
		Impact:             "medium",
	})

	return recs
}
