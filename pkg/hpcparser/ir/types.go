// Package ir provides the intermediate representation types for HPC job scripts.
// These types are scheduler-agnostic and represent the unified structure that all
// scheduler parsers (Slurm, PBS, LSF, etc.) produce.
package ir

import (
	"time"
)

// Resources represents the computational resources requested for a job.
// This is a flat struct (not nested) for simpler serialization and parsing.
type Resources struct {
	// NodeCount is the number of nodes requested
	NodeCount int `json:"nodeCount" yaml:"nodeCount"`

	// CpuCount is the number of CPUs per node (or total, depending on scheduler)
	CpuCount int `json:"cpuCount" yaml:"cpuCount"`

	// GpuCount is the number of GPUs requested
	GpuCount int `json:"gpuCount" yaml:"gpuCount"`

	// GpuType is the GPU type requested (e.g., "a100", "v100")
	GpuType string `json:"gpuType" yaml:"gpuType"`

	// Memory is the memory request in raw format (e.g., "4G", "4096M")
	Memory string `json:"memory" yaml:"memory"`

	// Walltime is the maximum job duration
	Walltime time.Duration `json:"walltime" yaml:"walltime"`
}

// JobSpec represents a scheduler-agnostic job specification.
// All HPC scheduler parsers produce this unified structure.
type JobSpec struct {
	// Resources is embedded flat (not nested) for simpler access
	Resources `json:",inline" yaml:",inline"`

	// JobName is the name of the job
	JobName string `json:"jobName" yaml:"jobName"`

	// OutputFile is the path to the standard output file
	OutputFile string `json:"outputFile" yaml:"outputFile"`

	// ErrorFile is the path to the standard error file
	ErrorFile string `json:"errorFile" yaml:"errorFile"`

	// WorkingDirectory is the directory where the job will execute
	WorkingDirectory string `json:"workingDirectory" yaml:"workingDirectory"`

	// Queue is the queue/partition name (called Partition in Slurm)
	Queue string `json:"queue" yaml:"queue"`

	// Account is the account to charge for resource usage
	Account string `json:"account" yaml:"account"`

	// QoS is the Quality of Service level
	QoS string `json:"qos" yaml:"qos"`

	// Dependencies is a list of job IDs that must complete before this job
	Dependencies []string `json:"dependencies" yaml:"dependencies"`

	// MailType specifies when to send email notifications (e.g., "BEGIN,END,FAIL")
	MailType string `json:"mailType" yaml:"mailType"`

	// MailUser is the email address for notifications
	MailUser string `json:"mailUser" yaml:"mailUser"`

	// Environment contains environment variables to set for the job
	Environment map[string]string `json:"environment" yaml:"environment"`

	// ArrayIndex is the raw array job index range (e.g., "1-100:2")
	ArrayIndex string `json:"arrayIndex" yaml:"arrayIndex"`

	// ArrayStep is the step value for array jobs
	ArrayStep int `json:"arrayStep" yaml:"arrayStep"`

	// ScriptBody contains the raw script content
	ScriptBody string `json:"scriptBody" yaml:"scriptBody"`

	// Constraints contains raw constraint expressions (scheduler interprets)
	Constraints string `json:"constraints" yaml:"constraints"`

	// SourceScheduler indicates which scheduler produced this JobSpec
	SourceScheduler string `json:"sourceScheduler" yaml:"sourceScheduler"`

	// Extensions holds scheduler-specific fields that don't map to universal fields
	Extensions map[string]interface{} `json:"extensions" yaml:"extensions"`

	// Directives tracks source provenance for each parsed directive
	Directives []Directive `json:"directives" yaml:"directives"`

	// DetectedScheduler is the auto-detected scheduler type
	DetectedScheduler string `json:"detectedScheduler" yaml:"detectedScheduler"`

	// ConfidenceScore is the confidence level of scheduler detection (0.0-1.0)
	ConfidenceScore float64 `json:"confidenceScore" yaml:"confidenceScore"`

	// DetectionReasons explains why this scheduler was detected
	DetectionReasons []string `json:"detectionReasons" yaml:"detectionReasons"`
}
