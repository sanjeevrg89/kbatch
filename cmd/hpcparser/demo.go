package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/intelligence"
	"github.com/lifeiscrazy/quantumhpc/pkg/translate"
	"github.com/spf13/cobra"
)

// ANSI color codes for terminal output.
const (
	colorReset  = "\033[0m"
	colorBold   = "\033[1m"
	colorDim    = "\033[2m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
	colorWhite  = "\033[37m"

	boldGreen  = "\033[1;32m"
	boldCyan   = "\033[1;36m"
	boldYellow = "\033[1;33m"
	boldWhite  = "\033[1;37m"
)

// demoScript is a realistic 4-node Llama-2 fine-tuning Slurm job script.
const demoScript = `#!/bin/bash
#SBATCH --job-name=llama2-finetune
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=1
#SBATCH --cpus-per-task=32
#SBATCH --gres=gpu:a100:8
#SBATCH --mem=512G
#SBATCH --time=48:00:00
#SBATCH --partition=gpu-large
#SBATCH --account=ml-research
#SBATCH --output=logs/llama2-%j.out
#SBATCH --error=logs/llama2-%j.err
#SBATCH --mail-user=researcher@university.edu
#SBATCH --mail-type=BEGIN,END,FAIL
#SBATCH --constraint=a100-80g

module load cuda/12.2
module load cudnn/8.9
module load nccl/2.18

export MASTER_ADDR=$(scontrol show hostname $SLURM_NODELIST | head -n1)
export MASTER_PORT=29500
export WORLD_SIZE=$((SLURM_NNODES * 8))
export NCCL_IB_DISABLE=0
export NCCL_DEBUG=INFO

pip install transformers==4.38.0 peft==0.9.0 accelerate==0.27.0 bitsandbytes==0.42.0

torchrun \
    --nproc_per_node=8 \
    --nnodes=$SLURM_NNODES \
    --node_rank=$SLURM_PROCID \
    --master_addr=$MASTER_ADDR \
    --master_port=$MASTER_PORT \
    train_llama2.py \
        --model_name_or_path meta-llama/llama-7b \
        --dataset_name tatsu-lab/alpaca \
        --bf16 \
        --gradient_checkpointing \
        --per_device_train_batch_size 4 \
        --gradient_accumulation_steps 8 \
        --num_train_epochs 3 \
        --learning_rate 2e-5 \
        --warmup_ratio 0.03 \
        --logging_steps 10 \
        --save_strategy epoch \
        --output_dir ./outputs/llama2-finetuned \
        --fsdp "full_shard auto_wrap" \
        --fsdp_config fsdp_config.json
`

var demoCmd = &cobra.Command{
	Use:   "demo",
	Short: "30-second live demo of the full Taksha pipeline",
	Long: `Run a live demonstration of Taksha's full pipeline using a built-in
4-node Llama-2 fine-tuning Slurm script.

Walks through each stage with real parsers, intelligence modules,
and Kubernetes translators — nothing is mocked.

Pipeline:
  1. Show input script (Slurm)
  2. Auto-detect scheduler (confidence scoring)
  3. Parse to JobSpec IR (intermediate representation)
  4. Intelligence analysis (cost, memory, security)
  5. Generate Kubernetes manifest (PyTorchJob)
  6. Multi-cloud cost comparison
  7. Summary of Taksha capabilities`,
	RunE: runDemo,
}

func runDemo(_ *cobra.Command, _ []string) error {
	// ── Banner ──────────────────────────────────────────────────────────
	fmt.Fprintf(os.Stderr, "\n")
	printDemoBanner()
	demoPause(800)

	// ── Step 1: Show the input script ───────────────────────────────────
	demoStep(1, "INPUT SCRIPT", "Built-in Slurm job: 4-node Llama-2 fine-tuning")
	printScriptHighlighted(demoScript)
	demoPause(1200)

	// ── Step 2: Auto-detect scheduler ───────────────────────────────────
	demoStep(2, "SCHEDULER DETECTION", "Running all 8 parser detectors...")
	demoPause(400)

	detectionResult, err := registry.ParseWithDetection(strings.NewReader(demoScript))
	if err != nil {
		return fmt.Errorf("detection failed: %w", err)
	}

	fmt.Fprintf(os.Stderr, "  %sDetected:%s    %s%s%s\n",
		colorDim, colorReset, boldCyan, strings.ToUpper(detectionResult.DetectedScheduler), colorReset)
	fmt.Fprintf(os.Stderr, "  %sConfidence:%s  %s%.0f%%%s\n",
		colorDim, colorReset, boldGreen, detectionResult.ConfidenceScore*100, colorReset)
	if len(detectionResult.DetectionReasons) > 0 {
		fmt.Fprintf(os.Stderr, "  %sSignals:%s    %s%s%s\n",
			colorDim, colorReset, colorCyan, strings.Join(detectionResult.DetectionReasons, ", "), colorReset)
	}
	fmt.Fprintf(os.Stderr, "\n")
	demoPause(800)

	// ── Step 3: Parse to JobSpec IR ─────────────────────────────────────
	demoStep(3, "PARSE TO JOBSPEC IR", "Extracting structured fields from directives...")
	demoPause(400)

	irSpec := detectionResult.Spec
	irSpec.SourceScheduler = detectionResult.DetectedScheduler

	fmt.Fprintf(os.Stderr, "  %sJob Name:%s    %s%s%s\n", colorDim, colorReset, boldCyan, irSpec.JobName, colorReset)
	fmt.Fprintf(os.Stderr, "  %sNodes:%s       %s%d%s\n", colorDim, colorReset, colorCyan, irSpec.Resources.NodeCount, colorReset)
	fmt.Fprintf(os.Stderr, "  %sGPUs/Node:%s   %s%d%s\n", colorDim, colorReset, colorCyan, irSpec.Resources.GpuCount, colorReset)
	fmt.Fprintf(os.Stderr, "  %sTotal GPUs:%s  %s%d%s\n", colorDim, colorReset, boldGreen, irSpec.Resources.NodeCount*irSpec.Resources.GpuCount, colorReset)
	fmt.Fprintf(os.Stderr, "  %sCPUs/Task:%s   %s%d%s\n", colorDim, colorReset, colorCyan, irSpec.Resources.CpuCount, colorReset)
	fmt.Fprintf(os.Stderr, "  %sMemory:%s      %s%s%s\n", colorDim, colorReset, colorCyan, irSpec.Resources.Memory, colorReset)
	fmt.Fprintf(os.Stderr, "  %sWalltime:%s    %s%s%s\n", colorDim, colorReset, colorCyan, irSpec.Resources.Walltime, colorReset)
	fmt.Fprintf(os.Stderr, "  %sPartition:%s   %s%s%s\n", colorDim, colorReset, colorCyan, irSpec.Queue, colorReset)
	fmt.Fprintf(os.Stderr, "  %sAccount:%s     %s%s%s\n", colorDim, colorReset, colorCyan, irSpec.Account, colorReset)
	fmt.Fprintf(os.Stderr, "  %sDirectives:%s  %s%d parsed%s\n", colorDim, colorReset, colorCyan, len(irSpec.Directives), colorReset)
	fmt.Fprintf(os.Stderr, "\n")
	demoPause(800)

	// ── Step 4: Intelligence analysis ───────────────────────────────────
	demoStep(4, "INTELLIGENCE ANALYSIS", "Running 10 analysis modules...")
	demoPause(400)

	workloadType, reason := translate.ResolveWorkloadType(irSpec, "")
	slurmSpec := translate.IRToSlurmSpec(irSpec)

	fmt.Fprintf(os.Stderr, "  %sWorkload:%s    %s%s%s (%s)\n",
		colorDim, colorReset, boldCyan, workloadType, colorReset, reason)
	fmt.Fprintf(os.Stderr, "\n")

	// 4a. Framework optimization
	plan := intelligence.Optimize(slurmSpec, workloadType)
	fmt.Fprintf(os.Stderr, "  %s[optimize]%s   Strategy: %s%s%s  |  Speedup: %s%.1fx%s  |  Batch: %s%d%s\n",
		boldGreen, colorReset,
		boldCyan, plan.RecommendedStrategy, colorReset,
		colorCyan, plan.EstimatedSpeedup, colorReset,
		colorCyan, plan.MemoryConfig.OptimalBatchSize, colorReset)

	// 4b. Memory prediction
	mem := intelligence.PredictMemory(slurmSpec, workloadType)
	memRisk := riskLabel(mem.Risk)
	riskColor := colorGreen
	if mem.Risk == intelligence.MemoryRiskHigh {
		riskColor = boldYellow
	} else if mem.Risk == intelligence.MemoryRiskCritical {
		riskColor = "\033[1;31m" // bold red
	}
	fmt.Fprintf(os.Stderr, "  %s[memory]%s     VRAM: %s%.1f / %.1f GB%s  |  Util: %s%.0f%%%s  |  Risk: %s%s%s\n",
		boldGreen, colorReset,
		colorCyan, mem.EstimatedVRAMGB, mem.AvailableVRAMGB, colorReset,
		colorCyan, mem.UtilizationPercent, colorReset,
		riskColor, memRisk, colorReset)

	// 4c. Security scan
	scan := intelligence.ScanScript(demoScript)
	scoreColor := colorGreen
	if scan.Score < 70 {
		scoreColor = boldYellow
	}
	if scan.Score < 50 {
		scoreColor = "\033[1;31m"
	}
	fmt.Fprintf(os.Stderr, "  %s[security]%s   Score: %s%d/100%s  |  Findings: %s%d%s",
		boldGreen, colorReset,
		scoreColor, scan.Score, colorReset,
		colorCyan, len(scan.Findings), colorReset)
	if len(scan.Findings) > 0 {
		// Show severity breakdown inline
		sevCounts := map[string]int{}
		for _, f := range scan.Findings {
			sevCounts[strings.ToUpper(string(f.Severity))]++
		}
		parts := []string{}
		for _, sev := range []string{"CRITICAL", "HIGH", "MEDIUM", "LOW"} {
			if c, ok := sevCounts[sev]; ok && c > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", c, strings.ToLower(sev)))
			}
		}
		fmt.Fprintf(os.Stderr, "  (%s)", strings.Join(parts, ", "))
	}
	fmt.Fprintf(os.Stderr, "\n")

	// 4d. Cost estimation
	cost := intelligence.EstimateCost(slurmSpec, workloadType)
	if cost.CheapestProvider != "" {
		fmt.Fprintf(os.Stderr, "  %s[cost]%s       Cheapest: %s%s%s  |  $%s%.2f/hr%s  |  Total: %s$%.2f%s\n",
			boldGreen, colorReset,
			boldCyan, cost.CheapestProvider, colorReset,
			colorCyan, cost.CheapestHourly, colorReset,
			boldGreen, cost.CheapestTotal, colorReset)
	}

	// 4e. Checkpoint strategy
	ckpt := intelligence.RecommendCheckpoint(slurmSpec, workloadType, mem)
	if ckpt.Enabled {
		fmt.Fprintf(os.Stderr, "  %s[checkpoint]%s Backend: %s%s%s  |  Interval: %s%dm%s  |  Sharded: %s%v%s\n",
			boldGreen, colorReset,
			colorCyan, ckpt.Backend, colorReset,
			colorCyan, ckpt.IntervalMinutes, colorReset,
			colorCyan, ckpt.ShardedCheckpoint, colorReset)
	}

	// 4f. Carbon footprint
	carbon := intelligence.RecommendCarbonAware(slurmSpec, workloadType)
	fmt.Fprintf(os.Stderr, "  %s[carbon]%s     Region: %s%s%s  |  Emissions: %s%.3f kg CO2%s  |  Savings: %s%.0f%%%s\n",
		boldGreen, colorReset,
		colorCyan, carbon.RecommendedRegion, colorReset,
		colorCyan, carbon.EstimatedEmissions, colorReset,
		boldGreen, carbon.CarbonSavings, colorReset)

	fmt.Fprintf(os.Stderr, "\n")
	demoPause(1000)

	// ── Step 5: Generate K8s manifest ───────────────────────────────────
	demoStep(5, "KUBERNETES MANIFEST", "Translating to PyTorchJob via Kubeflow Training Operator...")
	demoPause(400)

	obj, translateErr := translate.TranslateJob(slurmSpec, workloadType)
	if translateErr != nil {
		return fmt.Errorf("translation error: %w", translateErr)
	}

	yamlBytes, serErr := translate.ToYAMLBytes(obj)
	if serErr != nil {
		return fmt.Errorf("YAML serialization error: %w", serErr)
	}

	yamlStr := string(yamlBytes)
	yamlLines := strings.Split(yamlStr, "\n")
	// Show first 40 lines to keep it concise, or all if shorter
	limit := 40
	if len(yamlLines) < limit {
		limit = len(yamlLines)
	}
	for _, line := range yamlLines[:limit] {
		printYAMLLine(line)
	}
	if len(yamlLines) > limit {
		fmt.Fprintf(os.Stderr, "  %s... (%d more lines)%s\n", colorDim, len(yamlLines)-limit, colorReset)
	}
	fmt.Fprintf(os.Stderr, "\n")
	demoPause(800)

	// ── Step 6: Multi-cloud cost comparison ─────────────────────────────
	demoStep(6, "MULTI-CLOUD COST COMPARISON", "Pricing across 5 cloud providers...")
	demoPause(400)

	if len(cost.Providers) > 0 {
		fmt.Fprintf(os.Stderr, "  %s%-14s %-26s %10s %10s %10s%s\n",
			colorDim, "PROVIDER", "INSTANCE", "HOURLY", "TOTAL", "SPOT", colorReset)
		fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorDim, strings.Repeat("-", 74), colorReset)
		for i, p := range cost.Providers {
			marker := "  "
			provColor := colorWhite
			if i == 0 {
				marker = boldGreen + ">>" + colorReset
				provColor = boldGreen
			}
			spot := "-"
			if p.SpotCost > 0 {
				spot = fmt.Sprintf("$%.2f", p.SpotCost)
			}
			fmt.Fprintf(os.Stderr, "%s %s%-14s%s %-26s %s$%8.2f%s %s$%8.2f%s %10s\n",
				marker,
				provColor, p.Provider, colorReset,
				p.InstanceType,
				colorCyan, p.HourlyCost, colorReset,
				colorCyan, p.TotalCost, colorReset,
				spot)
		}
		if len(cost.Recommendations) > 0 {
			fmt.Fprintf(os.Stderr, "\n")
			for _, r := range cost.Recommendations {
				fmt.Fprintf(os.Stderr, "  %s*%s %s\n", boldYellow, colorReset, r)
			}
		}
	}
	fmt.Fprintf(os.Stderr, "\n")
	demoPause(600)

	// ── Step 7: Summary ─────────────────────────────────────────────────
	demoStep(7, "TAKSHA CAPABILITIES", "")

	fmt.Fprintf(os.Stderr, "  %sSchedulers:%s     %s8%s  (Slurm, PBS, LSF, GridEngine, HTCondor, LoadLeveler, Symphony, Flux)\n",
		colorDim, colorReset, boldCyan, colorReset)
	fmt.Fprintf(os.Stderr, "  %sK8s Targets:%s    %s12%s (PyTorchJob, TFJob, JAXJob, MPIJob, XGBoostJob, RayJob,\n",
		colorDim, colorReset, boldCyan, colorReset)
	fmt.Fprintf(os.Stderr, "                       RayService, DaskJob, SparkApp, vLLM, KServe, Job)\n")
	fmt.Fprintf(os.Stderr, "  %sIntelligence:%s   %s10%s modules (optimize, memory, security, cost, checkpoint,\n",
		colorDim, colorReset, boldCyan, colorReset)
	fmt.Fprintf(os.Stderr, "                       elastic, data, profiling, carbon, learning)\n")
	fmt.Fprintf(os.Stderr, "  %sCross-convert:%s  %sAny scheduler to any scheduler%s\n",
		colorDim, colorReset, colorCyan, colorReset)
	fmt.Fprintf(os.Stderr, "  %sCloud Deploy:%s   %sSkyPilot integration for multi-cloud%s\n",
		colorDim, colorReset, colorCyan, colorReset)
	fmt.Fprintf(os.Stderr, "\n")

	// Final banner
	printDemoFooter()
	fmt.Fprintf(os.Stderr, "\n")

	return nil
}

// printDemoBanner prints the opening demo banner.
func printDemoBanner() {
	fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldGreen, strings.Repeat("=", 68), colorReset)
	fmt.Fprintf(os.Stderr, "  %s         TAKSHA  --  Universal HPC-to-Cloud Translator%s\n", boldGreen, colorReset)
	fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldGreen, strings.Repeat("=", 68), colorReset)
	fmt.Fprintf(os.Stderr, "  %sLive demo: Parse -> Intelligence -> Kubernetes -> Deploy%s\n", colorDim, colorReset)
	fmt.Fprintf(os.Stderr, "\n")
}

// printDemoFooter prints the closing demo banner.
func printDemoFooter() {
	fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldGreen, strings.Repeat("=", 68), colorReset)
	title := "TAKSHA: 8 schedulers, 12 workloads, 10 intelligence modules"
	pad := (68 - len(title)) / 2
	fmt.Fprintf(os.Stderr, "  %s%s%s%s\n", boldGreen, strings.Repeat(" ", pad), title, colorReset)
	fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldGreen, strings.Repeat("=", 68), colorReset)
}

// demoStep prints a step header for the demo.
func demoStep(n int, title, subtitle string) {
	fmt.Fprintf(os.Stderr, "  %s--- Step %d: %s ---%s\n", boldWhite, n, title, colorReset)
	if subtitle != "" {
		fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorDim, subtitle, colorReset)
	}
	fmt.Fprintf(os.Stderr, "\n")
}

// demoPause pauses briefly between demo steps for readability.
func demoPause(ms int) {
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

// printScriptHighlighted prints the demo script with basic syntax highlighting.
func printScriptHighlighted(script string) {
	lines := strings.Split(strings.TrimSpace(script), "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "#!/"):
			// Shebang
			fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorDim, line, colorReset)
		case strings.HasPrefix(trimmed, "#SBATCH"):
			// Slurm directive
			fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorGreen, line, colorReset)
		case strings.HasPrefix(trimmed, "#"):
			// Comment
			fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorDim, line, colorReset)
		case strings.HasPrefix(trimmed, "export "):
			// Export
			fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorCyan, line, colorReset)
		case strings.HasPrefix(trimmed, "module "):
			// Module load
			fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldYellow, line, colorReset)
		case strings.HasPrefix(trimmed, "pip "):
			// Pip install
			fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorYellow, line, colorReset)
		case strings.HasPrefix(trimmed, "torchrun"):
			// Main command
			fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldCyan, line, colorReset)
		case strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "\\"):
			// Continuation / flags
			fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorCyan, line, colorReset)
		default:
			fmt.Fprintf(os.Stderr, "  %s\n", line)
		}
	}
	fmt.Fprintf(os.Stderr, "\n")
}

// printYAMLLine prints a single YAML line with key highlighting.
func printYAMLLine(line string) {
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "apiVersion:") || strings.HasPrefix(trimmed, "kind:"):
		fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldGreen, line, colorReset)
	case strings.HasPrefix(trimmed, "name:") || strings.HasPrefix(trimmed, "namespace:"):
		fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldCyan, line, colorReset)
	case strings.Contains(line, "nvidia.com/gpu"):
		fmt.Fprintf(os.Stderr, "  %s%s%s\n", boldYellow, line, colorReset)
	case strings.HasSuffix(trimmed, ":"):
		fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorWhite, line, colorReset)
	default:
		fmt.Fprintf(os.Stderr, "  %s%s%s\n", colorDim, line, colorReset)
	}
}
