// Package parser provides the Parser interface and Registry for extensible HPC scheduler support.
// This package enables pluggable parser implementations with no global state,
// explicit registration, and clean extensibility.
package parser

import (
	"io"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// Parser is the interface that all HPC scheduler parsers must implement.
// It provides methods for parsing, detection, and validation of job scripts.
type Parser interface {
	// Name returns the scheduler name this parser handles (e.g., "slurm", "pbs", "lsf").
	Name() string

	// Parse reads a job script from the provided reader and returns a JobSpec.
	// Returns an error if parsing fails.
	//
	// The io.Reader parameter allows flexible input sources:
	// - *os.File for file-based parsing
	// - *strings.Reader for string-based parsing
	// - os.Stdin for stdin input
	Parse(r io.Reader) (*ir.JobSpec, error)

	// Detect analyzes the input to determine if this parser can handle it.
	// Returns:
	// - scheduler: the detected scheduler name (e.g., "slurm")
	// - confidence: a value between 0.0 (no match) and 1.0 (certain match)
	// - reasons: human-readable explanations for the detection
	// - err: any error that occurred during detection
	//
	// Confidence levels:
	// - 0.0-0.3: Weak indicators present
	// - 0.4-0.6: Moderate indicators present
	// - 0.7-0.9: Strong indicators present
	// - 1.0: Definitive match (e.g., "#SBATCH" directive found)
	Detect(r io.Reader) (scheduler string, confidence float64, reasons []string, err error)

	// Validate checks the input for syntax and semantic errors without producing a JobSpec.
	// This is a dry-run validation that returns all issues found.
	// Returns an empty slice if validation passes with no issues.
	Validate(r io.Reader) ([]hpcerrors.ValidationError, error)
}
