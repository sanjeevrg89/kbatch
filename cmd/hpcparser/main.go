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

var version = "0.2.0"
var commit = "none"
var date = "unknown"

// Global registry initialized in main (NOT via init())
var registry *parser.Registry

var rootCmd = &cobra.Command{
	Use:   "hpcparser",
	Short: "Parse HPC job scripts from any scheduler",
	Long: `hpcparser v` + version + ` - Universal HPC job script parser

Parse job scripts from Slurm, PBS, LSF, Grid Engine, HTCondor, and LoadLeveler.
Outputs structured JSON/YAML for programmatic consumption.

Sky Pilot integration converts HPC scripts to cloud-native tasks, enabling
seamless migration from on-premise clusters to cloud infrastructure.

Examples:
  hpcparser parse job.sh                 Parse and output as JSON
  hpcparser parse job.sh --format yaml   Output as YAML
  hpcparser detect job.sh                Detect scheduler type
  hpcparser validate job.sh              Validate syntax
  hpcparser sky-config job.sh            Generate Sky Pilot YAML
  hpcparser deploy job.sh                Deploy to cloud via Sky Pilot
  hpcparser status                       Show Sky Pilot cluster status
  hpcparser cancel mycluster             Cancel cluster jobs
  hpcparser logs mycluster -f            Stream cluster logs
  hpcparser jobs                         Show managed spot job queue
  hpcparser jobs cancel 42               Cancel managed spot job
  hpcparser k8s job.sh                   Generate Kubernetes manifest
  hpcparser k8s job.sh --type pytorchjob Force PyTorchJob output

Supported Schedulers:
  Slurm (#SBATCH), PBS (#PBS), LSF (#BSUB),
  Grid Engine (#$), HTCondor (.sub), LoadLeveler (#@)`,
	Version: version,
}

func main() {
	// Set up signal-aware context for graceful shutdown
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Initialize registry with all 6 parsers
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

	// Environment variable tools
	rootCmd.AddCommand(envvarCmd)

	// Coverage reporting
	rootCmd.AddCommand(coverageCmd)

	// Shell completion
	rootCmd.AddCommand(completionCmd)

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
