package ir

import (
	"fmt"
	"time"
)

// MaxScriptSize is the maximum allowed input size for any scheduler parser.
// Inputs exceeding this limit are rejected to prevent denial-of-service via
// memory exhaustion. The value is 10 MB, which is generous for any realistic
// HPC job script.
const MaxScriptSize = 10 * 1024 * 1024 // 10 MB

// ErrScriptTooLarge is returned when the input exceeds MaxScriptSize.
var ErrScriptTooLarge = fmt.Errorf("script exceeds maximum size of %dMB", MaxScriptSize/(1024*1024))

// JobSpec is the scheduler-agnostic intermediate representation of an HPC job.
// All parsers produce a JobSpec, and all converters consume one, making it the
// universal exchange format between HPC schedulers and cloud platforms.
type JobSpec struct {
	// SourceScheduler identifies which scheduler originally defined the job
	// (e.g., "slurm", "pbs", "lsf", "gridengine", "htcondor", "loadleveler").
	SourceScheduler string `json:"source_scheduler" yaml:"source_scheduler"`

	// JobName is the user-assigned name for the job.
	JobName string `json:"job_name,omitempty" yaml:"job_name,omitempty"`

	// Queue is the target queue or partition for the job.
	Queue string `json:"queue,omitempty" yaml:"queue,omitempty"`

	// Account is the billing or accounting group for the job.
	Account string `json:"account,omitempty" yaml:"account,omitempty"`

	// QoS is the quality-of-service level requested.
	QoS string `json:"qos,omitempty" yaml:"qos,omitempty"`

	// Resources specifies the compute resources required by the job.
	Resources Resources `json:"resources" yaml:"resources"`

	// OutputFile is the path for standard output redirection.
	OutputFile string `json:"output_file,omitempty" yaml:"output_file,omitempty"`

	// ErrorFile is the path for standard error redirection.
	ErrorFile string `json:"error_file,omitempty" yaml:"error_file,omitempty"`

	// WorkingDirectory is the working directory for the job.
	WorkingDirectory string `json:"working_directory,omitempty" yaml:"working_directory,omitempty"`

	// MailUser is the email address for job notifications.
	MailUser string `json:"mail_user,omitempty" yaml:"mail_user,omitempty"`

	// MailType specifies when to send email notifications
	// (e.g., "BEGIN", "END", "FAIL", "ALL").
	MailType string `json:"mail_type,omitempty" yaml:"mail_type,omitempty"`

	// Dependencies lists job dependency expressions
	// (e.g., "afterok:12345", "beforeany:67890").
	Dependencies []string `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`

	// DependencyExpr is the parsed AST of the Dependencies strings.
	// nil when not applicable or when dependency parsing fails.
	DependencyExpr *DependencyExpr `json:"dependency_expr,omitempty" yaml:"dependency_expr,omitempty"`

	// Constraints specifies node feature requirements
	// (e.g., "gpu", "haswell", "infiniband").
	Constraints string `json:"constraints,omitempty" yaml:"constraints,omitempty"`

	// ConstraintExpr is the parsed AST of the Constraints string.
	// Only populated for Slurm scripts with --constraint expressions.
	// nil when not applicable or when constraint parsing fails.
	ConstraintExpr *ConstraintExpr `json:"constraint_expr,omitempty" yaml:"constraint_expr,omitempty"`

	// Chunks holds PBS heterogeneous resource chunks from select= with + separator.
	// nil for non-PBS scripts or when select= has no + (single chunk).
	Chunks []Chunk `json:"chunks,omitempty" yaml:"chunks,omitempty"`

	// Placement is the parsed PBS -l place= directive.
	// nil for non-PBS scripts or when place= is not specified.
	Placement *Placement `json:"placement,omitempty" yaml:"placement,omitempty"`

	// ResourceReq is the parsed LSF -R resource requirement string.
	// nil for non-LSF scripts or when -R is not specified.
	ResourceReq *ResourceRequirement `json:"resource_req,omitempty" yaml:"resource_req,omitempty"`

	// ArrayIndex specifies array job index expression (e.g., "1-100", "1-10:2").
	ArrayIndex string `json:"array_index,omitempty" yaml:"array_index,omitempty"`

	// ArraySpec is the parsed representation of the ArrayIndex string.
	// nil when not applicable or when array spec parsing fails.
	ArraySpec *ArraySpec `json:"array_spec,omitempty" yaml:"array_spec,omitempty"`

	// ScriptBody is the shell script content after all directives.
	ScriptBody string `json:"script_body,omitempty" yaml:"script_body,omitempty"`

	// Environment holds environment variables to set for the job.
	Environment map[string]string `json:"environment,omitempty" yaml:"environment,omitempty"`

	// DetectedVars lists scheduler-specific environment variables found in
	// the script body. Each entry includes the variable name, its source
	// location, and its classification (derivable or runtime-only).
	DetectedVars []DetectedVar `json:"detected_vars,omitempty" yaml:"detected_vars,omitempty"`

	// Extensions holds scheduler-specific fields that do not map to
	// standard JobSpec fields. Keys are scheduler-dependent.
	Extensions map[string]interface{} `json:"extensions,omitempty" yaml:"extensions,omitempty"`

	// Directives preserves all parsed directives in order for provenance
	// tracking and round-trip conversion.
	Directives []Directive `json:"directives,omitempty" yaml:"directives,omitempty"`
}

// Resources specifies the compute resources required by a job.
// All fields use scheduler-neutral units.
type Resources struct {
	// NodeCount is the number of compute nodes requested.
	NodeCount int `json:"node_count,omitempty" yaml:"node_count,omitempty"`

	// CpuCount is the number of CPU cores per task or per node.
	CpuCount int `json:"cpu_count,omitempty" yaml:"cpu_count,omitempty"`

	// Memory is the memory requirement as a string (e.g., "4G", "2048MB").
	Memory string `json:"memory,omitempty" yaml:"memory,omitempty"`

	// GpuCount is the number of GPUs requested.
	GpuCount int `json:"gpu_count,omitempty" yaml:"gpu_count,omitempty"`

	// GpuType is the specific GPU model requested (e.g., "V100", "A100").
	GpuType string `json:"gpu_type,omitempty" yaml:"gpu_type,omitempty"`

	// Walltime is the maximum wall-clock time allowed for the job.
	Walltime time.Duration `json:"walltime,omitempty" yaml:"walltime,omitempty"`

	// TasksPerNode is the number of tasks to run per node (for MPI jobs).
	TasksPerNode int `json:"tasks_per_node,omitempty" yaml:"tasks_per_node,omitempty"`
}

// DetectedVar represents a scheduler-specific environment variable
// found during script body analysis.
type DetectedVar struct {
	// Name is the variable name as it appears in the script (e.g., "SLURM_JOB_ID").
	Name string `json:"name,omitempty"`

	// Scheduler identifies which scheduler this variable belongs to
	// (e.g., "slurm", "pbs", "lsf").
	Scheduler string `json:"scheduler,omitempty"`

	// Canonical is the scheduler-neutral name for this variable's concept
	// (e.g., "job_id"). Empty if the variable is not in the cross-reference table.
	Canonical string `json:"canonical,omitempty"`

	// Class is the variable classification: "derivable" or "runtime".
	Class string `json:"class,omitempty"`

	// Line is the 1-based line number where the variable was found.
	Line int `json:"line,omitempty"`

	// Column is the 1-based column number where the variable was found.
	Column int `json:"column,omitempty"`
}
