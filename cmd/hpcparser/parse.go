package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

// Flags for parse command
var parseFormat string
var parseScheduler string
var parseStrict bool
var parseVerbose bool

var parseCmd = &cobra.Command{
	Use:   "parse [file]",
	Short: "Parse a job script to JobSpec with diagnostics",
	Long: `Parse an HPC job script and output the JobSpec with compiler-style diagnostics.

Input can be from a file argument or from stdin (for piping).

Examples:
  hpcparser parse job.sh                       Parse with rich diagnostics (default)
  hpcparser parse job.sh --format compact      Compact file:line:col diagnostics
  hpcparser parse job.sh --format json         JSON JobSpec output, JSON diagnostics
  hpcparser parse job.sh --format yaml         YAML JobSpec output
  cat job.sh | hpcparser parse                 Parse from stdin
  hpcparser parse job.sh --scheduler slurm     Use Slurm parser explicitly
  hpcparser parse job.sh --verbose             Show directive-by-directive breakdown
  hpcparser parse job.sh --strict              Enable strict validation mode

Output Formats:
  rich (default) - JSON JobSpec to stdout, compiler-style diagnostics to stderr
  compact        - JSON JobSpec to stdout, file:line:col diagnostics to stderr
  json           - JSON JobSpec to stdout, JSON diagnostics to stderr
  yaml           - YAML JobSpec to stdout, compact diagnostics to stderr

Diagnostics go to stderr, JobSpec goes to stdout. Colors auto-detected via TTY.

Exit Codes:
  0 - Success (clean parse or warnings only)
  1 - Parse error (partial result still emitted to stdout)
  2 - Usage error`,
	Args: cobra.MaximumNArgs(1),
	RunE: runParse,
}

func init() {
	parseCmd.Flags().StringVarP(&parseFormat, "format", "f", "rich", "Output format (rich, compact, json, yaml)")
	parseCmd.Flags().StringVarP(&parseScheduler, "scheduler", "s", "", "Scheduler type (slurm, pbs, lsf, gridengine, htcondor, loadleveler)")
	parseCmd.Flags().BoolVar(&parseStrict, "strict", false, "Enable strict validation mode")
	parseCmd.Flags().BoolVarP(&parseVerbose, "verbose", "v", false, "Show directive-by-directive breakdown to stderr")
}

// validFormats lists accepted --format values.
var validFormats = map[string]bool{
	"rich":    true,
	"compact": true,
	"json":    true,
	"yaml":    true,
}

func runParse(cmd *cobra.Command, args []string) error {
	// Validate format flag
	parseFormat = strings.ToLower(parseFormat)
	if !validFormats[parseFormat] {
		fmt.Fprintf(os.Stderr, "Error: invalid format '%s', must be one of: rich, compact, json, yaml\n", parseFormat)
		os.Exit(2)
	}

	// Read input from file or stdin
	var content []byte
	var err error
	var filename string

	if len(args) == 0 {
		// Read from stdin
		filename = "stdin"
		content, err = io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading from stdin: %v\n", err)
			os.Exit(1)
		}
	} else {
		// Read from file
		filename = args[0]
		file, fileErr := os.Open(filename)
		if fileErr != nil {
			fmt.Fprintf(os.Stderr, "Error opening file '%s': %v\n", filename, fileErr)
			os.Exit(1)
		}
		defer file.Close()
		content, err = io.ReadAll(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading file '%s': %v\n", filename, err)
			os.Exit(1)
		}
	}

	// Parse the job script using ParseDetailed for rich diagnostics
	var result *ir.ParseResult

	if parseScheduler != "" {
		// Use explicit scheduler
		_, exists := registry.Get(parseScheduler)
		if !exists {
			fmt.Fprintf(os.Stderr, "Error: unknown scheduler '%s'\n", parseScheduler)
			fmt.Fprintf(os.Stderr, "Available schedulers: %s\n", strings.Join(registry.List(), ", "))
			os.Exit(2)
		}
		result, err = registry.ParseDetailed(parseScheduler, strings.NewReader(string(content)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
			os.Exit(1)
		}
		if result.Spec != nil {
			result.Spec.SourceScheduler = parseScheduler
		}
	} else {
		// Use auto-detection
		result, err = registry.ParseDetailedWithDetection(strings.NewReader(string(content)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
			os.Exit(1)
		}
	}

	// Verbose output to stderr (legacy behavior)
	if parseVerbose && result.Spec != nil {
		printVerboseOutput(result.Spec)
	}

	// Output diagnostics to stderr (if any)
	if len(result.Diagnostics) > 0 {
		sourceLines := strings.Split(string(content), "\n")
		isTTY := term.IsTerminal(int(os.Stderr.Fd()))

		var diagOutput string
		switch parseFormat {
		case "rich":
			diagOutput = hpcerrors.FormatRich(result, sourceLines, filename, isTTY)
		case "compact", "yaml":
			diagOutput = hpcerrors.FormatCompact(result, filename)
		case "json":
			diagOutput, err = hpcerrors.FormatJSON(result)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error formatting diagnostics: %v\n", err)
			}
		}
		if diagOutput != "" {
			fmt.Fprint(os.Stderr, diagOutput)
		}
	}

	// Output JobSpec to stdout
	var output []byte
	spec := result.Spec
	if spec == nil {
		// Even on errors, emit an empty spec for consistent output
		spec = &ir.JobSpec{}
	}

	if parseFormat == "yaml" {
		output, err = yaml.Marshal(spec)
	} else {
		output, err = json.MarshalIndent(spec, "", "  ")
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error formatting output: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(string(output))

	// Exit code: 1 if there are error-severity diagnostics
	if result.HasErrors() {
		os.Exit(1)
	}

	return nil
}

// printVerboseOutput prints directive-by-directive breakdown to stderr
func printVerboseOutput(jobspec *ir.JobSpec) {
	fmt.Fprintln(os.Stderr, "=== Parse Results ===")
	fmt.Fprintf(os.Stderr, "Scheduler: %s\n", jobspec.SourceScheduler)
	fmt.Fprintln(os.Stderr)

	fmt.Fprintln(os.Stderr, "=== Job Specification ===")
	fmt.Fprintf(os.Stderr, "Name:     %s\n", jobspec.JobName)
	fmt.Fprintf(os.Stderr, "Queue:    %s\n", jobspec.Queue)
	fmt.Fprintf(os.Stderr, "Account:  %s\n", jobspec.Account)
	fmt.Fprintf(os.Stderr, "Nodes:    %d\n", jobspec.Resources.NodeCount)
	fmt.Fprintf(os.Stderr, "CPUs:     %d\n", jobspec.Resources.CpuCount)
	fmt.Fprintf(os.Stderr, "GPUs:     %d\n", jobspec.Resources.GpuCount)
	if jobspec.Resources.Memory != "" {
		fmt.Fprintf(os.Stderr, "Memory:   %s\n", jobspec.Resources.Memory)
	}
	if jobspec.Resources.Walltime > 0 {
		fmt.Fprintf(os.Stderr, "Walltime: %s\n", jobspec.Resources.Walltime)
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
