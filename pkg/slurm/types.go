package slurm

import (
	"fmt"
	"time"
)

// JobSpec represents a parsed Slurm job specification
type JobSpec struct {
	// Core job parameters
	Name         string
	JobName      string
	Nodes        int
	GPUsPerNode  int
	CPUsPerTask  int
	TasksPerNode int
	Memory       string // e.g., "64G", "128000M"

	// Queue and accounting
	Partition string // Maps to Kueue LocalQueue
	Account   string // Maps to cost-center label
	QOS       string // Quality of Service

	// Time and scheduling
	TimeLimit time.Duration
	BeginTime time.Time // --begin parameter

	// Job script and execution
	Script  string            // Actual job script content (after #SBATCH directives)
	WorkDir string            // --chdir
	Env     map[string]string // Environment variables

	// Output and logging
	Output string // --output
	Error  string // --error

	// Notifications
	Email    string // --mail-user
	MailType string // --mail-type (BEGIN,END,FAIL,ALL)

	// Dependencies
	Dependency string // --dependency (e.g., afterok:12345)

	// Container image override
	Image string // --container / --image (user-specified container image)

	// Job arrays
	ArraySpec string // --array (e.g., "1-100", "1-1000%50")

	// Module loads detected from script (e.g., ["cuda/12.2", "cudnn/8.9"])
	ModuleLoads []string

	// Advanced options
	Exclusive  bool   // --exclusive (whole node allocation)
	Requeue    bool   // --requeue
	Constraint string // --constraint (node features)
	GRES       string // --gres (GPU resources, e.g., "gpu:h100:4")

	// Original file path (for debugging)
	SourceFile string
}

// Helper methods for JobSpec

// TotalGPUs returns total GPUs across all nodes
func (js *JobSpec) TotalGPUs() int {
	return js.Nodes * js.GPUsPerNode
}

// TotalCPUs returns total CPUs across all nodes
func (js *JobSpec) TotalCPUs() int {
	return js.Nodes * js.CPUsPerTask
}

// MemoryGB returns memory in GB (parses the Memory string)
func (js *JobSpec) MemoryGB() int64 {
	// Simple parsing - handles "64G", "128000M" formats
	if js.Memory == "" {
		return 0
	}

	mem := js.Memory
	multiplier := int64(1)

	// Remove trailing unit and get multiplier
	if len(mem) > 0 {
		lastChar := mem[len(mem)-1]
		if lastChar == 'G' || lastChar == 'g' {
			multiplier = 1
			mem = mem[:len(mem)-1]
		} else if lastChar == 'M' || lastChar == 'm' {
			multiplier = 1024
			mem = mem[:len(mem)-1]
		} else if lastChar == 'T' || lastChar == 't' {
			multiplier = 1024 * 1024
			mem = mem[:len(mem)-1]
		}
	}

	// Parse number
	var value int64
	fmt.Sscanf(mem, "%d", &value)
	if len(js.Memory) > 0 {
		lastChar := js.Memory[len(js.Memory)-1]
		if lastChar == 'T' || lastChar == 't' {
			return value * 1024
		}
	}
	return value / multiplier
}

// WorkloadType indicates what kind of job this is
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
	// Modern AI / Kubernetes-native batch & serving CRDs
	WorkloadTypeJobSet          // Kubernetes JobSet (jobset.x-k8s.io/v1alpha2)
	WorkloadTypeLeaderWorkerSet // LeaderWorkerSet (leaderworkerset.x-k8s.io/v1)
	WorkloadTypeTrainJob        // Kubeflow Trainer v2 (trainer.kubeflow.org/v1alpha1)
	// Generic
	WorkloadTypeGenericBatch
)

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
	case WorkloadTypeJobSet:
		return "JobSet"
	case WorkloadTypeLeaderWorkerSet:
		return "LeaderWorkerSet"
	case WorkloadTypeTrainJob:
		return "TrainJob"
	case WorkloadTypeGenericBatch:
		return "GenericBatch"
	default:
		return "Unknown"
	}
}

// Category returns the high-level category of the workload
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

// ParseResult contains both the parsed spec and detected workload type
type ParseResult struct {
	Spec         *JobSpec
	WorkloadType WorkloadType
}
