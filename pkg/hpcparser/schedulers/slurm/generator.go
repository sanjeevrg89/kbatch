package slurm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/generator"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
)

// SlurmGenerator produces Slurm job scripts (#SBATCH directives) from
// a scheduler-agnostic JobSpec. It implements the generator.Generator interface.
type SlurmGenerator struct{}

// NewGenerator creates a new Slurm script generator.
func NewGenerator() *SlurmGenerator {
	return &SlurmGenerator{}
}

// Name returns the target scheduler name.
func (g *SlurmGenerator) Name() string {
	return "slurm"
}

// Generate converts a JobSpec into a valid Slurm job script string with
// #SBATCH directives, environment exports, and script body.
func (g *SlurmGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
	result, err := g.GenerateDetailed(spec, opts...)
	if err != nil {
		return "", err
	}
	return result.Script, nil
}

// GenerateDetailed converts a JobSpec into a GenerateResult with the generated
// Slurm script and structured diagnostics for every lossy translation.
// Slurm is the most expressive scheduler; OR and NOT dependency nodes are the
// primary sources of loss.
func (g *SlurmGenerator) GenerateDetailed(spec *ir.JobSpec, opts ...generator.GenerateOption) (*generator.GenerateResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("slurm generator: nil JobSpec")
	}

	cfg := generator.ApplyOptions(opts...)
	var b strings.Builder
	var diags []ir.ParseDiagnostic

	// Shebang
	b.WriteString("#!/bin/bash\n")

	// Provenance header
	if cfg.IncludeProvenance {
		source := cfg.SourceScheduler
		if source == "" {
			source = spec.SourceScheduler
		}
		if source == "" {
			source = "unknown"
		}
		b.WriteString(generator.FormatProvenance(source, "slurm", cfg.SourceFile))
	}

	// Directives in canonical order
	if spec.JobName != "" {
		writeDirective(&b, "job-name", spec.JobName)
	}
	if spec.Queue != "" {
		writeDirective(&b, "partition", spec.Queue)
	}
	if spec.Account != "" {
		writeDirective(&b, "account", spec.Account)
	}
	if spec.QoS != "" {
		writeDirective(&b, "qos", spec.QoS)
	}
	if spec.Resources.NodeCount > 0 {
		writeDirective(&b, "nodes", fmt.Sprintf("%d", spec.Resources.NodeCount))
	}
	if spec.Resources.TasksPerNode > 0 {
		writeDirective(&b, "ntasks-per-node", fmt.Sprintf("%d", spec.Resources.TasksPerNode))
	}
	if spec.Resources.CpuCount > 0 {
		writeDirective(&b, "cpus-per-task", fmt.Sprintf("%d", spec.Resources.CpuCount))
	}
	if spec.Resources.Memory != "" {
		writeDirective(&b, "mem", generator.FormatMemory(spec.Resources.Memory, "slurm"))
	}
	if spec.Resources.GpuCount > 0 {
		writeGPUDirective(&b, spec.Resources.GpuType, spec.Resources.GpuCount)
	}
	if spec.Resources.Walltime > 0 {
		writeDirective(&b, "time", generator.FormatTime(spec.Resources.Walltime, "slurm"))
	}
	sourceForTokens := cfg.SourceScheduler
	if sourceForTokens == "" {
		sourceForTokens = spec.SourceScheduler
	}
	if spec.OutputFile != "" {
		outFile := spec.OutputFile
		if sourceForTokens == "pbs" {
			outFile = strings.ReplaceAll(outFile, "${PBS_JOBID}", "%j")
		}
		writeDirective(&b, "output", outFile)
	}
	if spec.ErrorFile != "" {
		errFile := spec.ErrorFile
		if sourceForTokens == "pbs" {
			errFile = strings.ReplaceAll(errFile, "${PBS_JOBID}", "%j")
		}
		writeDirective(&b, "error", errFile)
	}
	if spec.WorkingDirectory != "" {
		writeDirective(&b, "chdir", spec.WorkingDirectory)
	}
	if spec.MailUser != "" {
		writeDirective(&b, "mail-user", spec.MailUser)
	}
	if spec.MailType != "" {
		writeDirective(&b, "mail-type", spec.MailType)
	}
	if spec.DependencyExpr != nil {
		diags = append(diags, collectSlurmDepDiags(spec.DependencyExpr)...)
		writeDirective(&b, "dependency", serializeSlurmDep(spec.DependencyExpr))
	} else if len(spec.Dependencies) > 0 {
		writeDirective(&b, "dependency", strings.Join(spec.Dependencies, ","))
	}
	if spec.ArraySpec != nil {
		writeDirective(&b, "array", spec.ArraySpec.String())
	} else if spec.ArrayIndex != "" {
		writeDirective(&b, "array", spec.ArrayIndex)
	}
	if spec.Constraints != "" {
		writeDirective(&b, "constraint", spec.Constraints)
	}

	// Environment exports
	if len(spec.Environment) > 0 {
		b.WriteString("\n")
		keys := make([]string, 0, len(spec.Environment))
		for k := range spec.Environment {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString(fmt.Sprintf("export %s=%q\n", k, spec.Environment[k]))
		}
	}

	// Script body
	if spec.ScriptBody != "" {
		b.WriteString("\n")
		body := spec.ScriptBody
		if cfg.TranslateEnvVars {
			source := cfg.SourceScheduler
			if source == "" {
				source = spec.SourceScheduler
			}
			if source != "" && source != "slurm" {
				body = generator.SubstituteEnvVars(body, source, "slurm")
			}
		}
		b.WriteString(body)
		// Ensure script ends with newline
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}

	if cfg.Strict && len(diags) > 0 {
		return nil, fmt.Errorf("slurm generator: strict mode: %d lossy translation(s): %s", len(diags), diags[0].Message)
	}

	return &generator.GenerateResult{Script: b.String(), Diagnostics: diags}, nil
}

// collectSlurmDepDiags walks the dependency expression tree and emits
// a warning diagnostic for each OR or NOT node (Slurm has no native support).
func collectSlurmDepDiags(expr *ir.DependencyExpr) []ir.ParseDiagnostic {
	if expr == nil {
		return nil
	}
	var diags []ir.ParseDiagnostic
	switch expr.Op {
	case ir.DependencyOr:
		diags = append(diags, ir.ParseDiagnostic{
			Severity:   ir.SeverityWarning,
			Field:      "DependencyExpr",
			RawValue:   expr.String(),
			Message:    "Slurm does not support OR dependency expressions; falling back to raw string",
			Suggestion: "Use separate Slurm jobs with afterok/afterany dependencies instead of OR logic",
		})
	case ir.DependencyNot:
		diags = append(diags, ir.ParseDiagnostic{
			Severity:   ir.SeverityWarning,
			Field:      "DependencyExpr",
			RawValue:   expr.String(),
			Message:    "Slurm does not support NOT dependency expressions; falling back to raw string",
			Suggestion: "Use separate Slurm jobs with explicit dependency types instead of NOT logic",
		})
	}
	for _, child := range expr.Children {
		diags = append(diags, collectSlurmDepDiags(child)...)
	}
	return diags
}

// serializeSlurmDep serializes a DependencyExpr to a Slurm --dependency= value string.
// Leaf nodes produce "type:target1:target2" (singleton produces just "singleton").
// AND nodes produce comma-separated children. OR/NOT nodes fall back to Raw if available.
func serializeSlurmDep(expr *ir.DependencyExpr) string {
	if expr == nil {
		return ""
	}
	// Leaf node
	if expr.Op == "" {
		native := ir.SlurmDependencyType(expr.Type)
		if native == "" {
			native = string(expr.Type)
		}
		if len(expr.Targets) == 0 {
			return native
		}
		return native + ":" + strings.Join(expr.Targets, ":")
	}
	// AND node: comma-join children
	if expr.Op == ir.DependencyAnd {
		parts := make([]string, 0, len(expr.Children))
		for _, child := range expr.Children {
			parts = append(parts, serializeSlurmDep(child))
		}
		return strings.Join(parts, ",")
	}
	// OR/NOT: Slurm doesn't support these natively; fall back to Raw
	if expr.Raw != "" {
		return expr.Raw
	}
	return expr.String()
}

// writeDirective writes a single #SBATCH directive line using long-form flags.
func writeDirective(b *strings.Builder, flag, value string) {
	b.WriteString(fmt.Sprintf("#SBATCH --%s=%s\n", flag, value))
}

// writeGPUDirective writes the GPU --gres directive in the correct format.
func writeGPUDirective(b *strings.Builder, gpuType string, gpuCount int) {
	if gpuType != "" {
		b.WriteString(fmt.Sprintf("#SBATCH --gres=gpu:%s:%d\n", gpuType, gpuCount))
	} else {
		b.WriteString(fmt.Sprintf("#SBATCH --gres=gpu:%d\n", gpuCount))
	}
}
