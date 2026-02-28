// Package schedulers provides ready-to-use parser implementations for common HPC schedulers.
//
// This package includes parsers for:
//   - Slurm (#SBATCH directives)
//   - PBS (#PBS directives)
//   - LSF (#BSUB directives)
//   - Grid Engine (#$ directives)
//   - HTCondor (submit file syntax, DAGMan workflows)
//   - LoadLeveler (#@ directives)
//
// Quick Start:
//
//	// Create a registry with all parsers pre-registered
//	registry := schedulers.NewDefaultRegistry()
//
//	// Parse with automatic scheduler detection
//	jobspec, err := registry.ParseWithDetection(reader)
//	if err != nil {
//	    // handle error
//	}
//
//	// Or use a specific parser
//	parser, _ := registry.Get("slurm")
//	jobspec, err := parser.Parse(reader)
//
// Manual Registration:
//
//	// Create an empty registry and register only what you need
//	registry := parser.NewRegistry()
//	registry.Register("slurm", slurm.NewParser())
//	registry.Register("pbs", pbs.NewParser())
package schedulers

import (
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/gridengine"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/htcondor"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/loadleveler"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/lsf"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/pbs"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/slurm"
)

// NewDefaultRegistry creates a Registry with all 6 scheduler parsers registered.
// This is the recommended way to get started - it provides automatic detection
// for all supported HPC schedulers.
//
// Registered parsers:
//   - slurm: Slurm workload manager (#SBATCH directives)
//   - pbs: PBS/Torque (#PBS directives)
//   - lsf: IBM Spectrum LSF (#BSUB directives)
//   - gridengine: Grid Engine (#$ directives)
//   - htcondor: HTCondor (submit file syntax, DAGMan workflows)
//   - loadleveler: IBM LoadLeveler (#@ directives)
//
// Example:
//
//	registry := schedulers.NewDefaultRegistry()
//	jobspec, err := registry.ParseWithDetection(reader)
func NewDefaultRegistry() *parser.Registry {
	registry := parser.NewRegistry()
	RegisterAll(registry)
	return registry
}

// RegisterAll registers all 6 scheduler parsers into the provided registry.
// Use this when you want to add standard parsers to an existing registry.
//
// Parsers registered:
//   - slurm: Slurm workload manager
//   - pbs: PBS/Torque
//   - lsf: IBM Spectrum LSF
//   - gridengine: Grid Engine (Sun Grid Engine, Univa Grid Engine)
//   - htcondor: HTCondor (including DAGMan workflow support)
//   - loadleveler: IBM LoadLeveler
//
// Example:
//
//	registry := parser.NewRegistry()
//	// Register standard schedulers
//	schedulers.RegisterAll(registry)
//	// Add custom parser
//	registry.Register("custom", myCustomParser)
func RegisterAll(registry *parser.Registry) {
	registry.Register("slurm", slurm.NewParser())
	registry.Register("pbs", pbs.NewParser())
	registry.Register("lsf", lsf.NewParser())
	registry.Register("gridengine", gridengine.NewParser())
	registry.Register("htcondor", htcondor.NewParser())
	registry.Register("loadleveler", loadleveler.NewParser())
}
