package slurm

import "github.com/sanjeevrg89/kbatch/pkg/hpcparser/coverage"

type coverageReporter struct{}

// Name returns the scheduler name.
func (r *coverageReporter) Name() string { return "slurm" }

// Coverage returns the static directive coverage table for Slurm.
func (r *coverageReporter) Coverage() []coverage.DirectiveCoverage {
	return slurmCoverage
}

// NewCoverageReporter returns a CoverageReporter for the Slurm scheduler.
func NewCoverageReporter() coverage.CoverageReporter {
	return &coverageReporter{}
}

var slurmCoverage = []coverage.DirectiveCoverage{
	// Resource specifications
	{
		Directive: "--nodes",
		Aliases:   []string{"-N"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.NodeCount",
	},
	{
		Directive: "--cpus-per-task",
		Aliases:   []string{"-c"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.CpuCount",
	},
	{
		Directive: "--gres",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.GpuCount",
	},
	{
		Directive: "--mem",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Memory",
	},
	{
		Directive: "--time",
		Aliases:   []string{"-t"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.Walltime",
	},

	// Queue and account
	{
		Directive: "--partition",
		Aliases:   []string{"-p"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Queue",
	},
	{
		Directive: "--account",
		Aliases:   []string{"-A"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Account",
	},
	{
		Directive: "--qos",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.QoS",
	},

	// Job identification
	{
		Directive: "--job-name",
		Aliases:   []string{"-J"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.JobName",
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
		Directive: "--chdir",
		Aliases:   []string{"-D"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.WorkingDirectory",
	},

	// Email notifications
	{
		Directive: "--mail-user",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailUser",
	},
	{
		Directive: "--mail-type",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.MailType",
	},

	// Dependencies
	{
		Directive: "--dependency",
		Aliases:   []string{"-d"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.DependencyExpr",
		Notes:     "Supports afterok, afternotok, afterany, aftercorr, singleton; no OR/NOT",
	},

	// Constraints
	{
		Directive: "--constraint",
		Aliases:   []string{"-C"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Constraints",
	},

	// Boolean flags
	{
		Directive: "--exclusive",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Exclusive",
	},
	{
		Directive: "--requeue",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Requeue",
	},

	// Deferred to Extensions
	{
		Directive: "--begin",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.BeginTime",
	},
	{
		Directive: "--array",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.ArraySpec",
		Notes:     "Supports range, step, throttle (%N), and comma-separated indices",
	},

	// Additional resource & runtime directives
	{
		Directive: "--mem-per-cpu",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.MemPerCPU",
		Notes:     "Stored in Extensions.MemPerCPU for per-CPU memory accounting",
	},
	{
		Directive: "--ntasks",
		Aliases:   []string{"-n"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.TasksPerNode",
		Notes:     "Stored in Extensions.ntasks and derives TasksPerNode when unset",
	},
	{
		Directive: "--ntasks-per-node",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.TasksPerNode",
	},
	{
		Directive: "--gpus",
		Aliases:   []string{"-G"},
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.GpuCount",
		Notes:     "Supports N and type:N formats",
	},
	{
		Directive: "--gpus-per-node",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Resources.GpuCount",
		Notes:     "Supports N and type:N formats",
	},
	{
		Directive: "--signal",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Extensions.Signal",
	},
	{
		Directive: "--export",
		Status:    coverage.StatusSupported,
		MapsTo:    "JobSpec.Environment",
		Notes:     "Parses KEY=VAL entries into Environment and preserves ALL/NONE policy in Extensions",
	},

	// Unsupported directives
	{
		Directive: "--nodelist",
		Aliases:   []string{"-w"},
		Status:    coverage.StatusUnsupported,
		Notes:     "Specific node selection not portable",
	},
	{
		Directive: "--exclude",
		Aliases:   []string{"-x"},
		Status:    coverage.StatusUnsupported,
	},
	{
		Directive: "--reservation",
		Status:    coverage.StatusUnsupported,
	},
}
