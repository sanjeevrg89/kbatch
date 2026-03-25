package intelligence

import (
	"math"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// MemoryPrediction contains the predicted GPU memory usage for a workload.
type MemoryPrediction struct {
	EstimatedVRAMGB    float64    // Predicted VRAM usage in GB
	AvailableVRAMGB    float64    // GPU VRAM capacity
	UtilizationPercent float64    // Estimated utilization %
	Risk               MemoryRisk // Risk level
	Warnings           []string
	Recommendations    []string
}

// MemoryRisk categorises the likelihood of running out of GPU memory.
type MemoryRisk string

const (
	MemoryRiskSafe     MemoryRisk = "safe"     // <70%
	MemoryRiskModerate MemoryRisk = "moderate" // 70-85%
	MemoryRiskHigh     MemoryRisk = "high"     // 85-95%
	MemoryRiskCritical MemoryRisk = "critical" // >95% — will likely OOM
)

// modelInfo holds static metadata about a known model architecture.
type modelInfo struct {
	Name   string
	Params float64 // parameter count
}

// knownModels maps lowercase search patterns to approximate parameter counts.
var knownModels = []modelInfo{
	// Order matters: more specific patterns first so "llama-70b" matches before
	// a hypothetical "llama" prefix.
	{Name: "llama-70b", Params: 70e9},
	{Name: "llama-13b", Params: 13e9},
	{Name: "llama-7b", Params: 7e9},
	{Name: "bert-large", Params: 340e6},
	{Name: "bert-base", Params: 110e6},
	{Name: "gpt-2", Params: 500e6},
	{Name: "vit-large", Params: 300e6},
	{Name: "resnet50", Params: 25e6},
}

// gpuVRAM maps GPU model substrings to VRAM in GB. Entries with more specific
// suffixes (e.g. "a100-80g") are checked first.
type gpuVRAMEntry struct {
	Substring string
	VRAMGB    float64
}

var gpuVRAMTable = []gpuVRAMEntry{
	// Specific variants first.
	{Substring: "v100-32g", VRAMGB: 32},
	{Substring: "a100-80g", VRAMGB: 80},
	// Generic models.
	{Substring: "b200", VRAMGB: 192},
	{Substring: "h100", VRAMGB: 80},
	{Substring: "a100", VRAMGB: 40},
	{Substring: "a10g", VRAMGB: 24},
	{Substring: "l4", VRAMGB: 24},
	{Substring: "v100", VRAMGB: 16},
	{Substring: "t4", VRAMGB: 16},
}

const defaultVRAMGB = 16.0

// PredictMemory analyses a Slurm job specification and returns a prediction of
// GPU memory usage along with risk assessment and recommendations.
func PredictMemory(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *MemoryPrediction {
	if spec == nil {
		return &MemoryPrediction{}
	}

	pred := &MemoryPrediction{}

	// Step 1: determine available VRAM.
	pred.AvailableVRAMGB = resolveGPUVRAM(spec)
	if pred.AvailableVRAMGB == 0 {
		// No GPU detected — nothing to predict.
		pred.Warnings = append(pred.Warnings, "no GPU detected in job specification")
		return pred
	}

	// Step 2: estimate model memory from script body.
	script := strings.ToLower(spec.Script)
	params, modelFound := detectModelParams(script)

	if !modelFound {
		pred.Warnings = append(pred.Warnings, "unknown model: memory estimate may be inaccurate")
		// Fall back to a conservative estimate: assume 1B params to still
		// provide some guidance.
		params = 1e9
	}

	// Determine bytes per parameter (base precision).
	bytesPerParam := 4.0 // fp32 default

	// Step 3: detect memory-saving techniques.
	hasGradCheckpoint := containsAny(script, "gradient_checkpointing", "checkpoint_activations")
	hasMixedPrecision := containsAny(script, "mixed_precision", "fp16", "bf16", "autocast")
	hasCPUOffload := containsAny(script, "cpu_offload")
	hasQuantization := containsAny(script, "8bit", "bnb", "bitsandbytes")
	hasLoRA := containsAny(script, "lora", "qlora")

	// Model memory in GB.
	modelMemGB := (params * bytesPerParam) / 1e9

	if hasMixedPrecision {
		// Mixed precision halves model + gradient memory.
		bytesPerParam = 2.0
		modelMemGB = (params * bytesPerParam) / 1e9
	}

	if hasQuantization {
		// 8-bit / 4-bit quantization reduces model memory to ~25%.
		modelMemGB *= 0.25
	}

	if hasLoRA {
		// LoRA/QLoRA: only 1-5% of model is trainable. This drastically
		// reduces optimizer state and gradient memory but the full model
		// must still be loaded (possibly quantized above).
		trainableFraction := 0.03 // middle of 1-5% range
		optimizerMemGB := modelMemGB * trainableFraction * 2 // Adam states for trainable params
		gradientMemGB := modelMemGB * trainableFraction
		activationMemGB := modelMemGB * trainableFraction * 2
		if hasGradCheckpoint {
			activationMemGB = modelMemGB * trainableFraction * math.Sqrt(2)
		}
		pred.EstimatedVRAMGB = modelMemGB + optimizerMemGB + gradientMemGB + activationMemGB
	} else {
		// Full training memory budget.
		// Optimizer state: Adam = 2x model, SGD = 1x. Default to Adam.
		optimizerMul := 2.0
		if containsAny(script, "sgd") && !containsAny(script, "adam", "adamw") {
			optimizerMul = 1.0
		}
		optimizerMemGB := modelMemGB * optimizerMul
		if hasCPUOffload {
			optimizerMemGB *= 0.20 // 80% reduction
		}

		gradientMemGB := modelMemGB

		activationMemGB := modelMemGB * 2.0
		if hasGradCheckpoint {
			activationMemGB = modelMemGB * math.Sqrt(2)
		}

		pred.EstimatedVRAMGB = modelMemGB + optimizerMemGB + gradientMemGB + activationMemGB
	}

	// Step 4: calculate risk.
	pred.UtilizationPercent = (pred.EstimatedVRAMGB / pred.AvailableVRAMGB) * 100
	pred.Risk = classifyRisk(pred.UtilizationPercent)

	// Step 5: generate recommendations.
	pred.Recommendations = buildMemoryRecommendations(pred.Risk, hasGradCheckpoint, hasMixedPrecision, hasLoRA, modelFound)

	if pred.Risk == MemoryRiskCritical {
		pred.Warnings = append(pred.Warnings, "predicted OOM: estimated VRAM exceeds available GPU memory")
	}

	return pred
}

// resolveGPUVRAM determines the GPU VRAM capacity from GRES and Constraint fields.
func resolveGPUVRAM(spec *slurm.JobSpec) float64 {
	combined := strings.ToLower(spec.GRES + " " + spec.Constraint)

	// No GPU indicator at all.
	if !strings.Contains(strings.ToLower(spec.GRES), "gpu") && spec.GPUsPerNode == 0 {
		return 0
	}

	for _, entry := range gpuVRAMTable {
		if strings.Contains(combined, entry.Substring) {
			return entry.VRAMGB
		}
	}
	return defaultVRAMGB
}

// detectModelParams searches the script body for known model names and returns
// the estimated parameter count. The boolean indicates whether a model was found.
func detectModelParams(script string) (float64, bool) {
	for _, m := range knownModels {
		if strings.Contains(script, m.Name) {
			return m.Params, true
		}
	}
	return 0, false
}

// containsAny returns true if s contains any of the given substrings.
func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// classifyRisk maps a utilization percentage to a MemoryRisk level.
func classifyRisk(utilization float64) MemoryRisk {
	switch {
	case utilization > 95:
		return MemoryRiskCritical
	case utilization > 85:
		return MemoryRiskHigh
	case utilization > 70:
		return MemoryRiskModerate
	default:
		return MemoryRiskSafe
	}
}

// buildMemoryRecommendations generates actionable recommendations based on the
// risk level and detected optimizations.
func buildMemoryRecommendations(risk MemoryRisk, hasGradCheckpoint, hasMixedPrecision, hasLoRA, modelFound bool) []string {
	var recs []string

	if risk == MemoryRiskCritical {
		recs = append(recs, "Predicted OOM. Reduce batch size or enable gradient checkpointing")
	}
	if risk == MemoryRiskHigh {
		recs = append(recs, "Memory pressure detected. Consider --type bf16 mixed precision")
	}
	if !hasGradCheckpoint {
		recs = append(recs, "Enable gradient checkpointing to reduce activation memory by ~50%")
	}
	if !hasMixedPrecision {
		recs = append(recs, "Enable bf16 mixed precision to halve model memory")
	}
	if modelFound && !hasLoRA {
		recs = append(recs, "Consider LoRA/QLoRA for fine-tuning to reduce trainable parameters to 1-5%")
	}

	return recs
}
