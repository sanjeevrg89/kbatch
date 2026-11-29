// Package slurm provides a Slurm scheduler parser implementing the hpcparser.Parser interface.
// This package parses SBATCH directives from Slurm job scripts and produces
// scheduler-agnostic JobSpec structures.
package slurm

// DirectiveMapping maps SBATCH directives to JobSpec fields.
// This internal structure guides parsing and field assignment.
type DirectiveMapping struct {
	// SBATCHFlag is the directive flag (e.g., "--nodes", "-N")
	SBATCHFlag string

	// JobSpecField is the target JobSpec field path (e.g., "Resources.NodeCount")
	JobSpecField string

	// Parser hints at how to parse the value: "int", "string", "duration", "bool", "memory"
	Parser string
}

// slurmDirectives maps all supported SBATCH directives to their JobSpec field targets.
// Both long form (--nodes) and short form (-N) are included.
var slurmDirectives = []DirectiveMapping{
	// Resource specifications
	{SBATCHFlag: "--nodes", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{SBATCHFlag: "-N", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{SBATCHFlag: "--cpus-per-task", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{SBATCHFlag: "-c", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{SBATCHFlag: "--ntasks", JobSpecField: "Resources.NTasks", Parser: "int"},
	{SBATCHFlag: "-n", JobSpecField: "Resources.NTasks", Parser: "int"},
	{SBATCHFlag: "--ntasks-per-node", JobSpecField: "Resources.TasksPerNode", Parser: "int"},
	{SBATCHFlag: "--gres", JobSpecField: "Resources.GpuCount", Parser: "gpu"},
	{SBATCHFlag: "--gpus", JobSpecField: "Resources.GpuFlag", Parser: "gpu"},
	{SBATCHFlag: "-G", JobSpecField: "Resources.GpuFlag", Parser: "gpu"},
	{SBATCHFlag: "--gpus-per-node", JobSpecField: "Resources.GpuFlag", Parser: "gpu"},
	{SBATCHFlag: "--mem", JobSpecField: "Resources.Memory", Parser: "memory"},
	{SBATCHFlag: "--mem-per-cpu", JobSpecField: "Extensions.MemPerCPU", Parser: "memory"},
	{SBATCHFlag: "--time", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{SBATCHFlag: "-t", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{SBATCHFlag: "--export", JobSpecField: "Environment", Parser: "export"},
	{SBATCHFlag: "--signal", JobSpecField: "Extensions.Signal", Parser: "string"},

	// Queue and account
	{SBATCHFlag: "--partition", JobSpecField: "Queue", Parser: "string"},
	{SBATCHFlag: "-p", JobSpecField: "Queue", Parser: "string"},
	{SBATCHFlag: "--account", JobSpecField: "Account", Parser: "string"},
	{SBATCHFlag: "-A", JobSpecField: "Account", Parser: "string"},
	{SBATCHFlag: "--qos", JobSpecField: "QoS", Parser: "string"},

	// Job identification
	{SBATCHFlag: "--job-name", JobSpecField: "JobName", Parser: "string"},
	{SBATCHFlag: "-J", JobSpecField: "JobName", Parser: "string"},

	// Output and error files
	{SBATCHFlag: "--output", JobSpecField: "OutputFile", Parser: "string"},
	{SBATCHFlag: "-o", JobSpecField: "OutputFile", Parser: "string"},
	{SBATCHFlag: "--error", JobSpecField: "ErrorFile", Parser: "string"},
	{SBATCHFlag: "-e", JobSpecField: "ErrorFile", Parser: "string"},

	// Working directory
	{SBATCHFlag: "--chdir", JobSpecField: "WorkingDirectory", Parser: "string"},
	{SBATCHFlag: "-D", JobSpecField: "WorkingDirectory", Parser: "string"},

	// Email notifications
	{SBATCHFlag: "--mail-user", JobSpecField: "MailUser", Parser: "string"},
	{SBATCHFlag: "--mail-type", JobSpecField: "MailType", Parser: "string"},

	// Dependencies
	{SBATCHFlag: "--dependency", JobSpecField: "Dependencies", Parser: "dependencies"},
	{SBATCHFlag: "-d", JobSpecField: "Dependencies", Parser: "dependencies"},

	// Constraints
	{SBATCHFlag: "--constraint", JobSpecField: "Constraints", Parser: "string"},
	{SBATCHFlag: "-C", JobSpecField: "Constraints", Parser: "string"},

	// Boolean flags
	{SBATCHFlag: "--exclusive", JobSpecField: "Extensions.Exclusive", Parser: "bool"},
	{SBATCHFlag: "--requeue", JobSpecField: "Extensions.Requeue", Parser: "bool"},

	// Deferred to Extensions (scheduler-specific)
	{SBATCHFlag: "--begin", JobSpecField: "Extensions.BeginTime", Parser: "datetime"},
	{SBATCHFlag: "--array", JobSpecField: "ArrayIndex", Parser: "string"},
}

// WorkloadType indicates what kind of job this is (Slurm-specific detection).
// This enum is used to classify workloads based on script content analysis.
type WorkloadType int

const (
	WorkloadTypeUnknown WorkloadType = iota
	// Training workloads
	WorkloadTypePyTorch
	WorkloadTypeTensorFlow
	WorkloadTypeJAX
	WorkloadTypeMPI
	WorkloadTypeXGBoost
	WorkloadTypePaddlePaddle
	// Distributed compute
	WorkloadTypeRay      // Ray general (jobs, tuning, etc.)
	WorkloadTypeRayTrain // Ray Train (distributed training)
	WorkloadTypeRayServe // Ray Serve (inference)
	WorkloadTypeDask     // Dask distributed
	WorkloadTypeSpark    // Spark on K8s
	// Inference
	WorkloadTypevLLM   // vLLM inference
	WorkloadTypeKServe // KServe (model serving)
	WorkloadTypeTriton // NVIDIA Triton
	// HPC simulations
	WorkloadTypeOpenFOAM // CFD simulations
	WorkloadTypeGROMACS  // Molecular dynamics
	WorkloadTypeLAMMPS   // Molecular dynamics
	// Generic
	WorkloadTypeGenericBatch
)

// String returns the human-readable name of the workload type.
func (w WorkloadType) String() string {
	switch w {
	case WorkloadTypePyTorch:
		return "PyTorch"
	case WorkloadTypeTensorFlow:
		return "TensorFlow"
	case WorkloadTypeJAX:
		return "JAX"
	case WorkloadTypeMPI:
		return "MPI"
	case WorkloadTypeXGBoost:
		return "XGBoost"
	case WorkloadTypePaddlePaddle:
		return "PaddlePaddle"
	case WorkloadTypeRay:
		return "Ray"
	case WorkloadTypeRayTrain:
		return "RayTrain"
	case WorkloadTypeRayServe:
		return "RayServe"
	case WorkloadTypeDask:
		return "Dask"
	case WorkloadTypeSpark:
		return "Spark"
	case WorkloadTypevLLM:
		return "vLLM"
	case WorkloadTypeKServe:
		return "KServe"
	case WorkloadTypeTriton:
		return "Triton"
	case WorkloadTypeOpenFOAM:
		return "OpenFOAM"
	case WorkloadTypeGROMACS:
		return "GROMACS"
	case WorkloadTypeLAMMPS:
		return "LAMMPS"
	case WorkloadTypeGenericBatch:
		return "GenericBatch"
	default:
		return "Unknown"
	}
}

// Category returns the high-level category of the workload.
func (w WorkloadType) Category() string {
	switch w {
	case WorkloadTypePyTorch, WorkloadTypeTensorFlow, WorkloadTypeJAX,
		WorkloadTypeXGBoost, WorkloadTypePaddlePaddle:
		return "ML Training"
	case WorkloadTypeRay, WorkloadTypeRayTrain, WorkloadTypeDask, WorkloadTypeSpark:
		return "Distributed Compute"
	case WorkloadTypeRayServe, WorkloadTypevLLM, WorkloadTypeKServe, WorkloadTypeTriton:
		return "Inference/Serving"
	case WorkloadTypeMPI, WorkloadTypeOpenFOAM, WorkloadTypeGROMACS, WorkloadTypeLAMMPS:
		return "HPC Simulation"
	default:
		return "Batch"
	}
}
