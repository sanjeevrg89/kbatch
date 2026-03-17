package loadleveler

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"

type coverageReporter struct{}

// Name returns the scheduler name.
func (r *coverageReporter) Name() string { return "loadleveler" }

// Coverage returns the static directive coverage table for LoadLeveler.
func (r *coverageReporter) Coverage() []coverage.DirectiveCoverage {
	return loadlevelerCoverage
}

// NewCoverageReporter returns a CoverageReporter for the LoadLeveler scheduler.
func NewCoverageReporter() coverage.CoverageReporter {
	return &coverageReporter{}
}

var loadlevelerCoverage = []coverage.DirectiveCoverage{
	// Job identification
	{
		Directive: "job_name",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.JobName",
	},

	// Queue and account
	{
		Directive: "class",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Queue",
	},
	{
		Directive: "account_no",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Account",
	},

	// Resources
	{
		Directive: "node",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.NodeCount",
	},
	{
		Directive: "total_tasks",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.CpuCount",
	},
	{
		Directive: "tasks_per_node",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.TasksPerNode",
	},
	{
		Directive: "wall_clock_limit",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Walltime",
	},

	// Output and error files
	{
		Directive: "output",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.OutputFile",
	},
	{
		Directive: "error",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ErrorFile",
	},

	// Notifications
	{
		Directive: "notify_user",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailUser",
	},
	{
		Directive: "notification",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailType",
	},

	// Dependencies
	{
		Directive: "# @ dependency",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.DependencyExpr",
		Notes:     "Supports afterok and afterany; OR/NOT fall back to Raw string",
	},

	// Array jobs (unsupported)
	{
		Directive: "(none)",
		Status:    coverage.StatusUnsupported,
		MapsTo:    "JobSpec.ArraySpec",
		Notes:     "LoadLeveler has no array job support; emitted as comment",
	},

	// Working directory
	{
		Directive: "initialdir",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.WorkingDirectory",
	},

	// Job type and network
	{
		Directive: "job_type",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.JobType",
	},
	{
		Directive: "network.MPI",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Network",
	},

	// Constraints
	{
		Directive: "resources",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Constraints",
	},

	// Unsupported directives
	{
		Directive: "queue",
		Status:    coverage.StatusUnsupported,
		Notes:     "Queue directive handled implicitly by class",
	},
	{
		Directive: "step_name",
		Status:    coverage.StatusUnsupported,
		Notes:     "Step name not mapped to JobSpec",
	},
	{
		Directive: "executable",
		Status:    coverage.StatusUnsupported,
		Notes:     "Executable not mapped; script body used directly",
	},
	{
		Directive: "arguments",
		Status:    coverage.StatusUnsupported,
		Notes:     "Arguments not mapped; embedded in script body",
	},
	{
		Directive: "environment",
		Status:    coverage.StatusUnsupported,
		Notes:     "Environment variables not mapped",
	},
	{
		Directive: "restart",
		Status:    coverage.StatusUnsupported,
		Notes:     "Restart policy not mapped",
	},
	{
		Directive: "checkpoint",
		Status:    coverage.StatusUnsupported,
		Notes:     "Checkpoint configuration not mapped",
	},
	{
		Directive: "preferences",
		Status:    coverage.StatusUnsupported,
		Notes:     "Node preferences not mapped",
	},
	{
		Directive: "requirements",
		Status:    coverage.StatusUnsupported,
		Notes:     "Requirements expression not mapped; different from resources",
	},
}
