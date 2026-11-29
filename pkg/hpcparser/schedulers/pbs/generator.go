package pbs

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/generator"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
)

// PBSGenerator produces PBS/Torque job scripts (#PBS directives) from
// a scheduler-agnostic JobSpec. It implements the generator.Generator interface.
type PBSGenerator struct{}

// NewGenerator creates a new PBS script generator.
func NewGenerator() *PBSGenerator {
	return &PBSGenerator{}
}

// Name returns the target scheduler name.
func (g *PBSGenerator) Name() string {
	return "pbs"
}

// Generate converts a JobSpec into a valid PBS job script string with
// #PBS directives, environment exports, and script body.
func (g *PBSGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
	result, err := g.GenerateDetailed(spec, opts...)
	if err != nil {
		return "", err
	}
	return result.Script, nil
}

// GenerateDetailed converts a JobSpec into a GenerateResult with the generated
// PBS script and structured diagnostics for every lossy translation.
// PBS loses: array throttle, OR/NOT dependencies, singleton dependency.
func (g *PBSGenerator) GenerateDetailed(spec *ir.JobSpec, opts ...generator.GenerateOption) (*generator.GenerateResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("pbs generator: nil JobSpec")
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
		b.WriteString(generator.FormatProvenance(source, "pbs", cfg.SourceFile))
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

	// Resource list: select= line
	selectLine := buildSelectLine(spec)
	if selectLine != "" {
		writeDirective(&b, "-l", selectLine)
	}

	// Walltime
	if spec.Resources.Walltime > 0 {
		writeDirective(&b, "-l", "walltime="+generator.FormatTime(spec.Resources.Walltime, "pbs"))
	}

	// Placement
	if spec.Placement != nil {
		placeLine := buildPlacementLine(spec.Placement)
		if placeLine != "" {
			writeDirective(&b, "-l", "place="+placeLine)
		}
	}

	// Output/Error files (translate Slurm %j job-id token when converting from slurm)
	source := cfg.SourceScheduler
	if source == "" {
		source = spec.SourceScheduler
	}
	if spec.OutputFile != "" {
		outFile := spec.OutputFile
		if source == "slurm" {
			outFile = strings.ReplaceAll(outFile, "%j", "${PBS_JOBID}")
		}
		writeDirective(&b, "-o", outFile)
	}
	if spec.ErrorFile != "" {
		errFile := spec.ErrorFile
		if source == "slurm" {
			errFile = strings.ReplaceAll(errFile, "%j", "${PBS_JOBID}")
		}
		writeDirective(&b, "-e", errFile)
	}

	// Mail
	if spec.MailUser != "" {
		writeDirective(&b, "-M", spec.MailUser)
	}
	if spec.MailType != "" {
		writeDirective(&b, "-m", translateMailType(spec.MailType))
	}

	// Dependencies
	if spec.DependencyExpr != nil {
		diags = append(diags, collectPBSDepDiags(spec.DependencyExpr)...)
		writeDirective(&b, "-W", "depend="+serializePBSDep(spec.DependencyExpr))
	} else if len(spec.Dependencies) > 0 {
		writeDirective(&b, "-W", "depend="+strings.Join(spec.Dependencies, ","))
	}

	// Array index (prefer ArraySpec over ArrayIndex)
	if spec.ArraySpec != nil {
		if spec.ArraySpec.Throttle > 0 {
			// PBS -J does not support throttle; emit warning and strip throttle
			b.WriteString(fmt.Sprintf("# WARNING: PBS -J does not support throttle (was: %%%d). Use qsub -J ... with manual throttling.\n", spec.ArraySpec.Throttle))
			diags = append(diags, ir.ParseDiagnostic{
				Severity:   ir.SeverityWarning,
				Field:      "ArraySpec.Throttle",
				RawValue:   fmt.Sprintf("%d", spec.ArraySpec.Throttle),
				Message:    fmt.Sprintf("PBS -J does not support array throttle (was: %%%d); throttle stripped", spec.ArraySpec.Throttle),
				Suggestion: "Use qsub -J with a scheduler-level slot limit or manage concurrency externally",
			})
			rangeOnly := *spec.ArraySpec
			rangeOnly.Throttle = 0
			writeDirective(&b, "-J", rangeOnly.String())
		} else {
			writeDirective(&b, "-J", spec.ArraySpec.String())
		}
	} else if spec.ArrayIndex != "" {
		writeDirective(&b, "-J", spec.ArrayIndex)
	}

	// Working directory
	if spec.WorkingDirectory != "" {
		writeDirective(&b, "-d", spec.WorkingDirectory)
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
			if source != "" && source != "pbs" {
				body = generator.SubstituteEnvVars(body, source, "pbs")
			}
		}
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}

	if cfg.Strict && len(diags) > 0 {
		return nil, fmt.Errorf("pbs generator: strict mode: %d lossy translation(s): %s", len(diags), diags[0].Message)
	}

	return &generator.GenerateResult{Script: b.String(), Diagnostics: diags}, nil
}

// collectPBSDepDiags walks the dependency expression tree and emits
// warning diagnostics for OR and NOT nodes (PBS has no native support).
func collectPBSDepDiags(expr *ir.DependencyExpr) []ir.ParseDiagnostic {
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
			Message:    "PBS does not support OR dependency expressions; falling back to raw string",
			Suggestion: "Use separate PBS jobs with afterok/afterany dependencies instead of OR logic",
		})
	case ir.DependencyNot:
		diags = append(diags, ir.ParseDiagnostic{
			Severity:   ir.SeverityWarning,
			Field:      "DependencyExpr",
			RawValue:   expr.String(),
			Message:    "PBS does not support NOT dependency expressions; falling back to raw string",
			Suggestion: "Use separate PBS jobs with explicit dependency types instead of NOT logic",
		})
	}
	for _, child := range expr.Children {
		diags = append(diags, collectPBSDepDiags(child)...)
	}
	return diags
}

// serializePBSDep serializes a DependencyExpr to a PBS -W depend= value string.
// Leaf nodes produce "type:target1:target2" using PBS native type names.
// AND nodes produce comma-separated children. OR/NOT nodes fall back to Raw if available.
func serializePBSDep(expr *ir.DependencyExpr) string {
	if expr == nil {
		return ""
	}
	// Leaf node
	if expr.Op == "" {
		native := ir.PBSDependencyType(expr.Type)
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
			parts = append(parts, serializePBSDep(child))
		}
		return strings.Join(parts, ",")
	}
	// OR/NOT: PBS doesn't support these natively; fall back to Raw
	if expr.Raw != "" {
		return expr.Raw
	}
	return expr.String()
}

// buildSelectLine constructs the PBS select= resource specification.
// If Chunks are present, builds multi-chunk syntax: select=N1:ncpus=C1:mem=M1+N2:...
// Otherwise builds from top-level Resources fields.
func buildSelectLine(spec *ir.JobSpec) string {
	if len(spec.Chunks) > 0 {
		return buildMultiChunkSelect(spec.Chunks)
	}

	// Build from top-level resources
	res := spec.Resources
	if res.NodeCount == 0 && res.CpuCount == 0 && res.Memory == "" && res.GpuCount == 0 {
		return ""
	}

	var parts []string
	nodeCount := res.NodeCount
	if nodeCount == 0 {
		nodeCount = 1
	}
	parts = append(parts, fmt.Sprintf("select=%d", nodeCount))

	effectiveCPUs := res.CpuCount
	if res.TasksPerNode > 1 {
		if effectiveCPUs <= 1 {
			effectiveCPUs = res.TasksPerNode
		} else {
			effectiveCPUs = res.TasksPerNode * effectiveCPUs
		}
	}
	if effectiveCPUs > 0 {
		parts = append(parts, fmt.Sprintf("ncpus=%d", effectiveCPUs))
	}
	if res.TasksPerNode > 0 {
		parts = append(parts, fmt.Sprintf("mpiprocs=%d", res.TasksPerNode))
	}
	if res.Memory != "" {
		parts = append(parts, "mem="+generator.FormatMemory(res.Memory, "pbs"))
	}
	if res.GpuCount > 0 {
		parts = append(parts, fmt.Sprintf("ngpus=%d", res.GpuCount))
	}

	return strings.Join(parts, ":")
}

// buildMultiChunkSelect builds a PBS multi-chunk select expression.
func buildMultiChunkSelect(chunks []ir.Chunk) string {
	var chunkStrs []string
	for _, chunk := range chunks {
		var parts []string
		count := chunk.Count
		if count == 0 {
			count = 1
		}
		parts = append(parts, fmt.Sprintf("%d", count))
		if chunk.NCpus > 0 {
			parts = append(parts, fmt.Sprintf("ncpus=%d", chunk.NCpus))
		}
		if chunk.Mem != "" {
			parts = append(parts, "mem="+generator.FormatMemory(chunk.Mem, "pbs"))
		}
		if chunk.NGpus > 0 {
			parts = append(parts, fmt.Sprintf("ngpus=%d", chunk.NGpus))
		}
		if chunk.MpiProcs > 0 {
			parts = append(parts, fmt.Sprintf("mpiprocs=%d", chunk.MpiProcs))
		}
		// Custom entries sorted for deterministic output
		if len(chunk.Custom) > 0 {
			keys := make([]string, 0, len(chunk.Custom))
			for k := range chunk.Custom {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				parts = append(parts, k+"="+chunk.Custom[k])
			}
		}
		chunkStrs = append(chunkStrs, strings.Join(parts, ":"))
	}
	return "select=" + strings.Join(chunkStrs, "+")
}

// buildPlacementLine constructs the PBS place= value from a Placement struct.
func buildPlacementLine(p *ir.Placement) string {
	var parts []string
	if p.Arrangement != "" {
		parts = append(parts, string(p.Arrangement))
	}
	if p.Sharing != "" {
		parts = append(parts, p.Sharing)
	}
	if p.GroupBy != "" {
		parts = append(parts, "group="+p.GroupBy)
	}
	return strings.Join(parts, ":")
}

// translateMailType converts canonical mail type names to PBS -m flags.
// PBS uses: b=begin, e=end, a=abort(fail), n=none.
func translateMailType(mailType string) string {
	mt := strings.ToUpper(mailType)
	if mt == "ALL" {
		return "abe"
	}
	if mt == "NONE" {
		return "n"
	}

	var result strings.Builder
	parts := strings.Split(mt, ",")
	for _, p := range parts {
		switch strings.TrimSpace(p) {
		case "BEGIN":
			result.WriteString("b")
		case "END":
			result.WriteString("e")
		case "FAIL":
			result.WriteString("a")
		}
	}
	if result.Len() == 0 {
		return mailType // return as-is if not recognized
	}
	return result.String()
}

// writeDirective writes a single #PBS directive line.
func writeDirective(b *strings.Builder, flag, value string) {
	b.WriteString(fmt.Sprintf("#PBS %s %s\n", flag, value))
}
