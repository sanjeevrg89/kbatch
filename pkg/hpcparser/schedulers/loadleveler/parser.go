package loadleveler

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

// loadlevelerParser implements the parser.Parser and parser.DetailedParser interfaces
// for LoadLeveler job scripts.
type loadlevelerParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a loadlevelerParser during construction.
type Option func(*loadlevelerParser)

// WithStrict enables strict parsing mode.
func WithStrict() Option {
	return func(p *loadlevelerParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *loadlevelerParser) {
		p.logger = l
	}
}

// NewParser creates a new LoadLeveler parser with the given options.
func NewParser(opts ...Option) *loadlevelerParser {
	p := &loadlevelerParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *loadlevelerParser) Name() string {
	return "loadleveler"
}

// llRegex matches LoadLeveler # @ directive lines.
// Format: # @ key = value or # @ queue
var llRegex = regexp.MustCompile(`^\s*#\s*@\s+(.+)$`)

// otherSchedulerPrefixes maps comment prefixes from other schedulers
// to their scheduler names, for cross-scheduler detection diagnostics.
var otherSchedulerPrefixes = map[string]string{
	"#SBATCH": "Slurm",
	"#PBS":    "PBS",
	"#BSUB":   "LSF",
	"#$":      "Grid Engine",
}

// isNonDirectiveComment returns true if the line is a shell comment but NOT a # @ directive.
func isNonDirectiveComment(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(trimmed, "#") && !llRegex.MatchString(trimmed)
}

// Parse reads a LoadLeveler job script and returns a unified JobSpec.
// This method delegates to ParseDetailed internally and converts the result
// back to the original (spec, error) contract for backward compatibility.
func (p *loadlevelerParser) Parse(r io.Reader) (*ir.JobSpec, error) {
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

// ParseDetailed reads a LoadLeveler job script and returns a rich ParseResult with
// partial results, diagnostics, coverage, and optional source tracking.
func (p *loadlevelerParser) ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error) {
	popts := parser.ApplyParseOptions(opts...)

	spec := &ir.JobSpec{
		SourceScheduler: "loadleveler",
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

	p.logger.Debug("starting parse detailed", "scheduler", "loadleveler", "strict", p.strict, "source_tracking", popts.SourceTracking)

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

		if matches := llRegex.FindStringSubmatch(line); matches != nil {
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
						Message:    fmt.Sprintf("this looks like a %s directive -- did you mean # @?", scheduler),
						RawValue:   trimmed,
						Suggestion: "Convert this directive to # @ format for LoadLeveler",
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
	spec.DetectedVars = envvar.Detect(content, envvar.LoadLeveler)

	p.logger.Debug("parse detailed complete",
		"directives", len(spec.Directives),
		"errors", len(result.Errors()),
		"warnings", len(result.Warnings()),
		"info", len(result.Info()),
		"detected_vars", len(spec.DetectedVars),
	)

	return result, nil
}

// parseDirectiveDetailed parses a single # @ directive line with error recovery.
func (p *loadlevelerParser) parseDirectiveDetailed(result *ir.ParseResult, args, raw string, lineNum, argsStart int, lineByteOffset int) {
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

	// Handle bare "queue" directive (job step separator)
	if args == "queue" {
		// Track queue directive count for multi-step detection
		qCount := 1
		if existing, ok := spec.Extensions["queueDirectiveCount"].(int); ok {
			qCount = existing + 1
		}
		spec.Extensions["queueDirectiveCount"] = qCount

		if qCount > 1 {
			result.AddDiagnostic(ir.ParseDiagnostic{
				Severity: ir.SeverityInfo,
				Location: loc,
				Field:    "ArraySpec",
				Message:  "LoadLeveler multi-step job detected (multiple queue directives). Multi-step jobs are separate sequential steps, not array tasks. ArraySpec is not applicable.",
			})
		}

		spec.Directives = append(spec.Directives, ir.Directive{
			Line:      lineNum,
			Column:    column,
			EndColumn: endColumn,
			Key:       "queue",
			Value:     "",
			Raw:       raw,
			Explicit:  true,
		})
		return
	}

	// Parse key = value
	parts := strings.SplitN(args, "=", 2)
	if len(parts) != 2 {
		return
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	matched := false
	for _, mapping := range loadlevelerDirectives {
		if strings.EqualFold(mapping.LLKey, key) {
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
				Message:  "unknown or unsupported LoadLeveler directive",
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

// applyMappingDetailed applies a directive mapping to the JobSpec fields
// with error recovery, recording success/error in the ParseResult.
func (p *loadlevelerParser) applyMappingDetailed(result *ir.ParseResult, mapping DirectiveMapping, value string, loc ir.SourceLoc) {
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
	case "Resources.TasksPerNode":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.TasksPerNode = v
			spec.Extensions["tasksPerNode"] = v
			result.RecordSuccess("Resources.TasksPerNode", loc)
		} else {
			result.RecordError(loc, "Resources.TasksPerNode", value,
				fmt.Sprintf("invalid integer for tasks per node: %q", value))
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
	case "OutputFile":
		spec.OutputFile = translateLLVars(value)
		result.RecordSuccess("OutputFile", loc)
	case "ErrorFile":
		spec.ErrorFile = translateLLVars(value)
		result.RecordSuccess("ErrorFile", loc)
	case "MailUser":
		spec.MailUser = value
		result.RecordSuccess("MailUser", loc)
	case "MailType":
		spec.MailType = translateLLNotification(value)
		result.RecordSuccess("MailType", loc)
	case "Dependencies":
		spec.Dependencies = append(spec.Dependencies, value)
		result.RecordSuccess("Dependencies", loc)
		if depExpr, err := parseLLDependency(value); err == nil {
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
	case "WorkingDirectory":
		spec.WorkingDirectory = value
		result.RecordSuccess("WorkingDirectory", loc)
	case "Constraints":
		spec.Constraints = value
		result.RecordSuccess("Constraints", loc)
	case "Extensions.JobType":
		spec.Extensions["jobType"] = value
		result.RecordSuccess("Extensions.JobType", loc)
	case "Extensions.Network":
		spec.Extensions["network"] = value
		result.RecordSuccess("Extensions.Network", loc)
	}
}

// translateLLVars converts LoadLeveler variable references from $(VAR) to ${VAR}.
func translateLLVars(s string) string {
	// Convert $(VAR) to ${VAR} for shell compatibility
	result := strings.Builder{}
	i := 0
	for i < len(s) {
		if i+1 < len(s) && s[i] == '$' && s[i+1] == '(' {
			// Find the closing paren
			end := strings.Index(s[i:], ")")
			if end >= 0 {
				varName := s[i+2 : i+end]
				result.WriteString("${")
				result.WriteString(varName)
				result.WriteByte('}')
				i += end + 1
				continue
			}
		}
		result.WriteByte(s[i])
		i++
	}
	return result.String()
}

// translateLLNotification converts LoadLeveler notification values to standard mail types.
// LoadLeveler uses: always, never, start, complete, error
func translateLLNotification(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "always":
		return "BEGIN,END,FAIL"
	case "never":
		return ""
	case "start":
		return "BEGIN"
	case "complete":
		return "END"
	case "error":
		return "FAIL"
	default:
		return value
	}
}

// parseTimeLimitDetailed converts LoadLeveler time formats to time.Duration.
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

// parseTimeLimit converts LoadLeveler time formats to time.Duration.
// Kept for backward compatibility.
func parseTimeLimit(s string) time.Duration {
	dur, _ := parseTimeLimitDetailed(s)
	return dur
}

// parseLLDependency parses a LoadLeveler dependency value into a DependencyExpr.
// Format: "jobid:exitcode" or "jobid", comma-separated for multiple clauses.
// Exit code 0 -> DepAfterOK; nonzero N -> DepAfterFail with ExitCode N; absent -> DepAfterAny.
func parseLLDependency(raw string) (*ir.DependencyExpr, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty dependency expression")
	}
	clauses := strings.Split(raw, ",")
	leaves := make([]*ir.DependencyExpr, 0, len(clauses))
	for _, clause := range clauses {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		parts := strings.SplitN(clause, ":", 2)
		jobID := strings.TrimSpace(parts[0])
		if jobID == "" {
			continue
		}
		leaf := &ir.DependencyExpr{Targets: []string{jobID}}
		if len(parts) == 2 {
			exitStr := strings.TrimSpace(parts[1])
			exitCode, err := strconv.Atoi(exitStr)
			if err != nil {
				return nil, fmt.Errorf("invalid exit code %q in dependency clause %q", exitStr, clause)
			}
			if exitCode == 0 {
				leaf.Type = ir.DepAfterOK
			} else {
				leaf.Type = ir.DepAfterFail
				leaf.ExitCode = exitCode
			}
		} else {
			leaf.Type = ir.DepAfterAny
		}
		leaves = append(leaves, leaf)
	}
	if len(leaves) == 0 {
		return nil, fmt.Errorf("no valid dependency clauses in %q", raw)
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

// setDefaultsDetailed sets permissive defaults and records them in the ParseResult.
func (p *loadlevelerParser) setDefaultsDetailed(result *ir.ParseResult) {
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

// setDefaults sets permissive defaults for missing values.
// Kept for backward compatibility.
func (p *loadlevelerParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
	}
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
func (p *loadlevelerParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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
	hasLL := false
	hasQueue := false

	for _, line := range lines {
		if llRegex.MatchString(line) {
			hasLL = true
			if strings.Contains(line, "queue") {
				hasQueue = true
			}
		}
	}

	if !hasLL {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "# @",
			Message: "no # @ directives found in script",
		})
	}

	if hasLL && !hasQueue {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "queue",
			Message: "missing required 'queue' directive",
		})
	}

	return validationErrors, nil
}
