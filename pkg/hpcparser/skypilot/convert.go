package skypilot

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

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

	// Autostop configures automatic cluster teardown.
	Autostop *SkyAutostop `yaml:"autostop,omitempty"`

	// Setup contains commands to run once during cluster provisioning.
	Setup string `yaml:"setup,omitempty"`

	// Run contains the main commands to execute on the cluster.
	Run string `yaml:"run,omitempty"`

	// Envs holds environment variables to set for the task.
	Envs map[string]string `yaml:"envs,omitempty"`

	// WorkDir is the local directory to sync to the cluster.
	WorkDir string `yaml:"workdir,omitempty"`

	// Infra specifies the target cloud infrastructure.
	// Empty means SkyPilot auto-selects.
	Infra string `yaml:"infra,omitempty"`

	// MaxCost is the maximum hourly cost budget (0 means no limit).
	MaxCost float64 `yaml:"max_cost,omitempty"`

	// Provenance maps SkyPilot field names to their source HPC directives.
	// Used for annotating generated YAML with comments.
	Provenance map[string]string `yaml:"-"`
}

// SkyAutostop configures automatic cluster teardown on idle.
type SkyAutostop struct {
	// IdleMinutes is the idle time threshold after which the cluster is stopped.
	IdleMinutes int `yaml:"idle_minutes,omitempty"`

	// Down indicates whether to fully tear down (vs. just stop) the cluster.
	Down bool `yaml:"down,omitempty"`
}

// ConvertOptions carries optional parameters for the Convert function.
type ConvertOptions struct {
	// Infra specifies the target cloud infrastructure (e.g., "aws", "gcp/us-central1", "kubernetes").
	// Empty means SkyPilot auto-selects.
	Infra string

	// Spot enables spot/preemptible instances for cost savings.
	Spot bool

	// MaxCost is the maximum hourly cost budget for the job (0 means no limit).
	MaxCost float64
}

// Convert converts an ir.JobSpec into a SkyPilot SkyTask using the given options.
// It returns the converted task and any non-fatal warnings about translation limitations.
func Convert(spec *ir.JobSpec, sourceFile string, opts ConvertOptions) (*SkyTask, []Warning) {
	var warnings []Warning
	task := &SkyTask{}

	// Job name
	task.Name = spec.JobName

	// Resources
	task.Resources = mapResources(spec.Resources)

	// Spot instance configuration
	if opts.Spot {
		task.Resources.UseSpot = true
		task.Resources.JobRecovery = "FAILOVER"
	}

	// MaxCost
	task.MaxCost = opts.MaxCost

	// Infrastructure
	task.Infra = opts.Infra

	// Autostop from walltime
	if spec.Resources.Walltime > 0 {
		minutes := int(spec.Resources.Walltime / time.Minute)
		task.Autostop = &SkyAutostop{
			IdleMinutes: minutes,
			Down:        true,
		}
	}

	// NumNodes — only set when greater than 1
	if spec.Resources.NodeCount > 1 {
		task.NumNodes = spec.Resources.NodeCount
	}

	// Environment
	if len(spec.Environment) > 0 {
		task.Envs = make(map[string]string, len(spec.Environment))
		for k, v := range spec.Environment {
			task.Envs[k] = v
		}
	}

	// Script body — translate HPC commands first
	if spec.ScriptBody != "" {
		result := TranslateHPCCommands(spec.ScriptBody, spec.Resources.NodeCount)
		task.Run = result.Script
		if result.Changed {
			for _, msg := range result.Warnings {
				warnings = append(warnings, Warning{Field: "run", Message: msg})
			}
		} else {
			task.Run = spec.ScriptBody
		}
	}

	// Multi-node coordination warning — only when HPC commands were NOT translated
	if spec.Resources.NodeCount > 1 {
		result := TranslateHPCCommands(spec.ScriptBody, spec.Resources.NodeCount)
		if !result.Changed {
			warnings = append(warnings, Warning{
				Field:   "num_nodes",
				Message: fmt.Sprintf("multi-node job with %d nodes may require distributed coordination", spec.Resources.NodeCount),
			})
		}
	}

	// Constraints warning
	if spec.Constraints != "" {
		warnings = append(warnings, Warning{
			Field:   "constraints",
			Message: fmt.Sprintf("node constraints %q cannot be directly mapped to SkyPilot; specify instance type or accelerator type manually", spec.Constraints),
		})
	}

	// Array job warning
	if spec.ArrayIndex != "" {
		warnings = append(warnings, Warning{
			Field:   "array",
			Message: fmt.Sprintf("array job index %q not supported in SkyPilot; convert to a loop in the run script", spec.ArrayIndex),
		})
	}

	// Kubernetes absolute path warning
	if strings.EqualFold(opts.Infra, "kubernetes") || strings.HasPrefix(strings.ToLower(opts.Infra), "kubernetes") {
		if containsAbsolutePaths(spec.ScriptBody) {
			warnings = append(warnings, Warning{
				Field:   "infra",
				Message: "script contains absolute paths which may not exist in Kubernetes pods; use relative paths or volume mounts",
			})
		}
	}

	// Build provenance map from directives
	provenance := buildProvenance(spec)
	if len(provenance) > 0 {
		task.Provenance = provenance
	}

	return task, warnings
}

// mapResources converts ir.Resources to SkyPilot resource specifications.
func mapResources(res ir.Resources) SkyResources {
	sky := SkyResources{}

	if res.CpuCount > 0 {
		sky.Cpus = fmt.Sprintf("%d+", res.CpuCount)
	}

	if res.Memory != "" {
		sky.Memory = normalizeMemory(res.Memory)
	}

	if res.GpuCount > 0 {
		if res.GpuType != "" {
			sky.Accelerators = fmt.Sprintf("%s:%d", strings.ToUpper(res.GpuType), res.GpuCount)
		} else {
			sky.Accelerators = fmt.Sprintf("GPU:%d", res.GpuCount)
		}
	}

	return sky
}

// buildProvenance constructs the provenance map from explicit directives.
// Only directives marked as Explicit are included.
func buildProvenance(spec *ir.JobSpec) map[string]string {
	prov := make(map[string]string)

	// Source scheduler
	if spec.SourceScheduler != "" {
		prov["scheduler"] = spec.SourceScheduler
	}

	for _, d := range spec.Directives {
		if !d.Explicit {
			continue
		}
		switch d.Key {
		case "job-name", "J", "name":
			prov["name"] = d.Raw
		case "nodes", "N":
			prov["num_nodes"] = d.Raw
		case "cpus", "ntasks", "cpus-per-task":
			prov["cpus"] = d.Raw
		case "mem", "memory":
			prov["memory"] = d.Raw
		case "gres":
			prov["accelerators"] = d.Raw
		case "time":
			prov["walltime"] = d.Raw
		}
	}

	if len(prov) == 0 {
		return nil
	}
	return prov
}

// containsAbsolutePaths checks whether a shell script body contains absolute paths.
func containsAbsolutePaths(script string) bool {
	absPathRe := regexp.MustCompile(`(?m)\s/[a-zA-Z0-9_]`)
	return absPathRe.MatchString(script)
}

// SanitizeClusterName converts an arbitrary string into a SkyPilot-safe cluster
// name: lowercase, hyphens only, no leading/trailing hyphens, max 40 chars.
func SanitizeClusterName(name string) string {
	if name == "" {
		return "hpcparser-job"
	}

	// Lowercase
	name = strings.ToLower(name)

	// Replace all non-alphanumeric characters with hyphens
	var b strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	name = b.String()

	// Collapse consecutive hyphens
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}

	// Trim leading/trailing hyphens
	name = strings.Trim(name, "-")

	if name == "" {
		return "hpcparser-job"
	}

	// Truncate to 40 characters
	if len(name) > 40 {
		name = name[:40]
		name = strings.TrimRight(name, "-")
	}

	return name
}
