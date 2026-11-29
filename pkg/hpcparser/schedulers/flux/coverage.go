package flux

import "github.com/sanjeevrg89/kbatch/pkg/hpcparser/coverage"

type coverageReporter struct{}

// Name returns the scheduler name.
func (r *coverageReporter) Name() string { return "flux" }

// Coverage returns the static directive coverage table for Flux.
func (r *coverageReporter) Coverage() []coverage.DirectiveCoverage {
	return fluxCoverage
}

// NewCoverageReporter returns a CoverageReporter for the Flux Framework scheduler.
func NewCoverageReporter() coverage.CoverageReporter {
	return &coverageReporter{}
}

var fluxCoverage = []coverage.DirectiveCoverage{
	// Job identification
	{
		Directive: "--job-name",
		Aliases:   []string{"-J"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.JobName",
	},

	// Queue
	{
		Directive: "--queue",
		Aliases:   []string{"-q"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Queue",
	},

	// Account / bank
	{
		Directive: "--bank",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Account",
	},

	// Resources
	{
		Directive: "--nodes",
		Aliases:   []string{"-N"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.NodeCount",
	},
	{
		Directive: "--ntasks",
		Aliases:   []string{"-n"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.CpuCount",
	},
	{
		Directive: "--cores-per-task",
		Aliases:   []string{"-c"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.CpuCount",
		Notes:     "Maps to CpuCount; per-task semantics may differ",
	},
	{
		Directive: "--gpus-per-task",
		Aliases:   []string{"-g"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.GpuCount",
	},
	{
		Directive: "--time",
		Aliases:   []string{"-t"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Walltime",
		Notes:     "Supports HH:MM:SS, D-HH:MM:SS, and Flux shorthand (1h, 30m, 3600s)",
	},
	{
		Directive: "--mem",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Memory",
	},

	// Output and error files
	{
		Directive: "--output",
		Aliases:   []string{"-o"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.OutputFile",
	},
	{
		Directive: "--error",
		Aliases:   []string{"-e"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ErrorFile",
	},

	// Working directory
	{
		Directive: "--cwd",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.WorkingDirectory",
	},

	// Dependencies
	{
		Directive: "--dependency",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.DependencyExpr",
		Notes:     "Basic dependency support; complex DAG workflows not fully mapped",
	},

	// Array jobs (Flux uses --cc for job copies)
	{
		Directive: "--cc",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ArraySpec",
		Notes:     "Flux uses --cc for carbon-copy job submission; populates ArraySpec and Extensions.CarbonCopy",
	},

	// Scheduler-specific
	{
		Directive: "--urgency",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Urgency",
	},
	{
		Directive: "--exclusive",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Exclusive",
	},
	{
		Directive: "--requires",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Requires",
		Notes:     "Flux constraint expressions for node/resource properties",
	},

	// Unsupported directives
	{
		Directive: "--setattr",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.SetAttr",
		Notes:     "Arbitrary jobspec attribute setting",
	},
	{
		Directive: "--taskmap",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.TaskMap",
		Notes:     "Task-to-resource mapping strategy",
	},
	{
		Directive: "jobspec-yaml",
		Status:    coverage.StatusUnsupported,
		Notes:     "Native Flux YAML jobspec format not parsed; use #flux: directives",
	},
	{
		Directive: "flux-config",
		Status:    coverage.StatusUnsupported,
		Notes:     "Flux instance configuration not mapped",
	},
}
