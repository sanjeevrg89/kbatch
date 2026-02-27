// Package gridengine provides a Grid Engine/SGE scheduler parser implementing the hpcparser.Parser interface.
// This package parses #$ directives from Grid Engine/SGE job scripts and produces
// scheduler-agnostic JobSpec structures.
package gridengine

import "strings"

// WorkloadType indicates what kind of job this is (script-based detection).
// This enum is used to classify workloads based on script content analysis.
// It is scheduler-agnostic and shared across all scheduler implementations.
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

// DetectWorkloadType analyzes the script body to determine the workload type.
// This performs content-based detection regardless of which scheduler submitted the job.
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
		(strings.Contains(scriptLower, "qrsh") && strings.Contains(scriptLower, "mpi")) {
		return WorkloadTypeMPI
	}

	// Default to generic batch
	return WorkloadTypeGenericBatch
}
