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

// GenerateResult holds the generated script and any lossy-translation diagnostics
// produced during generation. Diagnostics are emitted for every feature that cannot
// be faithfully represented in the target scheduler's syntax.
type GenerateResult struct {
	// Script is the generated job script text.
	Script string

	// Diagnostics contains structured warnings for every lossy translation.
	// Each entry describes what was lost and provides actionable advice.
	Diagnostics []ir.ParseDiagnostic
}

// DetailedGenerator extends Generator with diagnostic-aware generation.
// Implementations emit structured ir.ParseDiagnostic entries for every
// lossy translation (e.g., throttle loss, unsupported dependency types,
// array spec approximations) instead of only emitting comment strings.
// If GenerateConfig.Strict is set, any lossy translation causes an error
// instead of a warning diagnostic.
type DetailedGenerator interface {
	Generator
	// GenerateDetailed converts a JobSpec into a GenerateResult containing
	// both the script and structured diagnostics for all lossy translations.
	GenerateDetailed(spec *ir.JobSpec, opts ...GenerateOption) (*GenerateResult, error)
}
