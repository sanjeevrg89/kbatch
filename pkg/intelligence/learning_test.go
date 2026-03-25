package intelligence

import (
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func makeRecord(id, gpuType, workloadType string, gpuCount int, succeeded bool, throughput float64, strategy ParallelStrategy, batchSize int, mixedPrec string, settings map[string]string) JobRecord {
	return JobRecord{
		ID:             id,
		Timestamp:      time.Now(),
		GPUType:        gpuType,
		GPUCount:       gpuCount,
		Nodes:          1,
		WorkloadType:   workloadType,
		Framework:      "pytorch",
		Strategy:       strategy,
		BatchSize:      batchSize,
		MixedPrecision: mixedPrec,
		Succeeded:      succeeded,
		ThroughputGPU:  throughput,
		GPUUtilization: 85.0,
		PeakMemoryGB:   40.0,
		Settings:       settings,
	}
}

func a100Spec(gpus int) *slurm.JobSpec {
	return &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: gpus,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:" + itoa(gpus),
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

// Test 1: Empty history returns zero confidence and generic recommendation.
func TestRecommend_EmptyHistory(t *testing.T) {
	lo := NewLearningOptimizer()
	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if rec.Confidence != 0.0 {
		t.Errorf("expected confidence 0.0, got %f", rec.Confidence)
	}
	if rec.BasedOnJobs != 0 {
		t.Errorf("expected 0 jobs, got %d", rec.BasedOnJobs)
	}
	if len(rec.Recommendations) == 0 {
		t.Fatal("expected at least one recommendation")
	}
	if rec.Recommendations[0] != "Limited history. Using default optimization. Run more jobs to improve recommendations." {
		t.Errorf("unexpected recommendation: %s", rec.Recommendations[0])
	}
}

// Test 2: One matching job returns low confidence.
func TestRecommend_OneMatch_LowConfidence(t *testing.T) {
	lo := NewLearningOptimizer()
	lo.RecordJob(makeRecord("j1", "a100", "PyTorch", 4, true, 100.0, StrategyDDP, 64, "bf16", nil))

	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if rec.Confidence != 0.3 {
		t.Errorf("expected confidence 0.3, got %f", rec.Confidence)
	}
	if rec.BasedOnJobs != 1 {
		t.Errorf("expected 1 job, got %d", rec.BasedOnJobs)
	}
}

// Test 3: 10 matching jobs returns high confidence and best throughput selected.
func TestRecommend_TenMatches_HighConfidence(t *testing.T) {
	lo := NewLearningOptimizer()
	for i := 0; i < 10; i++ {
		throughput := 50.0 + float64(i)*10 // 50, 60, ..., 140
		lo.RecordJob(makeRecord("j"+itoa(i), "a100", "PyTorch", 4, true, throughput, StrategyDDP, 32+i*8, "bf16", nil))
	}

	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if rec.Confidence != 0.8 {
		t.Errorf("expected confidence 0.8, got %f", rec.Confidence)
	}
	if rec.BasedOnJobs != 10 {
		t.Errorf("expected 10 jobs, got %d", rec.BasedOnJobs)
	}
	// Best throughput is 140.0 (last job, i=9), batch size = 32 + 9*8 = 104
	if rec.BatchSize != 104 {
		t.Errorf("expected batch size 104 from best performer, got %d", rec.BatchSize)
	}
}

// Test 4: No matching GPU type returns zero confidence.
func TestRecommend_NoMatchingGPUType(t *testing.T) {
	lo := NewLearningOptimizer()
	lo.RecordJob(makeRecord("j1", "v100", "PyTorch", 4, true, 100.0, StrategyDDP, 64, "fp16", nil))

	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if rec.Confidence != 0.0 {
		t.Errorf("expected confidence 0.0 for mismatched GPU, got %f", rec.Confidence)
	}
	if rec.BasedOnJobs != 0 {
		t.Errorf("expected 0 jobs, got %d", rec.BasedOnJobs)
	}
}

// Test 5: Mixed success/failure -- only successful jobs are used.
func TestRecommend_OnlySuccessful(t *testing.T) {
	lo := NewLearningOptimizer()
	// Failed job has higher throughput but should be excluded.
	lo.RecordJob(makeRecord("fail1", "a100", "PyTorch", 4, false, 999.0, StrategyFSDP, 256, "bf16", nil))
	lo.RecordJob(makeRecord("ok1", "a100", "PyTorch", 4, true, 80.0, StrategyDDP, 64, "bf16", nil))

	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if rec.BasedOnJobs != 1 {
		t.Errorf("expected 1 successful job, got %d", rec.BasedOnJobs)
	}
	if rec.Strategy != StrategyDDP {
		t.Errorf("expected DDP from successful job, got %s", rec.Strategy)
	}
}

// Test 6: Strategy from best performer is recommended.
func TestRecommend_StrategyFromBest(t *testing.T) {
	lo := NewLearningOptimizer()
	lo.RecordJob(makeRecord("j1", "a100", "PyTorch", 4, true, 50.0, StrategyDDP, 32, "fp16", nil))
	lo.RecordJob(makeRecord("j2", "a100", "PyTorch", 4, true, 150.0, StrategyFSDP, 128, "bf16", nil))
	lo.RecordJob(makeRecord("j3", "a100", "PyTorch", 4, true, 80.0, StrategyZeRO2, 64, "fp16", nil))

	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if rec.Strategy != StrategyFSDP {
		t.Errorf("expected FSDP from best throughput job, got %s", rec.Strategy)
	}
}

// Test 7: Batch size from best performer.
func TestRecommend_BatchSizeFromBest(t *testing.T) {
	lo := NewLearningOptimizer()
	lo.RecordJob(makeRecord("j1", "a100", "PyTorch", 4, true, 50.0, StrategyDDP, 32, "fp16", nil))
	lo.RecordJob(makeRecord("j2", "a100", "PyTorch", 4, true, 200.0, StrategyDDP, 128, "bf16", nil))

	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if rec.BatchSize != 128 {
		t.Errorf("expected batch size 128 from best performer, got %d", rec.BatchSize)
	}
	if rec.MixedPrecision != "bf16" {
		t.Errorf("expected bf16 from best performer, got %s", rec.MixedPrecision)
	}
}

// Test 8: Stats returns correct counts by workload type.
func TestStats_CorrectCounts(t *testing.T) {
	lo := NewLearningOptimizer()
	lo.RecordJob(makeRecord("j1", "a100", "PyTorch", 4, true, 100.0, StrategyDDP, 64, "bf16", nil))
	lo.RecordJob(makeRecord("j2", "a100", "PyTorch", 8, true, 90.0, StrategyDDP, 64, "bf16", nil))
	lo.RecordJob(makeRecord("j3", "a100", "TensorFlow", 4, true, 80.0, StrategyDDP, 32, "fp16", nil))
	lo.RecordJob(makeRecord("j4", "v100", "JAX", 2, false, 0.0, StrategyNone, 16, "fp32", nil))

	stats := lo.Stats()

	if stats["PyTorch"] != 2 {
		t.Errorf("expected 2 PyTorch jobs, got %d", stats["PyTorch"])
	}
	if stats["TensorFlow"] != 1 {
		t.Errorf("expected 1 TensorFlow job, got %d", stats["TensorFlow"])
	}
	if stats["JAX"] != 1 {
		t.Errorf("expected 1 JAX job, got %d", stats["JAX"])
	}
}

// Test 9: Similar GPU count matching (+-50%).
func TestRecommend_SimilarGPUCount(t *testing.T) {
	lo := NewLearningOptimizer()
	// Record with 6 GPUs should match spec with 4 GPUs (6/4 = 1.5, within range).
	lo.RecordJob(makeRecord("j1", "a100", "PyTorch", 6, true, 100.0, StrategyDDP, 64, "bf16", nil))
	// Record with 1 GPU should NOT match spec with 4 GPUs (1/4 = 0.25, out of range).
	lo.RecordJob(makeRecord("j2", "a100", "PyTorch", 1, true, 200.0, StrategyNone, 32, "fp16", nil))

	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if rec.BasedOnJobs != 1 {
		t.Errorf("expected 1 matching job (6 GPUs within +-50%% of 4), got %d", rec.BasedOnJobs)
	}
	if rec.Strategy != StrategyDDP {
		t.Errorf("expected DDP from the 6-GPU job, got %s", rec.Strategy)
	}
}

// Test 10: Settings propagation from best job.
func TestRecommend_SettingsPropagation(t *testing.T) {
	lo := NewLearningOptimizer()
	settings := map[string]string{
		"NCCL_ALGO":           "Tree",
		"NCCL_IB_DISABLE":     "0",
		"CUDA_VISIBLE_DEVICES": "0,1,2,3",
	}
	lo.RecordJob(makeRecord("j1", "a100", "PyTorch", 4, true, 150.0, StrategyFSDP, 128, "bf16", settings))

	rec := lo.Recommend(a100Spec(4), slurm.WorkloadTypePyTorch)

	if len(rec.Settings) != 3 {
		t.Errorf("expected 3 settings propagated, got %d", len(rec.Settings))
	}
	if rec.Settings["NCCL_ALGO"] != "Tree" {
		t.Errorf("expected NCCL_ALGO=Tree, got %s", rec.Settings["NCCL_ALGO"])
	}
	if rec.Settings["NCCL_IB_DISABLE"] != "0" {
		t.Errorf("expected NCCL_IB_DISABLE=0, got %s", rec.Settings["NCCL_IB_DISABLE"])
	}
}
