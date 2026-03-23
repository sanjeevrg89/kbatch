// Package htcondor provides an HTCondor scheduler parser implementing the hpcparser.Parser interface.
// This package parses HTCondor submit files (.sub, .condor) and DAGMan workflow files (.dag),
// producing scheduler-agnostic JobSpec structures.
package htcondor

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

// htcondorParser implements the parser.Parser and parser.DetailedParser interfaces
// for HTCondor submit files.
type htcondorParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a htcondorParser during construction.
type Option func(*htcondorParser)

// WithStrict enables strict parsing mode (errors on unknown directives).
func WithStrict() Option {
	return func(p *htcondorParser) {
		p.strict = true
	}
}

// WithLogger sets a custom logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *htcondorParser) {
		p.logger = l
	}
}

// NewParser creates a new HTCondor parser with the given options.
func NewParser(opts ...Option) *htcondorParser {
	p := &htcondorParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *htcondorParser) Name() string {
	return "htcondor"
}

// keyValuePairRegex matches HTCondor key=value syntax.
// HTCondor keys are case-insensitive. Values may be quoted or unquoted.
// Examples: executable = myprogram, output="result.txt", arguments = -v -i input.dat
var keyValuePairRegex = regexp.MustCompile(`(?i)^\s*(\w+)\s*=\s*(.+)$`)

// queueRegex matches HTCondor queue command variants.
// Examples: queue, queue 10, queue var in (a b c), queue matching files *.dat
var queueRegex = regexp.MustCompile(`(?i)^\s*queue\s*(.*)$`)

// commentRegex matches HTCondor comments (lines starting with #).
var commentRegex = regexp.MustCompile(`^\s*#`)

// Parse reads an HTCondor submit file and returns a unified JobSpec.
// HTCondor submit files use ClassAd key=value syntax, not shell script directives.
// The ScriptBody is left empty for HTCondor - executable and arguments are stored in Extensions.
// This method delegates to ParseDetailed internally and converts the result
// back to the original (spec, error) contract for backward compatibility.
func (p *htcondorParser) Parse(r io.Reader) (*ir.JobSpec, error) {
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

// ParseDetailed reads an HTCondor submit file and returns a rich ParseResult with
// partial results, diagnostics, coverage, and optional source tracking.
// HTCondor uses key=value format (no comment-prefix directives), so no cross-scheduler
// detection is performed.
func (p *htcondorParser) ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error) {
	popts := parser.ApplyParseOptions(opts...)

	spec := &ir.JobSpec{
		SourceScheduler: "htcondor",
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

	p.logger.Debug("starting parse detailed", "scheduler", "htcondor", "strict", p.strict, "source_tracking", popts.SourceTracking)

	// Read all content to check for DAGMan format.
	// Use LimitReader to prevent denial-of-service via memory exhaustion.
	content, err := io.ReadAll(io.LimitReader(r, ir.MaxScriptSize+1))
	if err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input",
			Err:     err,
		}
	}
	if len(content) > ir.MaxScriptSize {
		return nil, ir.ErrScriptTooLarge
	}

	text := string(content)

	// Check if this is a DAGMan workflow file
	if IsDAGManFile(text) {
		dagSpec, dagErr := ParseDAG(strings.NewReader(text))
		if dagErr != nil {
			return nil, dagErr
		}
		result.Spec = dagSpec
		return result, nil
	}

	// Parse as regular submit file
	scanner := bufio.NewScanner(strings.NewReader(text))
	lineNum := 0
	byteOffset := 0
	queueCount := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		lineByteOffset := byteOffset
		byteOffset += len(line) + 1

		// Skip empty lines and comments
		if trimmed == "" || commentRegex.MatchString(trimmed) {
			continue
		}

		// Handle queue command
		if matches := queueRegex.FindStringSubmatch(trimmed); matches != nil {
			queueCount++
			queueArgs := matches[1]
			column := 1
			endColumn := len(trimmed) + 1
			loc := ir.SourceLoc{
				Line:       lineNum,
				Column:     column,
				EndLine:    lineNum,
				EndColumn:  endColumn,
				ByteOffset: lineByteOffset,
			}
			p.parseQueueCommandDetailed(result, queueArgs, lineNum, loc)
			continue
		}

		// Parse key=value pairs
		if matches := keyValuePairRegex.FindStringSubmatch(trimmed); matches != nil {
			key := strings.ToLower(matches[1])
			value := p.unquoteValue(strings.TrimSpace(matches[2]))

			// Compute source location for the key=value pair
			column := 1
			endColumn := len(trimmed) + 1
			loc := ir.SourceLoc{
				Line:       lineNum,
				Column:     column,
				EndLine:    lineNum,
				EndColumn:  endColumn,
				ByteOffset: lineByteOffset,
			}

			p.parseKeyValueDetailed(result, key, value, line, lineNum, loc)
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

	// HTCondor: ScriptBody is left empty (not shell scripts)
	spec.ScriptBody = ""

	// Store queue count in Extensions
	if queueCount > 0 {
		spec.Extensions["queueCount"] = queueCount
	}

	// Map universe to workload type
	if universe, ok := spec.Extensions["universe"].(string); ok {
		u := ParseUniverse(universe)
		workload := mapUniverseToWorkload(u)
		spec.Extensions["workloadType"] = workload.String()
	}

	// Set permissive defaults with explicit=false (only in permissive mode)
	if !p.strict {
		p.setDefaultsDetailed(result)
	}

	// Detect scheduler-specific environment variables in the full submit file content.
	spec.DetectedVars = envvar.Detect(text, envvar.HTCondor)

	p.logger.Debug("parse detailed complete",
		"directives", len(spec.Directives),
		"errors", len(result.Errors()),
		"warnings", len(result.Warnings()),
		"info", len(result.Info()),
		"detected_vars", len(spec.DetectedVars),
	)

	return result, nil
}

// parseKeyValueDetailed parses a single key=value pair with error recovery.
func (p *htcondorParser) parseKeyValueDetailed(result *ir.ParseResult, key, value, raw string, lineNum int, loc ir.SourceLoc) {
	spec := result.Spec
	matched := false

	for _, mapping := range htcondorDirectives {
		if strings.EqualFold(mapping.HTCondorKey, key) {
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
				Message:  "unknown or unsupported HTCondor directive",
			})
		} else {
			spec.Extensions[key] = value
		}
	}

	// Always add to Directives for provenance
	spec.Directives = append(spec.Directives, ir.Directive{
		Line:      lineNum,
		Column:    loc.Column,
		EndColumn: loc.EndColumn,
		Key:       key,
		Value:     value,
		Raw:       raw,
		Explicit:  true,
	})
}

// applyMappingDetailed applies a directive mapping to the JobSpec with error recovery.
func (p *htcondorParser) applyMappingDetailed(result *ir.ParseResult, mapping DirectiveMapping, value string, loc ir.SourceLoc) {
	spec := result.Spec

	switch mapping.JobSpecField {
	// Resources
	case "Resources.CpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.CpuCount = v
			result.RecordSuccess("Resources.CpuCount", loc)
		} else {
			result.RecordError(loc, "Resources.CpuCount", value,
				fmt.Sprintf("invalid integer for CPU count: %q", value))
		}
	case "Resources.Memory":
		spec.Resources.Memory = value
		result.RecordSuccess("Resources.Memory", loc)
	case "Resources.GpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.GpuCount = v
			result.RecordSuccess("Resources.GpuCount", loc)
		} else {
			result.RecordError(loc, "Resources.GpuCount", value,
				fmt.Sprintf("invalid integer for GPU count: %q", value))
		}

	// Job identification
	case "JobName":
		spec.JobName = value
		result.RecordSuccess("JobName", loc)

	// Output and error files
	case "OutputFile":
		spec.OutputFile = value
		result.RecordSuccess("OutputFile", loc)
	case "ErrorFile":
		spec.ErrorFile = value
		result.RecordSuccess("ErrorFile", loc)

	// Working directory
	case "WorkingDirectory":
		spec.WorkingDirectory = value
		result.RecordSuccess("WorkingDirectory", loc)

	// Account
	case "Account":
		spec.Account = value
		result.RecordSuccess("Account", loc)

	// Constraints
	case "Constraints":
		spec.Constraints = value
		result.RecordSuccess("Constraints", loc)

	// Email
	case "MailUser":
		spec.MailUser = value
		result.RecordSuccess("MailUser", loc)
	case "MailType":
		spec.MailType = value
		result.RecordSuccess("MailType", loc)

	// Environment
	case "Environment":
		p.parseEnvironment(spec, value)
		result.RecordSuccess("Environment", loc)

	// Extensions
	case "Extensions.Executable":
		spec.Extensions["executable"] = value
		result.RecordSuccess("Extensions.Executable", loc)
	case "Extensions.Arguments":
		spec.Extensions["arguments"] = value
		result.RecordSuccess("Extensions.Arguments", loc)
	case "Extensions.Universe":
		spec.Extensions["universe"] = strings.ToLower(value)
		result.RecordSuccess("Extensions.Universe", loc)
	case "Extensions.LogFile":
		spec.Extensions["logFile"] = value
		result.RecordSuccess("Extensions.LogFile", loc)
	case "Extensions.RequestDisk":
		spec.Extensions["requestDisk"] = value
		result.RecordSuccess("Extensions.RequestDisk", loc)
	case "Extensions.Rank":
		spec.Extensions["rank"] = value
		result.RecordSuccess("Extensions.Rank", loc)
	case "Extensions.ShouldTransferFiles":
		spec.Extensions["shouldTransferFiles"] = value
		result.RecordSuccess("Extensions.ShouldTransferFiles", loc)
	case "Extensions.WhenToTransferOutput":
		spec.Extensions["whenToTransferOutput"] = value
		result.RecordSuccess("Extensions.WhenToTransferOutput", loc)
	case "Extensions.TransferInputFiles":
		spec.Extensions["transferInputFiles"] = value
		result.RecordSuccess("Extensions.TransferInputFiles", loc)
	case "Extensions.TransferOutputFiles":
		spec.Extensions["transferOutputFiles"] = value
		result.RecordSuccess("Extensions.TransferOutputFiles", loc)
	case "Extensions.TransferOutputRemaps":
		spec.Extensions["transferOutputRemaps"] = value
		result.RecordSuccess("Extensions.TransferOutputRemaps", loc)
	case "Extensions.PeriodicHold":
		spec.Extensions["periodicHold"] = value
		result.RecordSuccess("Extensions.PeriodicHold", loc)
	case "Extensions.PeriodicRelease":
		spec.Extensions["periodicRelease"] = value
		result.RecordSuccess("Extensions.PeriodicRelease", loc)
	case "Extensions.PeriodicRemove":
		spec.Extensions["periodicRemove"] = value
		result.RecordSuccess("Extensions.PeriodicRemove", loc)
	case "Extensions.MaxRetries":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Extensions["maxRetries"] = v
			result.RecordSuccess("Extensions.MaxRetries", loc)
		} else {
			result.RecordError(loc, "Extensions.MaxRetries", value,
				fmt.Sprintf("invalid integer for max retries: %q", value))
		}
	case "Extensions.Priority":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Extensions["priority"] = v
			result.RecordSuccess("Extensions.Priority", loc)
		} else {
			result.RecordError(loc, "Extensions.Priority", value,
				fmt.Sprintf("invalid integer for priority: %q", value))
		}
	case "Extensions.ContainerImage":
		spec.Extensions["containerImage"] = value
		result.RecordSuccess("Extensions.ContainerImage", loc)
	}
}

// parseQueueCommandDetailed handles the various queue command variants with error recovery.
func (p *htcondorParser) parseQueueCommandDetailed(result *ir.ParseResult, args string, lineNum int, loc ir.SourceLoc) {
	spec := result.Spec
	args = strings.TrimSpace(args)
	spec.Directives = append(spec.Directives, ir.Directive{
		Line:      lineNum,
		Column:    loc.Column,
		EndColumn: loc.EndColumn,
		Key:       "queue",
		Value:     args,
		Raw:       "queue " + args,
		Explicit:  true,
	})

	// Queue with no args = queue 1
	if args == "" {
		spec.Extensions["queue"] = 1
		return
	}

	// Queue N (just a number)
	if n, err := strconv.Atoi(args); err == nil {
		spec.Extensions["queue"] = n
		if n > 1 {
			spec.ArraySpec = &ir.ArraySpec{
				Ranges: []ir.ArrayRange{{Start: 0, End: n - 1}},
				Raw:    fmt.Sprintf("queue %d", n),
			}
			spec.ArrayIndex = fmt.Sprintf("0-%d", n-1)
			result.RecordSuccess("ArraySpec", loc)
		}
		return
	}

	// Queue var in (list)
	if strings.Contains(args, " in ") {
		parts := strings.SplitN(args, " in ", 2)
		if len(parts) == 2 {
			varName := strings.TrimSpace(parts[0])
			listStr := strings.TrimSpace(parts[1])
			listStr = strings.Trim(listStr, "()")
			items := strings.Fields(listStr)
			spec.Extensions["queueVar"] = varName
			spec.Extensions["queueItems"] = items
			spec.Extensions["queue"] = len(items)
		}
		result.AddDiagnostic(ir.ParseDiagnostic{
			Severity: ir.SeverityInfo,
			Location: loc,
			Field:    "ArraySpec",
			Message:  "advanced queue form stored in Extensions; static ArraySpec not applicable",
		})
		return
	}

	// Queue matching files
	if strings.HasPrefix(args, "matching") {
		spec.Extensions["queueMatching"] = strings.TrimPrefix(args, "matching")
		result.AddDiagnostic(ir.ParseDiagnostic{
			Severity: ir.SeverityInfo,
			Location: loc,
			Field:    "ArraySpec",
			Message:  "advanced queue form stored in Extensions; static ArraySpec not applicable",
		})
		return
	}

	// Unknown queue format
	spec.Extensions["queueRaw"] = args
}

// parseEnvironment parses HTCondor environment string.
// Format: "VAR1=value1 VAR2=value2" or quote-enclosed
func (p *htcondorParser) parseEnvironment(spec *ir.JobSpec, value string) {
	var pairs []string
	if strings.Contains(value, ";") {
		pairs = strings.Split(value, ";")
	} else {
		pairs = strings.Fields(value)
	}

	for _, pair := range pairs {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			spec.Environment[key] = p.unquoteValue(val)
		}
	}
}

// unquoteValue removes surrounding quotes from a value if present.
func (p *htcondorParser) unquoteValue(value string) string {
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') ||
			(value[0] == '\'' && value[len(value)-1] == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}

// setDefaultsDetailed sets permissive defaults and records them in the ParseResult.
func (p *htcondorParser) setDefaultsDetailed(result *ir.ParseResult) {
	spec := result.Spec
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "requestcpus", Value: "1", Raw: "default", Explicit: false,
		})
		result.RecordDefault("Resources.CpuCount")
	}

	// Set default universe if not specified
	if _, ok := spec.Extensions["universe"]; !ok {
		spec.Extensions["universe"] = "vanilla"
		spec.Extensions["workloadType"] = WorkloadTypeGeneric.String()
	}
}

// setDefaults sets permissive defaults for missing values with explicit=false.
// Kept for backward compatibility.
func (p *htcondorParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "requestcpus", Value: "1", Raw: "default", Explicit: false,
		})
	}

	// Set default universe if not specified
	if _, ok := spec.Extensions["universe"]; !ok {
		spec.Extensions["universe"] = "vanilla"
		spec.Extensions["workloadType"] = WorkloadTypeGeneric.String()
	}
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
func (p *htcondorParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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

	text := string(content)

	// Check if this is a DAGMan file
	if IsDAGManFile(text) {
		return p.validateDAG(text)
	}

	lines := strings.Split(text, "\n")
	hasExecutable := false
	hasQueue := false

	for lineNum, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || commentRegex.MatchString(trimmed) {
			continue
		}

		// Check for key=value syntax
		if !queueRegex.MatchString(trimmed) {
			if !keyValuePairRegex.MatchString(trimmed) {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   "syntax",
					Message: "line is not a valid key=value pair or queue command",
					Value:   trimmed,
				})
				continue
			}
		}

		// Track required fields
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "executable") && strings.Contains(lower, "=") {
			hasExecutable = true
		}
		if strings.HasPrefix(lower, "queue") {
			hasQueue = true
		}

		// Strict mode: check for unknown keys
		if p.strict {
			if matches := keyValuePairRegex.FindStringSubmatch(trimmed); matches != nil {
				key := strings.ToLower(matches[1])
				known := false
				for _, mapping := range htcondorDirectives {
					if strings.EqualFold(mapping.HTCondorKey, key) {
						known = true
						break
					}
				}
				if !known {
					validationErrors = append(validationErrors, hpcerrors.ValidationError{
						Line:    lineNum + 1,
						Field:   key,
						Message: "unknown HTCondor directive",
						Value:   trimmed,
					})
				}
			}
		}
	}

	// Check for required fields
	if !hasExecutable {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "executable",
			Message: "required field missing: executable",
			Value:   "",
		})
	}

	if !hasQueue {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "queue",
			Message: "required field missing: queue command",
			Value:   "",
		})
	}

	return validationErrors, nil
}

// validateDAG validates a DAGMan workflow file.
func (p *htcondorParser) validateDAG(content string) ([]hpcerrors.ValidationError, error) {
	var validationErrors []hpcerrors.ValidationError

	lines := strings.Split(content, "\n")
	definedJobs := make(map[string]bool)

	for lineNum, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		lower := strings.ToLower(trimmed)

		// Parse JOB definitions
		if strings.HasPrefix(lower, "job ") {
			fields := strings.Fields(trimmed[4:])
			if len(fields) < 2 {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   "JOB",
					Message: "JOB directive requires job name and submit file",
					Value:   trimmed,
				})
			} else {
				jobName := fields[0]
				definedJobs[jobName] = true
			}
		}

		// Validate PARENT/CHILD references
		if strings.HasPrefix(lower, "parent ") || strings.HasPrefix(lower, "child ") {
			if !strings.Contains(lower, "parent") || !strings.Contains(lower, "child") {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   "PARENT/CHILD",
					Message: "dependency line must contain both PARENT and CHILD keywords",
					Value:   trimmed,
				})
			}
		}
	}

	return validationErrors, nil
}

// parseTimeLimit converts HTCondor time format to duration.
// HTCondor typically uses seconds for timeouts.
func parseTimeLimit(s string) time.Duration {
	s = strings.TrimSpace(s)

	// Try parsing as seconds
	if secs, err := strconv.Atoi(s); err == nil {
		return time.Duration(secs) * time.Second
	}

	// Try HH:MM:SS format
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 2: // MM:SS
		m, _ := strconv.Atoi(parts[0])
		s, _ := strconv.Atoi(parts[1])
		return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	case 3: // HH:MM:SS
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		s, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	}

	return 0
}
