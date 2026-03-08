package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/skypilot"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// skyConfigCmd is the sky-config subcommand that generates Sky Pilot YAML from
// an HPC job script. It parses the script, converts the JobSpec to a SkyTask,
// and outputs valid Sky Pilot YAML to stdout with provenance comments.
//
// Registration in main.go is deferred to Plan 05.
var skyConfigCmd = &cobra.Command{
	Use:   "sky-config [script]",
	Short: "Generate Sky Pilot YAML from an HPC job script",
	Long: `Generate a Sky Pilot task YAML configuration from an HPC job script.

Parses the input script (Slurm, PBS, LSF, etc.), maps resources to Sky Pilot
equivalents, and outputs valid YAML to stdout with provenance comments showing
where each value originated.

Examples:
  hpcparser sky-config job.sh                       Generate Sky Pilot YAML
  hpcparser sky-config job.sh > task.yaml           Save to file
  hpcparser sky-config job.sh -s slurm              Use explicit scheduler
  hpcparser sky-config job.sh --infra aws           Target AWS infrastructure
  hpcparser sky-config job.sh --infra gcp/us-central1  Target GCP region
  hpcparser sky-config job.sh --infra kubernetes    Target local K8s
  cat job.sh | hpcparser sky-config                 Parse from stdin

Warnings about unmappable resources are printed to stderr.`,
	Args: cobra.MaximumNArgs(1),
	RunE: runSkyConfig,
}

var skyConfigScheduler string
var skyConfigInfra string

func init() {
	skyConfigCmd.Flags().StringVarP(&skyConfigScheduler, "scheduler", "s", "", "Scheduler type (slurm, pbs, lsf, gridengine, htcondor, loadleveler)")
	skyConfigCmd.Flags().StringVar(&skyConfigInfra, "infra", "", "Target infrastructure (e.g., aws, gcp/us-central1, kubernetes)")
}

func runSkyConfig(cmd *cobra.Command, args []string) error {
	// Determine source file name for provenance
	sourceFile := "<stdin>"

	// Read input from file or stdin
	var content []byte
	var err error

	if len(args) == 0 {
		content, err = io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading from stdin: %v\n", err)
			os.Exit(1)
		}
	} else {
		sourceFile = args[0]
		file, ferr := os.Open(sourceFile)
		if ferr != nil {
			fmt.Fprintf(os.Stderr, "Error opening file '%s': %v\n", sourceFile, ferr)
			os.Exit(1)
		}
		defer file.Close()
		content, err = io.ReadAll(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading file '%s': %v\n", sourceFile, err)
			os.Exit(1)
		}
	}

	// Parse the job script using the global registry
	var jobspec = parseJobScript(content, skyConfigScheduler)

	// Convert JobSpec to SkyTask
	task, warnings := skypilot.Convert(jobspec, sourceFile, skypilot.ConvertOptions{Infra: skyConfigInfra})

	// Print warnings to stderr
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "Warning [%s]: %s\n", w.Field, w.Message)
	}

	// Build YAML document with provenance comments
	doc, err := skypilot.BuildYAMLDocument(task, sourceFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error building YAML: %v\n", err)
		os.Exit(1)
	}

	// Encode to stdout
	enc := yaml.NewEncoder(os.Stdout)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding YAML: %v\n", err)
		os.Exit(1)
	}
	if err := enc.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "Error closing YAML encoder: %v\n", err)
		os.Exit(1)
	}

	return nil
}

// parseJobScript parses content using the global registry, with optional explicit scheduler.
func parseJobScript(content []byte, scheduler string) *ir.JobSpec {
	var jobspec *ir.JobSpec
	var err error

	if scheduler != "" {
		p, exists := registry.Get(scheduler)
		if !exists {
			fmt.Fprintf(os.Stderr, "Error: unknown scheduler '%s'\n", scheduler)
			fmt.Fprintf(os.Stderr, "Available schedulers: %s\n", strings.Join(registry.List(), ", "))
			os.Exit(2)
		}
		jobspec, err = p.Parse(strings.NewReader(string(content)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
			os.Exit(1)
		}
		jobspec.DetectedScheduler = scheduler
	} else {
		jobspec, err = registry.ParseWithDetection(strings.NewReader(string(content)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
			os.Exit(1)
		}
	}

	return jobspec
}
