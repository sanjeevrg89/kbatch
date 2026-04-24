package symphony

import (
	"fmt"
	"sort"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// SymphonyGenerator produces IBM Spectrum Symphony job scripts (#SYM directives)
// from a scheduler-agnostic JobSpec. It implements the generator.Generator interface.
type SymphonyGenerator struct{}

// NewGenerator creates a new Symphony script generator.
func NewGenerator() *SymphonyGenerator {
	return &SymphonyGenerator{}
}

// Name returns the target scheduler name.
func (g *SymphonyGenerator) Name() string {
	return "symphony"
}

// Generate converts a JobSpec into a valid Symphony job script string.
func (g *SymphonyGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
	result, err := g.GenerateDetailed(spec, opts...)
	if err != nil {
		return "", err
	}
	return result.Script, nil
}

// GenerateDetailed converts a JobSpec into a GenerateResult with the generated
// Symphony script and structured diagnostics for lossy translations.
func (g *SymphonyGenerator) GenerateDetailed(spec *ir.JobSpec, opts ...generator.GenerateOption) (*generator.GenerateResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("symphony generator: nil JobSpec")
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
		b.WriteString(generator.FormatProvenance(source, "symphony", cfg.SourceFile))
	}

	// Directives in canonical order
	if spec.JobName != "" {
		writeDirective(&b, "app_name", spec.JobName)
	}
	if spec.Queue != "" {
		writeDirective(&b, "consumer", spec.Queue)
	}
	if spec.Account != "" {
		writeDirective(&b, "service_name", spec.Account)
	}
	if spec.Resources.NodeCount > 0 {
		writeDirective(&b, "hosts", fmt.Sprintf("%d", spec.Resources.NodeCount))
	}
	if spec.Resources.CpuCount > 0 {
		writeDirective(&b, "slots", fmt.Sprintf("%d", spec.Resources.CpuCount))
	}
	if spec.Resources.GpuCount > 0 {
		writeDirective(&b, "gpu", fmt.Sprintf("%d", spec.Resources.GpuCount))
	}
	if spec.Resources.Walltime > 0 {
		writeDirective(&b, "wall_clock_limit", generator.FormatTime(spec.Resources.Walltime, "symphony"))
	}
	if spec.Resources.Memory != "" {
		writeDirective(&b, "mem_limit", spec.Resources.Memory)
	}
	if spec.OutputFile != "" {
		writeDirective(&b, "stdout", spec.OutputFile)
	}
	if spec.ErrorFile != "" {
		writeDirective(&b, "stderr", spec.ErrorFile)
	}
	if spec.WorkingDirectory != "" {
		writeDirective(&b, "workdir", spec.WorkingDirectory)
	}
	if spec.MailUser != "" {
		writeDirective(&b, "notify_user", spec.MailUser)
	}
	if spec.MailType != "" {
		writeDirective(&b, "notification", spec.MailType)
	}
	if len(spec.Dependencies) > 0 {
		writeDirective(&b, "dependency", strings.Join(spec.Dependencies, ","))
	}

	// ArraySpec warning (Symphony uses SOAM API for task parallelism)
	if spec.ArraySpec != nil {
		b.WriteString("# WARNING: Symphony uses SOAM API for task-level parallelism, not array jobs.\n")
		b.WriteString(fmt.Sprintf("# Original array spec: %s (%d tasks)\n", spec.ArraySpec.String(), spec.ArraySpec.Count()))
		diags = append(diags, ir.ParseDiagnostic{
			Severity:   ir.SeverityWarning,
			Field:      "ArraySpec",
			RawValue:   spec.ArraySpec.String(),
			Message:    fmt.Sprintf("Symphony does not support array jobs; array spec %q (%d tasks) cannot be represented", spec.ArraySpec.String(), spec.ArraySpec.Count()),
			Suggestion: "Use Symphony SOAM API with multiple task submissions",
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
			if source != "" && source != "symphony" {
				body = generator.SubstituteEnvVars(body, source, "symphony")
			}
		}
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}

	if cfg.Strict && len(diags) > 0 {
		return nil, fmt.Errorf("symphony generator: strict mode: %d lossy translation(s): %s", len(diags), diags[0].Message)
	}

	return &generator.GenerateResult{Script: b.String(), Diagnostics: diags}, nil
}

// writeDirective writes a single #SYM key = value directive line.
func writeDirective(b *strings.Builder, key, value string) {
	b.WriteString(fmt.Sprintf("#SYM %s = %s\n", key, value))
}
