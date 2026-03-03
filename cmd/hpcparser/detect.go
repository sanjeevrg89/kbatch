package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
)

// Flags for detect command
var detectFormat string

var detectCmd = &cobra.Command{
	Use:   "detect [file]",
	Short: "Detect the scheduler type of an HPC script",
	Long: `Detect which scheduler type an HPC job script is written for.

Analyzes the script content and returns the detected scheduler type
with confidence score and reasoning.

Output format (JSON default, YAML via --format flag):
  {
    "scheduler": "slurm",
    "confidence": 0.95,
    "reasons": ["Found #SBATCH directives", "Found srun command"]
  }

Examples:
  hpcparser detect job.sh                     Detect scheduler type
  hpcparser detect job.sh --format yaml       Output as YAML
  cat job.sh | hpcparser detect               Detect from stdin`,
	Args: cobra.MaximumNArgs(1),
	RunE: runDetect,
}

func init() {
	detectCmd.Flags().StringVarP(&detectFormat, "format", "f", "json", "Output format (json|yaml)")
}

func runDetect(cmd *cobra.Command, args []string) error {
	// Read input from file or stdin
	var content []byte
	var err error

	if len(args) == 0 {
		// Check if stdin is piped
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) != 0 {
			return fmt.Errorf("no input file specified and stdin is not piped")
		}
		content, err = io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("failed to read from stdin: %w", err)
		}
	} else {
		// Read from file
		filePath := args[0]
		file, err := os.Open(filePath)
		if err != nil {
			return fmt.Errorf("cannot open file: %w", err)
		}
		defer file.Close()
		content, err = io.ReadAll(file)
		if err != nil {
			return fmt.Errorf("failed to read file: %w", err)
		}
	}

	// Detect scheduler
	result := parser.DetectScheduler(string(content), registry)

	// Format output
	output := struct {
		Scheduler  string   `json:"scheduler" yaml:"scheduler"`
		Confidence float64  `json:"confidence" yaml:"confidence"`
		Reasons    []string `json:"reasons,omitempty" yaml:"reasons,omitempty"`
	}{
		Scheduler:  result.Scheduler,
		Confidence: result.Confidence,
		Reasons:    result.Reasons,
	}

	switch detectFormat {
	case "yaml":
		data, err := yaml.Marshal(output)
		if err != nil {
			return fmt.Errorf("failed to marshal YAML: %w", err)
		}
		fmt.Print(string(data))
	default: // json
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(output); err != nil {
			return fmt.Errorf("failed to marshal JSON: %w", err)
		}
	}

	return nil
}
