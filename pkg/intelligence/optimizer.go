// Package intelligence provides ML framework optimization recommendations.
// It analyzes parsed HPC job specifications (GPU count, node count, framework type)
// and recommends optimal distributed training settings based on real ML engineering
// best practices.
package intelligence

// OptimizationPlan contains recommended settings for a workload.
type OptimizationPlan struct {
	RecommendedStrategy ParallelStrategy
	MemoryConfig        MemoryConfig
	NetworkConfig       NetworkConfig
	DataConfig          DataConfig
	EstimatedSpeedup    float64
	Recommendations     []Recommendation
}

// ParallelStrategy defines the distributed parallelism approach.
type ParallelStrategy string

const (
	StrategyDDP              ParallelStrategy = "ddp"
	StrategyFSDP             ParallelStrategy = "fsdp"
	StrategyZeRO2            ParallelStrategy = "zero2"
	StrategyZeRO3            ParallelStrategy = "zero3"
	StrategyPipelineParallel ParallelStrategy = "pipeline_parallel"
	StrategyTensorParallel   ParallelStrategy = "tensor_parallel"
	StrategyNone             ParallelStrategy = "none"
)

// MemoryConfig holds memory optimization recommendations.
type MemoryConfig struct {
	GradientCheckpointing   bool
	ActivationRecomputation bool
	CPUOffload              bool
	OptimalBatchSize        int
	MixedPrecision          string // "fp16", "bf16", "fp32"
}

// NetworkConfig holds network optimization recommendations.
type NetworkConfig struct {
	UseRDMA         bool
	UseNVLink       bool
	GradCompression bool
	NCCLAlgorithm   string // "Ring", "Tree"
}

// DataConfig holds data loading optimization recommendations.
type DataConfig struct {
	NumWorkers     int
	PrefetchFactor int
	PinMemory      bool
}

// Recommendation is a single actionable optimization suggestion.
type Recommendation struct {
	Category           string
	Description        string
	RecommendedSetting string
	AutoApplicable     bool
	Impact             string // "high", "medium", "low"
}
