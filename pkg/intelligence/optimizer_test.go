package intelligence

import (
	"context"
	"testing"
)

func TestNewFrameworkOptimizer(t *testing.T) {
	config := OptimizerConfig{
		EnableAutoTuning:     true,
		EnableCompiler:       true,
		TargetGPUUtilization: 0.85,
		TargetMemoryUsage:    0.80,
	}

	opt := NewFrameworkOptimizer(config)
	if opt == nil {
		t.Fatal("expected non-nil optimizer")
	}

	// Check GPU specs are initialized
	if len(opt.gpuSpecs) == 0 {
		t.Error("expected GPU specs to be initialized")
	}

	// Check framework knowledge is initialized
	if len(opt.frameworkKnowledge) == 0 {
		t.Error("expected framework knowledge to be initialized")
	}
}

func TestGPUSpecs(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	// Test A100-80GB specs
	a100 := opt.gpuSpecs[GPUA100_80GB]
	if a100.MemoryGB != 80 {
		t.Errorf("expected A100-80GB to have 80GB memory, got %d", a100.MemoryGB)
	}
	if a100.Architecture != "Ampere" {
		t.Errorf("expected A100 architecture Ampere, got %s", a100.Architecture)
	}

	// Test H100 specs
	h100 := opt.gpuSpecs[GPUH100_80GB]
	if h100.MemoryGB != 80 {
		t.Errorf("expected H100-80GB to have 80GB memory, got %d", h100.MemoryGB)
	}
	if h100.TFLOPsFP8 == 0 {
		t.Error("expected H100 to have FP8 TFLOPS > 0")
	}
}

func TestFrameworkKnowledge(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	// Test PyTorch knowledge
	pytorch := opt.frameworkKnowledge[FrameworkPyTorch]
	if pytorch == nil {
		t.Fatal("expected PyTorch knowledge")
	}
	if !pytorch.SupportsDDP {
		t.Error("expected PyTorch to support DDP")
	}
	if !pytorch.SupportsFSDP {
		t.Error("expected PyTorch to support FSDP")
	}
	if !pytorch.SupportsCompile {
		t.Error("expected PyTorch to support compile")
	}

	// Test TensorFlow knowledge
	tf := opt.frameworkKnowledge[FrameworkTensorFlow]
	if tf == nil {
		t.Fatal("expected TensorFlow knowledge")
	}
	if tf.SupportsFSDP {
		t.Error("TensorFlow should not support FSDP")
	}

	// Test Ray knowledge
	ray := opt.frameworkKnowledge[FrameworkRay]
	if ray == nil {
		t.Fatal("expected Ray knowledge")
	}
	if ray.CommunicationPattern != "point-to-point" {
		t.Errorf("expected Ray to use point-to-point, got %s", ray.CommunicationPattern)
	}
}

func TestAnalyzeWorkload_SmallModel(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	profile := WorkloadProfile{
		Framework:      FrameworkPyTorch,
		ModelSize:      ModelSmall,
		NumGPUs:        4,
		GPUType:        GPUA100_40GB,
		MixedPrecision: false,
	}

	plan, err := opt.AnalyzeWorkload(context.Background(), profile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Small models should recommend DDP
	if plan.RecommendedStrategy != StrategyDDP {
		t.Errorf("expected DDP for small model, got %s", plan.RecommendedStrategy)
	}

	// Should recommend mixed precision
	hasMixedPrecisionRec := false
	for _, rec := range plan.Recommendations {
		if rec.Category == "Mixed Precision" {
			hasMixedPrecisionRec = true
			break
		}
	}
	if !hasMixedPrecisionRec {
		t.Error("expected mixed precision recommendation for non-mixed-precision workload")
	}
}

func TestAnalyzeWorkload_LargeModel(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	profile := WorkloadProfile{
		Framework:      FrameworkPyTorch,
		ModelSize:      ModelLarge,
		NumGPUs:        8,
		GPUType:        GPUA100_80GB,
		MixedPrecision: true,
	}

	plan, err := opt.AnalyzeWorkload(context.Background(), profile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Large models should recommend ZeRO-3 or FSDP
	validStrategies := map[ParallelStrategy]bool{
		StrategyZeRO3: true,
		StrategyFSDP:  true,
	}
	if !validStrategies[plan.RecommendedStrategy] {
		t.Errorf("expected ZeRO-3 or FSDP for large model, got %s", plan.RecommendedStrategy)
	}
}

func TestAnalyzeWorkload_HugeModel(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	profile := WorkloadProfile{
		Framework:      FrameworkPyTorch,
		ModelSize:      ModelHuge,
		NumGPUs:        64,
		GPUType:        GPUH100_80GB,
		MixedPrecision: true,
	}

	plan, err := opt.AnalyzeWorkload(context.Background(), profile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Huge models should recommend hybrid parallelism
	if plan.RecommendedStrategy != StrategyHybrid {
		t.Errorf("expected Hybrid for huge model, got %s", plan.RecommendedStrategy)
	}
}

func TestRecommendGPUType(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	tests := []struct {
		name      string
		modelSize ModelSize
		expected  GPUType
	}{
		{"tiny model", ModelTiny, GPUL40S},
		{"small model", ModelSmall, GPUL40S},
		{"medium model", ModelMedium, GPUA100_40GB},
		{"large model", ModelLarge, GPUH100_80GB},
		{"huge model", ModelHuge, GPUH100_80GB},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profile := WorkloadProfile{ModelSize: tt.modelSize}
			result := opt.recommendGPUType(profile)
			if result != tt.expected {
				t.Errorf("for %s expected %s, got %s", tt.name, tt.expected, result)
			}
		})
	}
}

func TestMemoryOptimization(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})
	knowledge := opt.frameworkKnowledge[FrameworkPyTorch]

	// Profile that would benefit from gradient checkpointing
	profile := WorkloadProfile{
		Framework: FrameworkPyTorch,
		ModelSize: ModelLarge,
		NumGPUs:   4,
		GPUType:   GPUA100_40GB,
		BatchSize: 32,
	}

	config := opt.analyzeMemory(profile, knowledge)

	// Large model on 40GB GPU should recommend checkpointing
	if !config.GradientCheckpointing {
		t.Error("expected gradient checkpointing for large model on 40GB GPU")
	}
}

func TestNetworkOptimization(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})
	knowledge := opt.frameworkKnowledge[FrameworkPyTorch]

	// Multi-node profile
	profile := WorkloadProfile{
		Framework: FrameworkPyTorch,
		NumGPUs:   32, // Multi-node
		GPUType:   GPUH100_80GB,
	}

	config := opt.analyzeNetwork(profile, knowledge)

	// Should recommend RDMA for multi-node
	if !config.UseRDMA {
		t.Error("expected RDMA for multi-node")
	}

	// H100 has NVLink
	if !config.UseNVLink {
		t.Error("expected NVLink for H100")
	}
}

func TestDataLoadingOptimization(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	profile := WorkloadProfile{
		NumGPUs:     8,
		GPUType:     GPUH100_80GB,
		DatasetSize: 5 * 1024 * 1024 * 1024, // 5GB
	}

	config := opt.analyzeDataLoading(profile)

	// Should recommend caching for small dataset
	if !config.CacheDataset {
		t.Error("expected dataset caching for 5GB dataset")
	}

	// Should have multiple workers
	if config.NumWorkers < 8 {
		t.Errorf("expected at least 8 workers, got %d", config.NumWorkers)
	}

	// Should pin memory
	if !config.PinMemory {
		t.Error("expected pin_memory=True")
	}
}

func TestEstimateSpeedup(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	plan := &OptimizationPlan{
		Recommendations: []OptimizationRecommendation{
			{Category: "Mixed Precision"},
			{Category: "Compilation"},
		},
	}

	speedup := opt.estimateSpeedup(plan)

	// Mixed precision (1.8x) * compilation (1.25x) = 2.25x
	if speedup < 2.0 {
		t.Errorf("expected speedup > 2.0, got %f", speedup)
	}
}

func TestEstimateCostSaving(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	plan := &OptimizationPlan{
		Profile: WorkloadProfile{
			NumGPUs: 8,
		},
		RecommendedGPUs:  4,
		EstimatedSpeedup: 2.0,
	}

	saving := opt.estimateCostSaving(plan)

	// 50% time saving + 50% GPU saving = significant cost reduction
	if saving < 0.25 {
		t.Errorf("expected significant cost saving, got %f", saving)
	}
}

func TestParallelStrategyRecommendation(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	tests := []struct {
		name      string
		framework Framework
		modelSize ModelSize
		gpuType   GPUType
		expected  []ParallelStrategy // Any of these is acceptable
	}{
		{
			name:      "tiny PyTorch",
			framework: FrameworkPyTorch,
			modelSize: ModelTiny,
			gpuType:   GPUA100_40GB,
			expected:  []ParallelStrategy{StrategyDDP, StrategyDataParallel},
		},
		{
			name:      "medium PyTorch",
			framework: FrameworkPyTorch,
			modelSize: ModelMedium,
			gpuType:   GPUA100_40GB,
			expected:  []ParallelStrategy{StrategyDDP, StrategyFSDP, StrategyZeRO2},
		},
		{
			name:      "large DeepSpeed",
			framework: FrameworkDeepSpeed,
			modelSize: ModelLarge,
			gpuType:   GPUH100_80GB,
			expected:  []ParallelStrategy{StrategyZeRO3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			knowledge := opt.frameworkKnowledge[tt.framework]
			if knowledge == nil {
				knowledge = opt.frameworkKnowledge[FrameworkPyTorch]
			}

			profile := WorkloadProfile{
				Framework: tt.framework,
				ModelSize: tt.modelSize,
				GPUType:   tt.gpuType,
			}

			result := opt.recommendParallelStrategy(profile, knowledge)

			found := false
			for _, exp := range tt.expected {
				if result == exp {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("for %s expected one of %v, got %s", tt.name, tt.expected, result)
			}
		})
	}
}

func TestBestPracticesIncluded(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	profile := WorkloadProfile{
		Framework: FrameworkPyTorch,
		ModelSize: ModelMedium,
		NumGPUs:   4,
		GPUType:   GPUA100_80GB,
	}

	plan, err := opt.AnalyzeWorkload(context.Background(), profile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should include best practice recommendations
	hasBestPractice := false
	for _, rec := range plan.Recommendations {
		if rec.Category == "Best Practice" {
			hasBestPractice = true
			break
		}
	}
	if !hasBestPractice {
		t.Error("expected best practice recommendations")
	}
}

func TestRecommendationPriority(t *testing.T) {
	opt := NewFrameworkOptimizer(OptimizerConfig{})

	profile := WorkloadProfile{
		Framework:      FrameworkPyTorch,
		ModelSize:      ModelMedium,
		NumGPUs:        4,
		GPUType:        GPUA100_80GB,
		MixedPrecision: false,
	}

	plan, err := opt.AnalyzeWorkload(context.Background(), profile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Recommendations should be sorted by priority
	for i := 1; i < len(plan.Recommendations); i++ {
		if plan.Recommendations[i].Priority < plan.Recommendations[i-1].Priority {
			t.Errorf("recommendations not sorted by priority at index %d", i)
		}
	}
}
