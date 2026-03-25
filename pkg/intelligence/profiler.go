package intelligence

import (
	"fmt"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// ProfilingConfig holds the configuration for framework-specific profiling.
type ProfilingConfig struct {
	Enabled      bool
	Framework    string // "pytorch", "tensorflow", "jax"
	ProfileSteps int    // Number of steps to profile
	WarmupSteps  int    // Steps before profiling starts
	Activities   []string
	WithStack    bool // Capture stack traces
	OutputDir    string
	EnvVars      map[string]string
	SetupCode    string // Code to inject for profiling
}

// ProfilingAnalysis contains the results of profiling metric analysis.
type ProfilingAnalysis struct {
	Bottleneck      string  // "compute", "communication", "dataloader", "memory", "balanced"
	GPUUtilization  float64 // 0-100%
	CommOverhead    float64 // % of time spent in communication
	DataloaderWait  float64 // % of time waiting for data
	Recommendations []ProfilingRecommendation
}

// ProfilingRecommendation is a single profiling-driven optimization suggestion.
type ProfilingRecommendation struct {
	Category string
	Fix      string
	Impact   string // "high", "medium", "low"
	EnvVar   string // Env var to apply the fix
	Value    string
}

// GenerateProfilingConfig creates a profiling configuration tailored to the
// detected framework and job specification.
func GenerateProfilingConfig(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *ProfilingConfig {
	framework := frameworkName(workloadType)

	profileSteps := 20
	warmupSteps := 5

	cfg := &ProfilingConfig{
		Enabled:      true,
		Framework:    framework,
		ProfileSteps: profileSteps,
		WarmupSteps:  warmupSteps,
		OutputDir:    "/profiling",
		EnvVars: map[string]string{
			"TAKSHA_PROFILE_ENABLED": "1",
			"TAKSHA_PROFILE_STEPS":   fmt.Sprintf("%d", profileSteps),
			"TAKSHA_PROFILE_OUTPUT":  "/profiling",
		},
	}

	switch framework {
	case "pytorch":
		cfg.Activities = []string{"cpu", "cuda"}
		cfg.WithStack = true
		cfg.SetupCode = pytorchProfilerSetupCode(profileSteps, warmupSteps)
	case "tensorflow":
		cfg.Activities = []string{"cpu", "cuda"}
		cfg.WithStack = false
		cfg.SetupCode = tensorflowProfilerSetupCode(profileSteps)
	case "jax":
		cfg.Activities = []string{"cpu", "cuda"}
		cfg.WithStack = false
		cfg.SetupCode = jaxProfilerSetupCode()
	default:
		cfg.Activities = []string{"cpu"}
		cfg.WithStack = false
	}

	return cfg
}

// AnalyzeProfile takes profiling metrics and classifies the bottleneck, then
// generates an optimization recipe with concrete recommendations.
func AnalyzeProfile(gpuUtil float64, commPercent float64, dataloaderPercent float64, memoryPressure float64) *ProfilingAnalysis {
	bottleneck := classifyBottleneck(gpuUtil, commPercent, dataloaderPercent, memoryPressure)

	analysis := &ProfilingAnalysis{
		Bottleneck:     bottleneck,
		GPUUtilization: gpuUtil,
		CommOverhead:   commPercent,
		DataloaderWait: dataloaderPercent,
	}

	analysis.Recommendations = buildProfilingRecommendations(bottleneck)
	return analysis
}

// classifyBottleneck determines the primary bottleneck from profiling metrics.
func classifyBottleneck(gpuUtil, commPercent, dataloaderPercent, memoryPressure float64) string {
	if dataloaderPercent > 30 {
		return "dataloader"
	}
	if commPercent > 40 {
		return "communication"
	}
	if gpuUtil < 60 && memoryPressure < 50 {
		return "compute"
	}
	if memoryPressure > 90 {
		return "memory"
	}
	return "balanced"
}

// buildProfilingRecommendations generates actionable recommendations for the
// identified bottleneck category.
func buildProfilingRecommendations(bottleneck string) []ProfilingRecommendation {
	switch bottleneck {
	case "dataloader":
		return []ProfilingRecommendation{
			{Category: "data", Fix: "Use FFCV or WebDataset for faster data loading", Impact: "high", EnvVar: "TAKSHA_DATALOADER", Value: "ffcv"},
			{Category: "data", Fix: "Increase num_workers to saturate I/O pipeline", Impact: "high", EnvVar: "TAKSHA_NUM_WORKERS", Value: "8"},
			{Category: "data", Fix: "Enable pin_memory for faster host-to-device transfers", Impact: "medium", EnvVar: "TAKSHA_PIN_MEMORY", Value: "1"},
			{Category: "data", Fix: "Increase prefetch_factor to overlap data loading with compute", Impact: "medium", EnvVar: "TAKSHA_PREFETCH_FACTOR", Value: "4"},
		}
	case "communication":
		return []ProfilingRecommendation{
			{Category: "network", Fix: "Enable gradient compression to reduce allreduce payload", Impact: "high", EnvVar: "TAKSHA_GRAD_COMPRESSION", Value: "1"},
			{Category: "network", Fix: "Use sparse allreduce for models with sparse gradients", Impact: "medium", EnvVar: "TAKSHA_SPARSE_ALLREDUCE", Value: "1"},
			{Category: "network", Fix: "Increase batch size to reduce communication rounds per epoch", Impact: "high", EnvVar: "TAKSHA_BATCH_SCALE", Value: "2x"},
			{Category: "network", Fix: "Use NCCL Tree algorithm for better multi-node bandwidth", Impact: "medium", EnvVar: "NCCL_ALGO", Value: "Tree"},
		}
	case "compute":
		return []ProfilingRecommendation{
			{Category: "compute", Fix: "Enable torch.compile for graph-level operator fusion", Impact: "high", EnvVar: "TAKSHA_TORCH_COMPILE", Value: "1"},
			{Category: "compute", Fix: "Use channels_last memory format for convolution speedup", Impact: "medium", EnvVar: "TAKSHA_CHANNELS_LAST", Value: "1"},
			{Category: "compute", Fix: "Set cudnn.benchmark=True for optimal kernel selection", Impact: "medium", EnvVar: "TAKSHA_CUDNN_BENCHMARK", Value: "1"},
			{Category: "compute", Fix: "Enable operator fusion to reduce kernel launch overhead", Impact: "low", EnvVar: "TAKSHA_OP_FUSION", Value: "1"},
		}
	case "memory":
		return []ProfilingRecommendation{
			{Category: "memory", Fix: "Enable gradient checkpointing to trade compute for memory", Impact: "high", EnvVar: "TAKSHA_GRAD_CHECKPOINT", Value: "1"},
			{Category: "memory", Fix: "Enable mixed precision (fp16/bf16) to halve memory usage", Impact: "high", EnvVar: "TAKSHA_MIXED_PRECISION", Value: "bf16"},
			{Category: "memory", Fix: "Reduce batch size to lower peak memory consumption", Impact: "medium", EnvVar: "TAKSHA_BATCH_SCALE", Value: "0.5x"},
			{Category: "memory", Fix: "Enable activation offload to CPU for large models", Impact: "medium", EnvVar: "TAKSHA_ACTIVATION_OFFLOAD", Value: "1"},
		}
	default: // balanced
		return []ProfilingRecommendation{
			{Category: "compute", Fix: "Well optimized. Consider torch.compile for additional 10-30% speedup", Impact: "low", EnvVar: "TAKSHA_TORCH_COMPILE", Value: "1"},
		}
	}
}

// frameworkName maps a WorkloadType to a profiling framework identifier.
func frameworkName(wt slurm.WorkloadType) string {
	switch wt {
	case slurm.WorkloadTypePyTorch:
		return "pytorch"
	case slurm.WorkloadTypeTensorFlow:
		return "tensorflow"
	case slurm.WorkloadTypeJAX:
		return "jax"
	default:
		return strings.ToLower(wt.String())
	}
}

// pytorchProfilerSetupCode returns a PyTorch profiler context manager snippet.
func pytorchProfilerSetupCode(profileSteps, warmupSteps int) string {
	return fmt.Sprintf(`import torch.profiler
profiler = torch.profiler.profile(
    activities=[
        torch.profiler.ProfilerActivity.CPU,
        torch.profiler.ProfilerActivity.CUDA,
    ],
    schedule=torch.profiler.schedule(wait=1, warmup=%d, active=%d, repeat=1),
    on_trace_ready=torch.profiler.tensorboard_trace_handler("/profiling"),
    record_shapes=True,
    with_stack=True,
)
profiler.start()`, warmupSteps, profileSteps)
}

// tensorflowProfilerSetupCode returns a TensorFlow profiler snippet.
func tensorflowProfilerSetupCode(profileSteps int) string {
	return fmt.Sprintf(`import tensorflow as tf
tf.profiler.experimental.start("/profiling")
# Profile for %d steps, then call:
# tf.profiler.experimental.stop()`, profileSteps)
}

// jaxProfilerSetupCode returns a JAX profiler snippet.
func jaxProfilerSetupCode() string {
	return `import jax
jax.profiler.start_trace("/profiling")`
}
