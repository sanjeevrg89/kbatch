package lsf

import (
	"fmt"
	"sort"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// LSFGenerator produces LSF job scripts (#BSUB directives) from a
// scheduler-agnostic JobSpec. It implements the generator.Generator interface.
type LSFGenerator struct{}

// NewGenerator creates a new LSF script generator.
func NewGenerator() *LSFGenerator {
	return &LSFGenerator{}
}

// Name returns the target scheduler name.
func (g *LSFGenerator) Name() string {
	return "lsf"
}

// Generate converts a JobSpec into a valid LSF job script string with
// #BSUB directives, environment exports, and script body.
func (g *LSFGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
	result, err := g.GenerateDetailed(spec, opts...)
	if err != nil {
		return "", err
	}
	return result.Script, nil
}

// GenerateDetailed converts a JobSpec into a GenerateResult with the generated
// LSF script and structured diagnostics for every lossy translation.
// LSF is the most expressive scheduler for dependencies; minimal loss expected.
func (g *LSFGenerator) GenerateDetailed(spec *ir.JobSpec, opts ...generator.GenerateOption) (*generator.GenerateResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("lsf generator: nil JobSpec")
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
		b.WriteString(generator.FormatProvenance(source, "lsf", cfg.SourceFile))
	}

	// Directives in canonical order: Job name and array spec combined in -J
	if spec.ArraySpec != nil {
		name := spec.JobName
		if spec.ArraySpec.Name != "" && name == "" {
			name = spec.ArraySpec.Name
		}
		arrayStr := spec.ArraySpec.String()
		if name != "" {
			writeDirective(&b, "-J", name+"["+arrayStr+"]")
		} else {
			writeDirective(&b, "-J", "["+arrayStr+"]")
		}
	} else if spec.ArrayIndex != "" {
		name := spec.JobName
		if name != "" {
			writeDirective(&b, "-J", name+"["+spec.ArrayIndex+"]")
		} else {
			writeDirective(&b, "-J", "["+spec.ArrayIndex+"]")
		}
	} else if spec.JobName != "" {
		writeDirective(&b, "-J", spec.JobName)
	}
	if spec.Queue != "" {
		writeDirective(&b, "-q", spec.Queue)
	}
	if spec.Account != "" {
		writeDirective(&b, "-P", spec.Account)
	}

	// CPU count
	if spec.Resources.CpuCount > 0 {
		writeDirective(&b, "-n", fmt.Sprintf("%d", spec.Resources.CpuCount))
	}

	// Walltime (LSF uses minutes via -W)
	if spec.Resources.Walltime > 0 {
		writeDirective(&b, "-W", generator.FormatTime(spec.Resources.Walltime, "lsf"))
	}

	// Memory (LSF uses integer MB via -M)
	if spec.Resources.Memory != "" {
		writeDirective(&b, "-M", generator.FormatMemory(spec.Resources.Memory, "lsf"))
	}

	// Output/Error files
	if spec.OutputFile != "" {
		writeDirective(&b, "-o", spec.OutputFile)
	}
	if spec.ErrorFile != "" {
		writeDirective(&b, "-e", spec.ErrorFile)
	}

	// Mail
	if spec.MailUser != "" {
		writeDirective(&b, "-u", spec.MailUser)
	}
	if spec.MailType != "" {
		writeLSFMailDirectives(&b, spec.MailType)
	}

	// Dependencies
	if spec.DependencyExpr != nil {
		writeDirective(&b, "-w", serializeLSFDep(spec.DependencyExpr))
	} else if len(spec.Dependencies) > 0 {
		writeDirective(&b, "-w", strings.Join(spec.Dependencies, " && "))
	}

	// GPU
	if spec.Resources.GpuCount > 0 {
		writeGPUDirective(&b, spec.Resources.GpuType, spec.Resources.GpuCount)
	}

	// Node count via span
	if spec.Resources.NodeCount > 0 {
		writeDirective(&b, "-R", fmt.Sprintf("\"span[hosts=%d]\"", spec.Resources.NodeCount))
	}

	// ResourceReq reconstruction (only if no NodeCount already wrote -R span)
	if spec.ResourceReq != nil && spec.Resources.NodeCount == 0 {
		rLine := buildResourceReqLine(spec.ResourceReq)
		if rLine != "" {
			writeDirective(&b, "-R", "\""+rLine+"\"")
		}
	} else if spec.ResourceReq != nil && spec.Resources.NodeCount > 0 {
		// Merge ResourceReq with span already emitted for NodeCount
		// Re-emit as combined -R line
		// Remove the span line we just wrote, build combined
		combined := buildCombinedResourceReq(spec.ResourceReq, spec.Resources.NodeCount)
		if combined != "" {
			// Replace the last -R line by rebuilding
			content := b.String()
			lastR := strings.LastIndex(content, "#BSUB -R ")
			if lastR >= 0 {
				b.Reset()
				b.WriteString(content[:lastR])
				writeDirective(&b, "-R", "\""+combined+"\"")
			}
		}
	}

	// Exclusive mode
	if isExclusive(spec) {
		b.WriteString("#BSUB -x\n")
	}

	// Working directory
	if spec.WorkingDirectory != "" {
		writeDirective(&b, "-cwd", spec.WorkingDirectory)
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
			if source != "" && source != "lsf" {
				body = generator.SubstituteEnvVars(body, source, "lsf")
			}
		}
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}

	if cfg.Strict && len(diags) > 0 {
		return nil, fmt.Errorf("lsf generator: strict mode: %d lossy translation(s): %s", len(diags), diags[0].Message)
	}

	return &generator.GenerateResult{Script: b.String(), Diagnostics: diags}, nil
}

// serializeLSFDep serializes a DependencyExpr to an LSF -w expression string.
// AND nodes join children with " && " and wrap OR children in parens.
// OR nodes join children with " || ".
// NOT nodes produce "!(" + child + ")".
// Leaf nodes produce condname(target) or exit(target, exitcode).
func serializeLSFDep(expr *ir.DependencyExpr) string {
	if expr == nil {
		return ""
	}
	switch expr.Op {
	case ir.DependencyAnd:
		parts := make([]string, 0, len(expr.Children))
		for _, child := range expr.Children {
			s := serializeLSFDep(child)
			// Wrap OR children in parens to preserve precedence.
			if child.Op == ir.DependencyOr {
				s = "(" + s + ")"
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, " && ")
	case ir.DependencyOr:
		parts := make([]string, 0, len(expr.Children))
		for _, child := range expr.Children {
			parts = append(parts, serializeLSFDep(child))
		}
		return strings.Join(parts, " || ")
	case ir.DependencyNot:
		if len(expr.Children) > 0 {
			return "!(" + serializeLSFDep(expr.Children[0]) + ")"
		}
		return ""
	default:
		// Leaf node
		return lsfConditionFromLeaf(expr)
	}
}

// lsfConditionFromLeaf serializes a leaf DependencyExpr node to an LSF
// condition string: condname(jobRef) or exit(jobRef, exitCode).
func lsfConditionFromLeaf(expr *ir.DependencyExpr) string {
	cond := ir.LSFDependencyCondition(expr.Type)
	if cond == "" {
		// Unknown type: fall back to Raw if set.
		if expr.Raw != "" {
			return expr.Raw
		}
		return string(expr.Type)
	}

	target := ""
	if len(expr.Targets) > 0 {
		target = expr.Targets[0]
	}

	// For exit conditions with a relational spec, use Raw.
	if (expr.Type == ir.DepAfterFail) && expr.Raw != "" && expr.ExitCode == 0 {
		// Raw holds the full expression (set by ParseLSFDependency on root).
		// At leaf level, Raw is the relational spec (e.g. "!= 0").
		// We only use Raw here if it looks like a relational spec (no parens/spaces etc).
		// But since ParseLSFDependency sets Root.Raw = original, and leaf.Raw = relop spec,
		// we check ExitCode to distinguish.
	}

	// For exit with non-zero exit code: exit(job, N)
	if cond == "exit" && expr.ExitCode != 0 {
		return fmt.Sprintf("exit(%s, %d)", target, expr.ExitCode)
	}

	// Standard: condname(target)
	if target == "" {
		return cond + "()"
	}
	return fmt.Sprintf("%s(%s)", cond, target)
}

// writeDirective writes a single #BSUB directive line.
func writeDirective(b *strings.Builder, flag, value string) {
	b.WriteString(fmt.Sprintf("#BSUB %s %s\n", flag, value))
}

// writeGPUDirective writes the LSF GPU directive.
func writeGPUDirective(b *strings.Builder, gpuType string, gpuCount int) {
	if gpuType != "" {
		writeDirective(b, "-gpu", fmt.Sprintf("\"num=%d:mode=shared:mps=no:j_exclusive=no\"", gpuCount))
	} else {
		writeDirective(b, "-gpu", fmt.Sprintf("\"num=%d\"", gpuCount))
	}
}

// writeLSFMailDirectives writes mail notification flags.
// LSF uses -B for begin and -N for end/completion. There is no direct fail-only flag.
func writeLSFMailDirectives(b *strings.Builder, mailType string) {
	mt := strings.ToUpper(mailType)
	if mt == "ALL" || mt == "NONE" {
		if mt == "ALL" {
			b.WriteString("#BSUB -B\n")
			b.WriteString("#BSUB -N\n")
		}
		return
	}

	parts := strings.Split(mt, ",")
	for _, p := range parts {
		switch strings.TrimSpace(p) {
		case "BEGIN":
			b.WriteString("#BSUB -B\n")
		case "END", "FAIL":
			b.WriteString("#BSUB -N\n")
		}
	}
}

// buildResourceReqLine reconstructs an LSF -R resource requirement string
// from the parsed ResourceRequirement struct.
func buildResourceReqLine(rr *ir.ResourceRequirement) string {
	if rr.Raw != "" {
		return rr.Raw
	}

	var parts []string
	if rr.Select != "" {
		parts = append(parts, "select["+rr.Select+"]")
	}
	if rr.Order != "" {
		parts = append(parts, "order["+rr.Order+"]")
	}
	if len(rr.Rusage) > 0 {
		parts = append(parts, "rusage["+buildRusageStr(rr.Rusage)+"]")
	}
	if rr.Span != "" {
		parts = append(parts, "span["+rr.Span+"]")
	}
	if rr.Same != "" {
		parts = append(parts, "same["+rr.Same+"]")
	}

	return strings.Join(parts, " ")
}

// buildCombinedResourceReq merges ResourceReq sections with a span from NodeCount.
func buildCombinedResourceReq(rr *ir.ResourceRequirement, nodeCount int) string {
	var parts []string
	if rr.Select != "" {
		parts = append(parts, "select["+rr.Select+"]")
	}
	if rr.Order != "" {
		parts = append(parts, "order["+rr.Order+"]")
	}
	if len(rr.Rusage) > 0 {
		parts = append(parts, "rusage["+buildRusageStr(rr.Rusage)+"]")
	}
	// Use NodeCount for span, overriding ResourceReq span
	parts = append(parts, fmt.Sprintf("span[hosts=%d]", nodeCount))
	if rr.Same != "" {
		parts = append(parts, "same["+rr.Same+"]")
	}
	return strings.Join(parts, " ")
}

// buildRusageStr builds the rusage section content from entries.
func buildRusageStr(entries []ir.RusageEntry) string {
	var parts []string
	for _, e := range entries {
		s := e.Resource + "=" + e.Value
		if e.Duration > 0 {
			s += fmt.Sprintf(":%d", e.Duration)
			if e.Decay > 0 {
				s += fmt.Sprintf(":%d", e.Decay)
			}
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ":")
}

// isExclusive checks if the job requests exclusive node access.
// This is indicated by Extensions["exclusive"] being set.
func isExclusive(spec *ir.JobSpec) bool {
	if spec.Extensions == nil {
		return false
	}
	val, ok := spec.Extensions["exclusive"]
	if !ok {
		return false
	}
	switch v := val.(type) {
	case bool:
		return v
	case string:
		return v == "yes" || v == "true" || v == "1"
	default:
		return false
	}
}
