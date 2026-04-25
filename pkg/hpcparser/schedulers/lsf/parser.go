package lsf

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/constraint"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/envvar"
	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
)

// lsfParser implements the parser.Parser and parser.DetailedParser interfaces
// for LSF job scripts.
type lsfParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures an lsfParser during construction.
type Option func(*lsfParser)

// WithStrict enables strict parsing mode.
func WithStrict() Option {
	return func(p *lsfParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *lsfParser) {
		p.logger = l
	}
}

// NewParser creates a new LSF parser with the given options.
func NewParser(opts ...Option) *lsfParser {
	p := &lsfParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *lsfParser) Name() string {
	return "lsf"
}

// bsubRegex matches #BSUB directive lines.
var bsubRegex = regexp.MustCompile(`^\s*#BSUB\s+(.+)$`)

// otherSchedulerPrefixes maps comment prefixes from other schedulers
// to their scheduler names, for cross-scheduler detection diagnostics.
var otherSchedulerPrefixes = map[string]string{
	"#SBATCH": "Slurm",
	"#PBS":    "PBS",
	"#$":      "Grid Engine",
	"#@":      "LoadLeveler",
}

// isNonDirectiveComment returns true if the line is a shell comment but NOT a #BSUB directive.
func isNonDirectiveComment(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#BSUB")
}

// Parse reads an LSF job script and returns a unified JobSpec.
// This method delegates to ParseDetailed internally and converts the result
// back to the original (spec, error) contract for backward compatibility.
func (p *lsfParser) Parse(r io.Reader) (*ir.JobSpec, error) {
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

// ParseDetailed reads an LSF job script and returns a rich ParseResult with
// partial results, diagnostics, coverage, and optional source tracking.
func (p *lsfParser) ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error) {
	popts := parser.ApplyParseOptions(opts...)

	spec := &ir.JobSpec{
		SourceScheduler: "lsf",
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

	p.logger.Debug("starting parse detailed", "scheduler", "lsf", "strict", p.strict, "source_tracking", popts.SourceTracking)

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
	var rValues []string       // Accumulate raw -R values
	var rLocs []ir.SourceLoc   // Source locations for -R values

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		lineByteOffset := byteOffset
		byteOffset += len(line) + 1

		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		if matches := bsubRegex.FindStringSubmatch(line); matches != nil {
			argsStart := strings.Index(line, matches[1])
			// Intercept -R directives to accumulate for post-loop merge
			argsTrimmed := strings.TrimSpace(matches[1])
			if strings.HasPrefix(argsTrimmed, "-R ") || strings.HasPrefix(argsTrimmed, "-R\t") {
				rVal := strings.TrimSpace(argsTrimmed[2:])
				// Strip surrounding quotes (common in LSF -R directives)
				rVal = strings.Trim(rVal, "\"'")
				rValues = append(rValues, rVal)
				column := argsStart + 1
				endColumn := argsStart + len(argsTrimmed) + 1
				rLocs = append(rLocs, ir.SourceLoc{
					Line:       lineNum,
					Column:     column,
					EndLine:    lineNum,
					EndColumn:  endColumn,
					ByteOffset: lineByteOffset + argsStart,
				})
			}
			p.parseDirectiveDetailed(result, matches[1], line, lineNum, argsStart, lineByteOffset)
			continue
		}

		// Cross-scheduler detection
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
						Message:    fmt.Sprintf("this looks like a %s directive -- did you mean #BSUB?", scheduler),
						RawValue:   trimmed,
						Suggestion: "Convert this directive to #BSUB format for LSF",
					})
					break
				}
			}
		}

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

	// Parse and merge accumulated -R resource requirements
	if len(rValues) > 0 {
		var parsedReqs []*ir.ResourceRequirement
		for i, rv := range rValues {
			loc := rLocs[i]
			if req, err := constraint.ParseLSFResourceReq(rv); err == nil {
				parsedReqs = append(parsedReqs, req)
			} else {
				result.AddDiagnostic(ir.ParseDiagnostic{
					Severity: ir.SeverityWarning,
					Location: loc,
					Field:    "ResourceReq",
					RawValue: rv,
					Message:  fmt.Sprintf("resource requirement parse failed: %v", err),
				})
			}
		}
		if len(parsedReqs) > 0 {
			spec.ResourceReq = constraint.MergeLSFResourceReqs(parsedReqs)
			result.RecordSuccess("ResourceReq", rLocs[0])
		}
	}

	// Derive NodeCount from span[ptile=N] or span[hosts=N] with total CPU count.
	if spec.ResourceReq != nil && spec.ResourceReq.Span != "" {
		spanVal := spec.ResourceReq.Span
		if strings.HasPrefix(spanVal, "ptile=") {
			if ptile, err := strconv.Atoi(strings.TrimPrefix(spanVal, "ptile=")); err == nil && ptile > 0 && spec.Resources.CpuCount > 0 {
				spec.Resources.NodeCount = spec.Resources.CpuCount / ptile
				if spec.Resources.NodeCount < 1 {
					spec.Resources.NodeCount = 1
				}
				spec.Resources.CpuCount = ptile
			}
		} else if strings.HasPrefix(spanVal, "hosts=") {
			if hosts, err := strconv.Atoi(strings.TrimPrefix(spanVal, "hosts=")); err == nil && hosts > 0 {
				spec.Resources.NodeCount = hosts
				if spec.Resources.CpuCount > 0 && hosts > 0 {
					spec.Resources.CpuCount = spec.Resources.CpuCount / hosts
					if spec.Resources.CpuCount < 1 {
						spec.Resources.CpuCount = 1
					}
				}
			}
		}
	}

	if !p.strict {
		p.setDefaultsDetailed(result)
	}

	// Detect scheduler-specific environment variables in the full script content.
	spec.DetectedVars = envvar.Detect(content, envvar.LSF)

	p.logger.Debug("parse detailed complete",
		"directives", len(spec.Directives),
		"errors", len(result.Errors()),
		"warnings", len(result.Warnings()),
		"info", len(result.Info()),
		"detected_vars", len(spec.DetectedVars),
	)

	return result, nil
}

// parseDirectiveDetailed parses a single #BSUB directive with error recovery.
func (p *lsfParser) parseDirectiveDetailed(result *ir.ParseResult, args, raw string, lineNum, argsStart int, lineByteOffset int) {
	spec := result.Spec
	args = strings.TrimSpace(args)
	parts := strings.Fields(args)
	if len(parts) == 0 {
		return
	}

	flag := parts[0]
	value := ""
	if len(parts) > 1 {
		value = strings.Join(parts[1:], " ")
	}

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
	for _, mapping := range lsfDirectives {
		if mapping.BSUBFlag == flag {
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
				Message:  "unknown or unsupported BSUB directive",
			})
		} else {
			spec.Extensions[flag] = value
		}
	}

	spec.Directives = append(spec.Directives, ir.Directive{
		Line:      lineNum,
		Column:    column,
		EndColumn: endColumn,
		Key:       flag,
		Value:     value,
		Raw:       raw,
		Explicit:  true,
	})
}

// applyMappingDetailed applies a directive mapping to the JobSpec fields,
// recording success or error in the ParseResult for each field.
func (p *lsfParser) applyMappingDetailed(result *ir.ParseResult, mapping DirectiveMapping, value string, loc ir.SourceLoc) {
	spec := result.Spec

	switch mapping.JobSpecField {
	case "JobName":
		if strings.Contains(value, "[") {
			name, arrSpec, err := ir.ParseLSFArraySpec(value)
			if err == nil {
				spec.JobName = name
				spec.ArraySpec = arrSpec
				spec.ArrayIndex = arrSpec.String()
				result.RecordSuccess("JobName", loc)
				result.RecordSuccess("ArraySpec", loc)
			} else {
				spec.JobName = value
				result.RecordSuccess("JobName", loc)
				result.AddDiagnostic(ir.ParseDiagnostic{
					Severity: ir.SeverityWarning,
					Location: loc,
					Field:    "ArraySpec",
					Message:  fmt.Sprintf("LSF -J value %q looks like array spec but failed to parse: %v", value, err),
				})
			}
		} else {
			spec.JobName = value
			result.RecordSuccess("JobName", loc)
		}
	case "Queue":
		spec.Queue = value
		result.RecordSuccess("Queue", loc)
	case "Account":
		spec.Account = value
		result.RecordSuccess("Account", loc)
	case "Resources.CpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.CpuCount = v
			result.RecordSuccess("Resources.CpuCount", loc)
		} else {
			result.RecordError(loc, "Resources.CpuCount", value,
				fmt.Sprintf("invalid integer for CPU count: %q", value))
		}
	case "Resources.Memory":
		// LSF -M specifies memory in MB by default; append "M" if purely numeric
		mem := value
		if _, err := strconv.Atoi(value); err == nil {
			mem = value + "M"
		}
		spec.Resources.Memory = mem
		result.RecordSuccess("Resources.Memory", loc)
	case "Resources.Walltime":
		dur, ok := parseTimeLimitDetailed(value)
		spec.Resources.Walltime = dur
		if !ok {
			result.RecordError(loc, "Resources.Walltime", value,
				fmt.Sprintf("invalid time format: %q", value))
		} else {
			result.RecordSuccess("Resources.Walltime", loc)
		}
	case "Resources.GpuCount":
		count, gpuErr := parseGPUDetailed(value)
		spec.Resources.GpuCount = count
		if gpuErr != "" {
			result.RecordError(loc, "Resources.GpuCount", value, gpuErr)
		} else {
			result.RecordSuccess("Resources.GpuCount", loc)
		}
	case "Constraints":
		spec.Constraints = value
		result.RecordSuccess("Constraints", loc)
	case "OutputFile":
		spec.OutputFile = translateLSFVars(value)
		result.RecordSuccess("OutputFile", loc)
	case "ErrorFile":
		spec.ErrorFile = translateLSFVars(value)
		result.RecordSuccess("ErrorFile", loc)
	case "MailUser":
		spec.MailUser = value
		result.RecordSuccess("MailUser", loc)
	case "MailType":
		if spec.MailType != "" {
			spec.MailType += ","
		}
		spec.MailType += value
		result.RecordSuccess("MailType", loc)
	case "Dependencies":
		spec.Dependencies = append(spec.Dependencies, value)
		result.RecordSuccess("Dependencies", loc)
		if depExpr, err := ParseLSFDependency(value); err == nil {
			if spec.DependencyExpr != nil {
				// AND-accumulate multiple -w lines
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
	case "WorkingDirectory":
		spec.WorkingDirectory = value
		result.RecordSuccess("WorkingDirectory", loc)
	case "Extensions.Exclusive":
		spec.Extensions["exclusive"] = true
		result.RecordSuccess("Extensions.Exclusive", loc)
	}
}

// parseTimeLimitDetailed converts LSF time formats to time.Duration.
// Returns the duration and whether parsing succeeded.
func parseTimeLimitDetailed(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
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
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			return 0, false
		}
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute, true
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

// translateLSFVars converts LSF-specific variable placeholders to shell variables.
// %J -> ${LSF_JOBID}, %I -> ${LSF_JOBINDEX}
func translateLSFVars(s string) string {
	s = strings.ReplaceAll(s, "%J", "${LSF_JOBID}")
	s = strings.ReplaceAll(s, "%I", "${LSF_JOBINDEX}")
	return s
}

// parseTimeLimit converts LSF time formats to time.Duration.
// Kept for backward compatibility.
func parseTimeLimit(s string) time.Duration {
	dur, _ := parseTimeLimitDetailed(s)
	return dur
}

// parseGPUDetailed parses LSF GPU specification.
// Returns GPU count and error message (empty if no error).
// LSF GPU values may be quoted: "num=4:mode=shared" or just a number.
func parseGPUDetailed(value string) (int, string) {
	value = strings.TrimSpace(value)
	// Remove surrounding quotes if present
	value = strings.Trim(value, "\"'")
	if strings.Contains(value, "num=") {
		parts := strings.Split(value, ":")
		for _, p := range parts {
			if strings.HasPrefix(p, "num=") {
				if n, err := strconv.Atoi(strings.TrimPrefix(p, "num=")); err == nil {
					return n, ""
				}
				return 1, fmt.Sprintf("invalid GPU num value in: %q", value)
			}
		}
	}
	if n, err := strconv.Atoi(value); err == nil {
		return n, ""
	}
	return 1, ""
}

// parseGPU parses LSF GPU specification.
// Kept for backward compatibility.
func parseGPU(value string) int {
	count, _ := parseGPUDetailed(value)
	return count
}

// setDefaultsDetailed sets permissive defaults and records them in the ParseResult.
func (p *lsfParser) setDefaultsDetailed(result *ir.ParseResult) {
	spec := result.Spec
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		result.RecordDefault("Resources.NodeCount")
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		result.RecordDefault("Resources.CpuCount")
	}
	if spec.Queue == "" {
		spec.Queue = "default"
		result.RecordDefault("Queue")
	}
}

// setDefaults sets permissive defaults for missing values.
// Kept for backward compatibility.
func (p *lsfParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
	}
	if spec.Queue == "" {
		spec.Queue = "default"
	}
}

// Detect analyzes the input to determine if this parser can handle it.
func (p *lsfParser) Detect(r io.Reader) (string, float64, []string, error) {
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
	bsubCount := 0
	var confidence float64
	var reasons []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#BSUB") {
			bsubCount++
			reasons = append(reasons, trimmed)
		}
	}

	if bsubCount == 0 {
		return "lsf", 0.0, []string{"no #BSUB directives found"}, nil
	}

	// Score based on directive count: 1→0.6, 3→0.8, 5+→0.9, 10+→0.95
	switch {
	case bsubCount >= 10:
		confidence = 0.95
	case bsubCount >= 5:
		confidence = 0.90
	case bsubCount >= 3:
		confidence = 0.80
	case bsubCount >= 1:
		confidence = 0.60
	}

	return "lsf", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
func (p *lsfParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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
	hasBSUB := false

	for _, line := range lines {
		if bsubRegex.MatchString(line) {
			hasBSUB = true
		}
	}

	if !hasBSUB {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "#BSUB",
			Message: "no #BSUB directives found in script",
		})
	}

	return validationErrors, nil
}
