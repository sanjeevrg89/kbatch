// Package schedulers provides a convenience function to register all built-in
// HPC scheduler parsers with a parser.Registry in a single call.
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

// NewDefaultRegistry creates a new Registry with all built-in parsers registered.
// This is a convenience function combining NewRegistry() and RegisterAll().
func NewDefaultRegistry() *parser.Registry {
	r := parser.NewRegistry()
	RegisterAll(r)
	return r
}

// RegisterAll registers all built-in HPC scheduler parsers with the given registry.
// After calling RegisterAll, the registry can parse and auto-detect job scripts
// for Slurm, PBS, LSF, GridEngine, HTCondor, and LoadLeveler schedulers.
//
// Each parser is registered under its canonical lowercase name:
//   - "slurm" for Slurm/SBATCH scripts
//   - "pbs" for PBS/PBS Pro scripts
//   - "lsf" for IBM Spectrum LSF scripts
//   - "gridengine" for Sun/Oracle Grid Engine scripts
//   - "htcondor" for HTCondor submit files
//   - "loadleveler" for IBM LoadLeveler scripts
func RegisterAll(registry *parser.Registry) {
	registry.Register("slurm", slurm.NewParser())
	registry.Register("pbs", pbs.NewParser())
	registry.Register("lsf", lsf.NewParser())
	registry.Register("gridengine", gridengine.NewParser())
	registry.Register("htcondor", htcondor.NewParser())
	registry.Register("loadleveler", loadleveler.NewParser())
}
