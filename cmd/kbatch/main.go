package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/parser"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers"
	"github.com/spf13/cobra"
)

var version = "1.0.0"
var commit = "none"
var date = "unknown"

// Global registry initialized in main (NOT via init())
var registry *parser.Registry

var rootCmd = &cobra.Command{
	Use:   "kbatch",
	Short: "kbatch — The Kubernetes Batch & HPC Compiler",
	Long: `kbatch — The Kubernetes Batch & HPC Compiler

Compile HPC job scripts from 8 schedulers into a unified JobSpec IR, run
10 pre-flight intelligence passes (VRAM, cost, security, carbon, parallelism),
and emit portable Kubernetes manifests, SkyPilot configs, or cross-scheduler scripts.

Supported Schedulers (8):
  Slurm (#SBATCH), PBS (#PBS), LSF (#BSUB), Grid Engine (#$),
  HTCondor (.sub), LoadLeveler (#@), Symphony (#SYM), Flux (#flux:)

Kubernetes Targets (15):
  PyTorchJob, TFJob, JAXJob, XGBoostJob, MPIJob, TrainJob (Kubeflow v2),
  JobSet, LeaderWorkerSet (lws), RayJob, RayService, DaskCluster,
  SparkApplication, vLLM Deployment, InferenceService, Job (Indexed for --array)

Examples:
  kbatch parse job.sh                            Parse any HPC script to JSON
  kbatch intelligence job.sh --format sarif      Emit SARIF 2.1.0 for GitHub Code Scanning
  kbatch intelligence job.sh --fail-on high      CI pre-flight security & OOM gate
  kbatch k8s job.sh --type jobset --explain      Emit JobSet + migration diagnostics
  kbatch k8s job.sh --type lws                   Emit LeaderWorkerSet for multi-host LLM serving
  kbatch k8s job.sh --cloud aws --namespace ml   Cloud-profiled K8s manifest
  kbatch convert --to pbs job.sh                 Cross-scheduler translation
  kbatch apply job.sh                            Apply directly to Kubernetes
  cat job.sh | kbatch k8s --type trainjob        Pipe support`,
	Version: version,
}

func main() {
	// Set up signal-aware context for graceful shutdown
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Initialize registry with all 8 parsers
	registry = parser.NewRegistry()
	schedulers.RegisterAll(registry)

	// Add subcommands
	rootCmd.AddCommand(parseCmd)
	rootCmd.AddCommand(validateCmd)
	rootCmd.AddCommand(detectCmd)

	// Sky Pilot integration commands
	rootCmd.AddCommand(skyConfigCmd)
	rootCmd.AddCommand(deployCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(cancelCmd)
	rootCmd.AddCommand(logsCmd)
	rootCmd.AddCommand(jobsCmd)

	// Script conversion
	rootCmd.AddCommand(convertCmd)

	// Kubernetes manifest generation
	rootCmd.AddCommand(k8sCmd)

	// Direct apply to Kubernetes cluster
	rootCmd.AddCommand(applyCmd)

	// Intelligence analysis engine
	rootCmd.AddCommand(intelligenceCmd)

	// Environment variable tools
	rootCmd.AddCommand(envvarCmd)

	// Coverage reporting
	rootCmd.AddCommand(coverageCmd)

	// Shell completion
	rootCmd.AddCommand(completionCmd)

	// Live demo
	rootCmd.AddCommand(demoCmd)

	// Execute root command with signal-aware context
	if err := rootCmd.ExecuteContext(ctx); err != nil {
		// Exit 130 on SIGINT (standard Unix convention)
		if ctx.Err() != nil {
			os.Exit(130)
		}
		// Errors already printed by Cobra
		os.Exit(1)
	}
}
