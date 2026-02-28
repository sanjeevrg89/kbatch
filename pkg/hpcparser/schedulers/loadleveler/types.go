// Package loadleveler provides an IBM LoadLeveler scheduler parser implementing the hpcparser.Parser interface.
// This package parses #@ directives from LoadLeveler job scripts and produces
// scheduler-agnostic JobSpec structures.
//
// LoadLeveler was withdrawn by IBM in 2016, but this parser supports legacy
// migration scenarios for sites moving workloads to modern schedulers.
package loadleveler

import (
	"strconv"
	"strings"
	"time"
)

// DirectiveMapping maps LoadLeveler directives to JobSpec fields.
// This internal structure guides parsing and field assignment.
type DirectiveMapping struct {
	// LLKeyword is the LoadLeveler directive keyword (e.g., "job_name", "class")
	LLKeyword string

	// JobSpecField is the target JobSpec field path (e.g., "Resources.NodeCount")
	JobSpecField string

	// Parser hints at how to parse the value: "int", "string", "duration", "bool", "memory"
	Parser string
}

// loadlevelerDirectives maps all supported LoadLeveler keywords to their JobSpec field targets.
// This is a comprehensive mapping covering ~40+ directives for legacy migration support.
// LoadLeveler uses #@ or # @ prefix format.
var loadlevelerDirectives = []DirectiveMapping{
	// Core directives - Job identification
	{LLKeyword: "job_name", JobSpecField: "JobName", Parser: "string"},
	{LLKeyword: "output", JobSpecField: "OutputFile", Parser: "string"},
	{LLKeyword: "error", JobSpecField: "ErrorFile", Parser: "string"},
	{LLKeyword: "input", JobSpecField: "Extensions.InputFile", Parser: "string"},
	{LLKeyword: "initialdir", JobSpecField: "WorkingDirectory", Parser: "string"},
	{LLKeyword: "executable", JobSpecField: "Extensions.Executable", Parser: "string"},
	{LLKeyword: "arguments", JobSpecField: "Extensions.Arguments", Parser: "string"},

	// Core directives - Queue and account
	{LLKeyword: "class", JobSpecField: "Queue", Parser: "string"},
	{LLKeyword: "account_no", JobSpecField: "Account", Parser: "string"},

	// Core directives - Resources
	{LLKeyword: "wall_clock_limit", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{LLKeyword: "node", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{LLKeyword: "nodes", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{LLKeyword: "total_tasks", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{LLKeyword: "tasks_per_node", JobSpecField: "Extensions.TasksPerNode", Parser: "int"},
	{LLKeyword: "memory", JobSpecField: "Resources.Memory", Parser: "memory"},

	// Core directives - Notifications
	{LLKeyword: "notification", JobSpecField: "MailType", Parser: "mailtype"},
	{LLKeyword: "notify_user", JobSpecField: "MailUser", Parser: "string"},

	// IBM-specific extensions - Job type
	{LLKeyword: "job_type", JobSpecField: "Extensions.JobType", Parser: "string"},
	{LLKeyword: "blocking", JobSpecField: "Extensions.Blocking", Parser: "string"},
	{LLKeyword: "blocking_unlimited", JobSpecField: "Extensions.BlockingUnlimited", Parser: "bool"},

	// IBM-specific extensions - Data transfer
	{LLKeyword: "bulkxfer", JobSpecField: "Extensions.BulkXfer", Parser: "bool"},
	{LLKeyword: "grid_resource", JobSpecField: "Extensions.GridResource", Parser: "string"},

	// IBM-specific extensions - Checkpoint
	{LLKeyword: "checkpoint", JobSpecField: "Extensions.Checkpoint", Parser: "string"},
	{LLKeyword: "checkpoint_dir", JobSpecField: "Extensions.CheckpointDir", Parser: "string"},
	{LLKeyword: "checkpoint_time", JobSpecField: "Extensions.CheckpointTime", Parser: "duration"},

	// IBM-specific extensions - Environment
	{LLKeyword: "environment", JobSpecField: "Environment", Parser: "envmap"},

	// IBM-specific extensions - Requirements and constraints
	{LLKeyword: "requirements", JobSpecField: "Extensions.Requirements", Parser: "string"},
	{LLKeyword: "preferences", JobSpecField: "Extensions.Preferences", Parser: "string"},
	{LLKeyword: "machine", JobSpecField: "Extensions.Machine", Parser: "string"},
	{LLKeyword: "group", JobSpecField: "Extensions.Group", Parser: "string"},

	// IBM-specific extensions - Resource limits
	{LLKeyword: "image_size", JobSpecField: "Extensions.ImageSize", Parser: "memory"},
	{LLKeyword: "user_priority", JobSpecField: "Extensions.UserPriority", Parser: "int"},
	{LLKeyword: "max_processors", JobSpecField: "Extensions.MaxProcessors", Parser: "int"},

	// IBM-specific extensions - Job steps
	{LLKeyword: "queue", JobSpecField: "Extensions.QueueAction", Parser: "string"},

	// IBM-specific extensions - Additional resources
	{LLKeyword: "resources", JobSpecField: "Extensions.Resources", Parser: "string"},
	{LLKeyword: "consumable", JobSpecField: "Extensions.Consumable", Parser: "string"},

	// IBM-specific extensions - Networking
	{LLKeyword: "network", JobSpecField: "Extensions.Network", Parser: "string"},
	{LLKeyword: "mp_network", JobSpecField: "Extensions.MPNetwork", Parser: "string"},
	{LLKeyword: "mp_instances", JobSpecField: "Extensions.MPInstances", Parser: "int"},

	// IBM-specific extensions - Shared memory
	{LLKeyword: "shared_memory", JobSpecField: "Extensions.SharedMemory", Parser: "string"},

	// IBM-specific extensions - Hold
	{LLKeyword: "hold", JobSpecField: "Extensions.Hold", Parser: "string"},

	// IBM-specific extensions - Project
	{LLKeyword: "project_name", JobSpecField: "Extensions.ProjectName", Parser: "string"},

	// IBM-specific extensions - Comment
	{LLKeyword: "comment", JobSpecField: "Extensions.Comment", Parser: "string"},

	// IBM-specific extensions - Remote
	{LLKeyword: "remote_initialdir", JobSpecField: "Extensions.RemoteInitialDir", Parser: "string"},
	{LLKeyword: "remote_execution", JobSpecField: "Extensions.RemoteExecution", Parser: "bool"},

	// IBM-specific extensions - Dependency
	{LLKeyword: "dependency", JobSpecField: "Dependencies", Parser: "dependencies"},
}

// JobStep represents a single step in a multi-step LoadLeveler job.
// Multi-step jobs are common in LoadLeveler workflows.
type JobStep struct {
	// Name is the step identifier
	Name string `json:"name" yaml:"name"`

	// Executable is the command or script to run
	Executable string `json:"executable" yaml:"executable"`

	// Arguments are the command-line arguments
	Arguments string `json:"arguments" yaml:"arguments"`

	// Input is the input file path
	Input string `json:"input" yaml:"input"`

	// Output is the output file path
	Output string `json:"output" yaml:"output"`

	// Error is the error file path
	Error string `json:"error" yaml:"error"`

	// InitialDir is the working directory
	InitialDir string `json:"initialDir" yaml:"initialDir"`

	// Requirements are the job requirements expression
	Requirements string `json:"requirements" yaml:"requirements"`

	// Resources holds resource specifications
	Resources map[string]string `json:"resources" yaml:"resources"`

	// Environment holds environment variables
	Environment map[string]string `json:"environment" yaml:"environment"`
}

// parseWallClockLimit parses LoadLeveler wall_clock_limit format.
// Supports: HH:MM:SS, HH:MM, MM (minutes only), or seconds as integer.
// Examples: "1:30:00" (1h30m), "45:00" (45m), "30" (30 minutes), "3600" (1 hour in seconds)
func parseWallClockLimit(s string) time.Duration {
	s = strings.TrimSpace(s)

	// Check if it's purely numeric (could be seconds or minutes)
	if !strings.Contains(s, ":") {
		// LoadLeveler treats bare numbers as minutes
		val, err := strconv.Atoi(s)
		if err != nil {
			return 0
		}
		return time.Duration(val) * time.Minute
	}

	// Parse colon-separated format: HH:MM:SS or MM:SS
	parts := strings.Split(s, ":")
	var hours, minutes, seconds int

	switch len(parts) {
	case 2: // MM:SS
		minutes, _ = strconv.Atoi(parts[0])
		seconds, _ = strconv.Atoi(parts[1])
	case 3: // HH:MM:SS
		hours, _ = strconv.Atoi(parts[0])
		minutes, _ = strconv.Atoi(parts[1])
		seconds, _ = strconv.Atoi(parts[2])
	default:
		return 0
	}

	return time.Duration(hours)*time.Hour +
		time.Duration(minutes)*time.Minute +
		time.Duration(seconds)*time.Second
}

// mapNotification maps LoadLeveler notification values to MailType.
// LoadLeveler values: always, error, start, never, complete
func mapNotification(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))

	switch s {
	case "always":
		return "BEGIN,END,FAIL"
	case "error":
		return "FAIL"
	case "start":
		return "BEGIN"
	case "never":
		return "NONE"
	case "complete":
		return "END"
	default:
		return strings.ToUpper(s)
	}
}

// WorkloadType indicates what kind of job this is (scheduler-agnostic detection).
// The same classification applies across all schedulers.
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
	WorkloadTypeRay
	WorkloadTypeRayTrain
	WorkloadTypeRayServe
	WorkloadTypeDask
	WorkloadTypeSpark
	// Inference
	WorkloadTypevLLM
	WorkloadTypeKServe
	WorkloadTypeTriton
	// HPC simulations
	WorkloadTypeOpenFOAM
	WorkloadTypeGROMACS
	WorkloadTypeLAMMPS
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
func DetectWorkloadType(script string) WorkloadType {
	scriptLower := strings.ToLower(script)

	// ML Training Frameworks (check most specific first)

	// JAX detection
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

	// Ray Train
	if strings.Contains(scriptLower, "ray.train") ||
		strings.Contains(scriptLower, "from ray.train") ||
		strings.Contains(scriptLower, "train.torch.torchtrainer") {
		return WorkloadTypeRayTrain
	}

	// Ray Serve
	if strings.Contains(scriptLower, "ray.serve") ||
		strings.Contains(scriptLower, "from ray.serve") ||
		strings.Contains(scriptLower, "@serve.deployment") {
		return WorkloadTypeRayServe
	}

	// Ray (general)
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
		strings.Contains(scriptLower, "poe") {
		return WorkloadTypeMPI
	}

	// Default to generic batch
	return WorkloadTypeGenericBatch
}
