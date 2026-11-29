// Package slurm provides a Slurm scheduler parser implementing the hpcparser.Parser interface.
// This package parses SBATCH directives from Slurm job scripts and produces
// scheduler-agnostic JobSpec structures.
package slurm

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/constraint"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/envvar"
	hpcerrors "github.com/sanjeevrg89/kbatch/pkg/hpcparser/errors"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/parser"
)

// slurmParser implements the parser.Parser and parser.DetailedParser interfaces
// for Slurm job scripts.
type slurmParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a slurmParser during construction.
type Option func(*slurmParser)

// WithStrict enables strict parsing mode where unknown directives cause errors.
func WithStrict() Option {
	return func(p *slurmParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *slurmParser) {
		p.logger = l
	}
}

// NewParser creates a new Slurm parser with the given options.
func NewParser(opts ...Option) *slurmParser {
	p := &slurmParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *slurmParser) Name() string {
	return "slurm"
}

// sbatchRegex matches #SBATCH directive lines with optional flag and value.
var sbatchRegex = regexp.MustCompile(`^\s*#SBATCH\s+(.+)$`)

// otherSchedulerPrefixes maps comment prefixes from other schedulers
// to their scheduler names, for cross-scheduler detection diagnostics.
var otherSchedulerPrefixes = map[string]string{
	"#PBS":  "PBS",
	"#BSUB": "LSF",
	"#$":    "Grid Engine",
	"#@":    "LoadLeveler",
}

// isNonDirectiveComment returns true if the line is a shell comment but NOT an #SBATCH directive.
func isNonDirectiveComment(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#SBATCH")
}

// Parse reads a Slurm job script and returns a unified JobSpec.
// It extracts #SBATCH directives and separates the shell script body.
// This method delegates to ParseDetailed internally and converts the result
// back to the original (spec, error) contract for backward compatibility.
func (p *slurmParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	result, err := p.ParseDetailed(r)
	if err != nil {
		return nil, err
	}

	// Convert diagnostics to ErrorList for backward compatibility.
	var errList hpcerrors.ErrorList
	for _, d := range result.Diagnostics {
		kind := hpcerrors.KindInfo
		switch d.Severity {
		case ir.SeverityError:
			kind = hpcerrors.KindError
		case ir.SeverityWarning:
			kind = hpcerrors.KindWarning
		case ir.SeverityInfo:
			kind = hpcerrors.KindInfo
		}
		errList.Add(hpcerrors.ParseError{
			Kind:    kind,
			Line:    d.Location.Line,
			Column:  d.Location.Column,
			Field:   d.Field,
			Message: d.Message,
			Raw:     d.RawValue,
		})
	}

	if errList.HasErrors() {
		return result.Spec, errList
	}

	return result.Spec, nil
}

// ParseDetailed reads a Slurm job script and returns a rich ParseResult with
// partial results, diagnostics, coverage, and optional source tracking.
// This is the reference implementation of the DetailedParser interface.
func (p *slurmParser) ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error) {
	popts := parser.ApplyParseOptions(opts...)

	spec := &ir.JobSpec{
		SourceScheduler: "slurm",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	result := &ir.ParseResult{
		Spec:     spec,
		Coverage: &ir.ParseCoverage{Fields: make(map[string]ir.FieldStatus)},
	}

	if popts.SourceTracking {
		result.FieldOrigin = make(ir.FieldOrigin)
	}

	p.logger.Debug("starting parse detailed", "scheduler", "slurm", "strict", p.strict, "source_tracking", popts.SourceTracking)

	// Read all content upfront so we can pass it to envvar.Detect later.
	// Use LimitReader to prevent denial-of-service via memory exhaustion.
	contentBytes, err := io.ReadAll(io.LimitReader(r, ir.MaxScriptSize+1))
	if err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input",
			Err:     err,
		}
	}
	if len(contentBytes) > ir.MaxScriptSize {
		return nil, ir.ErrScriptTooLarge
	}
	content := string(contentBytes)

	scanner := bufio.NewScanner(strings.NewReader(content))
	lineNum := 0
	byteOffset := 0
	var scriptLines []string
	pastDirectives := false

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		lineByteOffset := byteOffset
		// Account for line content + newline for next line's offset.
		byteOffset += len(line) + 1

		// Skip shebang
		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		// Parse SBATCH directives
		if matches := sbatchRegex.FindStringSubmatch(line); matches != nil {
			// Compute column of the args portion (1-based).
			argsStart := strings.Index(line, matches[1])
			p.parseDirectiveDetailed(result, matches[1], line, lineNum, argsStart, lineByteOffset)
			continue
		}

		// Cross-scheduler detection: check for directives from other schedulers.
		if strings.HasPrefix(trimmed, "#") {
			for prefix, scheduler := range otherSchedulerPrefixes {
				if strings.HasPrefix(trimmed, prefix) {
					loc := ir.SourceLoc{
						Line:       lineNum,
						Column:     strings.Index(line, prefix) + 1,
						EndLine:    lineNum,
						EndColumn:  strings.Index(line, prefix) + len(trimmed) + 1,
						ByteOffset: lineByteOffset,
					}
					result.AddDiagnostic(ir.ParseDiagnostic{
						Severity:   ir.SeverityInfo,
						Location:   loc,
						Message:    fmt.Sprintf("this looks like a %s directive -- did you mean #SBATCH?", scheduler),
						RawValue:   trimmed,
						Suggestion: "Convert this directive to #SBATCH format for Slurm",
					})
					break
				}
			}
		}

		// After directives end, collect script body
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			pastDirectives = true
		}
		if pastDirectives || (trimmed != "" && !isNonDirectiveComment(trimmed)) {
			pastDirectives = true
			scriptLines = append(scriptLines, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Line:    lineNum,
			Message: "failed to read input",
			Err:     err,
		}
	}

	spec.ScriptBody = strings.TrimSpace(strings.Join(scriptLines, "\n"))

	// Set permissive defaults
	if !p.strict {
		p.setDefaultsDetailed(result)
	}

	// Detect workload type from script body and store in extensions.
	workload := DetectWorkloadType(spec.ScriptBody)
	spec.Extensions["workloadType"] = workload.String()

	// Detect scheduler-specific environment variables in the full script content.
	spec.DetectedVars = envvar.Detect(content, envvar.Slurm)

	p.logger.Debug("parse detailed complete",
		"directives", len(spec.Directives),
		"errors", len(result.Errors()),
		"warnings", len(result.Warnings()),
		"info", len(result.Info()),
		"detected_vars", len(spec.DetectedVars),
	)

	return result, nil
}

// parseDirectiveDetailed parses a single #SBATCH directive with error recovery,
// recording successes and failures in the ParseResult rather than silently skipping.
func (p *slurmParser) parseDirectiveDetailed(result *ir.ParseResult, args, raw string, lineNum, argsStart int, lineByteOffset int) {
	spec := result.Spec
	args = strings.TrimSpace(args)

	// Split on = for --key=value or use space for --key value
	var flag, value string
	if strings.Contains(args, "=") {
		parts := strings.SplitN(args, "=", 2)
		flag = strings.TrimSpace(parts[0])
		value = strings.TrimSpace(parts[1])
	} else {
		parts := strings.Fields(args)
		flag = parts[0]
		if len(parts) > 1 {
			value = strings.Join(parts[1:], " ")
		}
	}

	// Compute source location for the value portion.
	// Column is 1-based, pointing at the start of the args in the raw line.
	column := argsStart + 1
	endColumn := argsStart + len(args) + 1
	loc := ir.SourceLoc{
		Line:       lineNum,
		Column:     column,
		EndLine:    lineNum,
		EndColumn:  endColumn,
		ByteOffset: lineByteOffset + argsStart,
	}

	matched := false
	for _, mapping := range slurmDirectives {
		if mapping.SBATCHFlag == flag {
			matched = true
			p.applyMappingDetailed(result, mapping, value, loc)
			break
		}
	}

	if !matched {
		if p.strict {
			result.AddDiagnostic(ir.ParseDiagnostic{
				Severity: ir.SeverityError,
				Location: loc,
				Field:    flag,
				RawValue: raw,
				Message:  "unknown or unsupported SBATCH directive",
			})
		} else {
			// Store unknown directives in Extensions
			spec.Extensions[flag] = value
		}
	}

	// Normalize key: strip leading "--" or "-" so consumers get "nodes" not "--nodes".
	normalizedKey := strings.TrimPrefix(strings.TrimPrefix(flag, "--"), "-")

	spec.Directives = append(spec.Directives, ir.Directive{
		Line:      lineNum,
		Column:    column,
		EndColumn: endColumn,
		Key:       normalizedKey,
		Value:     value,
		Raw:       raw,
		Explicit:  true,
	})
}

// applyMappingDetailed applies a directive mapping to the JobSpec fields,
// recording success or error in the ParseResult for each field.
func (p *slurmParser) applyMappingDetailed(result *ir.ParseResult, mapping DirectiveMapping, value string, loc ir.SourceLoc) {
	spec := result.Spec

	switch mapping.JobSpecField {
	case "Resources.NodeCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.NodeCount = v
			result.RecordSuccess("Resources.NodeCount", loc)
		} else {
			result.RecordError(loc, "Resources.NodeCount", value,
				fmt.Sprintf("invalid integer for node count: %q", value))
		}
	case "Resources.CpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.CpuCount = v
			result.RecordSuccess("Resources.CpuCount", loc)
		} else {
			result.RecordError(loc, "Resources.CpuCount", value,
				fmt.Sprintf("invalid integer for CPU count: %q", value))
		}
	case "Resources.NTasks":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Extensions["ntasks"] = v
			if spec.Resources.TasksPerNode == 0 {
				if spec.Resources.NodeCount > 1 && v >= spec.Resources.NodeCount {
					spec.Resources.TasksPerNode = v / spec.Resources.NodeCount
				} else {
					spec.Resources.TasksPerNode = v
				}
			}
			result.RecordSuccess("Resources.TasksPerNode", loc)
		} else {
			result.RecordError(loc, "Resources.TasksPerNode", value,
				fmt.Sprintf("invalid integer for ntasks: %q", value))
		}
	case "Resources.TasksPerNode":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.TasksPerNode = v
			result.RecordSuccess("Resources.TasksPerNode", loc)
		} else {
			result.RecordError(loc, "Resources.TasksPerNode", value,
				fmt.Sprintf("invalid integer for ntasks-per-node: %q", value))
		}
	case "Resources.Memory":
		spec.Resources.Memory = value
		result.RecordSuccess("Resources.Memory", loc)
	case "Extensions.MemPerCPU":
		spec.Extensions["memPerCpu"] = value
		result.RecordSuccess("Extensions.MemPerCPU", loc)
	case "Resources.GpuCount":
		count, gpuErr := parseGPUDetailed(value, spec)
		spec.Resources.GpuCount = count
		if gpuErr != "" {
			result.RecordError(loc, "Resources.GpuCount", value, gpuErr)
		} else {
			result.RecordSuccess("Resources.GpuCount", loc)
		}
	case "Resources.GpuFlag":
		count, gpuErr := parseGPUFlagDetailed(value, spec)
		spec.Resources.GpuCount = count
		if gpuErr != "" {
			result.RecordError(loc, "Resources.GpuCount", value, gpuErr)
		} else {
			result.RecordSuccess("Resources.GpuCount", loc)
		}
	case "Environment":
		parseExportDirective(value, spec)
		result.RecordSuccess("Environment", loc)
	case "Extensions.Signal":
		spec.Extensions["signal"] = value
		result.RecordSuccess("Extensions.Signal", loc)
	case "Resources.Walltime":
		dur, ok := parseTimeLimitDetailed(value)
		spec.Resources.Walltime = dur
		if !ok {
			result.RecordError(loc, "Resources.Walltime", value,
				fmt.Sprintf("invalid time format: %q", value))
		} else {
			result.RecordSuccess("Resources.Walltime", loc)
		}
	case "Queue":
		spec.Queue = value
		result.RecordSuccess("Queue", loc)
	case "Account":
		spec.Account = value
		result.RecordSuccess("Account", loc)
	case "QoS":
		spec.QoS = value
		result.RecordSuccess("QoS", loc)
	case "JobName":
		spec.JobName = value
		result.RecordSuccess("JobName", loc)
	case "OutputFile":
		spec.OutputFile = value
		result.RecordSuccess("OutputFile", loc)
	case "ErrorFile":
		spec.ErrorFile = value
		result.RecordSuccess("ErrorFile", loc)
	case "WorkingDirectory":
		spec.WorkingDirectory = value
		result.RecordSuccess("WorkingDirectory", loc)
	case "MailUser":
		spec.MailUser = value
		result.RecordSuccess("MailUser", loc)
	case "MailType":
		spec.MailType = value
		result.RecordSuccess("MailType", loc)
	case "Dependencies":
		spec.Dependencies = append(spec.Dependencies, value)
		result.RecordSuccess("Dependencies", loc)
		if depExpr, err := parseSlurmDependency(value); err == nil {
			if spec.DependencyExpr != nil {
				// AND-accumulate multiple dependency lines
				spec.DependencyExpr = &ir.DependencyExpr{
					Op:       ir.DependencyAnd,
					Children: []*ir.DependencyExpr{spec.DependencyExpr, depExpr},
				}
			} else {
				spec.DependencyExpr = depExpr
			}
			result.RecordSuccess("DependencyExpr", loc)
		} else {
			result.AddDiagnostic(ir.ParseDiagnostic{
				Severity: ir.SeverityWarning,
				Location: loc,
				Field:    "DependencyExpr",
				RawValue: value,
				Message:  fmt.Sprintf("dependency expression parse failed: %v", err),
			})
		}
	case "Constraints":
		spec.Constraints = value
		result.RecordSuccess("Constraints", loc)
		if ast, err := constraint.ParseSlurmConstraint(value); err == nil {
			spec.ConstraintExpr = ast
			result.RecordSuccess("ConstraintExpr", loc)
		} else {
			result.AddDiagnostic(ir.ParseDiagnostic{
				Severity: ir.SeverityWarning,
				Location: loc,
				Field:    "ConstraintExpr",
				RawValue: value,
				Message:  fmt.Sprintf("constraint expression parse failed: %v", err),
			})
		}
	case "ArrayIndex":
		spec.ArrayIndex = value
		result.RecordSuccess("ArrayIndex", loc)
		if parsed, err := ir.ParseArraySpec(value); err == nil {
			spec.ArraySpec = parsed
			result.RecordSuccess("ArraySpec", loc)
		} else {
			result.AddDiagnostic(ir.ParseDiagnostic{
				Severity: ir.SeverityWarning,
				Location: loc,
				Field:    "ArraySpec",
				RawValue: value,
				Message:  fmt.Sprintf("could not parse array spec %q: %v", value, err),
			})
		}
	case "Extensions.Exclusive":
		spec.Extensions["exclusive"] = true
		result.RecordSuccess("Extensions.Exclusive", loc)
	case "Extensions.Requeue":
		spec.Extensions["requeue"] = true
		result.RecordSuccess("Extensions.Requeue", loc)
	case "Extensions.BeginTime":
		spec.Extensions["beginTime"] = value
		result.RecordSuccess("Extensions.BeginTime", loc)
	}
}

// parseGPUDetailed parses the --gres=gpu:N or --gres=gpu:type:N syntax.
// Returns the GPU count and an error message (empty string if no error).
func parseGPUDetailed(value string, spec *ir.JobSpec) (int, string) {
	parts := strings.Split(value, ":")
	switch len(parts) {
	case 1:
		// Just "gpu"
		return 1, ""
	case 2:
		// gpu:N or gpu:type
		if n, err := strconv.Atoi(parts[1]); err == nil {
			return n, ""
		}
		// gpu:type (assume 1)
		spec.Resources.GpuType = parts[1]
		return 1, ""
	case 3:
		// gpu:type:N
		spec.Resources.GpuType = parts[1]
		if n, err := strconv.Atoi(parts[2]); err == nil {
			return n, ""
		}
		return 1, fmt.Sprintf("invalid GPU count in gres value: %q", value)
	default:
		return 1, fmt.Sprintf("invalid gres format: %q", value)
	}
}

// parseGPUFlagDetailed parses --gpus and --gpus-per-node values such as
// "4", "a100:4", or "gpu:a100:4".
func parseGPUFlagDetailed(value string, spec *ir.JobSpec) (int, string) {
	v := strings.TrimSpace(value)
	if v == "" {
		return 0, "empty GPU specification"
	}
	if n, err := strconv.Atoi(v); err == nil {
		if n < 0 {
			return 0, fmt.Sprintf("invalid negative GPU count: %q", value)
		}
		return n, ""
	}
	parts := strings.Split(v, ":")
	switch len(parts) {
	case 2:
		if strings.EqualFold(parts[0], "gpu") {
			return parseGPUDetailed(v, spec)
		}
		if n, err := strconv.Atoi(parts[1]); err == nil && n >= 0 {
			spec.Resources.GpuType = parts[0]
			return n, ""
		}
		return 0, fmt.Sprintf("invalid GPU count in %q", value)
	case 3:
		return parseGPUDetailed(v, spec)
	default:
		return 0, fmt.Sprintf("invalid GPU format: %q", value)
	}
}

// parseExportDirective parses #SBATCH --export=ALL,FOO=bar,BAZ=qux.
func parseExportDirective(value string, spec *ir.JobSpec) {
	if spec.Environment == nil {
		spec.Environment = make(map[string]string)
	}
	spec.Extensions["export"] = value
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" || strings.EqualFold(item, "ALL") || strings.EqualFold(item, "NONE") {
			continue
		}
		if k, v, ok := strings.Cut(item, "="); ok {
			k = strings.TrimSpace(k)
			if k != "" {
				spec.Environment[k] = strings.TrimSpace(v)
			}
		}
	}
}

// parseTimeLimitDetailed converts Slurm time formats to time.Duration.
// Returns the duration and whether parsing succeeded.
// Supported formats: MM, MM:SS, HH:MM:SS, D-HH:MM:SS, D-HH.
func parseTimeLimitDetailed(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}

	// D-HH:MM:SS or D-HH
	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		days, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, false
		}
		dur := time.Duration(days) * 24 * time.Hour
		if len(parts) > 1 && parts[1] != "" {
			sub, ok := parseTimeLimitDetailed(parts[1])
			if !ok {
				return 0, false
			}
			dur += sub
		}
		return dur, true
	}

	parts := strings.Split(s, ":")
	switch len(parts) {
	case 1:
		m, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, false
		}
		return time.Duration(m) * time.Minute, true
	case 2:
		m, err1 := strconv.Atoi(parts[0])
		sec, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			return 0, false
		}
		return time.Duration(m)*time.Minute + time.Duration(sec)*time.Second, true
	case 3:
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		sec, err3 := strconv.Atoi(parts[2])
		if err1 != nil || err2 != nil || err3 != nil {
			return 0, false
		}
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second, true
	}

	return 0, false
}

// parseGPU parses the --gres=gpu:N or --gres=gpu:type:N syntax.
// Kept for backward compatibility with legacy code paths.
func parseGPU(value string, spec *ir.JobSpec) int {
	count, _ := parseGPUDetailed(value, spec)
	return count
}

// parseTimeLimit converts Slurm time formats to time.Duration.
// Kept for backward compatibility with legacy code paths.
func parseTimeLimit(s string) time.Duration {
	dur, _ := parseTimeLimitDetailed(s)
	return dur
}

// setDefaultsDetailed sets permissive defaults and records them in the ParseResult.
// Keys use the normalized form (no leading "--") to match parseDirectiveDetailed.
func (p *slurmParser) setDefaultsDetailed(result *ir.ParseResult) {
	spec := result.Spec
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "nodes", Value: "1", Raw: "default", Explicit: false,
		})
		result.RecordDefault("Resources.NodeCount")
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "cpus-per-task", Value: "1", Raw: "default", Explicit: false,
		})
		result.RecordDefault("Resources.CpuCount")
	}
	if spec.Queue == "" {
		spec.Queue = "default"
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "partition", Value: "default", Raw: "default", Explicit: false,
		})
		result.RecordDefault("Queue")
	}
}

// setDefaults sets permissive defaults for missing values.
// Kept for backward compatibility; delegates to setDefaultsDetailed via ParseDetailed.
func (p *slurmParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "--nodes", Value: "1", Raw: "default", Explicit: false,
		})
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "--cpus-per-task", Value: "1", Raw: "default", Explicit: false,
		})
	}
}

// slurmKeyIndicators are directive prefixes that strongly indicate a Slurm script.
var slurmKeyIndicators = []string{
	"#SBATCH",
}

// Detect analyzes the input to determine if this parser can handle it.
// Returns the scheduler name, confidence score (0.0-1.0), reasons, and error.
func (p *slurmParser) Detect(r io.Reader) (string, float64, []string, error) {
	content, err := io.ReadAll(io.LimitReader(r, ir.MaxScriptSize+1))
	if err != nil {
		return "", 0, nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for detection",
			Err:     err,
		}
	}
	if len(content) > ir.MaxScriptSize {
		return "", 0, nil, ir.ErrScriptTooLarge
	}

	lines := strings.Split(string(content), "\n")
	slurmCount := 0
	var confidence float64
	var reasons []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#SBATCH") {
			slurmCount++
			reasons = append(reasons, trimmed)
		}
	}

	if slurmCount == 0 {
		return "slurm", 0.0, []string{"no #SBATCH directives found"}, nil
	}

	// Score based on directive count: 1→0.6, 3→0.8, 5+→0.9, 10+→0.95
	switch {
	case slurmCount >= 10:
		confidence = 0.95
	case slurmCount >= 5:
		confidence = 0.90
	case slurmCount >= 3:
		confidence = 0.80
	case slurmCount >= 1:
		confidence = 0.60
	}

	return "slurm", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
func (p *slurmParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
	var validationErrors []hpcerrors.ValidationError

	content, err := io.ReadAll(io.LimitReader(r, ir.MaxScriptSize+1))
	if err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for validation",
			Err:     err,
		}
	}
	if len(content) > ir.MaxScriptSize {
		return nil, ir.ErrScriptTooLarge
	}

	lines := strings.Split(string(content), "\n")
	hasSbatch := false

	for lineNum, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#!") {
			continue
		}

		if matches := sbatchRegex.FindStringSubmatch(line); matches != nil {
			hasSbatch = true
			args := strings.TrimSpace(matches[1])

			// Check for known directives
			var flag string
			if strings.Contains(args, "=") {
				flag = strings.TrimSpace(strings.SplitN(args, "=", 2)[0])
			} else {
				flag = strings.Fields(args)[0]
			}

			if p.strict {
				known := false
				for _, mapping := range slurmDirectives {
					if mapping.SBATCHFlag == flag {
						known = true
						break
					}
				}
				if !known {
					validationErrors = append(validationErrors, hpcerrors.ValidationError{
						Line:    lineNum + 1,
						Field:   flag,
						Message: "unknown SBATCH directive",
						Value:   trimmed,
					})
				}
			}
		}
	}

	if !hasSbatch {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "#SBATCH",
			Message: "no #SBATCH directives found in script",
			Value:   "",
		})
	}

	return validationErrors, nil
}

// slurmDepTypeAliases maps Slurm-native type tokens to canonical DependencyType values.
// Slurm uses "after" where the canonical type is DepAfterStart ("afterstart").
var slurmDepTypeAliases = map[string]ir.DependencyType{
	"after": ir.DepAfterStart,
}

// parseSlurmDependency parses a Slurm --dependency= value into a DependencyExpr AST.
// The format is comma-separated clauses, each of the form "type:target1:target2...".
// Singleton has no targets. Multiple clauses produce an AND node.
func parseSlurmDependency(raw string) (*ir.DependencyExpr, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty dependency string")
	}

	clauses := strings.Split(raw, ",")
	leaves := make([]*ir.DependencyExpr, 0, len(clauses))

	for _, clause := range clauses {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		parts := strings.SplitN(clause, ":", 2)
		typStr := parts[0]
		depType := ir.DependencyType(typStr)

		if !ir.IsValidDependencyType(depType) {
			// Try Slurm-specific aliases (e.g., "after" -> DepAfterStart)
			if aliased, ok := slurmDepTypeAliases[typStr]; ok {
				depType = aliased
			} else {
				return nil, fmt.Errorf("unknown dependency type %q", typStr)
			}
		}

		var targets []string
		if depType != ir.DepSingleton && len(parts) == 2 && parts[1] != "" {
			targets = strings.Split(parts[1], ":")
		}

		leaves = append(leaves, &ir.DependencyExpr{
			Type:    depType,
			Targets: targets,
		})
	}

	if len(leaves) == 0 {
		return nil, fmt.Errorf("no valid clauses in dependency string %q", raw)
	}

	if len(leaves) == 1 {
		leaves[0].Raw = raw
		return leaves[0], nil
	}

	return &ir.DependencyExpr{
		Op:       ir.DependencyAnd,
		Children: leaves,
		Raw:      raw,
	}, nil
}

// DetectWorkloadType analyzes the script body to determine the workload type.
// This is content-based detection using known framework patterns.
func DetectWorkloadType(script string) WorkloadType {
	scriptLower := strings.ToLower(script)

	// JAX detection
	if strings.Contains(scriptLower, "import jax") || strings.Contains(scriptLower, "from jax") {
		return WorkloadTypeJAX
	}
	// PyTorch detection
	if strings.Contains(scriptLower, "torch.distributed") || strings.Contains(scriptLower, "torchrun") || strings.Contains(scriptLower, "import torch") {
		return WorkloadTypePyTorch
	}
	// TensorFlow detection
	if strings.Contains(scriptLower, "tensorflow") || strings.Contains(scriptLower, "tf.distribute") {
		return WorkloadTypeTensorFlow
	}
	// MPI detection
	if strings.Contains(scriptLower, "mpirun") || strings.Contains(scriptLower, "mpiexec") || strings.Contains(scriptLower, "srun") {
		return WorkloadTypeMPI
	}
	// vLLM detection
	if strings.Contains(scriptLower, "vllm") {
		return WorkloadTypevLLM
	}
	// Ray detection
	if strings.Contains(scriptLower, "ray start") || strings.Contains(scriptLower, "import ray") {
		return WorkloadTypeRay
	}

	return WorkloadTypeGenericBatch
}
