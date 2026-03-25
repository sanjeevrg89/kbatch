package intelligence

import (
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestRecommendCheckpoint_ShortJob(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 30 * time.Minute,
		Nodes:     1,
		Script:    "python train.py",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if cs.Enabled {
		t.Error("expected checkpointing disabled for short job (<1h)")
	}
	if len(cs.Recommendations) == 0 {
		t.Error("expected at least one recommendation for short job")
	}
}

func TestRecommendCheckpoint_MediumJob(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 3 * time.Hour,
		Nodes:     1,
		Script:    "python train.py",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if !cs.Enabled {
		t.Fatal("expected checkpointing enabled for 3h job")
	}
	if cs.IntervalMinutes != 30 {
		t.Errorf("expected 30 min interval for 1-4h job, got %d", cs.IntervalMinutes)
	}
}

func TestRecommendCheckpoint_LongJob(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 48 * time.Hour,
		Nodes:     2,
		Script:    "torchrun --nproc_per_node=4 train.py",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if !cs.Enabled {
		t.Fatal("expected checkpointing enabled for 48h job")
	}
	if cs.IntervalMinutes != 120 {
		t.Errorf("expected 120 min interval for >24h job, got %d", cs.IntervalMinutes)
	}
	if !cs.AsyncCheckpoint {
		t.Error("expected async checkpoint enabled for job >8h")
	}
}

func TestRecommendCheckpoint_SpotInstance(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 4 * time.Hour,
		Nodes:     1,
		Partition: "spot-gpu",
		Script:    "python train.py",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if !cs.Enabled {
		t.Fatal("expected checkpointing enabled")
	}
	// Base interval for 4h is 30 min; halved to 15 min for spot.
	if cs.IntervalMinutes != 15 {
		t.Errorf("expected 15 min interval for spot instance (halved from 30), got %d", cs.IntervalMinutes)
	}

	// Also verify requeue flag triggers spot detection.
	specRequeue := &slurm.JobSpec{
		TimeLimit: 8 * time.Hour,
		Nodes:     1,
		Requeue:   true,
		Script:    "python train.py",
	}
	csRequeue := RecommendCheckpoint(specRequeue, slurm.WorkloadTypePyTorch, nil)
	if csRequeue.IntervalMinutes != 30 {
		t.Errorf("expected 30 min interval for requeue spot (halved from 60), got %d", csRequeue.IntervalMinutes)
	}
}

func TestRecommendCheckpoint_BackendFSDP(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 6 * time.Hour,
		Nodes:     2,
		Script:    "torchrun --nproc_per_node=4 train.py --fsdp full_shard",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if cs.Backend != BackendFSDP {
		t.Errorf("expected backend %q, got %q", BackendFSDP, cs.Backend)
	}
	if v, ok := cs.EnvVars["FSDP_STATE_DICT_TYPE"]; !ok || v != "SHARDED_STATE_DICT" {
		t.Errorf("expected FSDP_STATE_DICT_TYPE=SHARDED_STATE_DICT, got %q", v)
	}
}

func TestRecommendCheckpoint_BackendDeepSpeed(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 12 * time.Hour,
		Nodes:     4,
		Script:    "deepspeed --num_gpus=8 train.py --deepspeed ds_config.json",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if cs.Backend != BackendDeepSpeed {
		t.Errorf("expected backend %q, got %q", BackendDeepSpeed, cs.Backend)
	}
	if _, ok := cs.EnvVars["DEEPSPEED_CHECKPOINT_DIR"]; !ok {
		t.Error("expected DEEPSPEED_CHECKPOINT_DIR env var")
	}
	if _, ok := cs.EnvVars["DEEPSPEED_CHECKPOINT_INTERVAL"]; !ok {
		t.Error("expected DEEPSPEED_CHECKPOINT_INTERVAL env var")
	}
}

func TestRecommendCheckpoint_BackendHuggingFace(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 2 * time.Hour,
		Nodes:     1,
		Script: `from transformers import Trainer, TrainingArguments
trainer = Trainer(model=model, args=TrainingArguments(output_dir="./results"))
trainer.train()`,
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if cs.Backend != BackendHuggingFace {
		t.Errorf("expected backend %q, got %q", BackendHuggingFace, cs.Backend)
	}
	if v, ok := cs.EnvVars["HF_SAVE_STEPS"]; !ok {
		t.Error("expected HF_SAVE_STEPS env var")
	} else if v != "1800" {
		// 30 min * 60 seconds = 1800 steps.
		t.Errorf("expected HF_SAVE_STEPS=1800, got %q", v)
	}
}

func TestRecommendCheckpoint_BackendLightning(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 5 * time.Hour,
		Nodes:     1,
		Script:    "import pytorch_lightning as pl\ntrainer = pl.Trainer(gpus=4)",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if cs.Backend != BackendPyTorchLightning {
		t.Errorf("expected backend %q, got %q", BackendPyTorchLightning, cs.Backend)
	}
	if _, ok := cs.EnvVars["PL_CHECKPOINT_DIR"]; !ok {
		t.Error("expected PL_CHECKPOINT_DIR env var")
	}
}

func TestRecommendCheckpoint_ShardedByModelSize(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 10 * time.Hour,
		Nodes:     2,
		Script:    "torchrun train.py",
	}
	memPred := &MemoryPrediction{
		EstimatedVRAMGB: 15.0, // > 10 GB threshold
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, memPred)

	if !cs.ShardedCheckpoint {
		t.Error("expected sharded checkpoint for model >10GB estimated VRAM")
	}
	if v, ok := cs.EnvVars["CHECKPOINT_SHARDED"]; !ok || v != "1" {
		t.Error("expected CHECKPOINT_SHARDED=1 env var")
	}
}

func TestRecommendCheckpoint_ShardedByNodeCount(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 6 * time.Hour,
		Nodes:     8, // > 4 nodes threshold
		Script:    "torchrun train.py",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	if !cs.ShardedCheckpoint {
		t.Error("expected sharded checkpoint for >4 nodes")
	}
}

func TestRecommendCheckpoint_NilSpec(t *testing.T) {
	cs := RecommendCheckpoint(nil, slurm.WorkloadTypePyTorch, nil)
	if cs.Enabled {
		t.Error("expected disabled strategy for nil spec")
	}
}

func TestRecommendCheckpoint_CommonEnvVars(t *testing.T) {
	spec := &slurm.JobSpec{
		TimeLimit: 6 * time.Hour,
		Nodes:     1,
		Script:    "python train.py",
	}

	cs := RecommendCheckpoint(spec, slurm.WorkloadTypePyTorch, nil)

	expected := map[string]string{
		"CHECKPOINT_DIR":              "/checkpoints",
		"CHECKPOINT_INTERVAL_MINUTES": "60",
		"CHECKPOINT_BACKEND":          "pytorch",
	}
	for k, want := range expected {
		if got, ok := cs.EnvVars[k]; !ok {
			t.Errorf("missing env var %s", k)
		} else if got != want {
			t.Errorf("env var %s: want %q, got %q", k, want, got)
		}
	}
}
