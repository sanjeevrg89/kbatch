package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/intelligence"
	"github.com/sanjeevrg89/kbatch/pkg/translate"
	"github.com/spf13/cobra"
)

// Flags for intelligence command
var (
	intelType      string
	intelScheduler string
	intelModules   string
	intelHistory   string
	intelFormat    string
	intelFailOn    string
)

var intelligenceCmd = &cobra.Command{
	Use:   "intelligence [file]",
	Short: "Run full intelligence analysis on an HPC script",
	Long: `Analyze any HPC job script through kbatch's 10-module intelligence engine.

Runs pre-flight, runtime, and operational analysis to generate a comprehensive
optimization report — before your workload ever touches a GPU.

Modules (all 10 run by default, or select with --modules):
  optimize       Distributed training strategy (FSDP/DDP/ZeRO)
  memory         GPU VRAM prediction and OOM risk (sharding-aware)
  security       Script security scan (credentials, injection, deps)
  cost           Multi-cloud cost estimation with spot pricing
  checkpoint     Checkpoint strategy and fault tolerance
  elastic        Elastic training auto-scaling configuration
  data           Data pipeline bottleneck detection
  profiling      Framework-native profiler injection
  carbon         Carbon emissions and sustainability analysis
  learning       Historical run-based recommendations (~/.kbatch/history.json)

Examples:
  kbatch intelligence train.sh
  kbatch intelligence train.sh --modules security,cost,memory
  kbatch intelligence train.sh --type pytorchjob
  cat job.sh | kbatch intelligence --type job`,
	Args: cobra.MaximumNArgs(1),
	RunE: runIntelligence,
}

func init() {
	intelligenceCmd.Flags().StringVarP(&intelType, "type", "t", "", "Target K8s workload type (overrides auto-detection)")
	intelligenceCmd.Flags().StringVarP(&intelScheduler, "scheduler", "s", "", "Source scheduler (overrides auto-detection)")
	intelligenceCmd.Flags().StringVarP(&intelModules, "modules", "m", "", "Comma-separated list of modules to run (default: all)")
	intelligenceCmd.Flags().StringVar(&intelHistory, "history", "", "Path to historical job records JSON (default: ~/.kbatch/history.json)")
	intelligenceCmd.Flags().StringVarP(&intelFormat, "format", "f", "text", "Output format: text, json, sarif")
	intelligenceCmd.Flags().StringVar(&intelFailOn, "fail-on", "", "Exit non-zero if security or OOM risk meets/exceeds: low, medium, high, critical")
}

// moduleEnabled returns true if the module should run.
func moduleEnabled(name string, selected map[string]bool) bool {
	if len(selected) == 0 {
		return true // all modules
	}
	return selected[name]
}

func runIntelligence(cmd *cobra.Command, args []string) error {
	// Validate --type flag
	if intelType != "" {
		if _, ok := translate.WorkloadTypeFromString(intelType); !ok {
			return fmt.Errorf("unknown workload type %q; available: %s",
				intelType, strings.Join(translate.ListSupportedTypes(), ", "))
		}
	}

	// Parse --modules flag
	selected := make(map[string]bool)
	if intelModules != "" {
		for _, m := range strings.Split(intelModules, ",") {
			selected[strings.TrimSpace(strings.ToLower(m))] = true
		}
	}

	// Read input
	var content []byte
	var err error
	var filename string

	if len(args) == 0 {
		filename = "stdin"
		content, err = io.ReadAll(os.Stdin)
	} else {
		filename = args[0]
		f, openErr := os.Open(filename)
		if openErr != nil {
			return fmt.Errorf("cannot open file %q: %w", filename, openErr)
		}
		defer f.Close()
		content, err = io.ReadAll(f)
	}
	if err != nil {
		return fmt.Errorf("failed to read input: %w", err)
	}

	scriptBody := string(content)

	// Parse with registry
	var irSpec = parseScript(scriptBody, intelScheduler)
	if irSpec == nil {
		return fmt.Errorf("failed to parse script")
	}

	// Resolve workload type and build slurm spec
	workloadType, reason := translate.ResolveWorkloadType(irSpec, intelType)
	slurmSpec := translate.IRToSlurmSpec(irSpec)

	format := strings.ToLower(strings.TrimSpace(intelFormat))
	if format == "" {
		format = "text"
	}
	if format != "text" && format != "json" && format != "sarif" {
		return fmt.Errorf("unknown --format %q (valid: text, json, sarif)", intelFormat)
	}

	report := &intelligence.Report{
		Source:   filename,
		Workload: workloadType.String(),
		Reason:   reason,
		GPUs:     slurmSpec.TotalGPUs(),
		Nodes:    maxInt(slurmSpec.Nodes, 1),
	}
	if slurmSpec.TimeLimit > 0 {
		report.Walltime = slurmSpec.TimeLimit.String()
	}

	if moduleEnabled("optimize", selected) {
		report.ModulesRun++
		report.Optimization = intelligence.Optimize(slurmSpec, workloadType)
	}
	if moduleEnabled("memory", selected) {
		report.ModulesRun++
		report.Memory = intelligence.PredictMemory(slurmSpec, workloadType)
	}
	if moduleEnabled("security", selected) {
		report.ModulesRun++
		report.Security = intelligence.ScanScript(scriptBody)
	}
	if moduleEnabled("cost", selected) {
		report.ModulesRun++
		report.Cost = intelligence.EstimateCost(slurmSpec, workloadType)
	}
	if moduleEnabled("checkpoint", selected) {
		report.ModulesRun++
		memPred := report.Memory
		if memPred == nil {
			memPred = intelligence.PredictMemory(slurmSpec, workloadType)
		}
		report.Checkpoint = intelligence.RecommendCheckpoint(slurmSpec, workloadType, memPred)
	}
	if moduleEnabled("elastic", selected) {
		report.ModulesRun++
		report.Elastic = intelligence.RecommendElastic(slurmSpec, workloadType)
	}
	if moduleEnabled("data", selected) {
		report.ModulesRun++
		report.Data = intelligence.OptimizeDataPipeline(slurmSpec, workloadType)
	}
	if moduleEnabled("profiling", selected) {
		report.ModulesRun++
		report.Profiling = intelligence.GenerateProfilingConfig(slurmSpec, workloadType)
	}
	if moduleEnabled("carbon", selected) {
		report.ModulesRun++
		report.Carbon = intelligence.RecommendCarbonAware(slurmSpec, workloadType)
	}
	var historyLoadErr error
	if moduleEnabled("learning", selected) {
		report.ModulesRun++
		histPath := intelHistory
		if histPath == "" {
			histPath = intelligence.DefaultHistoryPath()
		}
		lo, loadErr := intelligence.LoadHistory(histPath)
		if loadErr != nil {
			historyLoadErr = loadErr
		} else {
			report.Learning = lo.Recommend(slurmSpec, workloadType)
		}
	}

	switch format {
	case "json":
		out, mErr := json.MarshalIndent(report, "", "  ")
		if mErr != nil {
			return fmt.Errorf("failed to marshal JSON report: %w", mErr)
		}
		fmt.Println(string(out))
		return intelligence.CheckFailThreshold(intelFailOn, report.Security, report.Memory)

	case "sarif":
		out, sErr := intelligence.ToSARIF(filename, version, report.Security, report.Memory)
		if sErr != nil {
			return fmt.Errorf("failed to marshal SARIF report: %w", sErr)
		}
		fmt.Println(string(out))
		return intelligence.CheckFailThreshold(intelFailOn, report.Security, report.Memory)
	}

	// Header
	fmt.Fprintf(os.Stderr, "\n")
	printHeader("KBATCH INTELLIGENCE REPORT")
	fmt.Fprintf(os.Stderr, "  Source:        %s\n", filename)
	fmt.Fprintf(os.Stderr, "  Workload:      %s (%s)\n", workloadType, reason)
	fmt.Fprintf(os.Stderr, "  GPUs:          %d\n", slurmSpec.TotalGPUs())
	fmt.Fprintf(os.Stderr, "  Nodes:         %d\n", maxInt(slurmSpec.Nodes, 1))
	fmt.Fprintf(os.Stderr, "  Walltime:      %s\n", slurmSpec.TimeLimit)
	fmt.Fprintf(os.Stderr, "\n")

	if report.Optimization != nil {
		plan := report.Optimization
		printSection("1. FRAMEWORK OPTIMIZATION")
		fmt.Printf("  Strategy:        %s\n", plan.RecommendedStrategy)
		fmt.Printf("  Mixed Precision: %s\n", plan.MemoryConfig.MixedPrecision)
		fmt.Printf("  Batch Size:      %d\n", plan.MemoryConfig.OptimalBatchSize)
		fmt.Printf("  Est. Speedup:    %.1fx\n", plan.EstimatedSpeedup)
		printRecommendations(plan.Recommendations)
	}

	if report.Memory != nil {
		mem := report.Memory
		printSection("2. GPU MEMORY PREDICTION")
		if mem.DetectedModel != "" {
			fmt.Printf("  Model:           %s (~%.2fB params)\n", mem.DetectedModel, mem.ModelParamsB)
		}
		if mem.ShardingStrategy != "" {
			fmt.Printf("  Sharding:        %s\n", mem.ShardingStrategy)
		}
		fmt.Printf("  Estimated VRAM:  %.1f GB / GPU\n", mem.EstimatedVRAMGB)
		fmt.Printf("  Available VRAM:  %.1f GB / GPU\n", mem.AvailableVRAMGB)
		fmt.Printf("  Utilization:     %.0f%%\n", mem.UtilizationPercent)
		fmt.Printf("  Risk:            %s\n", riskLabel(mem.Risk))
		if len(mem.Warnings) > 0 {
			fmt.Printf("  Warnings:\n")
			for _, w := range mem.Warnings {
				fmt.Printf("    - %s\n", w)
			}
		}
		printStringRecommendations(mem.Recommendations)
	}

	if report.Security != nil {
		scan := report.Security
		printSection("3. SECURITY SCAN")
		fmt.Printf("  Score:           %d/100\n", scan.Score)
		fmt.Printf("  Findings:        %d\n", len(scan.Findings))
		fmt.Printf("  Summary:         %s\n", scan.Summary)
		if len(scan.Findings) > 0 {
			for _, f := range scan.Findings {
				fmt.Printf("    [%s] %s (line %d): %s\n",
					strings.ToUpper(string(f.Severity)), f.Category, f.Line, f.Description)
			}
		}
	}

	if report.Cost != nil {
		cost := report.Cost
		printSection("4. MULTI-CLOUD COST ESTIMATE")
		fmt.Printf("  Cheapest:        %s\n", cost.CheapestProvider)
		fmt.Printf("  Hourly:          $%.2f/hr\n", cost.CheapestHourly)
		fmt.Printf("  Total:           $%.2f\n", cost.CheapestTotal)
		if len(cost.Providers) > 0 {
			fmt.Printf("  Providers:\n")
			for _, p := range cost.Providers {
				spot := ""
				if p.SpotCost > 0 {
					spot = fmt.Sprintf(" (spot: $%.2f)", p.SpotCost)
				}
				fmt.Printf("    %-12s $%.2f/hr  %s%s\n", p.Provider, p.HourlyCost, p.InstanceType, spot)
			}
		}
		printStringRecommendations(cost.Recommendations)
	}

	if report.Checkpoint != nil {
		ckpt := report.Checkpoint
		printSection("5. CHECKPOINT STRATEGY")
		fmt.Printf("  Enabled:         %v\n", ckpt.Enabled)
		if ckpt.Enabled {
			fmt.Printf("  Backend:         %s\n", ckpt.Backend)
			fmt.Printf("  Interval:        %dm\n", ckpt.IntervalMinutes)
			fmt.Printf("  Sharded:         %v\n", ckpt.ShardedCheckpoint)
			fmt.Printf("  Async:           %v\n", ckpt.AsyncCheckpoint)
			fmt.Printf("  Storage:         %s\n", ckpt.StoragePath)
		}
		printStringRecommendations(ckpt.Recommendations)
	}

	if report.Elastic != nil {
		elastic := report.Elastic
		printSection("6. ELASTIC TRAINING")
		fmt.Printf("  Enabled:         %v\n", elastic.Enabled)
		if elastic.Enabled {
			fmt.Printf("  Framework:       %s\n", elastic.Framework)
			fmt.Printf("  Workers:         %d — %d\n", elastic.MinWorkers, elastic.MaxWorkers)
			fmt.Printf("  Rendezvous:      %s\n", elastic.RendezvousBackend)
		}
		printStringRecommendations(elastic.Recommendations)
	}

	if report.Data != nil {
		data := report.Data
		printSection("7. DATA PIPELINE")
		fmt.Printf("  Optimized:       %v\n", data.DataloaderOptimized)
		fmt.Printf("  Bottleneck:      %s\n", data.CurrentBottleneck)
		fmt.Printf("  Est. Speedup:    %.1fx\n", data.EstimatedSpeedup)
		for _, r := range data.Recommendations {
			fmt.Printf("    [%s] %s\n", r.Impact, r.Description)
		}
	}

	if report.Profiling != nil {
		prof := report.Profiling
		printSection("8. PROFILING CONFIG")
		fmt.Printf("  Framework:       %s\n", prof.Framework)
		fmt.Printf("  Profile Steps:   %d (warmup: %d)\n", prof.ProfileSteps, prof.WarmupSteps)
		fmt.Printf("  Stack Traces:    %v\n", prof.WithStack)
		fmt.Printf("  Output:          %s\n", prof.OutputDir)
	}

	if report.Carbon != nil {
		carbon := report.Carbon
		printSection("9. CARBON FOOTPRINT")
		fmt.Printf("  Best Region:     %s\n", carbon.RecommendedRegion)
		fmt.Printf("  Intensity:       %.0f gCO2/kWh\n", carbon.CurrentIntensity)
		fmt.Printf("  Emissions:       %.3f kg CO2\n", carbon.EstimatedEmissions)
		fmt.Printf("  Carbon Savings:  %.1f%% vs worst region\n", carbon.CarbonSavings)
		fmt.Printf("  Schedule:        %s\n", carbon.RecommendedTime)
		if len(carbon.Alternatives) > 1 {
			fmt.Printf("  Alternatives:\n")
			limit := len(carbon.Alternatives)
			if limit > 5 {
				limit = 5
			}
			for _, a := range carbon.Alternatives[:limit] {
				fmt.Printf("    %-18s %s  %.0f gCO2/kWh  %.3fkg\n",
					a.Region, a.Provider, a.Intensity, a.Emissions)
			}
		}
		printStringRecommendations(carbon.Recommendations)
	}

	if moduleEnabled("learning", selected) {
		printSection("10. HISTORICAL LEARNING")
		if historyLoadErr != nil {
			fmt.Printf("  Status:          history load warning (%v)\n", historyLoadErr)
		} else if report.Learning != nil {
			rec := report.Learning
			fmt.Printf("  Matching Runs:   %d\n", rec.BasedOnJobs)
			fmt.Printf("  Confidence:      %.0f%%\n", rec.Confidence*100)
			if rec.BasedOnJobs > 0 {
				fmt.Printf("  Best Strategy:   %s (batch=%d, precision=%s)\n",
					rec.Strategy, rec.BatchSize, rec.MixedPrecision)
			}
			printStringRecommendations(rec.Recommendations)
		}
	}

	// Footer (to stdout, alongside report body)
	fmt.Printf("\n")
	printFooter(fmt.Sprintf("ANALYSIS COMPLETE — %d modules", report.ModulesRun))
	fmt.Printf("\n")

	return intelligence.CheckFailThreshold(intelFailOn, report.Security, report.Memory)
}

// parseScript parses a script body using the global registry.
func parseScript(scriptBody, schedulerOverride string) *ir.JobSpec {
	if schedulerOverride != "" {
		schedulerOverride = strings.ToLower(schedulerOverride)
		spec, err := registry.Parse(schedulerOverride, strings.NewReader(scriptBody))
		if err != nil {
			return nil
		}
		spec.SourceScheduler = schedulerOverride
		return spec
	}
	result, err := registry.ParseWithDetection(strings.NewReader(scriptBody))
	if err != nil {
		return nil
	}
	return result.Spec
}

func printHeader(title string) {
	line := strings.Repeat("=", 60)
	fmt.Fprintf(os.Stderr, "  %s\n", line)
	pad := (60 - len(title)) / 2
	fmt.Fprintf(os.Stderr, "  %s%s\n", strings.Repeat(" ", pad), title)
	fmt.Fprintf(os.Stderr, "  %s\n", line)
}

func printFooter(title string) {
	line := strings.Repeat("=", 60)
	fmt.Printf("  %s\n", line)
	pad := (60 - len(title)) / 2
	fmt.Printf("  %s%s\n", strings.Repeat(" ", pad), title)
	fmt.Printf("  %s\n", line)
}

func printSection(title string) {
	fmt.Printf("\n  --- %s ---\n", title)
}

func printRecommendations(recs []intelligence.Recommendation) {
	if len(recs) == 0 {
		return
	}
	fmt.Printf("  Recommendations:\n")
	for _, r := range recs {
		fmt.Printf("    [%s] %s\n", r.Impact, r.Description)
	}
}

func printStringRecommendations(recs []string) {
	if len(recs) == 0 {
		return
	}
	fmt.Printf("  Recommendations:\n")
	for _, r := range recs {
		fmt.Printf("    - %s\n", r)
	}
}

func riskLabel(risk intelligence.MemoryRisk) string {
	switch risk {
	case intelligence.MemoryRiskSafe:
		return "SAFE"
	case intelligence.MemoryRiskModerate:
		return "MODERATE"
	case intelligence.MemoryRiskHigh:
		return "HIGH"
	case intelligence.MemoryRiskCritical:
		return "CRITICAL"
	default:
		return "UNKNOWN"
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
