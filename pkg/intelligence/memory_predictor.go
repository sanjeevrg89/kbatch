package intelligence

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
)

// MemoryPrediction contains the predicted per-GPU memory usage for a workload.
type MemoryPrediction struct {
	EstimatedVRAMGB    float64    // Predicted per-GPU VRAM usage in GB
	AvailableVRAMGB    float64    // Per-GPU VRAM capacity in GB
	UtilizationPercent float64    // Estimated per-GPU utilization %
	Risk               MemoryRisk // Risk level
	DetectedModel      string     // Detected model name or parameter tag (if found)
	ModelParamsB       float64    // Estimated model parameter count in billions
	ShardingStrategy   string     // Detected/assumed sharding (e.g. "single-gpu", "fsdp/zero-3", "zero-2", "ddp", "tensor-parallel")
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

// modelInfo holds static metadata about named model architectures whose names
// do not carry an explicit parameter count (e.g. "70b").
type modelInfo struct {
	Name   string
	Params float64 // parameter count
}

// knownModels maps lowercase search patterns to approximate parameter counts.
var knownModels = []modelInfo{
	{Name: "whisper-large", Params: 1.55e9},
	{Name: "sdxl", Params: 3.5e9},
	{Name: "bert-large", Params: 340e6},
	{Name: "bert-base", Params: 110e6},
	{Name: "roberta-large", Params: 355e6},
	{Name: "roberta-base", Params: 125e6},
	{Name: "gpt-2", Params: 500e6},
	{Name: "gpt2", Params: 500e6},
	{Name: "vit-large", Params: 300e6},
	{Name: "vit-base", Params: 86e6},
	{Name: "resnet152", Params: 60e6},
	{Name: "resnet50", Params: 25e6},
}

// Regexes for generic parameter-count extraction from model identifiers such as
// "meta-llama/Llama-2-70b-hf", "Qwen2.5-72B", "Mixtral-8x7B", "Phi-3-3.8B",
// or "--model-size 13b".
var (
	reMoEParams   = regexp.MustCompile(`(?i)\b([a-z0-9._/-]*?)(\d+)x(\d+(?:\.\d+)?)b\b`)
	reBillionSize = regexp.MustCompile(`(?i)(?:^|[\s/_\-=:])([a-z0-9._-]*?)(\d+(?:\.\d+)?)b(?:[\s/_\-.,;:'"]|$)`)
	reMicroBatch  = regexp.MustCompile(`(?i)(?:--per_device_train_batch_size|--micro-batch-size|--batch[-_]size)[\s=]+(\d+)`)
	reTPSize      = regexp.MustCompile(`(?i)(?:--tensor-parallel-size|--tp[-_]size|-tp)[\s=]+(\d+)`)
)

// gpuVRAMEntry maps GPU model substrings to VRAM in GB. More specific variants
// must appear before generic prefixes (e.g. "a100-80g" before "a100").
type gpuVRAMEntry struct {
	Substring string
	VRAMGB    float64
}

var gpuVRAMTable = []gpuVRAMEntry{
	// Specific variants first.
	{Substring: "v100-32g", VRAMGB: 32},
	{Substring: "v100_32g", VRAMGB: 32},
	{Substring: "a100-80g", VRAMGB: 80},
	{Substring: "a100_80g", VRAMGB: 80},
	{Substring: "a100-sxm4-80", VRAMGB: 80},
	// Modern frontier accelerators.
	{Substring: "gb200", VRAMGB: 192},
	{Substring: "b200", VRAMGB: 192},
	{Substring: "mi300x", VRAMGB: 192},
	{Substring: "h200", VRAMGB: 141},
	{Substring: "h100", VRAMGB: 80},
	{Substring: "l40s", VRAMGB: 48},
	{Substring: "a6000", VRAMGB: 48},
	{Substring: "a100", VRAMGB: 40},
	{Substring: "a10g", VRAMGB: 24},
	{Substring: "l4", VRAMGB: 24},
	{Substring: "v100", VRAMGB: 16},
	{Substring: "t4", VRAMGB: 16},
}

const (
	defaultVRAMGB     = 16.0
	cudaOverheadGB    = 1.5
	loraTrainableFrac = 0.03
)

// PredictMemory analyses a Slurm job specification and returns a per-GPU memory
// prediction accounting for model parameter count, precision, quantization,
// LoRA/QLoRA, gradient checkpointing, optimizer state, and multi-GPU sharding.
func PredictMemory(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *MemoryPrediction {
	if spec == nil {
		return &MemoryPrediction{}
	}

	pred := &MemoryPrediction{}

	// Step 1: determine available per-GPU VRAM.
	pred.AvailableVRAMGB = resolveGPUVRAM(spec)
	if pred.AvailableVRAMGB == 0 {
		pred.Warnings = append(pred.Warnings, "no GPU detected in job specification")
		return pred
	}

	// Step 2: detect model parameter count from script body.
	script := strings.ToLower(spec.Script)
	params, detectedName, modelFound := detectModelParams(spec.Script)

	if !modelFound {
		pred.Warnings = append(pred.Warnings, "unknown model: assuming 1B parameters for baseline estimate")
		params = 1e9
	} else {
		pred.DetectedModel = detectedName
	}
	pred.ModelParamsB = math.Round((params/1e9)*1000) / 1000

	// Determine total GPUs and per-node GPUs.
	totalGPUs := spec.TotalGPUs()
	if totalGPUs < 1 {
		totalGPUs = 1
	}
	gpusPerNode := spec.GPUsPerNode
	if gpusPerNode < 1 {
		gpusPerNode = totalGPUs
	}

	// Step 3: detect precision, quantization, and memory-saving techniques.
	hasGradCheckpoint := containsAny(script, "gradient_checkpointing", "checkpoint_activations", "activation_checkpointing")
	hasMixedPrecision := containsAny(script, "mixed_precision", "fp16", "bf16", "autocast", "amp")
	hasCPUOffload := containsAny(script, "cpu_offload", "offload_optimizer")
	has4Bit := containsAny(script, "4bit", "4-bit", "nf4", "qlora", "awq", "gptq")
	has8Bit := !has4Bit && containsAny(script, "8bit", "8-bit", "int8", "fp8", "bnb", "bitsandbytes")
	hasLoRA := containsAny(script, "lora", "qlora", "peft")

	// Branch for inference workloads (weights + KV cache only; no optimizer/grads).
	if isInferenceWorkload(workloadType, script) {
		bytesPerWeight := 2.0 // bf16/fp16 standard for LLM serving
		if has4Bit {
			bytesPerWeight = 0.55
		} else if has8Bit {
			bytesPerWeight = 1.05
		} else if containsAny(script, "fp32", "float32") {
			bytesPerWeight = 4.0
		}

		tp := detectTensorParallel(script, gpusPerNode)
		if tp > totalGPUs {
			tp = totalGPUs
		}
		if tp < 1 {
			tp = 1
		}
		if tp > 1 {
			pred.ShardingStrategy = fmt.Sprintf("tensor-parallel (TP=%d)", tp)
		} else {
			pred.ShardingStrategy = "single-gpu"
		}

		weightsPerGPU := (params * bytesPerWeight / 1e9) / float64(tp)
		kvCacheGB := weightsPerGPU * 0.25 // ~25% headroom for KV cache at moderate concurrency
		pred.EstimatedVRAMGB = roundTo(weightsPerGPU+kvCacheGB+cudaOverheadGB, 2)
		pred.UtilizationPercent = (pred.EstimatedVRAMGB / pred.AvailableVRAMGB) * 100
		pred.Risk = classifyRisk(pred.UtilizationPercent)
		if pred.Risk == MemoryRiskCritical {
			pred.Warnings = append(pred.Warnings, "predicted OOM: model weights + KV cache exceed available GPU memory")
			pred.Recommendations = append(pred.Recommendations, "Increase --tensor-parallel-size or enable FP8/AWQ quantization")
		}
		return pred
	}

	// Training path: compute weights, gradients, optimizer states, and activations.
	weightBytes := 4.0 // fp32
	if hasMixedPrecision {
		weightBytes = 2.0 // bf16/fp16 weights
	}
	if has4Bit {
		weightBytes = 0.55 // 4-bit NF4 + quantization metadata
	} else if has8Bit {
		weightBytes = 1.05 // 8-bit weights
	}

	modelMemGB := (params * weightBytes) / 1e9

	var gradMemGB, optimizerMemGB, activationMemGB float64
	microBatch := detectMicroBatch(script)

	if hasLoRA {
		// LoRA / QLoRA: base weights frozen; only ~3% adapter params have grads & Adam states.
		trainableParams := params * loraTrainableFrac
		gradMemGB = (trainableParams * 2.0) / 1e9
		optimizerMemGB = (trainableParams * 12.0) / 1e9 // FP32 master + Adam m/v
		activationMemGB = estimateActivationGB(params, microBatch, hasGradCheckpoint) * 0.6
	} else {
		// Full fine-tuning / pretraining.
		isSGD := containsAny(script, "sgd") && !containsAny(script, "adam", "adamw")
		if hasMixedPrecision {
			// Mixed precision (bf16/fp16): 2B grads + 4B FP32 master weights + Adam(8B) or SGD(4B).
			gradMemGB = (params * 2.0) / 1e9
			if isSGD {
				optimizerMemGB = (params * 8.0) / 1e9 // 4B master + 4B momentum
			} else if containsAny(script, "8bit_adam", "adamw_bnb_8bit", "paged_adamw") {
				optimizerMemGB = (params * 6.0) / 1e9 // 4B master + 2B 8-bit states
			} else {
				optimizerMemGB = (params * 12.0) / 1e9 // 4B FP32 master + 8B Adam m,v
			}
		} else {
			// Pure FP32 training: 4B grads + Adam(8B) or SGD(4B).
			gradMemGB = (params * 4.0) / 1e9
			if isSGD {
				optimizerMemGB = (params * 4.0) / 1e9
			} else {
				optimizerMemGB = (params * 8.0) / 1e9
			}
		}

		if hasCPUOffload {
			optimizerMemGB *= 0.20
		}
		activationMemGB = estimateActivationGB(params, microBatch, hasGradCheckpoint)
	}

	// Step 4: apply multi-GPU sharding (FSDP / ZeRO-3 / ZeRO-2 / ZeRO-1 / DDP).
	shardDiv := float64(totalGPUs)
	hasFSDP := containsAny(script, "fsdp", "zero_stage=3", "zero-3", "zero3", "deepspeed")
	hasZeRO2 := containsAny(script, "zero_stage=2", "zero-2", "zero2")
	hasZeRO1 := containsAny(script, "zero_stage=1", "zero-1", "zero1")

	switch {
	case totalGPUs == 1:
		pred.ShardingStrategy = "single-gpu"
	case hasFSDP || (params >= 13e9 && totalGPUs >= 4):
		// Full sharding (FSDP FULL_SHARD / ZeRO-3): shards weights, grads, and optimizer states.
		pred.ShardingStrategy = fmt.Sprintf("fsdp/zero-3 (%d GPUs)", totalGPUs)
		modelMemGB /= shardDiv
		gradMemGB /= shardDiv
		optimizerMemGB /= shardDiv
		if !hasFSDP {
			pred.Warnings = append(pred.Warnings,
				fmt.Sprintf("large model (%.0fB params) across %d GPUs assumes FSDP/ZeRO-3 sharding", params/1e9, totalGPUs))
		}
	case hasZeRO2:
		pred.ShardingStrategy = fmt.Sprintf("zero-2 (%d GPUs)", totalGPUs)
		gradMemGB /= shardDiv
		optimizerMemGB /= shardDiv
	case hasZeRO1:
		pred.ShardingStrategy = fmt.Sprintf("zero-1 (%d GPUs)", totalGPUs)
		optimizerMemGB /= shardDiv
	default:
		pred.ShardingStrategy = fmt.Sprintf("ddp (%d GPUs)", totalGPUs)
	}

	// Overhead scales slightly down for tiny models so ResNet/BERT stay accurate.
	overhead := cudaOverheadGB
	if params < 1e9 {
		overhead = 0.5
	}

	pred.EstimatedVRAMGB = roundTo(modelMemGB+optimizerMemGB+gradMemGB+activationMemGB+overhead, 2)
	pred.UtilizationPercent = (pred.EstimatedVRAMGB / pred.AvailableVRAMGB) * 100
	pred.Risk = classifyRisk(pred.UtilizationPercent)

	// Step 5: generate recommendations.
	pred.Recommendations = buildMemoryRecommendations(
		pred.Risk, hasGradCheckpoint, hasMixedPrecision, hasLoRA, modelFound, totalGPUs, params,
	)

	if pred.Risk == MemoryRiskCritical {
		pred.Warnings = append(pred.Warnings, "predicted OOM: estimated per-GPU VRAM exceeds available GPU memory")
	}

	return pred
}

// estimateActivationGB estimates per-GPU activation memory in GB as a function of
// parameter count, micro-batch size, and gradient checkpointing.
func estimateActivationGB(params float64, microBatch int, gradCheckpoint bool) float64 {
	// Empirically, for transformer models at seq_len=2048:
	//   - Without checkpointing: ~1.5-2.0 GB per 1B params at micro_batch=1 (grows with batch)
	//   - With gradient checkpointing: ~0.25-0.35 GB per 1B params at micro_batch=1
	batchScale := math.Sqrt(float64(microBatch))
	if batchScale < 1 {
		batchScale = 1
	}
	paramsB := params / 1e9
	if gradCheckpoint {
		// Activation checkpointing reduces activations roughly O(sqrt(L)) -> ~0.35 GB/B-param
		// with sublinear scaling for large models (layer norm + residual checkpoints).
		return math.Min(paramsB*0.35*batchScale, 18.0*batchScale)
	}
	return paramsB * 1.4 * batchScale
}

func isInferenceWorkload(wt slurm.WorkloadType, lowerScript string) bool {
	if wt == slurm.WorkloadTypevLLM || wt == slurm.WorkloadTypeKServe ||
		wt == slurm.WorkloadTypeRayServe || wt == slurm.WorkloadTypeTriton {
		return true
	}
	return containsAny(lowerScript, "vllm serve", "vllm.entrypoints", "tgi-launcher", "tritonserver")
}

func detectMicroBatch(lowerScript string) int {
	if m := reMicroBatch.FindStringSubmatch(lowerScript); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	return 1
}

func detectTensorParallel(lowerScript string, defaultTP int) int {
	if m := reTPSize.FindStringSubmatch(lowerScript); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	return defaultTP
}

// resolveGPUVRAM determines the per-GPU VRAM capacity from GRES and Constraint fields.
func resolveGPUVRAM(spec *slurm.JobSpec) float64 {
	combined := strings.ToLower(spec.GRES + " " + spec.Constraint)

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

// detectModelParams extracts a model's parameter count and human-readable label
// from the script body. Handles MoE names (e.g. Mixtral-8x7B), generic billion-scale
// names (Llama-2-70b-hf, Llama-3.1-405B, Qwen2.5-72B, DeepSeek-V3-671B), and
// classic named architectures (BERT, GPT-2, ViT, ResNet).
func detectModelParams(script string) (float64, string, bool) {
	lower := strings.ToLower(script)

	// 1. Check MoE pattern (e.g., mixtral-8x7b, 8x22b).
	if m := reMoEParams.FindStringSubmatch(script); len(m) == 4 {
		experts, err1 := strconv.ParseFloat(m[2], 64)
		perExpert, err2 := strconv.ParseFloat(m[3], 64)
		if err1 == nil && err2 == nil && experts >= 2 && perExpert >= 1 && experts*perExpert <= 2000 {
			// Sparse MoE total params are ~83% of experts*perExpert due to shared attention/embeddings.
			totalB := experts * perExpert * 0.83
			return totalB * 1e9, strings.TrimSpace(m[0]), true
		}
	}

	// 2. Check generic billion-parameter patterns (e.g., Llama-2-70b-hf, llama-7b, qwen-72b).
	matches := reBillionSize.FindAllStringSubmatch(script, -1)
	bestParams := 0.0
	bestName := ""
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		prefix := strings.ToLower(m[1])
		// Avoid false positives like "512gb", "64b" memory flags, or non-model sizes
		// by ignoring pure memory/storage prefixes ("g", "m", "k", "t").
		if strings.HasSuffix(prefix, "g") || strings.HasSuffix(prefix, "m") ||
			strings.HasSuffix(prefix, "k") || strings.HasSuffix(prefix, "t") {
			continue
		}
		val, err := strconv.ParseFloat(m[2], 64)
		if err != nil || val < 0.1 || val > 2000 {
			continue
		}
		// Prefer larger / explicitly model-prefixed hits.
		if val*1e9 > bestParams {
			bestParams = val * 1e9
			bestName = strings.Trim(m[0], " \t\n\r/\"',;:-")
		}
	}
	if bestParams > 0 {
		return bestParams, bestName, true
	}

	// 3. Fall back to classic named model catalog.
	for _, m := range knownModels {
		if strings.Contains(lower, m.Name) {
			return m.Params, m.Name, true
		}
	}

	return 0, "", false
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
func buildMemoryRecommendations(risk MemoryRisk, hasGradCheckpoint, hasMixedPrecision, hasLoRA, modelFound bool, totalGPUs int, params float64) []string {
	var recs []string

	if risk == MemoryRiskCritical {
		if totalGPUs == 1 && params >= 7e9 {
			recs = append(recs, "Predicted OOM on single GPU: scale to multiple GPUs with FSDP/ZeRO-3 or switch to QLoRA (4-bit)")
		} else {
			recs = append(recs, "Predicted OOM: reduce micro-batch size, enable gradient checkpointing, or shard across more GPUs with FSDP/ZeRO-3")
		}
	}
	if risk == MemoryRiskHigh {
		recs = append(recs, "Memory pressure detected (>85%): consider reducing micro-batch size or enabling CPU optimizer offload")
	}
	if !hasGradCheckpoint {
		recs = append(recs, "Enable gradient checkpointing to cut activation memory by ~70%")
	}
	if !hasMixedPrecision {
		recs = append(recs, "Enable bf16 mixed precision to halve weight & gradient memory")
	}
	if modelFound && !hasLoRA && params >= 7e9 {
		recs = append(recs, "Consider LoRA/QLoRA for fine-tuning to reduce trainable parameters to ~3%")
	}

	return recs
}
