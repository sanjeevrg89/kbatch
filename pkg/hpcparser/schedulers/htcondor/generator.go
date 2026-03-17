package htcondor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// HTCondorGenerator produces HTCondor ClassAd submit files from a
// scheduler-agnostic JobSpec. It implements the generator.Generator interface.
type HTCondorGenerator struct{}

// NewGenerator creates a new HTCondor submit file generator.
func NewGenerator() *HTCondorGenerator {
	return &HTCondorGenerator{}
}

// Name returns the target scheduler name.
func (g *HTCondorGenerator) Name() string {
	return "htcondor"
}

// Generate converts a JobSpec into a valid HTCondor ClassAd submit file string.
// HTCondor submit files use "key = value" format (not shell script directives).
// The "queue" command must be the last line.
func (g *HTCondorGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
	result, err := g.GenerateDetailed(spec, opts...)
	if err != nil {
		return "", err
	}
	return result.Script, nil
}

// GenerateDetailed converts a JobSpec into a GenerateResult with the generated
// HTCondor submit file and structured diagnostics for every lossy translation.
// HTCondor loses: multi-range/step/throttle array specs (flattened to count),
// and any dependency expression (emitted as comment only).
func (g *HTCondorGenerator) GenerateDetailed(spec *ir.JobSpec, opts ...generator.GenerateOption) (*generator.GenerateResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("htcondor generator: nil JobSpec")
	}

	cfg := generator.ApplyOptions(opts...)
	var b strings.Builder
	var diags []ir.ParseDiagnostic

	// Provenance header (as comments)
	if cfg.IncludeProvenance {
		source := cfg.SourceScheduler
		if source == "" {
			source = spec.SourceScheduler
		}
		if source == "" {
			source = "unknown"
		}
		b.WriteString(generator.FormatProvenance(source, "htcondor", cfg.SourceFile))
	}

	// Universe (always vanilla for standard jobs)
	writeClassAd(&b, "universe", "vanilla")

	// Executable
	b.WriteString("executable = job.sh\n")

	// Job identification
	if spec.JobName != "" {
		writeClassAd(&b, "+JobName", fmt.Sprintf("%q", spec.JobName))
	}

	// Resource requests
	if spec.Resources.CpuCount > 0 {
		writeClassAd(&b, "request_cpus", fmt.Sprintf("%d", spec.Resources.CpuCount))
	}
	if spec.Resources.Memory != "" {
		writeClassAd(&b, "request_memory", generator.FormatMemory(spec.Resources.Memory, "htcondor"))
	}
	if spec.Resources.GpuCount > 0 {
		writeClassAd(&b, "request_gpus", fmt.Sprintf("%d", spec.Resources.GpuCount))
	}

	// Output/error/log
	if spec.OutputFile != "" {
		writeClassAd(&b, "output", spec.OutputFile)
	}
	if spec.ErrorFile != "" {
		writeClassAd(&b, "error", spec.ErrorFile)
	}
	if spec.OutputFile != "" || spec.ErrorFile != "" {
		// HTCondor convention: always specify a log file
		writeClassAd(&b, "log", "condor.log")
	}

	// Working directory
	if spec.WorkingDirectory != "" {
		writeClassAd(&b, "initialdir", spec.WorkingDirectory)
	}

	// Notifications
	if spec.MailUser != "" {
		writeClassAd(&b, "notify_user", spec.MailUser)
	}
	if spec.MailType != "" {
		writeClassAd(&b, "notification", translateNotification(spec.MailType))
	}

	// Environment variables
	if len(spec.Environment) > 0 {
		keys := make([]string, 0, len(spec.Environment))
		for k := range spec.Environment {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		var envParts []string
		for _, k := range keys {
			envParts = append(envParts, fmt.Sprintf("%s=%s", k, spec.Environment[k]))
		}
		writeClassAd(&b, "environment", fmt.Sprintf("%q", strings.Join(envParts, " ")))
	}

	// Walltime as periodic_remove (HTCondor uses this for walltime limits)
	if spec.Resources.Walltime > 0 {
		seconds := int(spec.Resources.Walltime.Seconds())
		writeClassAd(&b, "+MaxWallTimeMins", fmt.Sprintf("%d", seconds/60))
	}

	// Dependency: HTCondor submit files have no native single-job dependency directive.
	// Emit an informational comment for round-trip awareness.
	if spec.DependencyExpr != nil {
		b.WriteString(fmt.Sprintf("# Dependency: %s\n", spec.DependencyExpr.String()))
		if _, hasDagDeps := spec.Extensions["dagDependencies"]; hasDagDeps {
			b.WriteString("# (DAG dependencies defined in .dag file)\n")
		}
		diags = append(diags, ir.ParseDiagnostic{
			Severity:   ir.SeverityWarning,
			Field:      "DependencyExpr",
			RawValue:   spec.DependencyExpr.String(),
			Message:    "HTCondor submit files have no native job dependency directive; dependency emitted as comment only",
			Suggestion: "Use a DAGMan .dag file to express job dependencies in HTCondor",
		})
	}

	// Script body as comment block (informational)
	if spec.ScriptBody != "" {
		body := spec.ScriptBody
		if cfg.TranslateEnvVars {
			source := cfg.SourceScheduler
			if source == "" {
				source = spec.SourceScheduler
			}
			if source != "" && source != "htcondor" {
				body = generator.SubstituteEnvVars(body, source, "htcondor")
			}
		}
		b.WriteString("\n# --- Script body (for reference) ---\n")
		for _, line := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
			b.WriteString(fmt.Sprintf("# %s\n", line))
		}
	}

	// Queue command MUST be last line
	b.WriteString("\n")
	if spec.ArraySpec != nil {
		count := spec.ArraySpec.Count()
		if count > 0 {
			isLossy := len(spec.ArraySpec.Ranges) > 1 || spec.ArraySpec.Ranges[0].Start != 0 || spec.ArraySpec.Ranges[0].Step > 1
			if isLossy {
				b.WriteString(fmt.Sprintf("# WARNING: HTCondor queue uses 0-based contiguous indices. Original array spec: %s\n", spec.ArraySpec.String()))
				diags = append(diags, ir.ParseDiagnostic{
					Severity:   ir.SeverityWarning,
					Field:      "ArraySpec",
					RawValue:   spec.ArraySpec.String(),
					Message:    fmt.Sprintf("HTCondor queue uses 0-based contiguous indices; original array spec %q approximated as %d tasks", spec.ArraySpec.String(), count),
					Suggestion: "Use $(Process) in your executable/arguments to map HTCondor process IDs back to original indices",
				})
			}
			if spec.ArraySpec.Throttle > 0 {
				diags = append(diags, ir.ParseDiagnostic{
					Severity:   ir.SeverityWarning,
					Field:      "ArraySpec.Throttle",
					RawValue:   fmt.Sprintf("%d", spec.ArraySpec.Throttle),
					Message:    fmt.Sprintf("HTCondor does not support array throttle (was: %%%d); throttle ignored", spec.ArraySpec.Throttle),
					Suggestion: "Use HTCondor concurrency limits or dagman_max_jobs_idle to control job throughput",
				})
			}
			fmt.Fprintf(&b, "queue %d\n", count)
		} else {
			b.WriteString("queue 1\n")
		}
	} else {
		b.WriteString("queue 1\n")
	}

	if cfg.Strict && len(diags) > 0 {
		return nil, fmt.Errorf("htcondor generator: strict mode: %d lossy translation(s): %s", len(diags), diags[0].Message)
	}

	return &generator.GenerateResult{Script: b.String(), Diagnostics: diags}, nil
}

// translateNotification converts standard mail types to HTCondor notification values.
// ALL->Always, END->Complete, FAIL->Error, NONE->Never
func translateNotification(mailType string) string {
	upper := strings.ToUpper(mailType)
	switch upper {
	case "ALL":
		return "Always"
	case "END":
		return "Complete"
	case "FAIL":
		return "Error"
	case "NONE":
		return "Never"
	default:
		// For compound types like "BEGIN,END", use Always as safest default
		if strings.Contains(upper, ",") {
			return "Always"
		}
		return mailType
	}
}

// writeClassAd writes a single HTCondor ClassAd key-value line.
func writeClassAd(b *strings.Builder, key, value string) {
	b.WriteString(fmt.Sprintf("%s = %s\n", key, value))
}
