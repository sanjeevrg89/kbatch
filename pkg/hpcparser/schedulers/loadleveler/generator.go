package loadleveler

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// LoadLevelerGenerator produces IBM LoadLeveler job command files (# @ directives)
// from a scheduler-agnostic JobSpec. It implements the generator.Generator interface.
type LoadLevelerGenerator struct{}

// NewGenerator creates a new LoadLeveler job command file generator.
func NewGenerator() *LoadLevelerGenerator {
	return &LoadLevelerGenerator{}
}

// Name returns the target scheduler name.
func (g *LoadLevelerGenerator) Name() string {
	return "loadleveler"
}

// Generate converts a JobSpec into a valid LoadLeveler job command file string
// with # @ directives. The "# @ queue" directive MUST be the last directive
// as it terminates the directive block.
func (g *LoadLevelerGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
	result, err := g.GenerateDetailed(spec, opts...)
	if err != nil {
		return "", err
	}
	return result.Script, nil
}

// GenerateDetailed converts a JobSpec into a GenerateResult with the generated
// LoadLeveler job command file and structured diagnostics for every lossy translation.
// LoadLeveler loses: any array spec (no array job support), OR/NOT dependencies,
// and singleton dependency syntax.
func (g *LoadLevelerGenerator) GenerateDetailed(spec *ir.JobSpec, opts ...generator.GenerateOption) (*generator.GenerateResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("loadleveler generator: nil JobSpec")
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
		b.WriteString(generator.FormatProvenance(source, "loadleveler", cfg.SourceFile))
	}

	// Directives in canonical order
	if spec.JobName != "" {
		writeDirective(&b, "job_name", spec.JobName)
	}
	if spec.Queue != "" {
		writeDirective(&b, "class", spec.Queue)
	}
	if spec.Account != "" {
		writeDirective(&b, "account_no", spec.Account)
	}
	if spec.Resources.NodeCount > 0 {
		writeDirective(&b, "node", fmt.Sprintf("%d", spec.Resources.NodeCount))
	}
	if spec.Resources.CpuCount > 0 {
		writeDirective(&b, "total_tasks", fmt.Sprintf("%d", spec.Resources.CpuCount))
	}
	if spec.Resources.Walltime > 0 {
		writeDirective(&b, "wall_clock_limit", generator.FormatTime(spec.Resources.Walltime, "loadleveler"))
	}
	if spec.Resources.Memory != "" {
		writeDirective(&b, "resources", fmt.Sprintf("ConsumableMemory(%s)", generator.FormatMemory(spec.Resources.Memory, "loadleveler")))
	}
	if spec.OutputFile != "" {
		writeDirective(&b, "output", spec.OutputFile)
	}
	if spec.ErrorFile != "" {
		writeDirective(&b, "error", spec.ErrorFile)
	}
	if spec.MailUser != "" {
		writeDirective(&b, "notify_user", spec.MailUser)
	}
	if spec.MailType != "" {
		writeDirective(&b, "notification", translateNotification(spec.MailType))
	}
	if spec.DependencyExpr != nil {
		diags = append(diags, collectLLDepDiags(spec.DependencyExpr)...)
		writeDirective(&b, "dependency", serializeLLDep(spec.DependencyExpr))
	} else if len(spec.Dependencies) > 0 {
		writeDirective(&b, "dependency", strings.Join(spec.Dependencies, ","))
	}

	// ArraySpec warning (LoadLeveler does not support array jobs)
	if spec.ArraySpec != nil {
		b.WriteString("# WARNING: LoadLeveler does not support array jobs. Consider using multi-step jobs or job_type = parallel.\n")
		b.WriteString(fmt.Sprintf("# Original array spec: %s (%d tasks)\n", spec.ArraySpec.String(), spec.ArraySpec.Count()))
		diags = append(diags, ir.ParseDiagnostic{
			Severity:   ir.SeverityWarning,
			Field:      "ArraySpec",
			RawValue:   spec.ArraySpec.String(),
			Message:    fmt.Sprintf("LoadLeveler does not support array jobs; array spec %q (%d tasks) cannot be represented", spec.ArraySpec.String(), spec.ArraySpec.Count()),
			Suggestion: "Use LoadLeveler multi-step jobs (step_name / job_type = serial) or submit N individual jobs",
		})
	}

	// Queue MUST be the last directive (terminates the directive block)
	b.WriteString("# @ queue\n")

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
			if source != "" && source != "loadleveler" {
				body = generator.SubstituteEnvVars(body, source, "loadleveler")
			}
		}
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}

	if cfg.Strict && len(diags) > 0 {
		return nil, fmt.Errorf("loadleveler generator: strict mode: %d lossy translation(s): %s", len(diags), diags[0].Message)
	}

	return &generator.GenerateResult{Script: b.String(), Diagnostics: diags}, nil
}

// translateNotification converts standard mail types to LoadLeveler notification values.
// ALL->always, END->complete, FAIL->error, NONE->never (lowercase)
func translateNotification(mailType string) string {
	upper := strings.ToUpper(mailType)
	switch upper {
	case "ALL":
		return "always"
	case "END":
		return "complete"
	case "FAIL":
		return "error"
	case "NONE":
		return "never"
	case "BEGIN":
		return "start"
	default:
		return strings.ToLower(mailType)
	}
}

// writeDirective writes a single # @ key = value directive line.
func writeDirective(b *strings.Builder, key, value string) {
	b.WriteString(fmt.Sprintf("# @ %s = %s\n", key, value))
}

// collectLLDepDiags walks the dependency expression tree and emits warning
// diagnostics for OR and NOT nodes (LoadLeveler has no boolean dependency syntax).
func collectLLDepDiags(expr *ir.DependencyExpr) []ir.ParseDiagnostic {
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
			Message:    "LoadLeveler does not support OR dependency expressions; falling back to raw string",
			Suggestion: "Use separate LoadLeveler jobs with explicit dependency chains instead of OR logic",
		})
	case ir.DependencyNot:
		diags = append(diags, ir.ParseDiagnostic{
			Severity:   ir.SeverityWarning,
			Field:      "DependencyExpr",
			RawValue:   expr.String(),
			Message:    "LoadLeveler does not support NOT dependency expressions; falling back to raw string",
			Suggestion: "Use separate LoadLeveler jobs with explicit dependency chains instead of NOT logic",
		})
	}
	for _, child := range expr.Children {
		diags = append(diags, collectLLDepDiags(child)...)
	}
	return diags
}

// serializeLLDep converts a DependencyExpr to a LoadLeveler dependency string.
// Leaf: "jobid:0" for DepAfterOK, "jobid:N" for DepAfterFail (N=ExitCode), "jobid" for DepAfterAny.
// AND nodes: comma-join children.
// OR/NOT: fall back to Raw field or string representation (LL has no boolean deps).
func serializeLLDep(expr *ir.DependencyExpr) string {
	if expr == nil {
		return ""
	}
	if expr.Op == "" {
		// Leaf node
		target := ""
		if len(expr.Targets) > 0 {
			target = expr.Targets[0]
		}
		switch expr.Type {
		case ir.DepAfterOK:
			return target + ":0"
		case ir.DepAfterFail:
			if expr.ExitCode > 0 {
				return target + ":" + strconv.Itoa(expr.ExitCode)
			}
			return target + ":1"
		default:
			// DepAfterAny and others: no exit code suffix
			return target
		}
	}
	if expr.Op == ir.DependencyAnd {
		parts := make([]string, 0, len(expr.Children))
		for _, child := range expr.Children {
			parts = append(parts, serializeLLDep(child))
		}
		return strings.Join(parts, ",")
	}
	// OR/NOT: fall back to raw string (LoadLeveler has no boolean deps)
	if expr.Raw != "" {
		return expr.Raw
	}
	return expr.String()
}
