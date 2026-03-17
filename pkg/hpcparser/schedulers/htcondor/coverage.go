package htcondor

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"

type coverageReporter struct{}

// Name returns the scheduler name.
func (r *coverageReporter) Name() string { return "htcondor" }

// Coverage returns the static directive coverage table for HTCondor.
func (r *coverageReporter) Coverage() []coverage.DirectiveCoverage {
	return htcondorCoverage
}

// NewCoverageReporter returns a CoverageReporter for the HTCondor scheduler.
func NewCoverageReporter() coverage.CoverageReporter {
	return &coverageReporter{}
}

var htcondorCoverage = []coverage.DirectiveCoverage{
	// Executable and arguments
	{
		Directive: "executable",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Executable",
	},
	{
		Directive: "arguments",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Arguments",
	},

	// Universe
	{
		Directive: "universe",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Universe",
	},

	// Resources
	{
		Directive: "request_cpus",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.CpuCount",
	},
	{
		Directive: "request_memory",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Memory",
	},
	{
		Directive: "request_gpus",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.GpuCount",
	},
	{
		Directive: "request_disk",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.RequestDisk",
	},

	// Output files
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
	{
		Directive: "log",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.LogFile",
	},

	// Working directory
	{
		Directive: "initialdir",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.WorkingDirectory",
	},

	// Account
	{
		Directive: "accounting_group",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Account",
	},

	// Job name
	{
		Directive: "job_name",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.JobName",
	},

	// Environment
	{
		Directive: "environment",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Environment",
	},

	// Requirements and rank
	{
		Directive: "requirements",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Constraints",
	},
	{
		Directive: "rank",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Rank",
	},

	// File transfer
	{
		Directive: "should_transfer_files",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.ShouldTransferFiles",
	},
	{
		Directive: "when_to_transfer_output",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.WhenToTransferOutput",
	},
	{
		Directive: "transfer_input_files",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.TransferInputFiles",
	},
	{
		Directive: "transfer_output_files",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.TransferOutputFiles",
	},
	{
		Directive: "transfer_output_remaps",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.TransferOutputRemaps",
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

	// Policy expressions
	{
		Directive: "periodic_hold",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.PeriodicHold",
	},
	{
		Directive: "periodic_release",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.PeriodicRelease",
	},
	{
		Directive: "periodic_remove",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.PeriodicRemove",
	},

	// Retries
	{
		Directive: "max_retries",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.MaxRetries",
	},

	// Priority
	{
		Directive: "priority",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Priority",
	},

	// Container
	{
		Directive: "container_image",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.ContainerImage",
	},

	// Unsupported directives
	{
		Directive: "concurrency_limits",
		Status:    coverage.StatusUnsupported,
		Notes:     "Concurrency limits not mapped to JobSpec",
	},
	{
		Directive: "machine_count",
		Status:    coverage.StatusUnsupported,
		Notes:     "Machine count not mapped to JobSpec",
	},
	{
		Directive: "on_exit_hold",
		Status:    coverage.StatusUnsupported,
		Notes:     "Exit hold expression not mapped",
	},
	{
		Directive: "on_exit_remove",
		Status:    coverage.StatusUnsupported,
		Notes:     "Exit remove expression not mapped",
	},
	{
		Directive: "+MaxWallTimeMins",
		Status:    coverage.StatusUnsupported,
		Notes:     "Used in generator but not parsed back",
	},
	{
		Directive: "hold",
		Status:    coverage.StatusUnsupported,
		Notes:     "Job hold not mapped",
	},
	{
		Directive: "getenv",
		Status:    coverage.StatusUnsupported,
		Notes:     "Environment inheritance not mapped",
	},
	// Array jobs (partial: count-only)
	{
		Directive: "queue",
		Status:    coverage.StatusPartial,
		MapsTo:    "JobSpec.ArraySpec",
		Notes:     "Count-only (queue N); range, step, and throttle are lost in translation",
	},

	// Dependencies (partial: comment-only)
	{
		Directive: "# Dependency",
		Status:    coverage.StatusPartial,
		MapsTo:    "JobSpec.DependencyExpr",
		Notes:     "No native dependency mechanism; dependencies emitted as comment only",
	},
}
