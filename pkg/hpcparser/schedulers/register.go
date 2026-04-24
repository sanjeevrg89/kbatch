// Package schedulers provides convenience functions to register all built-in
// HPC scheduler parsers and generators with their respective registries.
package schedulers

import (
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/flux"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/gridengine"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/htcondor"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/loadleveler"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/lsf"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/pbs"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/slurm"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/symphony"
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
	registry.Register("symphony", symphony.NewParser())
	registry.Register("flux", flux.NewParser())
}

// RegisterAllGenerators registers all built-in HPC scheduler generators with
// the given GeneratorRegistry. After calling RegisterAllGenerators, the registry
// can generate job scripts for all supported schedulers.
//
// Each generator is registered under its canonical lowercase name:
//   - "slurm" for Slurm/SBATCH scripts
//   - "pbs" for PBS/PBS Pro scripts
//   - "lsf" for IBM Spectrum LSF scripts
//   - "gridengine" for Sun/Oracle Grid Engine scripts
//   - "htcondor" for HTCondor submit files
//   - "loadleveler" for IBM LoadLeveler scripts
func RegisterAllGenerators(registry *generator.GeneratorRegistry) {
	registry.Register("slurm", slurm.NewGenerator())
	registry.Register("pbs", pbs.NewGenerator())
	registry.Register("lsf", lsf.NewGenerator())
	registry.Register("gridengine", gridengine.NewGenerator())
	registry.Register("htcondor", htcondor.NewGenerator())
	registry.Register("loadleveler", loadleveler.NewGenerator())
	registry.Register("symphony", symphony.NewGenerator())
	registry.Register("flux", flux.NewGenerator())
}

// NewDefaultGeneratorRegistry creates a new GeneratorRegistry with all built-in
// generators registered. This is a convenience function combining
// NewGeneratorRegistry() and RegisterAllGenerators().
func NewDefaultGeneratorRegistry() *generator.GeneratorRegistry {
	r := generator.NewGeneratorRegistry()
	RegisterAllGenerators(r)
	return r
}

// RegisterAllCoverage registers all built-in HPC scheduler coverage reporters
// with the given coverage Registry. After calling RegisterAllCoverage, the
// registry contains coverage data for all 6 supported schedulers.
//
// Each reporter is registered under its canonical lowercase name:
//   - "slurm" for Slurm/SBATCH directives
//   - "pbs" for PBS/PBS Pro directives
//   - "lsf" for IBM Spectrum LSF directives
//   - "gridengine" for Sun/Oracle Grid Engine directives
//   - "htcondor" for HTCondor ClassAd directives
//   - "loadleveler" for IBM LoadLeveler directives
func RegisterAllCoverage(registry *coverage.Registry) {
	registry.Register("slurm", slurm.NewCoverageReporter())
	registry.Register("pbs", pbs.NewCoverageReporter())
	registry.Register("lsf", lsf.NewCoverageReporter())
	registry.Register("gridengine", gridengine.NewCoverageReporter())
	registry.Register("htcondor", htcondor.NewCoverageReporter())
	registry.Register("loadleveler", loadleveler.NewCoverageReporter())
	registry.Register("symphony", symphony.NewCoverageReporter())
	registry.Register("flux", flux.NewCoverageReporter())
}

// NewDefaultCoverageRegistry creates a new coverage Registry with all built-in
// coverage reporters registered. This is a convenience function combining
// NewRegistry() and RegisterAllCoverage().
func NewDefaultCoverageRegistry() *coverage.Registry {
	r := coverage.NewRegistry()
	RegisterAllCoverage(r)
	return r
}
