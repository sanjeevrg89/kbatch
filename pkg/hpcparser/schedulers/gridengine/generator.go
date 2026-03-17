package gridengine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// GridEngineGenerator produces Grid Engine job scripts (#$ directives) from
// a scheduler-agnostic JobSpec. It implements the generator.Generator interface.
type GridEngineGenerator struct{}

// NewGenerator creates a new Grid Engine script generator.
func NewGenerator() *GridEngineGenerator {
	return &GridEngineGenerator{}
}

// Name returns the target scheduler name.
func (g *GridEngineGenerator) Name() string {
	return "gridengine"
}

// Generate converts a JobSpec into a valid Grid Engine job script string with
// #$ directives, environment exports, and script body.
func (g *GridEngineGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
	result, err := g.GenerateDetailed(spec, opts...)
	if err != nil {
		return "", err
	}
	return result.Script, nil
}

// GenerateDetailed converts a JobSpec into a GenerateResult with the generated
// SGE script and structured diagnostics for every lossy translation.
// SGE loses: non-afterok dependency types (approximated as hold_jid).
func (g *GridEngineGenerator) GenerateDetailed(spec *ir.JobSpec, opts ...generator.GenerateOption) (*generator.GenerateResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("gridengine generator: nil JobSpec")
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
		b.WriteString(generator.FormatProvenance(source, "gridengine", cfg.SourceFile))
	}

	// Current working directory (early, as it affects relative paths)
	if spec.WorkingDirectory != "" {
		writeDirective(&b, "-wd", spec.WorkingDirectory)
	} else {
		// Grid Engine convention: run in current directory
		b.WriteString("#$ -cwd\n")
	}

	// Directives in canonical order
	if spec.JobName != "" {
		writeDirective(&b, "-N", spec.JobName)
	}
	if spec.Queue != "" {
		writeDirective(&b, "-q", spec.Queue)
	}
	if spec.Account != "" {
		writeDirective(&b, "-A", spec.Account)
	}
	if spec.Resources.CpuCount > 0 {
		writeDirective(&b, "-pe smp", fmt.Sprintf("%d", spec.Resources.CpuCount))
	}
	if spec.Resources.Walltime > 0 {
		b.WriteString(fmt.Sprintf("#$ -l h_rt=%s\n", generator.FormatTime(spec.Resources.Walltime, "gridengine")))
	}
	if spec.Resources.Memory != "" {
		b.WriteString(fmt.Sprintf("#$ -l h_vmem=%s\n", generator.FormatMemory(spec.Resources.Memory, "gridengine")))
	}
	if spec.Resources.GpuCount > 0 {
		b.WriteString(fmt.Sprintf("#$ -l gpu=%d\n", spec.Resources.GpuCount))
	}
	if spec.OutputFile != "" {
		writeDirective(&b, "-o", spec.OutputFile)
	}
	if spec.ErrorFile != "" {
		writeDirective(&b, "-e", spec.ErrorFile)
	}
	if spec.MailUser != "" {
		writeDirective(&b, "-M", spec.MailUser)
	}
	if spec.MailType != "" {
		writeDirective(&b, "-m", translateMailType(spec.MailType))
	}
	if spec.DependencyExpr != nil {
		// SGE only supports hold_jid (afterok semantics) -- collect all targets
		targets := collectDependencyTargets(spec.DependencyExpr)
		if len(targets) > 0 {
			writeDirective(&b, "-hold_jid", strings.Join(targets, ","))
		}
		if hasNonAfterOKTypes(spec.DependencyExpr) {
			b.WriteString("# WARNING: SGE only supports hold (afterok) dependencies; other types approximated\n")
			diags = append(diags, collectSGEDepDiags(spec.DependencyExpr)...)
		}
	} else if len(spec.Dependencies) > 0 {
		writeDirective(&b, "-hold_jid", strings.Join(spec.Dependencies, ","))
	}
	if spec.ArraySpec != nil {
		rangeOnly := *spec.ArraySpec
		rangeOnly.Throttle = 0
		writeDirective(&b, "-t", rangeOnly.String())
		if spec.ArraySpec.Throttle > 0 {
			writeDirective(&b, "-tc", strconv.Itoa(spec.ArraySpec.Throttle))
		}
	} else if spec.ArrayIndex != "" {
		writeDirective(&b, "-t", spec.ArrayIndex)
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
			if source != "" && source != "gridengine" {
				body = generator.SubstituteEnvVars(body, source, "gridengine")
			}
		}
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}

	if cfg.Strict && len(diags) > 0 {
		return nil, fmt.Errorf("gridengine generator: strict mode: %d lossy translation(s): %s", len(diags), diags[0].Message)
	}

	return &generator.GenerateResult{Script: b.String(), Diagnostics: diags}, nil
}

// translateMailType converts standard mail types to Grid Engine -m flags.
// BEGIN->b, END->e, FAIL->a, ALL->bea
func translateMailType(mailType string) string {
	upper := strings.ToUpper(mailType)
	switch upper {
	case "ALL":
		return "bea"
	case "NONE":
		return "n"
	default:
		var flags strings.Builder
		parts := strings.Split(upper, ",")
		for _, p := range parts {
			switch strings.TrimSpace(p) {
			case "BEGIN":
				flags.WriteString("b")
			case "END":
				flags.WriteString("e")
			case "FAIL":
				flags.WriteString("a")
			}
		}
		if flags.Len() == 0 {
			return mailType // pass through if unrecognized
		}
		return flags.String()
	}
}

// writeDirective writes a single #$ directive line.
func writeDirective(b *strings.Builder, flag, value string) {
	b.WriteString(fmt.Sprintf("#$ %s %s\n", flag, value))
}

// collectDependencyTargets recursively collects all target strings from a
// DependencyExpr tree. Duplicates are preserved (dedup left to caller).
func collectDependencyTargets(expr *ir.DependencyExpr) []string {
	if expr == nil {
		return nil
	}
	if expr.Op == "" {
		// Leaf node
		return append([]string(nil), expr.Targets...)
	}
	var all []string
	for _, child := range expr.Children {
		all = append(all, collectDependencyTargets(child)...)
	}
	return all
}

// hasNonAfterOKTypes reports whether any leaf in the DependencyExpr tree
// has a type other than DepAfterOK (which SGE cannot natively express).
func hasNonAfterOKTypes(expr *ir.DependencyExpr) bool {
	if expr == nil {
		return false
	}
	if expr.Op == "" {
		return expr.Type != ir.DepAfterOK
	}
	for _, child := range expr.Children {
		if hasNonAfterOKTypes(child) {
			return true
		}
	}
	return false
}

// collectSGEDepDiags walks the dependency expression tree and emits
// a warning diagnostic for each leaf node that is not DepAfterOK.
func collectSGEDepDiags(expr *ir.DependencyExpr) []ir.ParseDiagnostic {
	if expr == nil {
		return nil
	}
	var diags []ir.ParseDiagnostic
	if expr.Op == "" {
		// Leaf node
		if expr.Type != ir.DepAfterOK {
			diags = append(diags, ir.ParseDiagnostic{
				Severity:   ir.SeverityWarning,
				Field:      "DependencyExpr",
				RawValue:   string(expr.Type),
				Message:    fmt.Sprintf("SGE only supports hold_jid (afterok) dependencies; %q approximated as afterok", string(expr.Type)),
				Suggestion: "Use afterok dependencies or manage ordering with SGE job arrays and -hold_jid",
			})
		}
		return diags
	}
	for _, child := range expr.Children {
		diags = append(diags, collectSGEDepDiags(child)...)
	}
	return diags
}
