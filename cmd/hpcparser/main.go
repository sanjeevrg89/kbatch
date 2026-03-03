package main

import (
	"os"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
	"github.com/spf13/cobra"
)

var version = "0.1.0"

// Global registry initialized in main (NOT via init())
var registry *parser.Registry

var rootCmd = &cobra.Command{
	Use:   "hpcparser",
	Short: "Parse HPC job scripts from any scheduler",
	Long: `hpcparser v` + version + ` - Universal HPC job script parser

Parse job scripts from Slurm, PBS, LSF, Grid Engine, HTCondor, and LoadLeveler.
Outputs structured JSON/YAML for programmatic consumption.

Examples:
  hpcparser parse job.sh              Parse and output as JSON
  hpcparser parse job.sh --format yaml   Output as YAML
  hpcparser detect job.sh             Detect scheduler type
  hpcparser validate job.sh           Validate syntax

Supported Schedulers:
  Slurm (#SBATCH), PBS (#PBS), LSF (#BSUB),
  Grid Engine (#$), HTCondor (.sub), LoadLeveler (#@)`,
	Version: version,
}

func main() {
	// Initialize registry with all 6 parsers
	registry = schedulers.NewDefaultRegistry()

	// Add subcommands
	rootCmd.AddCommand(parseCmd)
	rootCmd.AddCommand(validateCmd)
	rootCmd.AddCommand(detectCmd)

	// Execute root command
	if err := rootCmd.Execute(); err != nil {
		// Errors already printed by Cobra
		os.Exit(1)
	}
}
