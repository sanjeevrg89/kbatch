package pbs

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"

type coverageReporter struct{}

// Name returns the scheduler name.
func (r *coverageReporter) Name() string { return "pbs" }

// Coverage returns the static directive coverage table for PBS.
func (r *coverageReporter) Coverage() []coverage.DirectiveCoverage {
	return pbsCoverage
}

// NewCoverageReporter returns a CoverageReporter for the PBS scheduler.
func NewCoverageReporter() coverage.CoverageReporter {
	return &coverageReporter{}
}

var pbsCoverage = []coverage.DirectiveCoverage{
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
		Directive: "-l walltime=",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Walltime",
	},
	{
		Directive: "-l nodes=",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.NodeCount",
	},
	{
		Directive: "-l select=",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.NodeCount",
	},
	{
		Directive: "-l mem=",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Memory",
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
		Directive: "-W depend=",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.DependencyExpr",
		Notes:     "Supports afterok, afternotok, afterany; no singleton, no OR/NOT",
	},

	// Array jobs
	{
		Directive: "-J",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ArraySpec",
		Notes:     "Supports range and step; throttle not supported (dropped with warning)",
	},

	// Priority
	{
		Directive: "-p",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Priority",
	},

	// Unsupported directives
	{
		Directive: "-l place=",
		Status:    coverage.StatusUnsupported,
		Notes:     "Placement directive not mapped to JobSpec",
	},
	{
		Directive: "-l software=",
		Status:    coverage.StatusUnsupported,
		Notes:     "Software license specification not mapped",
	},
	{
		Directive: "-S",
		Status:    coverage.StatusUnsupported,
		Notes:     "Shell selection not mapped",
	},
	{
		Directive: "-r",
		Status:    coverage.StatusUnsupported,
		Notes:     "Rerunnable flag not mapped",
	},
	{
		Directive: "-V",
		Status:    coverage.StatusUnsupported,
		Notes:     "Export all environment variables not mapped",
	},
	{
		Directive: "-h",
		Status:    coverage.StatusUnsupported,
		Notes:     "Hold flag not mapped",
	},
}
