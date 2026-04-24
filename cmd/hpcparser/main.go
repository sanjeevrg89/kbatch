package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
	"github.com/spf13/cobra"
)

var version = "1.0.0"
var commit = "none"
var date = "unknown"

// Global registry initialized in main (NOT via init())
var registry *parser.Registry

var rootCmd = &cobra.Command{
	Use:   "taksha",
	Short: "Taksha — Translate any HPC script to Kubernetes and Cloud",
	Long: `Taksha — The universal HPC translator

Named after Takshashila, the world's first university where civilizations
shared knowledge. Taksha bridges HPC and Cloud — parse job scripts from
any scheduler, translate to Kubernetes manifests, or deploy to any cloud.

Supported Schedulers:
  Slurm (#SBATCH), PBS (#PBS), LSF (#BSUB),
  Grid Engine (#$), HTCondor (.sub), LoadLeveler (#@)

Kubernetes Targets:
  PyTorchJob, TFJob, JAXJob, XGBoostJob, MPIJob,
  RayJob, RayService, DaskJob, SparkApplication,
  vLLM Deployment, InferenceService, Job

Examples:
  taksha parse job.sh                    Parse any HPC script to JSON
  taksha k8s job.sh                      Auto-detect → K8s manifest
  taksha k8s job.sh --type pytorchjob    Force PyTorchJob output
  taksha convert --to pbs job.sh         Cross-scheduler translation
  taksha apply job.sh                    Apply directly to Kubernetes
  taksha deploy job.sh                   Deploy to cloud via SkyPilot
  taksha detect job.sh                   Identify scheduler type
  cat job.sh | taksha k8s --type rayjob  Pipe support`,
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
