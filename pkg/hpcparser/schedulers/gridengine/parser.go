package gridengine

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/envvar"
	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
)

// gridengineParser implements the parser.Parser and parser.DetailedParser interfaces
// for Grid Engine job scripts.
type gridengineParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a gridengineParser during construction.
type Option func(*gridengineParser)

// WithStrict enables strict parsing mode.
func WithStrict() Option {
	return func(p *gridengineParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *gridengineParser) {
		p.logger = l
	}
}

// NewParser creates a new Grid Engine parser with the given options.
func NewParser(opts ...Option) *gridengineParser {
	p := &gridengineParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *gridengineParser) Name() string {
	return "gridengine"
}

// geRegex matches #$ directive lines used by Grid Engine.
var geRegex = regexp.MustCompile(`^\s*#\$\s+(.+)$`)

// otherSchedulerPrefixes maps comment prefixes from other schedulers
// to their scheduler names, for cross-scheduler detection diagnostics.
var otherSchedulerPrefixes = map[string]string{
	"#SBATCH": "Slurm",
	"#PBS":    "PBS",
	"#BSUB":   "LSF",
	"#@":      "LoadLeveler",
}

// isNonDirectiveComment returns true if the line is a shell comment but NOT a #$ directive.
func isNonDirectiveComment(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#$")
}

// Parse reads a Grid Engine job script and returns a unified JobSpec.
// This method delegates to ParseDetailed internally and converts the result
// back to the original (spec, error) contract for backward compatibility.
func (p *gridengineParser) Parse(r io.Reader) (*ir.JobSpec, error) {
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

// ParseDetailed reads a Grid Engine job script and returns a rich ParseResult with
// partial results, diagnostics, coverage, and optional source tracking.
func (p *gridengineParser) ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error) {
	popts := parser.ApplyParseOptions(opts...)

	spec := &ir.JobSpec{
		SourceScheduler: "gridengine",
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

	p.logger.Debug("starting parse detailed", "scheduler", "gridengine", "strict", p.strict, "source_tracking", popts.SourceTracking)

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
		byteOffset += len(line) + 1

		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		if matches := geRegex.FindStringSubmatch(line); matches != nil {
			argsStart := strings.Index(line, matches[1])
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
						Message:    fmt.Sprintf("this looks like a %s directive -- did you mean #$?", scheduler),
						RawValue:   trimmed,
						Suggestion: "Convert this directive to #$ format for Grid Engine",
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

	// Merge -tc throttle into ArraySpec if both are present.
	if spec.ArraySpec != nil {
		if tc, ok := spec.Extensions["array_throttle"]; ok {
			if tcVal, ok := tc.(int); ok && tcVal > 0 {
				spec.ArraySpec.Throttle = tcVal
			}
		}
	}

	if !p.strict {
		p.setDefaultsDetailed(result)
	}

	// Detect scheduler-specific environment variables in the full script content.
	spec.DetectedVars = envvar.Detect(content, envvar.GridEngine)

	p.logger.Debug("parse detailed complete",
		"directives", len(spec.Directives),
		"errors", len(result.Errors()),
		"warnings", len(result.Warnings()),
		"info", len(result.Info()),
		"detected_vars", len(spec.DetectedVars),
	)

	return result, nil
}

// parseDirectiveDetailed parses a single #$ directive with error recovery.
func (p *gridengineParser) parseDirectiveDetailed(result *ir.ParseResult, args, raw string, lineNum, argsStart int, lineByteOffset int) {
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
	for _, mapping := range gridengineDirectives {
		if mapping.GEFlag == flag {
			matched = true
			switch mapping.Parser {
			case "pe":
				p.parsePEDetailed(result, value, loc)
			case "resource_list":
				p.parseResourceListDetailed(result, value, loc)
			case "cwd":
				spec.WorkingDirectory = "."
				spec.Extensions["cwd"] = true
				result.RecordSuccess("WorkingDirectory", loc)
			default:
				p.applyMappingDetailed(result, mapping, value, loc)
			}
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
				Message:  "unknown or unsupported Grid Engine directive",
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

// parsePEDetailed parses Grid Engine parallel environment specification with error recovery.
func (p *gridengineParser) parsePEDetailed(result *ir.ParseResult, value string, loc ir.SourceLoc) {
	spec := result.Spec
	parts := strings.Fields(value)
	if len(parts) < 2 {
		result.RecordError(loc, "Resources", value,
			fmt.Sprintf("parallel environment requires name and slot count: %q", value))
		return
	}
	envName := strings.ToLower(parts[0])
	slots, err := strconv.Atoi(parts[1])
	if err != nil {
		result.RecordError(loc, "Resources", value,
			fmt.Sprintf("invalid slot count in parallel environment: %q", parts[1]))
		return
	}

	spec.Extensions["parallelEnvironment"] = envName
	spec.Extensions["slots"] = slots

	switch {
	case strings.Contains(envName, "smp") || strings.Contains(envName, "threads"):
		spec.Resources.NodeCount = 1
		spec.Resources.CpuCount = slots
		result.RecordSuccess("Resources.NodeCount", loc)
		result.RecordSuccess("Resources.CpuCount", loc)
	case strings.Contains(envName, "mpi") || strings.Contains(envName, "orte"):
		spec.Resources.NodeCount = slots
		spec.Resources.CpuCount = 1
		result.RecordSuccess("Resources.NodeCount", loc)
		result.RecordSuccess("Resources.CpuCount", loc)
	default:
		spec.Resources.NodeCount = 1
		spec.Resources.CpuCount = slots
		result.RecordSuccess("Resources.NodeCount", loc)
		result.RecordSuccess("Resources.CpuCount", loc)
	}
}

// parseResourceListDetailed parses Grid Engine -l resource specifications with error recovery.
func (p *gridengineParser) parseResourceListDetailed(result *ir.ParseResult, value string, loc ir.SourceLoc) {
	spec := result.Spec
	parts := strings.Split(value, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		val := strings.TrimSpace(kv[1])

		switch key {
		case "h_rt", "s_rt":
			dur, ok := parseTimeLimitDetailed(val)
			spec.Resources.Walltime = dur
			if !ok {
				result.RecordError(loc, "Resources.Walltime", val,
					fmt.Sprintf("invalid time format: %q", val))
			} else {
				result.RecordSuccess("Resources.Walltime", loc)
			}
		case "mem_free", "h_vmem", "s_vmem":
			spec.Resources.Memory = val
			result.RecordSuccess("Resources.Memory", loc)
		case "gpu", "ngpus":
			if n, err := strconv.Atoi(val); err == nil {
				spec.Resources.GpuCount = n
				result.RecordSuccess("Resources.GpuCount", loc)
			} else {
				result.RecordError(loc, "Resources.GpuCount", val,
					fmt.Sprintf("invalid GPU count: %q", val))
			}
		default:
			spec.Extensions[key] = val
		}
	}
}

// applyMappingDetailed applies a simple directive mapping to JobSpec with recording.
func (p *gridengineParser) applyMappingDetailed(result *ir.ParseResult, mapping DirectiveMapping, value string, loc ir.SourceLoc) {
	spec := result.Spec

	switch mapping.JobSpecField {
	case "JobName":
		spec.JobName = value
		result.RecordSuccess("JobName", loc)
	case "Queue":
		spec.Queue = value
		result.RecordSuccess("Queue", loc)
	case "Account":
		spec.Account = value
		result.RecordSuccess("Account", loc)
	case "OutputFile":
		spec.OutputFile = value
		result.RecordSuccess("OutputFile", loc)
	case "ErrorFile":
		spec.ErrorFile = value
		result.RecordSuccess("ErrorFile", loc)
	case "MailUser":
		spec.MailUser = value
		result.RecordSuccess("MailUser", loc)
	case "MailType":
		spec.MailType = translateGEMailType(value)
		result.RecordSuccess("MailType", loc)
	case "Dependencies":
		targets := strings.Split(value, ",")
		for i, t := range targets {
			targets[i] = strings.TrimSpace(t)
		}
		spec.Dependencies = append(spec.Dependencies, targets...)
		result.RecordSuccess("Dependencies", loc)
		if depExpr, err := parseSGEDependency(value); err == nil {
			if spec.DependencyExpr != nil {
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
	case "Extensions.ArrayThrottle":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Extensions["array_throttle"] = v
			result.RecordSuccess("Extensions.ArrayThrottle", loc)
		} else {
			result.RecordError(loc, "Extensions.ArrayThrottle", value,
				fmt.Sprintf("invalid integer for array throttle: %q", value))
		}
	}
}

// parseTimeLimitDetailed converts Grid Engine time format (HH:MM:SS) to time.Duration.
// Returns the duration and whether parsing succeeded.
func parseTimeLimitDetailed(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	parts := strings.Split(s, ":")
	switch len(parts) {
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

// translateGEMailType converts Grid Engine mail type codes to standard names.
// Grid Engine uses single-character codes: b=begin, e=end, a=abort/fail, s=suspend, n=none.
func translateGEMailType(code string) string {
	code = strings.TrimSpace(code)
	if code == "n" || code == "" {
		return ""
	}
	var parts []string
	for _, c := range code {
		switch c {
		case 'b':
			parts = append(parts, "BEGIN")
		case 'e':
			parts = append(parts, "END")
		case 'a':
			parts = append(parts, "FAIL")
		case 's':
			parts = append(parts, "SUSPEND")
		}
	}
	return strings.Join(parts, ",")
}

// parseTimeLimit converts Grid Engine time format (HH:MM:SS) to time.Duration.
// Kept for backward compatibility.
func parseTimeLimit(s string) time.Duration {
	dur, _ := parseTimeLimitDetailed(s)
	return dur
}

// setDefaultsDetailed sets permissive defaults and records them in the ParseResult.
func (p *gridengineParser) setDefaultsDetailed(result *ir.ParseResult) {
	spec := result.Spec
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		result.RecordDefault("Resources.NodeCount")
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		result.RecordDefault("Resources.CpuCount")
	}
}

// parseSGEDependency parses a Grid Engine -hold_jid value into a DependencyExpr.
// SGE only has hold_jid which maps to DepAfterOK semantics. Targets are
// comma-separated job names or IDs; wildcard "*" is a valid literal target.
func parseSGEDependency(raw string) (*ir.DependencyExpr, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty dependency expression")
	}
	parts := strings.Split(raw, ",")
	targets := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			targets = append(targets, t)
		}
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no valid targets in dependency expression %q", raw)
	}
	return &ir.DependencyExpr{
		Type:    ir.DepAfterOK,
		Targets: targets,
		Raw:     raw,
	}, nil
}

// setDefaults sets permissive defaults for missing values.
// Kept for backward compatibility.
func (p *gridengineParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
	}
}

// Detect analyzes the input to determine if this parser can handle it.
func (p *gridengineParser) Detect(r io.Reader) (string, float64, []string, error) {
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
	geCount := 0
	var confidence float64
	var reasons []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#$") {
			geCount++
			reasons = append(reasons, trimmed)
		}
	}

	if geCount == 0 {
		return "gridengine", 0.0, []string{"no #$ directives found"}, nil
	}

	// Score based on directive count: 1→0.6, 3→0.8, 5+→0.9, 10+→0.95
	switch {
	case geCount >= 10:
		confidence = 0.95
	case geCount >= 5:
		confidence = 0.90
	case geCount >= 3:
		confidence = 0.80
	case geCount >= 1:
		confidence = 0.60
	}

	return "gridengine", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
func (p *gridengineParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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
	hasGE := false

	for _, line := range lines {
		if geRegex.MatchString(line) {
			hasGE = true
		}
	}

	if !hasGE {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "#$",
			Message: "no #$ directives found in script",
		})
	}

	return validationErrors, nil
}
