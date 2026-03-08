package skypilot

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// ConvertOptions holds options for the Convert function.
type ConvertOptions struct {
	Infra   string  // target cloud/region (e.g., "aws/us-west-2", "kubernetes")
	Spot    bool    // use spot/preemptible instances
	MaxCost float64 // max hourly cost (0 = no limit)
}

// hpcCommandPatterns matches common HPC-specific commands that won't work in cloud.
var hpcCommandPatterns = regexp.MustCompile(`\b(srun|mpirun|mpiexec|ibrun|module\s+load|module\s+purge|module\s+swap)\b`)

// absolutePathPattern matches absolute filesystem paths in script bodies.
var absolutePathPattern = regexp.MustCompile(`/\w+/\w+`)

// Convert transforms a parsed JobSpec into a SkyTask with correct resource mapping.
// It builds a provenance map linking each SkyTask field to its source directive raw text,
// and emits warnings for HPC constructs that cannot be directly mapped to Sky Pilot.
// The opts parameter specifies conversion options including target cloud/region and spot settings.
func Convert(spec *ir.JobSpec, sourceFile string, opts ConvertOptions) (*SkyTask, []Warning) {
	task := &SkyTask{
		Provenance: make(map[string]string),
	}
	var warnings []Warning

	// Set infra target
	task.Infra = opts.Infra

	// Record scheduler provenance
	if spec.SourceScheduler != "" {
		task.Provenance["scheduler"] = spec.SourceScheduler
	} else if spec.DetectedScheduler != "" {
		task.Provenance["scheduler"] = spec.DetectedScheduler
	}

	// Build provenance from directives
	provMap := buildProvenanceMap(spec.Directives)

	// Map job name
	if spec.JobName != "" {
		task.Name = SanitizeClusterName(spec.JobName)
		if raw, ok := provMap["job-name"]; ok {
			task.Provenance["name"] = raw
		}
	}

	// Map resources via MapResources
	result := MapResources(spec)
	task.Resources = result.Resources
	task.Autostop = result.Autostop
	task.NumNodes = result.NumNodes
	warnings = append(warnings, result.Warnings...)

	// Apply spot instance settings
	if opts.Spot {
		task.Resources.UseSpot = true
		task.Resources.JobRecovery = "FAILOVER"
	}

	// Apply max cost
	if opts.MaxCost > 0 {
		task.MaxCost = opts.MaxCost
	}

	// Set resource provenance from directives
	if raw, ok := provMap["nodes"]; ok {
		task.Provenance["num_nodes"] = raw
	}
	if raw, ok := provMap["cpus"]; ok {
		task.Provenance["cpus"] = raw
	} else if raw, ok := provMap["ntasks"]; ok {
		task.Provenance["cpus"] = raw
	}
	if raw, ok := provMap["mem"]; ok {
		task.Provenance["memory"] = raw
	} else if raw, ok := provMap["memory"]; ok {
		task.Provenance["memory"] = raw
	}
	if raw, ok := provMap["gres"]; ok {
		task.Provenance["accelerators"] = raw
	} else if raw, ok := provMap["gpus"]; ok {
		task.Provenance["accelerators"] = raw
	} else if raw, ok := provMap["gpu"]; ok {
		task.Provenance["accelerators"] = raw
	}
	if raw, ok := provMap["time"]; ok {
		task.Provenance["walltime"] = raw
	} else if raw, ok := provMap["walltime"]; ok {
		task.Provenance["walltime"] = raw
	}

	// Map environment variables
	if len(spec.Environment) > 0 {
		task.Envs = make(map[string]string, len(spec.Environment))
		for k, v := range spec.Environment {
			task.Envs[k] = v
		}
	}

	// Map script body and translate HPC commands
	hpcTranslated := false
	if spec.ScriptBody != "" {
		task.Run = spec.ScriptBody

		// Translate HPC commands (srun, mpirun, mpiexec, ibrun, module load/purge/swap/unload)
		// if multi-node or script contains distributed launch commands.
		if spec.Resources.NodeCount > 1 || hpcCommandPatterns.MatchString(spec.ScriptBody) {
			result := TranslateHPCCommands(spec.ScriptBody, spec.Resources.NodeCount)
			if result.Changed {
				task.Run = result.Script
				hpcTranslated = true
				for _, w := range result.Warnings {
					warnings = append(warnings, Warning{Field: "run", Message: w})
				}
			}
		}
	}

	// Warn about multi-node jobs needing distributed coordination only if
	// TranslateHPCCommands did NOT change the script (no HPC commands to translate
	// but still multi-node).
	if task.NumNodes > 1 && !hpcTranslated {
		warnings = append(warnings, Warning{
			Field:   "num_nodes",
			Message: fmt.Sprintf("multi-node job (%d nodes) requires distributed coordination; ensure your script handles inter-node communication", task.NumNodes),
		})
	}

	// Warn about array jobs (not directly mappable)
	if spec.ArrayIndex != "" {
		warnings = append(warnings, Warning{
			Field:   "array",
			Message: fmt.Sprintf("array job index %q is not directly mappable to Sky Pilot; consider using Sky Pilot's spot job queue or launching multiple tasks", spec.ArrayIndex),
		})
	}

	// Warn about absolute paths in script body when targeting Kubernetes
	if opts.Infra != "" && (strings.Contains(strings.ToLower(opts.Infra), "kubernetes") || strings.Contains(strings.ToLower(opts.Infra), "k8s")) {
		if spec.ScriptBody != "" {
			if paths := absolutePathPattern.FindAllString(spec.ScriptBody, -1); len(paths) > 0 {
				unique := uniqueStrings(paths)
				warnings = append(warnings, Warning{
					Field:   "infra",
					Message: fmt.Sprintf("script contains absolute paths that may not exist on Kubernetes pods: %s", strings.Join(unique, ", ")),
				})
			}
		}
	}

	return task, warnings
}

// SanitizeClusterName converts an HPC job name into a valid Sky Pilot cluster name.
// Sky Pilot cluster names must be lowercase alphanumeric with hyphens.
func SanitizeClusterName(jobName string) string {
	if jobName == "" {
		return "hpcparser-job"
	}

	// Lowercase
	name := strings.ToLower(jobName)

	// Replace non-alphanumeric characters with hyphens
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	name = b.String()

	// Collapse multiple hyphens
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}

	// Trim leading/trailing hyphens
	name = strings.Trim(name, "-")

	// Truncate to 40 chars
	if len(name) > 40 {
		name = name[:40]
		name = strings.TrimRight(name, "-")
	}

	// Fallback if empty after sanitization
	if name == "" {
		return "hpcparser-job"
	}

	return name
}

// buildProvenanceMap creates a lookup from directive key to raw text.
// For duplicate keys, the last occurrence wins.
func buildProvenanceMap(directives []ir.Directive) map[string]string {
	m := make(map[string]string, len(directives))
	for _, d := range directives {
		if d.Raw != "" && d.Explicit {
			m[d.Key] = d.Raw
		}
	}
	return m
}

// uniqueStrings returns deduplicated strings preserving first occurrence order.
func uniqueStrings(ss []string) []string {
	seen := make(map[string]bool, len(ss))
	var result []string
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	return result
}
