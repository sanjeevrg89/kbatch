package symphony

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"

type coverageReporter struct{}

// Name returns the scheduler name.
func (r *coverageReporter) Name() string { return "symphony" }

// Coverage returns the static directive coverage table for Symphony.
func (r *coverageReporter) Coverage() []coverage.DirectiveCoverage {
	return symphonyCoverage
}

// NewCoverageReporter returns a CoverageReporter for the Symphony scheduler.
func NewCoverageReporter() coverage.CoverageReporter {
	return &coverageReporter{}
}

var symphonyCoverage = []coverage.DirectiveCoverage{
	// Job identification
	{
		Directive: "app_name",
		Aliases:   []string{"job_name"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.JobName",
	},

	// Queue and account
	{
		Directive: "consumer",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Queue",
	},
	{
		Directive: "service_name",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Account",
	},

	// Resources
	{
		Directive: "slots",
		Aliases:   []string{"min_slots"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.CpuCount",
	},
	{
		Directive: "hosts",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.NodeCount",
	},
	{
		Directive: "mem_limit",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Memory",
	},
	{
		Directive: "wall_clock_limit",
		Aliases:   []string{"run_time_limit"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Walltime",
	},
	{
		Directive: "gpu",
		Aliases:   []string{"ngpus"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.GpuCount",
	},

	// Output and error files
	{
		Directive: "stdout",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.OutputFile",
	},
	{
		Directive: "stderr",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ErrorFile",
	},

	// Working directory
	{
		Directive: "workdir",
		Aliases:   []string{"cwd"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.WorkingDirectory",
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
		Directive: "dependency",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.DependencyExpr",
		Notes:     "Basic dependency support; complex DAG workflows not fully mapped",
	},

	// Array jobs (unsupported in Symphony)
	{
		Directive: "(none)",
		Status:    coverage.StatusUnsupported,
		MapsTo:    "JobSpec.ArraySpec",
		Notes:     "Symphony uses task-level parallelism via SOAM API, not array jobs",
	},

	// Scheduler-specific
	{
		Directive: "priority",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Priority",
	},
	{
		Directive: "exclusive",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Exclusive",
	},
	{
		Directive: "preemptable",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Preemptable",
	},

	// Unsupported directives
	{
		Directive: "app_profile",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.AppProfile",
		Notes:     "XML application profile reference",
	},
	{
		Directive: "resource_plan",
		Status:    coverage.StatusUnsupported,
		Notes:     "Resource plan XML not mapped",
	},
	{
		Directive: "session",
		Status:    coverage.StatusUnsupported,
		Notes:     "SOAM session management not mapped",
	},
	{
		Directive: "reclaim_grace_period",
		Status:    coverage.StatusUnsupported,
		Notes:     "Preemption grace period not mapped",
	},
}
