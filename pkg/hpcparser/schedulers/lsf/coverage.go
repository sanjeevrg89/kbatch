package lsf

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"

type coverageReporter struct{}

// Name returns the scheduler name.
func (r *coverageReporter) Name() string { return "lsf" }

// Coverage returns the static directive coverage table for LSF.
func (r *coverageReporter) Coverage() []coverage.DirectiveCoverage {
	return lsfCoverage
}

// NewCoverageReporter returns a CoverageReporter for the LSF scheduler.
func NewCoverageReporter() coverage.CoverageReporter {
	return &coverageReporter{}
}

var lsfCoverage = []coverage.DirectiveCoverage{
	// Job identification and array jobs
	{
		Directive: "-J",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.JobName",
	},
	{
		Directive: "-J",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ArraySpec",
		Notes:     "Supports range via bracket notation name[start-end]%throttle",
	},

	// Queue and account
	{
		Directive: "-q",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Queue",
	},
	{
		Directive: "-P",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Account",
	},

	// Resources
	{
		Directive: "-n",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.CpuCount",
	},
	{
		Directive: "-R",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Constraints",
	},
	{
		Directive: "-W",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Walltime",
	},
	{
		Directive: "-M",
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

	// Email notifications
	{
		Directive: "-u",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailUser",
	},
	{
		Directive: "-B",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailType",
		Notes:     "Send mail when job begins",
	},
	{
		Directive: "-N",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailType",
		Notes:     "Send mail when job ends",
	},

	// Dependencies
	{
		Directive: "-w",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.DependencyExpr",
		Notes:     "Full boolean expressions with AND/OR/NOT, all condition types",
	},

	// GPU
	{
		Directive: "-gpu",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.GpuCount",
	},

	// Working directory
	{
		Directive: "-cwd",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.WorkingDirectory",
	},

	// Exclusive
	{
		Directive: "-x",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Exclusive",
	},

	// Unsupported directives
	{
		Directive: "-sp",
		Status:    coverage.StatusUnsupported,
		Notes:     "Job priority not mapped",
	},
	{
		Directive: "-K",
		Status:    coverage.StatusUnsupported,
		Notes:     "Wait for completion not mapped",
	},
	{
		Directive: "-I",
		Status:    coverage.StatusUnsupported,
		Notes:     "Interactive mode not mapped",
	},
	{
		Directive: "-Jd",
		Status:    coverage.StatusUnsupported,
		Notes:     "Job description not mapped",
	},
	{
		Directive: "-app",
		Status:    coverage.StatusUnsupported,
		Notes:     "Application profile not mapped",
	},
	{
		Directive: "-G",
		Status:    coverage.StatusUnsupported,
		Notes:     "User group not mapped",
	},
}
