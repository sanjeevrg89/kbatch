package symphony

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

// symphonyParser implements the parser.Parser and parser.DetailedParser interfaces
// for IBM Spectrum Symphony job scripts.
type symphonyParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a symphonyParser during construction.
type Option func(*symphonyParser)

// WithStrict enables strict parsing mode.
func WithStrict() Option {
	return func(p *symphonyParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *symphonyParser) {
		p.logger = l
	}
}

// NewParser creates a new Symphony parser with the given options.
func NewParser(opts ...Option) *symphonyParser {
	p := &symphonyParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *symphonyParser) Name() string {
	return "symphony"
}

// symRegex matches #SYM directive lines.
// Format: #SYM key = value  or  #SYM key value
var symRegex = regexp.MustCompile(`^\s*#SYM\s+(.+)$`)

// soamsubRegex matches soamsub command invocations in script body.
var soamsubRegex = regexp.MustCompile(`soamsub\s+(.+)`)

// otherSchedulerPrefixes maps comment prefixes from other schedulers
// to their scheduler names, for cross-scheduler detection diagnostics.
var otherSchedulerPrefixes = map[string]string{
	"#SBATCH": "Slurm",
	"#PBS":    "PBS",
	"#BSUB":   "LSF",
	"#$":      "Grid Engine",
	"# @":     "LoadLeveler",
}

// isNonDirectiveComment returns true if the line is a shell comment but NOT a #SYM directive.
func isNonDirectiveComment(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#SYM")
}

// Parse reads a Symphony job script and returns a unified JobSpec.
func (p *symphonyParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	result, err := p.ParseDetailed(r)
	if err != nil {
		return nil, err
	}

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

// ParseDetailed reads a Symphony job script and returns a rich ParseResult.
func (p *symphonyParser) ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error) {
	popts := parser.ApplyParseOptions(opts...)

	spec := &ir.JobSpec{
		SourceScheduler: "symphony",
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

	p.logger.Debug("starting parse detailed", "scheduler", "symphony", "strict", p.strict, "source_tracking", popts.SourceTracking)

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

		// Parse #SYM directives
		if matches := symRegex.FindStringSubmatch(line); matches != nil {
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
						Message:    fmt.Sprintf("this looks like a %s directive -- did you mean #SYM?", scheduler),
						RawValue:   trimmed,
						Suggestion: "Convert this directive to #SYM format for Symphony",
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

	if !p.strict {
		p.setDefaultsDetailed(result)
	}

	// Detect scheduler-specific environment variables in the full script content.
	spec.DetectedVars = envvar.Detect(content, envvar.Symphony)

	p.logger.Debug("parse detailed complete",
		"directives", len(spec.Directives),
		"errors", len(result.Errors()),
		"warnings", len(result.Warnings()),
		"info", len(result.Info()),
		"detected_vars", len(spec.DetectedVars),
	)

	return result, nil
}

// parseDirectiveDetailed parses a single #SYM directive line.
func (p *symphonyParser) parseDirectiveDetailed(result *ir.ParseResult, args, raw string, lineNum, argsStart int, lineByteOffset int) {
	spec := result.Spec
	args = strings.TrimSpace(args)

	column := argsStart + 1
	endColumn := argsStart + len(args) + 1
	loc := ir.SourceLoc{
		Line:       lineNum,
		Column:     column,
		EndLine:    lineNum,
		EndColumn:  endColumn,
		ByteOffset: lineByteOffset + argsStart,
	}

	// Parse key = value or key value
	var key, value string
	if parts := strings.SplitN(args, "=", 2); len(parts) == 2 {
		key = strings.TrimSpace(parts[0])
		value = strings.TrimSpace(parts[1])
	} else {
		fields := strings.Fields(args)
		if len(fields) >= 2 {
			key = fields[0]
			value = strings.Join(fields[1:], " ")
		} else if len(fields) == 1 {
			key = fields[0]
			value = ""
		} else {
			return
		}
	}

	matched := false
	for _, mapping := range symphonyDirectives {
		if strings.EqualFold(mapping.SymKey, key) {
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
				Field:    key,
				RawValue: raw,
				Message:  "unknown or unsupported Symphony directive",
			})
		} else {
			spec.Extensions[key] = value
		}
	}

	spec.Directives = append(spec.Directives, ir.Directive{
		Line:      lineNum,
		Column:    column,
		EndColumn: endColumn,
		Key:       key,
		Value:     value,
		Raw:       raw,
		Explicit:  true,
	})
}

// applyMappingDetailed applies a directive mapping to the JobSpec fields.
func (p *symphonyParser) applyMappingDetailed(result *ir.ParseResult, mapping DirectiveMapping, value string, loc ir.SourceLoc) {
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
	case "Resources.NodeCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.NodeCount = v
			result.RecordSuccess("Resources.NodeCount", loc)
		} else {
			result.RecordError(loc, "Resources.NodeCount", value,
				fmt.Sprintf("invalid integer for host count: %q", value))
		}
	case "Resources.CpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.CpuCount = v
			result.RecordSuccess("Resources.CpuCount", loc)
		} else {
			result.RecordError(loc, "Resources.CpuCount", value,
				fmt.Sprintf("invalid integer for slot count: %q", value))
		}
	case "Resources.GpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.GpuCount = v
			result.RecordSuccess("Resources.GpuCount", loc)
		} else {
			result.RecordError(loc, "Resources.GpuCount", value,
				fmt.Sprintf("invalid integer for GPU count: %q", value))
		}
	case "Resources.Walltime":
		dur, ok := parseTimeLimitDetailed(value)
		spec.Resources.Walltime = dur
		if !ok {
			result.RecordError(loc, "Resources.Walltime", value,
				fmt.Sprintf("invalid time format: %q", value))
		} else {
			result.RecordSuccess("Resources.Walltime", loc)
		}
	case "Resources.Memory":
		spec.Resources.Memory = value
		result.RecordSuccess("Resources.Memory", loc)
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
	default:
		// Extensions fields
		if strings.HasPrefix(mapping.JobSpecField, "Extensions.") {
			extKey := strings.TrimPrefix(mapping.JobSpecField, "Extensions.")
			switch mapping.Parser {
			case "int":
				if v, err := strconv.Atoi(value); err == nil {
					spec.Extensions[extKey] = v
					result.RecordSuccess(mapping.JobSpecField, loc)
				} else {
					result.RecordError(loc, mapping.JobSpecField, value,
						fmt.Sprintf("invalid integer for %s: %q", extKey, value))
				}
			case "bool":
				spec.Extensions[extKey] = true
				result.RecordSuccess(mapping.JobSpecField, loc)
			default:
				spec.Extensions[extKey] = value
				result.RecordSuccess(mapping.JobSpecField, loc)
			}
		}
	}
}

// Detect analyzes the input to determine if this parser can handle it.
func (p *symphonyParser) Detect(r io.Reader) (scheduler string, confidence float64, reasons []string, err error) {
	content, err := io.ReadAll(io.LimitReader(r, ir.MaxScriptSize+1))
	if err != nil {
		return "symphony", 0, nil, err
	}
	if len(content) > ir.MaxScriptSize {
		return "symphony", 0, nil, ir.ErrScriptTooLarge
	}

	text := string(content)
	lines := strings.Split(text, "\n")

	symCount := 0
	soamCount := 0
	totalLines := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		totalLines++

		if strings.HasPrefix(trimmed, "#SYM") {
			symCount++
		}
		if strings.Contains(trimmed, "soamsub") || strings.Contains(trimmed, "soamview") ||
			strings.Contains(trimmed, "soamkill") {
			soamCount++
		}
	}

	if symCount == 0 && soamCount == 0 {
		return "symphony", 0, nil, nil
	}

	if symCount > 0 {
		// Score based on directive count: 1→0.6, 3→0.8, 5+→0.9, 10+→0.95
		switch {
		case symCount >= 10:
			confidence = 0.95
		case symCount >= 5:
			confidence = 0.90
		case symCount >= 3:
			confidence = 0.80
		case symCount >= 1:
			confidence = 0.60
		}
		reasons = append(reasons, fmt.Sprintf("found %d #SYM directive(s)", symCount))
	}

	if soamCount > 0 {
		soamConf := float64(soamCount) * 0.3
		if soamConf > 0.6 {
			soamConf = 0.6
		}
		if soamConf > confidence {
			confidence = soamConf
		}
		reasons = append(reasons, fmt.Sprintf("found %d soam command(s)", soamCount))
	}

	return "symphony", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic issues without producing a JobSpec.
func (p *symphonyParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
	result, err := p.ParseDetailed(r)
	if err != nil {
		return nil, err
	}

	var validationErrors []hpcerrors.ValidationError
	for _, d := range result.Diagnostics {
		if d.Severity == ir.SeverityError || d.Severity == ir.SeverityWarning {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    d.Location.Line,
				Field:   d.Field,
				Message: d.Message,
			})
		}
	}

	return validationErrors, nil
}

// setDefaultsDetailed sets permissive defaults for missing fields.
func (p *symphonyParser) setDefaultsDetailed(result *ir.ParseResult) {
	spec := result.Spec
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
	}
}

// parseTimeLimitDetailed parses time formats: HH:MM:SS, HH:MM, MM, D-HH:MM:SS
func parseTimeLimitDetailed(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}

	// D-HH:MM:SS format
	if idx := strings.Index(s, "-"); idx > 0 {
		days, err := strconv.Atoi(s[:idx])
		if err != nil {
			return 0, false
		}
		rest := s[idx+1:]
		dur, ok := parseHMS(rest)
		if !ok {
			return 0, false
		}
		return time.Duration(days)*24*time.Hour + dur, true
	}

	return parseHMS(s)
}

// parseHMS parses HH:MM:SS, HH:MM, or MM formats.
func parseHMS(s string) (time.Duration, bool) {
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 3:
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		sec, err3 := strconv.Atoi(parts[2])
		if err1 != nil || err2 != nil || err3 != nil {
			return 0, false
		}
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second, true
	case 2:
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			return 0, false
		}
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute, true
	case 1:
		m, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, false
		}
		return time.Duration(m) * time.Minute, true
	default:
		return 0, false
	}
}
