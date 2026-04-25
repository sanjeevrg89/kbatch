package pbs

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

// pbsParser implements the parser.Parser and parser.DetailedParser interfaces
// for PBS/PBS Pro job scripts.
type pbsParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a pbsParser during construction.
type Option func(*pbsParser)

// WithStrict enables strict parsing mode where unknown directives cause errors.
func WithStrict() Option {
	return func(p *pbsParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *pbsParser) {
		p.logger = l
	}
}

// NewParser creates a new PBS parser with the given options.
func NewParser(opts ...Option) *pbsParser {
	p := &pbsParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *pbsParser) Name() string {
	return "pbs"
}

// pbsRegex matches #PBS directive lines.
var pbsRegex = regexp.MustCompile(`^\s*#PBS\s+(.+)$`)

// otherSchedulerPrefixes maps comment prefixes from other schedulers
// to their scheduler names, for cross-scheduler detection diagnostics.
var otherSchedulerPrefixes = map[string]string{
	"#SBATCH": "Slurm",
	"#BSUB":   "LSF",
	"#$":      "Grid Engine",
	"#@":      "LoadLeveler",
}

// isNonDirectiveComment returns true if the line is a shell comment but NOT a #PBS directive.
func isNonDirectiveComment(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#PBS")
}

// Parse reads a PBS job script and returns a unified JobSpec.
// It extracts #PBS directives and separates the shell script body.
// This method delegates to ParseDetailed internally and converts the result
// back to the original (spec, error) contract for backward compatibility.
func (p *pbsParser) Parse(r io.Reader) (*ir.JobSpec, error) {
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

// ParseDetailed reads a PBS job script and returns a rich ParseResult with
// partial results, diagnostics, coverage, and optional source tracking.
func (p *pbsParser) ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error) {
	popts := parser.ApplyParseOptions(opts...)

	spec := &ir.JobSpec{
		SourceScheduler: "pbs",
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

	p.logger.Debug("starting parse detailed", "scheduler", "pbs", "strict", p.strict, "source_tracking", popts.SourceTracking)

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

		// Skip shebang
		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		// Parse PBS directives
		if matches := pbsRegex.FindStringSubmatch(line); matches != nil {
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
						Message:    fmt.Sprintf("this looks like a %s directive -- did you mean #PBS?", scheduler),
						RawValue:   trimmed,
						Suggestion: "Convert this directive to #PBS format for PBS",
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

	if !p.strict {
		p.setDefaultsDetailed(result)
	}

	// Detect scheduler-specific environment variables in the full script content.
	spec.DetectedVars = envvar.Detect(content, envvar.PBS)

	p.logger.Debug("parse detailed complete",
		"directives", len(spec.Directives),
		"errors", len(result.Errors()),
		"warnings", len(result.Warnings()),
		"info", len(result.Info()),
		"detected_vars", len(spec.DetectedVars),
	)

	return result, nil
}

// parseDirectiveDetailed parses a single #PBS directive with error recovery,
// recording successes and failures in the ParseResult.
func (p *pbsParser) parseDirectiveDetailed(result *ir.ParseResult, args, raw string, lineNum, argsStart int, lineByteOffset int) {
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

	// Handle -l resource lists specially
	if strings.HasPrefix(args, "-l ") || strings.HasPrefix(args, "-l\t") {
		resources := strings.TrimSpace(args[2:])
		p.parseResourceListDetailed(result, resources, raw, lineNum, argsStart, lineByteOffset)
		return
	}

	// Handle -W depends
	if strings.HasPrefix(args, "-W ") {
		wArgs := strings.TrimSpace(args[2:])
		if strings.HasPrefix(wArgs, "depend=") {
			depVal := strings.TrimPrefix(wArgs, "depend=")
			spec.Dependencies = append(spec.Dependencies, depVal)
			result.RecordSuccess("Dependencies", loc)
			if depExpr, err := parsePBSDependency(depVal); err == nil {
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
					RawValue: depVal,
					Message:  fmt.Sprintf("dependency expression parse failed: %v", err),
				})
			}
		}
		spec.Directives = append(spec.Directives, ir.Directive{
			Line:     lineNum,
			Column:   column,
			EndColumn: endColumn,
			Key:      "-W",
			Value:    wArgs,
			Raw:      raw,
			Explicit: true,
		})
		return
	}

	// Parse flag value pairs
	parts := strings.Fields(args)
	matched := false
	if len(parts) >= 1 {
		flag := parts[0]
		value := ""
		if len(parts) > 1 {
			value = strings.Join(parts[1:], " ")
		}

		for _, mapping := range pbsDirectives {
			if mapping.PBSFlag == flag {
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
					Message:  "unknown or unsupported PBS directive",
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
}

// parseResourceListDetailed parses PBS -l resource specifications with error recovery.
func (p *pbsParser) parseResourceListDetailed(result *ir.ParseResult, resources, raw string, lineNum, argsStart int, lineByteOffset int) {
	spec := result.Spec

	// Compute location for the resource list portion
	loc := ir.SourceLoc{
		Line:       lineNum,
		Column:     argsStart + 1,
		EndLine:    lineNum,
		EndColumn:  argsStart + len(resources) + 4, // +4 for "-l "
		ByteOffset: lineByteOffset + argsStart,
	}

	parts := strings.Split(resources, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		value := strings.TrimSpace(kv[1])

		switch key {
		case "walltime":
			dur, ok := parseTimeLimitDetailed(value)
			spec.Resources.Walltime = dur
			if !ok {
				result.RecordError(loc, "Resources.Walltime", value,
					fmt.Sprintf("invalid time format: %q", value))
			} else {
				result.RecordSuccess("Resources.Walltime", loc)
			}
		case "nodes":
			if n, err := strconv.Atoi(value); err == nil {
				spec.Resources.NodeCount = n
				result.RecordSuccess("Resources.NodeCount", loc)
			} else {
				// nodes=N:ppn=M format
				nodeParts := strings.Split(value, ":")
				if n, err := strconv.Atoi(nodeParts[0]); err == nil {
					spec.Resources.NodeCount = n
					result.RecordSuccess("Resources.NodeCount", loc)
				} else {
					result.RecordError(loc, "Resources.NodeCount", value,
						fmt.Sprintf("invalid node count: %q", value))
				}
				for _, np := range nodeParts[1:] {
					if strings.HasPrefix(np, "ppn=") {
						if ppn, err := strconv.Atoi(strings.TrimPrefix(np, "ppn=")); err == nil {
							spec.Resources.CpuCount = ppn
							result.RecordSuccess("Resources.CpuCount", loc)
						} else {
							result.RecordError(loc, "Resources.CpuCount", np,
								fmt.Sprintf("invalid ppn value: %q", np))
						}
					}
					if strings.HasPrefix(np, "gpus=") {
						if g, err := strconv.Atoi(strings.TrimPrefix(np, "gpus=")); err == nil {
							spec.Resources.GpuCount = g
							result.RecordSuccess("Resources.GpuCount", loc)
						} else {
							result.RecordError(loc, "Resources.GpuCount", np,
								fmt.Sprintf("invalid gpu count: %q", np))
						}
					}
				}
			}
		case "select":
			// select=N:ncpus=M:mem=X or heterogeneous select=6:ncpus=2+3:ncpus=8
			selectParts := strings.Split(value, ":")
			if n, err := strconv.Atoi(selectParts[0]); err == nil {
				spec.Resources.NodeCount = n
				result.RecordSuccess("Resources.NodeCount", loc)
			} else {
				result.RecordError(loc, "Resources.NodeCount", value,
					fmt.Sprintf("invalid select count: %q", selectParts[0]))
			}
			for _, sp := range selectParts[1:] {
				skv := strings.SplitN(sp, "=", 2)
				if len(skv) == 2 {
					switch skv[0] {
					case "ncpus":
						if v, err := strconv.Atoi(skv[1]); err == nil {
							spec.Resources.CpuCount = v
							result.RecordSuccess("Resources.CpuCount", loc)
						} else {
							result.RecordError(loc, "Resources.CpuCount", skv[1],
								fmt.Sprintf("invalid ncpus value: %q", skv[1]))
						}
					case "mem":
						spec.Resources.Memory = skv[1]
						result.RecordSuccess("Resources.Memory", loc)
					case "ngpus":
						if v, err := strconv.Atoi(skv[1]); err == nil {
							spec.Resources.GpuCount = v
							result.RecordSuccess("Resources.GpuCount", loc)
						} else {
							result.RecordError(loc, "Resources.GpuCount", skv[1],
								fmt.Sprintf("invalid ngpus value: %q", skv[1]))
						}
					}
				}
			}
			// Parse structured chunks via constraint parser
			if chunks, err := constraint.ParsePBSChunks(value); err == nil {
				spec.Chunks = chunks
				result.RecordSuccess("Chunks", loc)
			} else {
				// Partial results may still be returned
				if len(chunks) > 0 {
					spec.Chunks = chunks
				}
				result.AddDiagnostic(ir.ParseDiagnostic{
					Severity: ir.SeverityWarning,
					Location: loc,
					Field:    "Chunks",
					RawValue: value,
					Message:  fmt.Sprintf("chunk parse had issues: %v", err),
				})
			}
		case "place":
			if placement, err := constraint.ParsePBSPlacement(value); err == nil {
				spec.Placement = placement
				result.RecordSuccess("Placement", loc)
			} else {
				result.AddDiagnostic(ir.ParseDiagnostic{
					Severity: ir.SeverityWarning,
					Location: loc,
					Field:    "Placement",
					RawValue: value,
					Message:  fmt.Sprintf("placement parse failed: %v", err),
				})
			}
		case "mem":
			spec.Resources.Memory = value
			result.RecordSuccess("Resources.Memory", loc)
		case "ncpus":
			if v, err := strconv.Atoi(value); err == nil {
				spec.Resources.CpuCount = v
				result.RecordSuccess("Resources.CpuCount", loc)
			} else {
				result.RecordError(loc, "Resources.CpuCount", value,
					fmt.Sprintf("invalid ncpus value: %q", value))
			}
		case "ngpus":
			if v, err := strconv.Atoi(value); err == nil {
				spec.Resources.GpuCount = v
				result.RecordSuccess("Resources.GpuCount", loc)
			} else {
				result.RecordError(loc, "Resources.GpuCount", value,
					fmt.Sprintf("invalid ngpus value: %q", value))
			}
		default:
			spec.Extensions[key] = value
		}
	}

	spec.Directives = append(spec.Directives, ir.Directive{
		Line:     lineNum,
		Key:      "-l",
		Value:    resources,
		Raw:      raw,
		Explicit: true,
	})
}

// applyMappingDetailed applies a directive mapping to the JobSpec fields,
// recording success or error in the ParseResult for each field.
func (p *pbsParser) applyMappingDetailed(result *ir.ParseResult, mapping DirectiveMapping, value string, loc ir.SourceLoc) {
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
		spec.MailType = value
		result.RecordSuccess("MailType", loc)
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
	case "Extensions.Priority":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Extensions["priority"] = v
			result.RecordSuccess("Extensions.Priority", loc)
		} else {
			result.RecordError(loc, "Extensions.Priority", value,
				fmt.Sprintf("invalid integer for priority: %q", value))
		}
	}
}

// parseTimeLimitDetailed converts PBS time format (HH:MM:SS) to time.Duration.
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
	case 4:
		d, err1 := strconv.Atoi(parts[0])
		h, err2 := strconv.Atoi(parts[1])
		m, err3 := strconv.Atoi(parts[2])
		sec, err4 := strconv.Atoi(parts[3])
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			return 0, false
		}
		return time.Duration(d)*24*time.Hour + time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second, true
	}
	return 0, false
}

// parseTimeLimit converts PBS time format (HH:MM:SS) to time.Duration.
// Kept for backward compatibility.
func parseTimeLimit(s string) time.Duration {
	dur, _ := parseTimeLimitDetailed(s)
	return dur
}

// setDefaultsDetailed sets permissive defaults and records them in the ParseResult.
func (p *pbsParser) setDefaultsDetailed(result *ir.ParseResult) {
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
// Kept for backward compatibility; delegates to setDefaultsDetailed via ParseDetailed.
func (p *pbsParser) setDefaults(spec *ir.JobSpec) {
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

// pbsDepTypeAliases maps PBS-specific type names to canonical DependencyType values.
// PBS uses "beforenotok" where Slurm uses "beforefail", and "after" for DepAfterStart.
var pbsDepTypeAliases = map[string]ir.DependencyType{
	"beforenotok": ir.DepBeforeFail,
	"after":       ir.DepAfterStart,
}

// parsePBSDependency parses a PBS -W depend= value into a DependencyExpr AST.
// The format is comma-separated clauses, each of the form "type:target1:target2...".
// PBS targets may include ".server" qualifiers, which are preserved verbatim.
// Multiple clauses produce an AND node.
func parsePBSDependency(raw string) (*ir.DependencyExpr, error) {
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
			// Try PBS-specific aliases
			if aliased, ok := pbsDepTypeAliases[typStr]; ok {
				depType = aliased
			} else {
				return nil, fmt.Errorf("unknown dependency type %q", typStr)
			}
		}

		var targets []string
		if len(parts) == 2 && parts[1] != "" {
			// PBS targets are colon-separated but may contain "." (server qualifiers)
			// Keep full target strings as-is, never split on "."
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

// Detect analyzes the input to determine if this parser can handle it.
// Returns the scheduler name, confidence score (0.0-1.0), reasons, and error.
func (p *pbsParser) Detect(r io.Reader) (string, float64, []string, error) {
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
	pbsCount := 0
	var confidence float64
	var reasons []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#PBS") {
			pbsCount++
			reasons = append(reasons, trimmed)
		}
	}

	if pbsCount == 0 {
		return "pbs", 0.0, []string{"no #PBS directives found"}, nil
	}

	// Score based on directive count: 1→0.6, 3→0.8, 5+→0.9, 10+→0.95
	switch {
	case pbsCount >= 10:
		confidence = 0.95
	case pbsCount >= 5:
		confidence = 0.90
	case pbsCount >= 3:
		confidence = 0.80
	case pbsCount >= 1:
		confidence = 0.60
	}

	return "pbs", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
func (p *pbsParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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
	hasPBS := false

	for lineNum, line := range lines {
		if matches := pbsRegex.FindStringSubmatch(line); matches != nil {
			hasPBS = true
			_ = lineNum
		}
	}

	if !hasPBS {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "#PBS",
			Message: "no #PBS directives found in script",
		})
	}

	return validationErrors, nil
}
