package intelligence

import (
	"fmt"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// CheckpointStrategy contains checkpoint configuration recommendations for a
// workload. It is produced by RecommendCheckpoint and can be used to inject
// checkpoint-related environment variables and mount paths into the translated
// Kubernetes workload.
type CheckpointStrategy struct {
	Enabled           bool
	IntervalMinutes   int               // How often to checkpoint
	Backend           string            // "fsdp", "deepspeed", "pytorch_lightning", "huggingface", "pytorch"
	StoragePath       string            // Recommended storage (PVC mount or S3/GCS)
	ShardedCheckpoint bool              // Use sharded saves for large models
	AsyncCheckpoint   bool              // Non-blocking checkpoint (Nebula-style)
	EnvVars           map[string]string // Env vars to inject into the container
	Recommendations   []string
}

// Checkpoint backend constants.
const (
	BackendFSDP              = "fsdp"
	BackendDeepSpeed         = "deepspeed"
	BackendPyTorchLightning  = "pytorch_lightning"
	BackendHuggingFace       = "huggingface"
	BackendPyTorch           = "pytorch"
)

// Checkpoint storage defaults.
const (
	defaultCheckpointPath = "/checkpoints"
)

// Thresholds for sharded checkpoint decisions.
const (
	shardedModelSizeGB = 10.0 // Enable sharding above this estimated model size
	shardedNodeCount   = 4    // Enable sharding above this node count
)

// RecommendCheckpoint analyzes a workload and returns a CheckpointStrategy with
// recommended checkpoint configuration. It considers walltime, spot risk,
// framework detection, model size, and node count.
func RecommendCheckpoint(spec *slurm.JobSpec, workloadType slurm.WorkloadType, memPrediction *MemoryPrediction) *CheckpointStrategy {
	if spec == nil {
		return &CheckpointStrategy{Enabled: false}
	}

	cs := &CheckpointStrategy{
		EnvVars: make(map[string]string),
	}

	// Step 1: Determine checkpoint interval based on walltime.
	interval := computeInterval(spec.TimeLimit)
	if interval == 0 {
		// Short job: no checkpointing needed.
		cs.Enabled = false
		cs.Recommendations = append(cs.Recommendations,
			"Job walltime under 1h: checkpointing not recommended")
		return cs
	}

	cs.Enabled = true

	// Halve the interval if spot/preemptible instance patterns detected.
	if detectSpotInstance(spec) {
		interval /= 2
		if interval < 5 {
			interval = 5
		}
		cs.Recommendations = append(cs.Recommendations,
			"Spot/preemptible instance detected: checkpoint interval halved for resilience")
	}
	cs.IntervalMinutes = interval

	// Step 2: Select backend based on framework signals in the script.
	cs.Backend = selectBackend(spec.Script)

	// Step 3: Determine sharded checkpoint.
	cs.ShardedCheckpoint = shouldShard(spec, memPrediction)
	if cs.ShardedCheckpoint {
		cs.Recommendations = append(cs.Recommendations,
			"Sharded checkpointing enabled for large model or multi-node job")
	}

	// Step 4: Async checkpoint for long-running jobs.
	if spec.TimeLimit > 8*time.Hour {
		cs.AsyncCheckpoint = true
		cs.Recommendations = append(cs.Recommendations,
			"Async checkpoint enabled to reduce overhead on long-running job (>8h)")
	}

	// Step 5: Storage path.
	cs.StoragePath = defaultCheckpointPath
	if detectCloudWorkload(spec) {
		cs.Recommendations = append(cs.Recommendations,
			"Cloud workload detected: consider S3/GCS backend instead of PVC for checkpoint storage")
	}

	// Step 6: Generate env vars.
	cs.EnvVars["CHECKPOINT_DIR"] = cs.StoragePath
	cs.EnvVars["CHECKPOINT_INTERVAL_MINUTES"] = fmt.Sprintf("%d", cs.IntervalMinutes)
	cs.EnvVars["CHECKPOINT_BACKEND"] = cs.Backend

	injectBackendEnvVars(cs)

	return cs
}

// computeInterval returns the checkpoint interval in minutes based on walltime.
// Returns 0 if checkpointing is not needed (walltime < 1h).
func computeInterval(walltime time.Duration) int {
	hours := walltime.Hours()
	switch {
	case hours < 1:
		return 0
	case hours <= 4:
		return 30
	case hours <= 24:
		return 60
	default:
		return 120
	}
}

// detectSpotInstance checks for spot/preemptible instance signals in the job
// spec. It looks at QOS, partition names, script content, and the requeue flag.
func detectSpotInstance(spec *slurm.JobSpec) bool {
	lower := strings.ToLower(spec.Script + " " + spec.Partition + " " + spec.QOS)
	spotPatterns := []string{
		"spot", "preempt", "preemptible", "interruptible",
		"--spot", "spot_instance", "spot-instance",
	}
	for _, p := range spotPatterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	// Requeue flag is a strong indicator of preemptible workloads.
	return spec.Requeue
}

// selectBackend inspects the job script for framework indicators and returns
// the appropriate checkpoint backend.
func selectBackend(script string) string {
	lower := strings.ToLower(script)

	// Order matters: check more specific frameworks first.
	switch {
	case containsAny(lower, "fsdp", "fully_sharded_data_parallel", "fullyshardeddataparallel"):
		return BackendFSDP
	case containsAny(lower, "deepspeed", "deep_speed"):
		return BackendDeepSpeed
	case containsAny(lower, "pytorch_lightning", "pytorch-lightning", "lightning", "pl.trainer", "pl.lightningmodule"):
		return BackendPyTorchLightning
	case containsAny(lower, "huggingface", "transformers", "trainer(", "trainingarguments", "hf_trainer"):
		return BackendHuggingFace
	default:
		return BackendPyTorch
	}
}

// shouldShard returns true if sharded checkpoints should be enabled based on
// estimated model size or node count.
func shouldShard(spec *slurm.JobSpec, memPrediction *MemoryPrediction) bool {
	if spec.Nodes > shardedNodeCount {
		return true
	}
	if memPrediction != nil && memPrediction.EstimatedVRAMGB > shardedModelSizeGB {
		return true
	}
	return false
}

// detectCloudWorkload checks for cloud-related patterns that suggest the job
// will run on cloud infrastructure where object storage is preferred.
func detectCloudWorkload(spec *slurm.JobSpec) bool {
	lower := strings.ToLower(spec.Script + " " + spec.Partition)
	return containsAny(lower, "s3://", "gs://", "aws", "gcp", "azure", "cloud")
}

// injectBackendEnvVars adds framework-specific environment variables to the
// checkpoint strategy.
func injectBackendEnvVars(cs *CheckpointStrategy) {
	switch cs.Backend {
	case BackendFSDP:
		cs.EnvVars["FSDP_STATE_DICT_TYPE"] = "SHARDED_STATE_DICT"
		cs.EnvVars["FSDP_CHECKPOINT_DIR"] = cs.StoragePath
	case BackendDeepSpeed:
		cs.EnvVars["DEEPSPEED_CHECKPOINT_DIR"] = cs.StoragePath
		cs.EnvVars["DEEPSPEED_CHECKPOINT_INTERVAL"] = fmt.Sprintf("%d", cs.IntervalMinutes)
	case BackendPyTorchLightning:
		cs.EnvVars["PL_CHECKPOINT_DIR"] = cs.StoragePath
		cs.EnvVars["PL_CHECKPOINT_EVERY_N_MINUTES"] = fmt.Sprintf("%d", cs.IntervalMinutes)
	case BackendHuggingFace:
		cs.EnvVars["HF_CHECKPOINT_DIR"] = cs.StoragePath
		// Convert interval to approximate steps (assuming ~1 step/second as default).
		saveSteps := cs.IntervalMinutes * 60
		cs.EnvVars["HF_SAVE_STEPS"] = fmt.Sprintf("%d", saveSteps)
	case BackendPyTorch:
		cs.EnvVars["TORCH_CHECKPOINT_DIR"] = cs.StoragePath
	}

	if cs.AsyncCheckpoint {
		cs.EnvVars["CHECKPOINT_ASYNC"] = "1"
	}
	if cs.ShardedCheckpoint {
		cs.EnvVars["CHECKPOINT_SHARDED"] = "1"
	}
}
