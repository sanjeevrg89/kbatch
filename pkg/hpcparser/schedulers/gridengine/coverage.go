package gridengine

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"

type coverageReporter struct{}

// Name returns the scheduler name.
func (r *coverageReporter) Name() string { return "gridengine" }

// Coverage returns the static directive coverage table for Grid Engine.
func (r *coverageReporter) Coverage() []coverage.DirectiveCoverage {
	return gridengineCoverage
}

// NewCoverageReporter returns a CoverageReporter for the Grid Engine scheduler.
func NewCoverageReporter() coverage.CoverageReporter {
	return &coverageReporter{}
}

var gridengineCoverage = []coverage.DirectiveCoverage{
	// Job identification
	{
		Directive: "-N",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.JobName",
	},

	// Queue and account
	{
		Directive: "-q",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Queue",
	},
	{
		Directive: "-A",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Account",
	},
	{
		Directive: "-P",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Account",
	},

	// Resources
	{
		Directive: "-pe",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources",
		Notes:     "Parallel environment specification",
	},
	{
		Directive: "-l",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources",
		Notes:     "Resource list (h_rt, mem_free, gpu, etc.)",
	},

	// Output and error files
	{
		Directive: "-o",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.OutputFile",
	},
	{
		Directive: "-e",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ErrorFile",
	},

	// Notifications
	{
		Directive: "-M",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailUser",
	},
	{
		Directive: "-m",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailType",
	},

	// Dependencies
	{
		Directive: "-hold_jid",
		Status:    coverage.StatusPartial,
		MapsTo:    "JobSpec.DependencyExpr",
		Notes:     "Only afterok supported via -hold_jid; other dep types approximated",
	},

	// Array jobs
	{
		Directive: "-t",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ArraySpec",
		Notes:     "Supports range and step; throttle via separate -tc directive",
	},

	// Working directory
	{
		Directive: "-cwd",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.WorkingDirectory",
		Notes:     "Use current working directory",
	},

	// Unsupported directives
	{
		Directive: "-ac",
		Status:    coverage.StatusUnsupported,
		Notes:     "Context variables not mapped",
	},
	{
		Directive: "-js",
		Status:    coverage.StatusUnsupported,
		Notes:     "Job share not mapped",
	},
	{
		Directive: "-r",
		Status:    coverage.StatusUnsupported,
		Notes:     "Rerunnable flag not mapped",
	},
	{
		Directive: "-S",
		Status:    coverage.StatusUnsupported,
		Notes:     "Shell selection not mapped",
	},
	{
		Directive: "-V",
		Status:    coverage.StatusUnsupported,
		Notes:     "Export all environment variables not mapped",
	},
	{
		Directive: "-v",
		Status:    coverage.StatusUnsupported,
		Notes:     "Specific environment variable export not mapped",
	},
	{
		Directive: "-wd",
		Status:    coverage.StatusUnsupported,
		Notes:     "Use -cwd; -wd path not mapped separately",
	},
}
