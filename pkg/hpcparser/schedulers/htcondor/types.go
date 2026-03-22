package htcondor

// DirectiveMapping maps HTCondor submit file keys to JobSpec fields.
type DirectiveMapping struct {
	// HTCondorKey is the submit file key (e.g., "executable", "request_cpus")
	HTCondorKey string

	// JobSpecField is the target JobSpec field path (e.g., "Resources.CpuCount")
	JobSpecField string

	// Parser hints at how to parse the value
	Parser string
}

// htcondorDirectives maps all supported HTCondor submit file keys to their JobSpec field targets.
var htcondorDirectives = []DirectiveMapping{
	// Executable and arguments
	{HTCondorKey: "executable", JobSpecField: "Extensions.Executable", Parser: "string"},
	{HTCondorKey: "arguments", JobSpecField: "Extensions.Arguments", Parser: "string"},

	// Universe
	{HTCondorKey: "universe", JobSpecField: "Extensions.Universe", Parser: "string"},

	// Resources
	{HTCondorKey: "request_cpus", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{HTCondorKey: "request_memory", JobSpecField: "Resources.Memory", Parser: "memory"},
	{HTCondorKey: "request_gpus", JobSpecField: "Resources.GpuCount", Parser: "int"},
	{HTCondorKey: "request_disk", JobSpecField: "Extensions.RequestDisk", Parser: "string"},

	// Output files
	{HTCondorKey: "output", JobSpecField: "OutputFile", Parser: "string"},
	{HTCondorKey: "error", JobSpecField: "ErrorFile", Parser: "string"},
	{HTCondorKey: "log", JobSpecField: "Extensions.LogFile", Parser: "string"},

	// Working directory
	{HTCondorKey: "initialdir", JobSpecField: "WorkingDirectory", Parser: "string"},

	// Account and project
	{HTCondorKey: "accounting_group", JobSpecField: "Account", Parser: "string"},

	// Job name
	{HTCondorKey: "job_name", JobSpecField: "JobName", Parser: "string"},

	// Environment
	{HTCondorKey: "environment", JobSpecField: "Environment", Parser: "environment"},

	// Requirements and rank
	{HTCondorKey: "requirements", JobSpecField: "Constraints", Parser: "string"},
	{HTCondorKey: "rank", JobSpecField: "Extensions.Rank", Parser: "string"},

	// File transfer
	{HTCondorKey: "should_transfer_files", JobSpecField: "Extensions.ShouldTransferFiles", Parser: "string"},
	{HTCondorKey: "when_to_transfer_output", JobSpecField: "Extensions.WhenToTransferOutput", Parser: "string"},
	{HTCondorKey: "transfer_input_files", JobSpecField: "Extensions.TransferInputFiles", Parser: "string"},
	{HTCondorKey: "transfer_output_files", JobSpecField: "Extensions.TransferOutputFiles", Parser: "string"},
	{HTCondorKey: "transfer_output_remaps", JobSpecField: "Extensions.TransferOutputRemaps", Parser: "string"},

	// Notifications
	{HTCondorKey: "notify_user", JobSpecField: "MailUser", Parser: "string"},
	{HTCondorKey: "notification", JobSpecField: "MailType", Parser: "string"},

	// Policy expressions
	{HTCondorKey: "periodic_hold", JobSpecField: "Extensions.PeriodicHold", Parser: "string"},
	{HTCondorKey: "periodic_release", JobSpecField: "Extensions.PeriodicRelease", Parser: "string"},
	{HTCondorKey: "periodic_remove", JobSpecField: "Extensions.PeriodicRemove", Parser: "string"},

	// Retries
	{HTCondorKey: "max_retries", JobSpecField: "Extensions.MaxRetries", Parser: "int"},

	// Priority
	{HTCondorKey: "priority", JobSpecField: "Extensions.Priority", Parser: "int"},

	// Container
	{HTCondorKey: "container_image", JobSpecField: "Extensions.ContainerImage", Parser: "string"},
}

// Universe represents HTCondor universe types.
type Universe int

const (
	UniverseVanilla Universe = iota
	UniverseStandard
	UniverseJava
	UniverseScheduler
	UniverseLocal
	UniverseGrid
	UniverseParallel
	UniverseMPI
	UniverseVM
	UniverseDocker
	UniverseContainer
)

// ParseUniverse converts a string to a Universe type.
func ParseUniverse(s string) Universe {
	switch s {
	case "vanilla":
		return UniverseVanilla
	case "standard":
		return UniverseStandard
	case "java":
		return UniverseJava
	case "scheduler":
		return UniverseScheduler
	case "local":
		return UniverseLocal
	case "grid":
		return UniverseGrid
	case "parallel":
		return UniverseParallel
	case "mpi":
		return UniverseMPI
	case "vm":
		return UniverseVM
	case "docker":
		return UniverseDocker
	case "container":
		return UniverseContainer
	default:
		return UniverseVanilla
	}
}

// WorkloadType indicates the type of workload for HTCondor jobs.
type WorkloadType int

const (
	WorkloadTypeGeneric WorkloadType = iota
	WorkloadTypeJava
	WorkloadTypeMPI
	WorkloadTypeParallel
	WorkloadTypeVM
	WorkloadTypeContainer
	WorkloadTypeDocker
	WorkloadTypeGrid
)

// String returns the human-readable name of the workload type.
func (w WorkloadType) String() string {
	switch w {
	case WorkloadTypeJava:
		return "Java"
	case WorkloadTypeMPI:
		return "MPI"
	case WorkloadTypeParallel:
		return "Parallel"
	case WorkloadTypeVM:
		return "VM"
	case WorkloadTypeContainer:
		return "Container"
	case WorkloadTypeDocker:
		return "Docker"
	case WorkloadTypeGrid:
		return "Grid"
	default:
		return "Generic"
	}
}

// mapUniverseToWorkload maps HTCondor universe to a workload type.
// Both "mpi" and "parallel" universes represent MPI-style distributed workloads.
func mapUniverseToWorkload(u Universe) WorkloadType {
	switch u {
	case UniverseJava:
		return WorkloadTypeJava
	case UniverseMPI, UniverseParallel:
		return WorkloadTypeMPI
	case UniverseVM:
		return WorkloadTypeVM
	case UniverseDocker:
		return WorkloadTypeDocker
	case UniverseContainer:
		return WorkloadTypeContainer
	case UniverseGrid:
		return WorkloadTypeGrid
	default:
		return WorkloadTypeGeneric
	}
}
