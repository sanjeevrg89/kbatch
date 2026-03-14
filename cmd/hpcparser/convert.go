package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
	"github.com/spf13/cobra"
)

// Flags for convert command
var convertTo string
var convertFrom string
var convertOutput string
var convertStrict bool

// genRegistry is the global generator registry for the convert command.
var genRegistry *generator.GeneratorRegistry

var convertCmd = &cobra.Command{
	Use:   "convert [file]",
	Short: "Convert a job script between HPC schedulers",
	Long: `Convert an HPC job script from one scheduler format to another.

The source scheduler is auto-detected from the script content unless --from
is explicitly specified. The target scheduler is required via --to.

When reading from stdin, --from is required since auto-detection needs
the full script content to detect the scheduler type reliably.

Examples:
  hpcparser convert --to pbs job.sh              Convert Slurm script to PBS
  hpcparser convert --from slurm --to pbs job.sh Explicit source scheduler
  hpcparser convert --to lsf < job.sh --from slurm  Convert stdin to LSF
  hpcparser convert --to pbs job.sh -o output.sh Write to file
  hpcparser convert --to pbs --strict job.sh     Error on lossy translation

Supported Schedulers:
  slurm, pbs, lsf, gridengine, htcondor, loadleveler`,
	Args: cobra.MaximumNArgs(1),
	RunE: runConvert,
}

func init() {
	convertCmd.Flags().StringVar(&convertTo, "to", "", "Target scheduler (required)")
	convertCmd.Flags().StringVar(&convertFrom, "from", "", "Source scheduler (auto-detected if omitted)")
	convertCmd.Flags().StringVarP(&convertOutput, "output", "o", "", "Output file (stdout if omitted)")
	convertCmd.Flags().BoolVar(&convertStrict, "strict", false, "Error on lossy translation")
	_ = convertCmd.MarkFlagRequired("to")
}

func runConvert(cmd *cobra.Command, args []string) error {
	// Lazy-initialize generator registry
	if genRegistry == nil {
		genRegistry = schedulers.NewDefaultGeneratorRegistry()
	}

	// Validate --to against known generators
	convertTo = strings.ToLower(convertTo)
	if _, ok := genRegistry.Get(convertTo); !ok {
		return fmt.Errorf("unknown target scheduler %q; available: %s",
			convertTo, strings.Join(genRegistry.List(), ", "))
	}

	// Read input from file or stdin
	var content []byte
	var err error
	var filename string
	fromStdin := len(args) == 0

	if fromStdin {
		// Reading from stdin requires --from
		if convertFrom == "" {
			return fmt.Errorf("--from is required when reading from stdin (cannot auto-detect)")
		}
		filename = "stdin"
		content, err = io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("failed to read from stdin: %w", err)
		}
	} else {
		filename = args[0]
		f, openErr := os.Open(filename)
		if openErr != nil {
			return fmt.Errorf("cannot open file %q: %w", filename, openErr)
		}
		defer f.Close()
		content, err = io.ReadAll(f)
		if err != nil {
			return fmt.Errorf("failed to read file %q: %w", filename, err)
		}
	}

	// Determine source scheduler
	var sourceScheduler string
	var spec *ir.JobSpec

	if convertFrom != "" {
		// Explicit source scheduler
		convertFrom = strings.ToLower(convertFrom)
		if _, ok := registry.Get(convertFrom); !ok {
			return fmt.Errorf("unknown source scheduler %q; available: %s",
				convertFrom, strings.Join(registry.List(), ", "))
		}
		sourceScheduler = convertFrom
		spec, err = registry.Parse(convertFrom, strings.NewReader(string(content)))
		if err != nil {
			return fmt.Errorf("parse error: %w", err)
		}
		spec.SourceScheduler = convertFrom
	} else {
		// Auto-detect source scheduler
		result, detectErr := registry.ParseWithDetection(strings.NewReader(string(content)))
		if detectErr != nil {
			return fmt.Errorf("failed to detect source scheduler: %w", detectErr)
		}
		sourceScheduler = result.DetectedScheduler
		spec = result.Spec
		if spec.SourceScheduler == "" {
			spec.SourceScheduler = sourceScheduler
		}
	}

	// Build generate options
	var genOpts []generator.GenerateOption
	genOpts = append(genOpts, generator.WithSourceScheduler(sourceScheduler))
	genOpts = append(genOpts, generator.WithSourceFile(filename))
	if convertStrict {
		genOpts = append(genOpts, generator.WithStrict())
	}

	// Generate target script
	output, genErr := genRegistry.Generate(convertTo, spec, genOpts...)
	if genErr != nil {
		return fmt.Errorf("generation error: %w", genErr)
	}

	// Write output
	if convertOutput != "" {
		if writeErr := os.WriteFile(convertOutput, []byte(output), 0644); writeErr != nil {
			return fmt.Errorf("failed to write output file %q: %w", convertOutput, writeErr)
		}
		fmt.Fprintf(os.Stderr, "Converted %s -> %s: %s\n", sourceScheduler, convertTo, convertOutput)
	} else {
		fmt.Print(output)
	}

	return nil
}
