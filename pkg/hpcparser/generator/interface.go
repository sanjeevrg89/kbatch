// Package generator provides the core interface and registry for HPC job script
// generators. It defines the Generator interface that all scheduler-specific
// generators must implement, converting a scheduler-agnostic JobSpec into a
// native job script for a target scheduler.
package generator

import (
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// Generator is the core interface that all HPC scheduler generators must implement.
// Each scheduler (Slurm, PBS, LSF, GridEngine, HTCondor, LoadLeveler) provides
// a concrete implementation. Generator implementations must be safe for concurrent
// use if registered in a shared GeneratorRegistry.
type Generator interface {
	// Name returns the target scheduler name this generator produces
	// (e.g., "slurm", "pbs").
	Name() string

	// Generate converts a scheduler-agnostic JobSpec into a native job script
	// string for the target scheduler. Options control provenance comments,
	// environment variable translation, and strict mode behavior.
	Generate(spec *ir.JobSpec, opts ...GenerateOption) (string, error)
}
