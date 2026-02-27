// Package pbs provides a PBS/PBS Pro scheduler parser implementing the hpcparser.Parser interface.
// This package parses #PBS directives from PBS job scripts and produces
// scheduler-agnostic JobSpec structures.
package pbs

import "strings"

// DirectiveMapping maps PBS directives to JobSpec fields.
// This internal structure guides parsing and field assignment.
type DirectiveMapping struct {
	// PBSFlag is the directive flag (e.g., "-N", "-q")
	PBSFlag string

	// JobSpecField is the target JobSpec field path (e.g., "Resources.NodeCount")
	JobSpecField string

	// Parser hints at how to parse the value: "int", "string", "duration", "bool", "memory"
	Parser string
}

// pbsDirectives maps all supported #PBS directives to their JobSpec field targets.
var pbsDirectives = []DirectiveMapping{
	// Resource specifications
	{PBSFlag: "-l walltime", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{PBSFlag: "-l select", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{PBSFlag: "-l nodes", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{PBSFlag: "-l mem", JobSpecField: "Resources.Memory", Parser: "memory"},

	// Queue and account
	{PBSFlag: "-q", JobSpecField: "Queue", Parser: "string"},
	{PBSFlag: "-A", JobSpecField: "Account", Parser: "string"},
	{PBSFlag: "-P", JobSpecField: "Account", Parser: "string"},

	// Job identification
	{PBSFlag: "-N", JobSpecField: "JobName", Parser: "string"},

	// Output and error files
	{PBSFlag: "-o", JobSpecField: "OutputFile", Parser: "string"},
	{PBSFlag: "-e", JobSpecField: "ErrorFile", Parser: "string"},

	// Email notifications
	{PBSFlag: "-M", JobSpecField: "MailUser", Parser: "string"},
	{PBSFlag: "-m", JobSpecField: "MailType", Parser: "string"},

	// Dependencies
	{PBSFlag: "-W depend", JobSpecField: "Dependencies", Parser: "dependencies"},

	// Scheduler-specific (stored in Extensions)
	{PBSFlag: "-p", JobSpecField: "Extensions.Priority", Parser: "int"},

	// Array jobs
	{PBSFlag: "-J", JobSpecField: "ArrayIndex", Parser: "string"},
}

// WorkloadType indicates what kind of job this is (PBS-specific detection).
// This enum is used to classify workloads based on script content analysis.
// The classification is scheduler-agnostic - the same workload types apply
// across PBS, Slurm, LSF, and Grid Engine.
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

// DetectWorkloadType analyzes the script to determine workload type.
// This is scheduler-agnostic workload detection based on script content.
// The same logic applies across PBS, Slurm, LSF, and Grid Engine scripts.
func DetectWorkloadType(script string) WorkloadType {
	scriptLower := strings.ToLower(script)

	// ML Training Frameworks (check most specific first)

	// JAX detection (check before TensorFlow since JAX often uses TF backend)
	if strings.Contains(scriptLower, "import jax") ||
		strings.Contains(scriptLower, "from jax") ||
		strings.Contains(scriptLower, "jax.distributed") {
		return WorkloadTypeJAX
	}

	// PyTorch detection
	if strings.Contains(scriptLower, "torch.distributed") ||
		strings.Contains(scriptLower, "torchrun") ||
		strings.Contains(scriptLower, "pytorch") ||
		strings.Contains(scriptLower, "import torch") {
		return WorkloadTypePyTorch
	}

	// TensorFlow detection
	if strings.Contains(scriptLower, "tensorflow") ||
		strings.Contains(scriptLower, "tf.distribute") ||
		strings.Contains(scriptLower, "import tensorflow") {
		return WorkloadTypeTensorFlow
	}

	// XGBoost detection
	if strings.Contains(scriptLower, "xgboost") ||
		strings.Contains(scriptLower, "import xgb") ||
		strings.Contains(scriptLower, "xgb.dask") {
		return WorkloadTypeXGBoost
	}

	// PaddlePaddle detection
	if strings.Contains(scriptLower, "paddle") ||
		strings.Contains(scriptLower, "import paddle") {
		return WorkloadTypePaddlePaddle
	}

	// Distributed Compute Frameworks

	// Ray Train (specific Ray training)
	if strings.Contains(scriptLower, "ray.train") ||
		strings.Contains(scriptLower, "from ray.train") ||
		strings.Contains(scriptLower, "train.torch.torchtrainer") {
		return WorkloadTypeRayTrain
	}

	// Ray Serve (inference)
	if strings.Contains(scriptLower, "ray.serve") ||
		strings.Contains(scriptLower, "from ray.serve") ||
		strings.Contains(scriptLower, "@serve.deployment") {
		return WorkloadTypeRayServe
	}

	// Ray (general - after specific Ray types)
	if strings.Contains(scriptLower, "ray start") ||
		strings.Contains(scriptLower, "ray.init") ||
		strings.Contains(scriptLower, "import ray") {
		return WorkloadTypeRay
	}

	// Dask detection
	if strings.Contains(scriptLower, "dask") ||
		strings.Contains(scriptLower, "import dask") ||
		strings.Contains(scriptLower, "from dask") {
		return WorkloadTypeDask
	}

	// Spark detection
	if strings.Contains(scriptLower, "spark-submit") ||
		strings.Contains(scriptLower, "pyspark") ||
		strings.Contains(scriptLower, "from pyspark") {
		return WorkloadTypeSpark
	}

	// Inference/Serving

	// vLLM detection
	if strings.Contains(scriptLower, "vllm") ||
		strings.Contains(scriptLower, "vllm.entrypoints") {
		return WorkloadTypevLLM
	}

	// KServe detection
	if strings.Contains(scriptLower, "kserve") ||
		strings.Contains(scriptLower, "inferenceservice") {
		return WorkloadTypeKServe
	}

	// Triton detection
	if strings.Contains(scriptLower, "tritonserver") ||
		(strings.Contains(scriptLower, "triton") && strings.Contains(scriptLower, "inference")) {
		return WorkloadTypeTriton
	}

	// HPC Simulations

	// OpenFOAM detection
	if strings.Contains(scriptLower, "openfoam") ||
		strings.Contains(scriptLower, "simplefoam") ||
		strings.Contains(scriptLower, "pisofoam") {
		return WorkloadTypeOpenFOAM
	}

	// GROMACS detection
	if strings.Contains(scriptLower, "gromacs") ||
		strings.Contains(scriptLower, "gmx") ||
		strings.Contains(scriptLower, "mdrun") {
		return WorkloadTypeGROMACS
	}

	// LAMMPS detection
	if strings.Contains(scriptLower, "lammps") ||
		strings.Contains(scriptLower, "lmp_") {
		return WorkloadTypeLAMMPS
	}

	// MPI detection (generic HPC)
	if strings.Contains(scriptLower, "mpirun") ||
		strings.Contains(scriptLower, "mpiexec") ||
		strings.Contains(scriptLower, "pbsdsh") {
		return WorkloadTypeMPI
	}

	// Default to generic batch
	return WorkloadTypeGenericBatch
}
