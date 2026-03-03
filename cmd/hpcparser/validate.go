package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
	"github.com/spf13/cobra"
)

// Flags for validate command
var validateScheduler string
var validateStrict bool

var validateCmd = &cobra.Command{
	Use:   "validate [file]",
	Short: "Check job script syntax without translation",
	Long: `Validate an HPC job script for syntax errors.

This command checks the script for parsing errors without producing output.
On success, prints "OK: valid" to stderr.
On failure, prints validation errors to stderr.

Input can be from a file argument or from stdin (for piping).

Examples:
  hpcparser validate job.sh               Validate with auto-detection
  hpcparser validate job.sh --scheduler slurm   Use Slurm parser explicitly
  hpcparser validate job.sh --strict       Enable strict validation mode
  cat job.sh | hpcparser validate          Validate from stdin

Exit Codes:
  0 - Script is valid
  1 - Validation errors found
  2 - Usage error`,
	Args: cobra.MaximumNArgs(1),
	RunE: runValidate,
}

func init() {
	validateCmd.Flags().StringVarP(&validateScheduler, "scheduler", "s", "", "Scheduler type (slurm, pbs, lsf, gridengine, htcondor, loadleveler)")
	validateCmd.Flags().BoolVar(&validateStrict, "strict", false, "Enable strict validation mode")
}

func runValidate(cmd *cobra.Command, args []string) error {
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

	// Determine which parser to use
	var p parser.Parser
	var exists bool

	if validateScheduler != "" {
		// Use explicit scheduler
		p, exists = registry.Get(validateScheduler)
		if !exists {
			fmt.Fprintf(os.Stderr, "Error: unknown scheduler '%s'\n", validateScheduler)
			fmt.Fprintf(os.Stderr, "Available schedulers: %s\n", strings.Join(registry.List(), ", "))
			os.Exit(2)
		}
	} else {
		// Use auto-detection to find the parser
		result := parser.DetectScheduler(string(content), registry)
		if result.Error != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", result.Error)
			os.Exit(1)
		}
		if result.Confidence < parser.ConfidenceLow {
			fmt.Fprintf(os.Stderr, "Error: unable to detect scheduler type (confidence: %.2f)\n", result.Confidence)
			fmt.Fprintf(os.Stderr, "Reasons: %s\n", strings.Join(result.Reasons, ", "))
			os.Exit(1)
		}
		p, exists = registry.Get(result.Scheduler)
		if !exists {
			fmt.Fprintf(os.Stderr, "Error: no parser for detected scheduler '%s'\n", result.Scheduler)
			os.Exit(1)
		}
	}

	// Run validation
	validationErrors, err := p.Validate(strings.NewReader(string(content)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Validation error: %v\n", err)
		os.Exit(1)
	}

	// Check for validation errors
	if len(validationErrors) > 0 {
		fmt.Fprintln(os.Stderr, "Validation failed:")
		for _, ve := range validationErrors {
			fmt.Fprintf(os.Stderr, "  %v\n", ve.Error())
		}
		os.Exit(1)
	}

	// Success
	fmt.Fprintln(os.Stderr, "OK: valid")
	return nil
}
