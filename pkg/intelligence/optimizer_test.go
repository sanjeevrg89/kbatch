package intelligence

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestOptimize_SingleGPU(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 1,
		CPUsPerTask: 4,
		GRES:        "gpu:a100:1",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if plan.RecommendedStrategy != StrategyNone {
		t.Errorf("expected StrategyNone for single GPU, got %s", plan.RecommendedStrategy)
	}
	if plan.MemoryConfig.GradientCheckpointing {
		t.Error("gradient checkpointing should not be enabled for 1 GPU")
	}
	if plan.MemoryConfig.MixedPrecision != "bf16" {
		t.Errorf("expected bf16 for A100, got %s", plan.MemoryConfig.MixedPrecision)
	}
	if plan.MemoryConfig.OptimalBatchSize != 32 {
		t.Errorf("expected batch size 32, got %d", plan.MemoryConfig.OptimalBatchSize)
	}
	if plan.EstimatedSpeedup != 1.0 {
		t.Errorf("expected speedup 1.0, got %f", plan.EstimatedSpeedup)
	}
	if plan.DataConfig.NumWorkers != 4 {
		t.Errorf("expected 4 workers, got %d", plan.DataConfig.NumWorkers)
	}
	if !plan.DataConfig.PinMemory {
		t.Error("pin memory should be true for GPU workloads")
	}
}

func TestOptimize_4GPU_SingleNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:4",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if plan.RecommendedStrategy != StrategyDDP {
		t.Errorf("expected DDP for 4 GPUs single node, got %s", plan.RecommendedStrategy)
	}
	if plan.MemoryConfig.GradientCheckpointing {
		t.Error("gradient checkpointing should not be enabled for 4 GPUs")
	}
	if !plan.NetworkConfig.UseNVLink {
		t.Error("NVLink should be enabled for A100")
	}
	if plan.NetworkConfig.UseRDMA {
		t.Error("RDMA should not be enabled for single node")
	}
	if plan.MemoryConfig.OptimalBatchSize != 128 {
		t.Errorf("expected batch size 128, got %d", plan.MemoryConfig.OptimalBatchSize)
	}
}

func TestOptimize_32GPU_MultiNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		GRES:        "gpu:h100:8",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if plan.RecommendedStrategy != StrategyFSDP {
		t.Errorf("expected FSDP for 32 GPUs PyTorch, got %s", plan.RecommendedStrategy)
	}
	if plan.MemoryConfig.MixedPrecision != "bf16" {
		t.Errorf("expected bf16 for H100, got %s", plan.MemoryConfig.MixedPrecision)
	}
	if !plan.MemoryConfig.GradientCheckpointing {
		t.Error("gradient checkpointing should be enabled for 32 GPUs")
	}
	if !plan.MemoryConfig.ActivationRecomputation {
		t.Error("activation recomputation should be enabled for 32 GPUs")
	}
	if !plan.NetworkConfig.UseRDMA {
		t.Error("RDMA should be enabled for multi-node")
	}
	if !plan.NetworkConfig.UseNVLink {
		t.Error("NVLink should be enabled for H100")
	}
	if !plan.NetworkConfig.GradCompression {
		t.Error("gradient compression should be enabled for 32 GPUs")
	}
	if plan.DataConfig.NumWorkers != 8 {
		t.Errorf("expected 8 workers (capped), got %d", plan.DataConfig.NumWorkers)
	}
	// 4 nodes -- not >8 so Ring.
	if plan.NetworkConfig.NCCLAlgorithm != "Ring" {
		t.Errorf("expected Ring NCCL algorithm for 4 nodes, got %s", plan.NetworkConfig.NCCLAlgorithm)
	}
}

func TestOptimize_128GPU_LargeScale(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       16,
		GPUsPerNode: 8,
		CPUsPerTask: 32,
		GRES:        "gpu:h100:8",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if plan.RecommendedStrategy != StrategyFSDP {
		t.Errorf("expected FSDP for 128 GPUs, got %s", plan.RecommendedStrategy)
	}
	if !plan.MemoryConfig.CPUOffload {
		t.Error("CPU offload should be enabled for 128 GPUs with FSDP")
	}
	if !plan.MemoryConfig.ActivationRecomputation {
		t.Error("activation recomputation should be enabled for 128 GPUs")
	}
	if plan.NetworkConfig.NCCLAlgorithm != "Tree" {
		t.Errorf("expected Tree NCCL algorithm for 16 nodes, got %s", plan.NetworkConfig.NCCLAlgorithm)
	}
	if plan.MemoryConfig.OptimalBatchSize != 4096 {
		t.Errorf("expected batch size 4096 (capped), got %d", plan.MemoryConfig.OptimalBatchSize)
	}
	if plan.DataConfig.NumWorkers != 8 {
		t.Errorf("expected 8 workers (capped from 32), got %d", plan.DataConfig.NumWorkers)
	}

	// Verify tensor parallel recommendation is present for 128+ GPUs.
	foundTP := false
	for _, r := range plan.Recommendations {
		if r.RecommendedSetting == string(StrategyTensorParallel) {
			foundTP = true
			break
		}
	}
	if !foundTP {
		t.Error("expected tensor parallel recommendation for 128+ GPUs")
	}
}

func TestOptimize_256GPU_VeryLargeScale(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       32,
		GPUsPerNode: 8,
		CPUsPerTask: 32,
		GRES:        "gpu:h100:8",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if plan.RecommendedStrategy != StrategyFSDP {
		t.Errorf("expected FSDP for 256 GPUs, got %s", plan.RecommendedStrategy)
	}
	if !plan.MemoryConfig.CPUOffload {
		t.Error("CPU offload should be enabled for 256 GPUs")
	}
	if plan.MemoryConfig.OptimalBatchSize != 4096 {
		t.Errorf("expected batch size capped at 4096, got %d", plan.MemoryConfig.OptimalBatchSize)
	}
}

func TestOptimize_MPI_Workload(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:v100:4",
	}

	plan := Optimize(spec, slurm.WorkloadTypeMPI)

	// MPI workloads should use DDP, not FSDP.
	if plan.RecommendedStrategy != StrategyDDP {
		t.Errorf("expected DDP for MPI workload, got %s", plan.RecommendedStrategy)
	}
	if plan.MemoryConfig.MixedPrecision != "fp16" {
		t.Errorf("expected fp16 for V100, got %s", plan.MemoryConfig.MixedPrecision)
	}
	if !plan.NetworkConfig.UseRDMA {
		t.Error("RDMA should be enabled for multi-node MPI")
	}
}

func TestOptimize_Ray_Workload(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		GRES:        "gpu:a100:8",
	}

	plan := Optimize(spec, slurm.WorkloadTypeRay)

	if plan.RecommendedStrategy != StrategyNone {
		t.Errorf("expected StrategyNone for Ray (handles own parallelism), got %s", plan.RecommendedStrategy)
	}
}

func TestOptimize_RayTrain_Workload(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       2,
		GPUsPerNode: 8,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:8",
	}

	plan := Optimize(spec, slurm.WorkloadTypeRayTrain)

	if plan.RecommendedStrategy != StrategyNone {
		t.Errorf("expected StrategyNone for RayTrain, got %s", plan.RecommendedStrategy)
	}
}

func TestOptimize_TensorFlow_32GPU(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 8,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:8",
	}

	plan := Optimize(spec, slurm.WorkloadTypeTensorFlow)

	// TensorFlow doesn't get FSDP; it gets ZeRO2 in the 8-32 range.
	if plan.RecommendedStrategy != StrategyZeRO2 {
		t.Errorf("expected ZeRO2 for TensorFlow at 32 GPUs, got %s", plan.RecommendedStrategy)
	}
}

func TestOptimize_ZeroGPU(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 0,
		CPUsPerTask: 16,
	}

	plan := Optimize(spec, slurm.WorkloadTypeGenericBatch)

	if plan.RecommendedStrategy != StrategyNone {
		t.Errorf("expected StrategyNone for no GPUs, got %s", plan.RecommendedStrategy)
	}
	if plan.DataConfig.PinMemory {
		t.Error("pin memory should be false when no GPUs")
	}
	if plan.MemoryConfig.OptimalBatchSize != 32 {
		t.Errorf("expected batch size 32 for zero/no GPUs, got %d", plan.MemoryConfig.OptimalBatchSize)
	}
}

func TestOptimize_ConstraintGPUDetection(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:4",
		Constraint:  "h100",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if plan.MemoryConfig.MixedPrecision != "bf16" {
		t.Errorf("expected bf16 for H100 detected via constraint, got %s", plan.MemoryConfig.MixedPrecision)
	}
	if !plan.NetworkConfig.UseNVLink {
		t.Error("NVLink should be detected for H100 via constraint")
	}
}

func TestOptimize_HPC_Simulation(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       8,
		GPUsPerNode: 4,
		CPUsPerTask: 16,
		GRES:        "gpu:a100:4",
	}

	plan := Optimize(spec, slurm.WorkloadTypeGROMACS)

	if plan.RecommendedStrategy != StrategyNone {
		t.Errorf("expected StrategyNone for GROMACS, got %s", plan.RecommendedStrategy)
	}
}

func TestOptimize_5GPU_SingleNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 5,
		CPUsPerTask: 4,
		GRES:        "gpu:a100:5",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if plan.RecommendedStrategy != StrategyDDP {
		t.Errorf("expected DDP for 5 GPUs, got %s", plan.RecommendedStrategy)
	}
	if !plan.MemoryConfig.GradientCheckpointing {
		t.Error("gradient checkpointing should be enabled for 5 GPUs")
	}
}

func TestOptimize_NCCLAlgorithmThreshold(t *testing.T) {
	// 9 nodes should trigger Tree algorithm.
	spec := &slurm.JobSpec{
		Nodes:       9,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:4",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if plan.NetworkConfig.NCCLAlgorithm != "Tree" {
		t.Errorf("expected Tree for 9 nodes, got %s", plan.NetworkConfig.NCCLAlgorithm)
	}
}

func TestOptimize_RecommendationsPresent(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		GRES:        "gpu:h100:8",
	}

	plan := Optimize(spec, slurm.WorkloadTypePyTorch)

	if len(plan.Recommendations) == 0 {
		t.Fatal("expected recommendations to be generated")
	}

	categories := make(map[string]bool)
	for _, r := range plan.Recommendations {
		categories[r.Category] = true
		if r.Impact == "" {
			t.Errorf("recommendation %q has empty impact", r.Description)
		}
	}

	for _, cat := range []string{"parallelism", "memory", "network", "data"} {
		if !categories[cat] {
			t.Errorf("expected recommendation in category %q", cat)
		}
	}
}
