package skypilot

import (
	"fmt"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// SkyTask represents a complete SkyPilot task configuration.
// It is the top-level structure serialized to YAML for SkyPilot consumption.
type SkyTask struct {
	// Name is the task name, derived from JobSpec.JobName.
	Name string `yaml:"name,omitempty"`

	// Resources specifies the cloud compute resources for the task.
	Resources SkyResources `yaml:"resources,omitempty"`

	// NumNodes specifies the number of nodes for distributed tasks.
	// When greater than 1, SkyPilot provisions a multi-node cluster.
	NumNodes int `yaml:"num_nodes,omitempty"`

	// Setup contains commands to run once during cluster provisioning.
	Setup string `yaml:"setup,omitempty"`

	// Run contains the main commands to execute on the cluster.
	Run string `yaml:"run,omitempty"`

	// Envs holds environment variables to set for the task.
	Envs map[string]string `yaml:"envs,omitempty"`

	// WorkDir is the local directory to sync to the cluster.
	WorkDir string `yaml:"workdir,omitempty"`

	// FileTransfer holds file mount specifications.
	FileTransfer map[string]interface{} `yaml:"file_mounts,omitempty"`
}

// ConvertJobSpec converts an ir.JobSpec into a SkyPilot SkyTask.
// It maps resources, environment, script body, and distributed settings
// to the SkyPilot YAML format. Returns a ConversionError if the JobSpec
// contains fields that cannot be meaningfully translated.
func ConvertJobSpec(spec *ir.JobSpec) (*SkyTask, []Warning, error) {
	if spec == nil {
		return nil, nil, &ConversionError{
			Field:   "spec",
			Message: "nil JobSpec",
		}
	}

	var warnings []Warning
	task := &SkyTask{
		Name:     spec.JobName,
		NumNodes: spec.Resources.NodeCount,
	}

	// Map resources
	task.Resources = MapResources(spec.Resources)

	// Map environment
	if len(spec.Environment) > 0 {
		task.Envs = make(map[string]string)
		for k, v := range spec.Environment {
			task.Envs[k] = v
		}
	}

	// Map script body
	if spec.ScriptBody != "" {
		task.Run = spec.ScriptBody
	}

	// Handle working directory
	if spec.WorkingDirectory != "" && spec.WorkingDirectory != "." {
		task.WorkDir = spec.WorkingDirectory
	}

	// Check for HPC-specific features that don't translate directly
	if spec.ArrayIndex != "" {
		warnings = append(warnings, Warning{
			Field:   "ArrayIndex",
			Message: fmt.Sprintf("array jobs (%s) are not directly supported in SkyPilot; consider using a loop in the run script", spec.ArrayIndex),
		})
	}

	if len(spec.Dependencies) > 0 {
		warnings = append(warnings, Warning{
			Field:   "Dependencies",
			Message: fmt.Sprintf("job dependencies (%s) are not supported in SkyPilot; use sequential task chaining instead", strings.Join(spec.Dependencies, ", ")),
		})
	}

	if spec.MailUser != "" {
		warnings = append(warnings, Warning{
			Field:   "MailUser",
			Message: "email notifications are not supported in SkyPilot",
		})
	}

	// Handle distributed HPC commands
	if spec.ScriptBody != "" {
		result := TranslateHPCCommands(spec.ScriptBody, spec.Resources.NodeCount)
		if result.Modified {
			task.Run = result.Script
			warnings = append(warnings, result.Warnings...)
		}
	}

	return task, warnings, nil
}
