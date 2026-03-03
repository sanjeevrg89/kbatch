package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// Flags for parse command
var parseFormat string
var parseScheduler string
var parseStrict bool
var parseVerbose bool

var parseCmd = &cobra.Command{
	Use:   "parse [file]",
	Short: "Parse a job script to JobSpec (JSON/YAML output)",
	Long: `Parse an HPC job script and output the JobSpec as JSON or YAML.

Input can be from a file argument or from stdin (for piping).

Examples:
  hpcparser parse job.sh                  Parse and output as JSON
  hpcparser parse job.sh --format yaml    Output as YAML
  cat job.sh | hpcparser parse            Parse from stdin
  hpcparser parse job.sh --scheduler slurm   Use Slurm parser explicitly
  hpcparser parse job.sh --verbose         Show directive-by-directive breakdown
  hpcparser parse job.sh --strict          Enable strict validation mode

Output Formats:
  json (default) - JSON representation of JobSpec
  yaml           - YAML representation of JobSpec

Exit Codes:
  0 - Success
  1 - Parse error
  2 - Usage error`,
	Args: cobra.MaximumNArgs(1),
	RunE: runParse,
}

func init() {
	parseCmd.Flags().StringVarP(&parseFormat, "format", "f", "json", "Output format (json or yaml)")
	parseCmd.Flags().StringVarP(&parseScheduler, "scheduler", "s", "", "Scheduler type (slurm, pbs, lsf, gridengine, htcondor, loadleveler)")
	parseCmd.Flags().BoolVar(&parseStrict, "strict", false, "Enable strict validation mode")
	parseCmd.Flags().BoolVarP(&parseVerbose, "verbose", "v", false, "Show directive-by-directive breakdown to stderr")
}

func runParse(cmd *cobra.Command, args []string) error {
	// Validate format flag
	parseFormat = strings.ToLower(parseFormat)
	if parseFormat != "json" && parseFormat != "yaml" {
		fmt.Fprintf(os.Stderr, "Error: invalid format '%s', must be 'json' or 'yaml'\n", parseFormat)
		os.Exit(2)
	}

	// Read input from file or stdin
	var content []byte
	var err error

	if len(args) == 0 {
		// Read from stdin
		content, err = io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading from stdin: %v\n", err)
			os.Exit(1)
		}
	} else {
		// Read from file
		filePath := args[0]
		file, err := os.Open(filePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening file '%s': %v\n", filePath, err)
			os.Exit(1)
		}
		defer file.Close()
		content, err = io.ReadAll(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading file '%s': %v\n", filePath, err)
			os.Exit(1)
		}
	}

	// Parse the job script
	var jobspec *ir.JobSpec

	if parseScheduler != "" {
		// Use explicit scheduler
		p, exists := registry.Get(parseScheduler)
		if !exists {
			fmt.Fprintf(os.Stderr, "Error: unknown scheduler '%s'\n", parseScheduler)
			fmt.Fprintf(os.Stderr, "Available schedulers: %s\n", strings.Join(registry.List(), ", "))
			os.Exit(2)
		}

		// Create a fresh reader from content
		jobspec, err = p.Parse(strings.NewReader(string(content)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
			os.Exit(1)
		}
		jobspec.DetectedScheduler = parseScheduler
	} else {
		// Use auto-detection
		jobspec, err = registry.ParseWithDetection(strings.NewReader(string(content)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
			os.Exit(1)
		}
	}

	// Verbose output to stderr
	if parseVerbose {
		printVerboseOutput(jobspec)
	}

	// Output JobSpec to stdout
	var output []byte
	if parseFormat == "yaml" {
		output, err = yaml.Marshal(jobspec)
	} else {
		output, err = json.MarshalIndent(jobspec, "", "  ")
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error formatting output: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(string(output))
	return nil
}

// printVerboseOutput prints directive-by-directive breakdown to stderr
func printVerboseOutput(jobspec *ir.JobSpec) {
	fmt.Fprintln(os.Stderr, "=== Parse Results ===")
	fmt.Fprintf(os.Stderr, "Scheduler: %s (confidence: %.2f)\n", jobspec.DetectedScheduler, jobspec.ConfidenceScore)
	if len(jobspec.DetectionReasons) > 0 {
		fmt.Fprintf(os.Stderr, "Detection reasons: %s\n", strings.Join(jobspec.DetectionReasons, ", "))
	}
	fmt.Fprintln(os.Stderr)

	fmt.Fprintln(os.Stderr, "=== Job Specification ===")
	fmt.Fprintf(os.Stderr, "Name:     %s\n", jobspec.JobName)
	fmt.Fprintf(os.Stderr, "Queue:    %s\n", jobspec.Queue)
	fmt.Fprintf(os.Stderr, "Account:  %s\n", jobspec.Account)
	fmt.Fprintf(os.Stderr, "Nodes:    %d\n", jobspec.NodeCount)
	fmt.Fprintf(os.Stderr, "CPUs:     %d\n", jobspec.CpuCount)
	fmt.Fprintf(os.Stderr, "GPUs:     %d\n", jobspec.GpuCount)
	if jobspec.Memory != "" {
		fmt.Fprintf(os.Stderr, "Memory:   %s\n", jobspec.Memory)
	}
	if jobspec.Walltime > 0 {
		fmt.Fprintf(os.Stderr, "Walltime: %s\n", jobspec.Walltime)
	}
	fmt.Fprintln(os.Stderr)

	if len(jobspec.Directives) > 0 {
		fmt.Fprintln(os.Stderr, "=== Directives ===")
		for _, d := range jobspec.Directives {
			fmt.Fprintf(os.Stderr, "Line %d: %s = %s\n", d.Line, d.Key, d.Value)
		}
		fmt.Fprintln(os.Stderr)
	}

	if len(jobspec.Environment) > 0 {
		fmt.Fprintln(os.Stderr, "=== Environment Variables ===")
		for k, v := range jobspec.Environment {
			fmt.Fprintf(os.Stderr, "%s=%s\n", k, v)
		}
		fmt.Fprintln(os.Stderr)
	}
}
