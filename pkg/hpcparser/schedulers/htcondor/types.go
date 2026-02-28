// Package htcondor provides an HTCondor scheduler parser implementing the hpcparser.Parser interface.
// This package parses HTCondor submit files (.sub, .condor) and DAGMan workflow files (.dag),
// producing scheduler-agnostic JobSpec structures.
//
// HTCondor uses ClassAd key=value syntax, fundamentally different from directive-based
// parsers (PBS, LSF, SGE, Slurm). Submit files are not shell scripts but configuration files.
package htcondor

// DirectiveMapping maps HTCondor submit file keys to JobSpec fields.
// This internal structure guides parsing and field assignment.
type DirectiveMapping struct {
	// HTCondorKey is the submit file key (e.g., "executable", "arguments", "output")
	HTCondorKey string

	// JobSpecField is the target JobSpec field path (e.g., "JobName", "Resources.NodeCount")
	JobSpecField string

	// Parser hints at how to parse the value: "int", "string", "duration", "bool", "memory"
	Parser string
}

// htcondorDirectives maps all supported HTCondor submit file keys to their JobSpec field targets.
// HTCondor keys are case-insensitive but conventionally lowercase.
var htcondorDirectives = []DirectiveMapping{
	// Job identification
	{HTCondorKey: "jobbatchname", JobSpecField: "JobName", Parser: "string"},

	// Output and error files
	{HTCondorKey: "output", JobSpecField: "OutputFile", Parser: "string"},
	{HTCondorKey: "error", JobSpecField: "ErrorFile", Parser: "string"},
	{HTCondorKey: "log", JobSpecField: "Extensions.LogFile", Parser: "string"},

	// Working directory
	{HTCondorKey: "initialdir", JobSpecField: "WorkingDirectory", Parser: "string"},

	// Queue and account
	{HTCondorKey: "accountinggroup", JobSpecField: "Account", Parser: "string"},

	// Resources - HTCondor expresses resources differently than batch schedulers
	{HTCondorKey: "requestcpus", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{HTCondorKey: "request_cpus", JobSpecField: "Resources.CpuCount", Parser: "int"}, // underscore variant
	{HTCondorKey: "requestmemory", JobSpecField: "Resources.Memory", Parser: "memory"},
	{HTCondorKey: "request_memory", JobSpecField: "Resources.Memory", Parser: "memory"}, // underscore variant
	{HTCondorKey: "requestdisk", JobSpecField: "Extensions.RequestDisk", Parser: "memory"},
	{HTCondorKey: "request_disk", JobSpecField: "Extensions.RequestDisk", Parser: "memory"}, // underscore variant
	{HTCondorKey: "requestgpus", JobSpecField: "Resources.GpuCount", Parser: "int"},
	{HTCondorKey: "request_gpus", JobSpecField: "Resources.GpuCount", Parser: "int"}, // underscore variant

	// Email notifications
	{HTCondorKey: "notifyuser", JobSpecField: "MailUser", Parser: "string"},
	{HTCondorKey: "notification", JobSpecField: "MailType", Parser: "string"},

	// Constraints (requirements expression)
	{HTCondorKey: "requirements", JobSpecField: "Constraints", Parser: "string"},
	{HTCondorKey: "rank", JobSpecField: "Extensions.Rank", Parser: "string"},

	// Environment
	{HTCondorKey: "environment", JobSpecField: "Environment", Parser: "env"},

	// Executable and arguments (stored in Extensions for HTCondor)
	{HTCondorKey: "executable", JobSpecField: "Extensions.Executable", Parser: "string"},
	{HTCondorKey: "arguments", JobSpecField: "Extensions.Arguments", Parser: "string"},

	// Universe (HTCondor-specific execution environment)
	{HTCondorKey: "universe", JobSpecField: "Extensions.Universe", Parser: "string"},

	// Transfer settings (HTCondor file transfer)
	{HTCondorKey: "shouldtransferfiles", JobSpecField: "Extensions.ShouldTransferFiles", Parser: "string"},
	{HTCondorKey: "whentotransferoutput", JobSpecField: "Extensions.WhenToTransferOutput", Parser: "string"},
	{HTCondorKey: "transferinputfiles", JobSpecField: "Extensions.TransferInputFiles", Parser: "string"},
	{HTCondorKey: "transferoutputfiles", JobSpecField: "Extensions.TransferOutputFiles", Parser: "string"},
	{HTCondorKey: "transferoutputremaps", JobSpecField: "Extensions.TransferOutputRemaps", Parser: "string"},

	// Periodic hold/remove/release
	{HTCondorKey: "periodichold", JobSpecField: "Extensions.PeriodicHold", Parser: "string"},
	{HTCondorKey: "periodicrelease", JobSpecField: "Extensions.PeriodicRelease", Parser: "string"},
	{HTCondorKey: "periodicremove", JobSpecField: "Extensions.PeriodicRemove", Parser: "string"},

	// Max retries
	{HTCondorKey: "maxretries", JobSpecField: "Extensions.MaxRetries", Parser: "int"},

	// Priority
	{HTCondorKey: "priority", JobSpecField: "Extensions.Priority", Parser: "int"},

	// Container image (for docker/vanilla universe)
	{HTCondorKey: "containerimage", JobSpecField: "Extensions.ContainerImage", Parser: "string"},
}

// Universe represents the HTCondor execution environment type.
// The universe determines how the job is executed.
type Universe int

const (
	// UniverseUnknown indicates an unknown or unspecified universe.
	UniverseUnknown Universe = iota
	// UniverseVanilla is the default universe for most jobs.
	UniverseVanilla
	// UniverseMPI is for MPI parallel jobs.
	UniverseMPI
	// UniverseParallel is for parallel jobs (non-MPI).
	UniverseParallel
	// UniverseDocker runs jobs in Docker containers.
	UniverseDocker
	// UniverseVM runs virtual machine images.
	UniverseVM
	// UniverseJava runs Java applications.
	UniverseJava
	// UniverseGrid submits to grid resources.
	UniverseGrid
	// UniverseLocal runs on the submit machine.
	UniverseLocal
	// UniverseScheduler runs under the condor scheduler.
	UniverseScheduler
)

// String returns the human-readable name of the universe.
func (u Universe) String() string {
	switch u {
	case UniverseVanilla:
		return "vanilla"
	case UniverseMPI:
		return "mpi"
	case UniverseParallel:
		return "parallel"
	case UniverseDocker:
		return "docker"
	case UniverseVM:
		return "vm"
	case UniverseJava:
		return "java"
	case UniverseGrid:
		return "grid"
	case UniverseLocal:
		return "local"
	case UniverseScheduler:
		return "scheduler"
	default:
		return "unknown"
	}
}

// ParseUniverse converts a string to Universe type.
// HTCondor universe names are case-insensitive.
func ParseUniverse(s string) Universe {
	switch s {
	case "vanilla", "VANILLA":
		return UniverseVanilla
	case "mpi", "MPI":
		return UniverseMPI
	case "parallel", "PARALLEL":
		return UniverseParallel
	case "docker", "DOCKER":
		return UniverseDocker
	case "vm", "VM":
		return UniverseVM
	case "java", "JAVA":
		return UniverseJava
	case "grid", "GRID":
		return UniverseGrid
	case "local", "LOCAL":
		return UniverseLocal
	case "scheduler", "SCHEDULER":
		return UniverseScheduler
	default:
		return UniverseUnknown
	}
}

// WorkloadType indicates what kind of job this is (HTCondor-specific detection).
// This enum is used to classify workloads based on universe and script content.
type WorkloadType int

const (
	WorkloadTypeUnknown WorkloadType = iota
	// WorkloadTypeMPI for MPI parallel jobs.
	WorkloadTypeMPI
	// WorkloadTypeDocker for containerized jobs.
	WorkloadTypeDocker
	// WorkloadTypeVM for virtual machine jobs.
	WorkloadTypeVM
	// WorkloadTypeHTC for high-throughput computing jobs (array jobs).
	WorkloadTypeHTC
	// WorkloadTypeInteractive for interactive jobs.
	WorkloadTypeInteractive
	// WorkloadTypeGeneric for generic batch jobs.
	WorkloadTypeGeneric
)

// String returns the human-readable name of the workload type.
func (w WorkloadType) String() string {
	switch w {
	case WorkloadTypeMPI:
		return "MPI"
	case WorkloadTypeDocker:
		return "Docker"
	case WorkloadTypeVM:
		return "VM"
	case WorkloadTypeHTC:
		return "HTC"
	case WorkloadTypeInteractive:
		return "Interactive"
	case WorkloadTypeGeneric:
		return "Generic"
	default:
		return "Unknown"
	}
}

// mapUniverseToWorkload maps HTCondor universe to a workload type.
// MPI and parallel universes map to MPI workload type for consistency
// with other scheduler parsers.
func mapUniverseToWorkload(u Universe) WorkloadType {
	switch u {
	case UniverseMPI, UniverseParallel:
		return WorkloadTypeMPI
	case UniverseDocker:
		return WorkloadTypeDocker
	case UniverseVM:
		return WorkloadTypeVM
	default:
		return WorkloadTypeGeneric
	}
}

// DAGManJob represents a job definition in a DAGMan workflow file.
type DAGManJob struct {
	// Name is the unique job identifier in the DAG.
	Name string
	// SubmitFile is the path to the submit file for this job.
	SubmitFile string
	// Vars contains optional variable definitions for this job.
	Vars map[string]string
	// Retry is the number of retry attempts for this job.
	Retry int
}

// DAGManDependency represents a PARENT/CHILD relationship in a DAGMan workflow.
type DAGManDependency struct {
	// Parents is the list of parent job names.
	Parents []string
	// Children is the list of child job names.
	Children []string
}

// DAGManScript represents a SCRIPT directive in a DAGMan workflow.
type DAGManScript struct {
	// Type is the script type: PRE, POST, or HOLD.
	Type string
	// JobName is the job this script is associated with.
	JobName string
	// Cmd is the command to execute.
	Cmd string
	// Args are the command arguments.
	Args []string
}
