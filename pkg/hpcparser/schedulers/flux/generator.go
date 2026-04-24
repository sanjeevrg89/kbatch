package flux

import (
	"fmt"
	"sort"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// FluxGenerator produces Flux Framework job scripts (#flux: directives)
// from a scheduler-agnostic JobSpec. It implements the generator.Generator interface.
type FluxGenerator struct{}

// NewGenerator creates a new Flux script generator.
func NewGenerator() *FluxGenerator {
	return &FluxGenerator{}
}

// Name returns the target scheduler name.
func (g *FluxGenerator) Name() string {
	return "flux"
}

// Generate converts a JobSpec into a valid Flux job script string.
func (g *FluxGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
	result, err := g.GenerateDetailed(spec, opts...)
	if err != nil {
		return "", err
	}
	return result.Script, nil
}

// GenerateDetailed converts a JobSpec into a GenerateResult with the generated
// Flux script and structured diagnostics for lossy translations.
func (g *FluxGenerator) GenerateDetailed(spec *ir.JobSpec, opts ...generator.GenerateOption) (*generator.GenerateResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("flux generator: nil JobSpec")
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
		b.WriteString(generator.FormatProvenance(source, "flux", cfg.SourceFile))
	}

	// Directives in canonical order
	if spec.JobName != "" {
		writeDirective(&b, "--job-name", spec.JobName)
	}
	if spec.Queue != "" {
		writeDirective(&b, "--queue", spec.Queue)
	}
	if spec.Account != "" {
		writeDirective(&b, "--bank", spec.Account)
	}
	if spec.Resources.NodeCount > 0 {
		writeDirective(&b, "--nodes", fmt.Sprintf("%d", spec.Resources.NodeCount))
	}
	if spec.Resources.CpuCount > 0 {
		writeDirective(&b, "--ntasks", fmt.Sprintf("%d", spec.Resources.CpuCount))
	}
	if spec.Resources.GpuCount > 0 {
		writeDirective(&b, "--gpus-per-task", fmt.Sprintf("%d", spec.Resources.GpuCount))
	}
	if spec.Resources.Walltime > 0 {
		writeDirective(&b, "--time", generator.FormatTime(spec.Resources.Walltime, "flux"))
	}
	if spec.Resources.Memory != "" {
		writeDirective(&b, "--mem", spec.Resources.Memory)
	}
	if spec.OutputFile != "" {
		writeDirective(&b, "--output", spec.OutputFile)
	}
	if spec.ErrorFile != "" {
		writeDirective(&b, "--error", spec.ErrorFile)
	}
	if spec.WorkingDirectory != "" {
		writeDirective(&b, "--cwd", spec.WorkingDirectory)
	}
	if len(spec.Dependencies) > 0 {
		writeDirective(&b, "--dependency", strings.Join(spec.Dependencies, ","))
	}

	// ArraySpec warning (Flux uses --cc for job arrays)
	if spec.ArraySpec != nil {
		b.WriteString("# WARNING: Flux uses --cc flag for job copies, not traditional array jobs.\n")
		b.WriteString(fmt.Sprintf("# Original array spec: %s (%d tasks)\n", spec.ArraySpec.String(), spec.ArraySpec.Count()))
		diags = append(diags, ir.ParseDiagnostic{
			Severity:   ir.SeverityWarning,
			Field:      "ArraySpec",
			RawValue:   spec.ArraySpec.String(),
			Message:    fmt.Sprintf("Flux does not support traditional array jobs; array spec %q (%d tasks) cannot be directly represented", spec.ArraySpec.String(), spec.ArraySpec.Count()),
			Suggestion: "Use Flux --cc flag for job copies or submit multiple jobs via flux submit loop",
		})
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
			if source != "" && source != "flux" {
				body = generator.SubstituteEnvVars(body, source, "flux")
			}
		}
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}

	if cfg.Strict && len(diags) > 0 {
		return nil, fmt.Errorf("flux generator: strict mode: %d lossy translation(s): %s", len(diags), diags[0].Message)
	}

	return &generator.GenerateResult{Script: b.String(), Diagnostics: diags}, nil
}

// writeDirective writes a single #flux: --flag=value directive line.
func writeDirective(b *strings.Builder, flag, value string) {
	b.WriteString(fmt.Sprintf("#flux: %s=%s\n", flag, value))
}
