// Package lsf provides an LSF scheduler parser implementing the hpcparser.Parser interface.
// This package parses BSUB directives from LSF job scripts and produces
// scheduler-agnostic JobSpec structures.
package lsf

// DirectiveMapping maps BSUB directives to JobSpec fields.
// This internal structure guides parsing and field assignment.
type DirectiveMapping struct {
	// BSUBFlag is the directive flag (e.g., "-J", "-q", "-n")
	BSUBFlag string

	// JobSpecField is the target JobSpec field path (e.g., "Resources.NodeCount")
	JobSpecField string

	// Parser hints at how to parse the value: "int", "string", "duration", "bool", "memory"
	Parser string
}

// lsfDirectives maps all supported BSUB directives to their JobSpec field targets.
var lsfDirectives = []DirectiveMapping{
	// Resource specifications
	{BSUBFlag: "-n", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{BSUBFlag: "-W", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{BSUBFlag: "-M", JobSpecField: "Resources.Memory", Parser: "memory"},
	{BSUBFlag: "-gpu", JobSpecField: "Resources.GpuCount", Parser: "gpu"},

	// Queue and account
	{BSUBFlag: "-q", JobSpecField: "Queue", Parser: "string"},
	{BSUBFlag: "-P", JobSpecField: "Account", Parser: "string"},
	{BSUBFlag: "-G", JobSpecField: "Account", Parser: "string"},

	// Job identification
	{BSUBFlag: "-J", JobSpecField: "JobName", Parser: "string"},

	// Output and error files
	{BSUBFlag: "-o", JobSpecField: "OutputFile", Parser: "string"},
	{BSUBFlag: "-e", JobSpecField: "ErrorFile", Parser: "string"},

	// Working directory
	{BSUBFlag: "-cwd", JobSpecField: "WorkingDirectory", Parser: "string"},

	// Dependencies
	{BSUBFlag: "-w", JobSpecField: "Dependencies", Parser: "dependencies"},

	// Boolean flags
	{BSUBFlag: "-x", JobSpecField: "Extensions.Exclusive", Parser: "bool"},
}

// WorkloadType indicates what kind of job this is (content-based detection).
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
