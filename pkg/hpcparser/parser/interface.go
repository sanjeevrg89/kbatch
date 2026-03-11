// Package parser provides the core interface and registry for HPC job script parsers.
// It defines the Parser interface that all scheduler-specific parsers must implement,
// and the Registry for managing parser registration and lookup.
package parser

import (
	"fmt"
	"io"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// Parser is the core interface that all HPC scheduler parsers must implement.
// Each scheduler (Slurm, PBS, LSF, GridEngine, HTCondor, LoadLeveler) provides
// a concrete implementation. Parser implementations must be safe for concurrent
// use if registered in a shared Registry.
type Parser interface {
	// Name returns the scheduler name this parser handles (e.g., "slurm", "pbs").
	Name() string

	// Parse reads a job script from r and produces a scheduler-agnostic JobSpec.
	// Directives, resource requirements, and script body are extracted.
	// In permissive mode, unknown directives produce warnings; in strict mode, errors.
	Parse(r io.Reader) (*ir.JobSpec, error)

	// Detect analyzes the input to determine if this parser can handle it.
	// Returns the scheduler name, a confidence score (0.0 to 1.0),
	// a list of reasons for the score, and any error encountered.
	Detect(r io.Reader) (scheduler string, confidence float64, reasons []string, err error)

	// Validate checks the input for syntax and semantic issues without producing a JobSpec.
	// Returns all validation issues found, allowing batch error reporting.
	Validate(r io.Reader) ([]hpcerrors.ValidationError, error)
}

// DetailedParser is a backward-compatible extension of Parser that supports
// rich error recovery, diagnostics, and source tracking. Existing code continues
// to use Parser; new code can type-assert to DetailedParser for enhanced capabilities.
//
// Implementations return a ParseResult containing a partial JobSpec (with as many
// fields as could be parsed), diagnostics for any issues, and optional source tracking.
type DetailedParser interface {
	Parser
	// ParseDetailed reads a job script and returns a rich ParseResult with
	// partial results, diagnostics, coverage, and optional source tracking.
	ParseDetailed(r io.Reader, opts ...ParseOption) (*ir.ParseResult, error)
}

// NoParserError is returned when no parser is registered for a given scheduler name.
// It contains the scheduler name that was requested so callers can provide
// helpful error messages.
type NoParserError struct {
	// Scheduler is the name that was looked up but not found in the registry.
	Scheduler string
}

// Error implements the error interface for NoParserError.
func (e *NoParserError) Error() string {
	return fmt.Sprintf("no parser registered for scheduler %q", e.Scheduler)
}
