package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/skypilot"
	"github.com/spf13/cobra"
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
	task, warnings, cerr := skypilot.ConvertJobSpec(jobspec)
	if cerr != nil {
		fmt.Fprintf(os.Stderr, "Conversion error: %v\n", cerr)
		os.Exit(1)
	}

	// Apply infra targeting
	if skyConfigInfra != "" {
		parts := strings.SplitN(skyConfigInfra, "/", 2)
		task.Resources.Cloud = parts[0]
		if len(parts) > 1 {
			task.Resources.Region = parts[1]
		}
	}

	// Print warnings to stderr
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "Warning [%s]: %s\n", w.Field, w.Message)
	}

	// Build YAML document with provenance comments
	doc, err := skypilot.BuildYAMLDocument(task, warnings)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error building YAML: %v\n", err)
		os.Exit(1)
	}

	// Output to stdout
	fmt.Println(doc)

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
		jobspec.SourceScheduler = scheduler
	} else {
		detResult, err := registry.ParseWithDetection(strings.NewReader(string(content)))
		if err == nil {
			jobspec = detResult.Spec
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
			os.Exit(1)
		}
	}

	return jobspec
}
