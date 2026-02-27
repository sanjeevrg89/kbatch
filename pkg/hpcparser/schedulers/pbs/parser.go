// Package pbs provides a PBS/PBS Pro scheduler parser implementing the hpcparser.Parser interface.
// This package parses #PBS directives from PBS job scripts and produces
// scheduler-agnostic JobSpec structures.
package pbs

import (
	"bufio"
	"io"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// pbsParser implements the parser.Parser interface for PBS job scripts.
type pbsParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a pbsParser during construction.
type Option func(*pbsParser)

// WithStrict enables strict parsing mode (errors on unknown directives).
func WithStrict() Option {
	return func(p *pbsParser) {
		p.strict = true
	}
}

// WithLogger sets a custom logger for the parser.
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

// Regex patterns for parsing #PBS directives.
// Adapted from pkg/parser/pbs.go with additions for all supported directives.
var pbsRegex = map[string]*regexp.Regexp{
	"job-name":   regexp.MustCompile(`#PBS\s+-N\s+(\S+)`),
	"queue":      regexp.MustCompile(`#PBS\s+-q\s+(\S+)`),
	"walltime":   regexp.MustCompile(`#PBS\s+-l\s+walltime=(\S+)`),
	"select":     regexp.MustCompile(`#PBS\s+-l\s+select=(\d+)((?::\S+)*)`),
	"nodes":      regexp.MustCompile(`#PBS\s+-l\s+nodes=(\d+)(?::ppn=(\d+))?(?::gpus=(\d+))?`),
	"mem":        regexp.MustCompile(`#PBS\s+-l\s+mem=(\S+)`),
	"output":     regexp.MustCompile(`#PBS\s+-o\s+(\S+)`),
	"error":      regexp.MustCompile(`#PBS\s+-e\s+(\S+)`),
	"account":    regexp.MustCompile(`#PBS\s+-A\s+(\S+)`),
	"project":    regexp.MustCompile(`#PBS\s+-P\s+(\S+)`),
	"mail-user":  regexp.MustCompile(`#PBS\s+-M\s+(\S+)`),
	"mail-type":  regexp.MustCompile(`#PBS\s+-m\s+(\S+)`),
	"priority":   regexp.MustCompile(`#PBS\s+-p\s+(-?\d+)`),
	"dependency": regexp.MustCompile(`#PBS\s+-W\s+depend=(\S+)`),
	"array":      regexp.MustCompile(`#PBS\s+-J\s+(\S+)`),
}

// Resource extraction patterns for PBS select syntax.
// Used to parse sub-resources within select= specifier (PBS Pro style).
var pbsSelectResourcePatterns = map[string]*regexp.Regexp{
	"ncpus": regexp.MustCompile(`ncpus=(\d+)`),
	"mem":   regexp.MustCompile(`mem=([^:]+)`),
	"ngpus": regexp.MustCompile(`ngpus=(\d+)`),
}

// Parse reads a PBS job script and returns a unified JobSpec.
// It implements the parser.Parser interface.
func (p *pbsParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "pbs",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	p.logger.Debug("starting parse", "scheduler", "pbs", "strict", p.strict)

	scriptLines := []string{}
	scanner := bufio.NewScanner(r)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Skip shebang
		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		// Parse PBS directives
		if strings.HasPrefix(trimmed, "#PBS") {
			p.parseDirective(spec, line, lineNum, &errors)
		} else if strings.HasPrefix(trimmed, "#") {
			// Regular comment, skip
			continue
		} else {
			// Actual script content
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

	// Store script body
	spec.ScriptBody = strings.Join(scriptLines, "\n")

	// Strict mode: validate required fields before setting defaults
	if p.strict {
		p.validateRequiredFields(spec, &errors)
	}

	// Set permissive defaults with explicit=false (only in permissive mode)
	if !p.strict {
		p.setDefaults(spec)
	}

	// Detect workload type (store in Extensions)
	workloadType := DetectWorkloadType(spec.ScriptBody)
	spec.Extensions["workloadType"] = workloadType.String()

	p.logger.Debug("parse complete",
		"directives", len(spec.Directives),
		"warnings", len(errors.OnlyWarnings()),
		"errors", len(errors.OnlyErrors()),
	)

	if errors.HasErrors() {
		return spec, errors
	}

	return spec, nil
}

// parseDirective extracts PBS directive values from a single line.
// It tracks line numbers and field context for all parsed directives.
func (p *pbsParser) parseDirective(spec *ir.JobSpec, line string, lineNum int, errors *hpcerrors.ErrorList) {
	// Track if any known directive matched
	matched := false

	// Job name: #PBS -N <name>
	if m := pbsRegex["job-name"].FindStringSubmatch(line); m != nil {
		spec.JobName = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "job-name", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Queue: #PBS -q <queue>
	if m := pbsRegex["queue"].FindStringSubmatch(line); m != nil {
		spec.Queue = strings.TrimSpace(m[1])
		spec.QoS = mapPBSQueueToQOS(spec.Queue)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "queue", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Walltime: #PBS -l walltime=HH:MM:SS
	if m := pbsRegex["walltime"].FindStringSubmatch(line); m != nil {
		spec.Resources.Walltime = parsePBSWalltime(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "walltime", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Select (PBS Pro style: select=N:ncpus=X:mem=YYgb:ngpus=Z)
	if m := pbsRegex["select"].FindStringSubmatch(line); m != nil {
		nodes, _ := strconv.Atoi(m[1])
		spec.Resources.NodeCount = nodes

		// Parse resources from the resource string (match[2] contains ":resource=value:...")
		resourceStr := m[2]
		if resourceStr != "" {
			// Extract ncpus
			if cpuMatch := pbsSelectResourcePatterns["ncpus"].FindStringSubmatch(resourceStr); cpuMatch != nil {
				cpus, _ := strconv.Atoi(cpuMatch[1])
				spec.Resources.CpuCount = cpus
			}
			// Extract mem
			if memMatch := pbsSelectResourcePatterns["mem"].FindStringSubmatch(resourceStr); memMatch != nil {
				spec.Resources.Memory = memMatch[1]
			}
			// Extract ngpus
			if gpuMatch := pbsSelectResourcePatterns["ngpus"].FindStringSubmatch(resourceStr); gpuMatch != nil {
				gpus, _ := strconv.Atoi(gpuMatch[1])
				spec.Resources.GpuCount = gpus
			}
		}
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "select", Value: m[1] + m[2], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Nodes (classic PBS style: nodes=N:ppn=X:gpus=Y)
	if m := pbsRegex["nodes"].FindStringSubmatch(line); m != nil {
		nodes, _ := strconv.Atoi(m[1])
		spec.Resources.NodeCount = nodes

		if len(m) > 2 && m[2] != "" {
			ppn, _ := strconv.Atoi(m[2])
			spec.Resources.CpuCount = ppn
		}

		if len(m) > 3 && m[3] != "" {
			gpus, _ := strconv.Atoi(m[3])
			spec.Resources.GpuCount = gpus
		}

		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "nodes", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Memory (per job): #PBS -l mem=<amount>
	if m := pbsRegex["mem"].FindStringSubmatch(line); m != nil {
		spec.Resources.Memory = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mem", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Output file: #PBS -o <path>
	if m := pbsRegex["output"].FindStringSubmatch(line); m != nil {
		spec.OutputFile = expandPBSVariables(strings.TrimSpace(m[1]))
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "output", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Error file: #PBS -e <path>
	if m := pbsRegex["error"].FindStringSubmatch(line); m != nil {
		spec.ErrorFile = expandPBSVariables(strings.TrimSpace(m[1]))
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "error", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Account: #PBS -A <account>
	if m := pbsRegex["account"].FindStringSubmatch(line); m != nil {
		spec.Account = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "account", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Project (also treated as account, overwrites -A if set): #PBS -P <project>
	if m := pbsRegex["project"].FindStringSubmatch(line); m != nil {
		spec.Account = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "project", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Mail user: #PBS -M <email>
	if m := pbsRegex["mail-user"].FindStringSubmatch(line); m != nil {
		spec.MailUser = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mail-user", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Mail type: #PBS -m <events>
	// PBS uses letters: a=abort, b=begin, e=end, n=none
	if m := pbsRegex["mail-type"].FindStringSubmatch(line); m != nil {
		spec.MailType = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mail-type", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Priority: #PBS -p <priority>
	// PBS priority range is -1024 to +1023
	// Store as integer in Extensions["priority"]
	if m := pbsRegex["priority"].FindStringSubmatch(line); m != nil {
		priority, _ := strconv.Atoi(m[1])
		spec.Extensions["priority"] = priority
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "priority", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Dependency: #PBS -W depend=<deps>
	if m := pbsRegex["dependency"].FindStringSubmatch(line); m != nil {
		deps := parsePBSDependency(m[1])
		spec.Dependencies = deps
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "dependency", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Array job: #PBS -J <range>
	// Store in ArrayIndex field (e.g., "1-100", "0-99:2")
	if m := pbsRegex["array"].FindStringSubmatch(line); m != nil {
		spec.ArrayIndex = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "array", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Handle unknown directives
	if !matched {
		trimmed := strings.TrimSpace(line)
		parts := strings.Fields(trimmed)
		field := "unknown"
		if len(parts) >= 2 {
			field = parts[1]
		}

		if p.strict {
			// Strict mode: unknown directives are errors
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindError,
				Line:    lineNum,
				Field:   field,
				Message: "unknown or unsupported PBS directive",
				Raw:     trimmed,
			})
			p.logger.Warn("unknown directive (strict mode)",
				"line", lineNum,
				"field", field,
				"raw", trimmed,
			)
		} else {
			// Permissive mode: unknown directives are warnings
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindWarning,
				Line:    lineNum,
				Field:   field,
				Message: "unknown PBS directive, ignoring",
				Raw:     trimmed,
			})
			p.logger.Debug("unknown directive (permissive mode)",
				"line", lineNum,
				"field", field,
				"raw", trimmed,
			)
		}
	}
}

// setDefaults sets permissive defaults for missing values with explicit=false.
func (p *pbsParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "nodes", Value: "1", Raw: "default", Explicit: false,
		})
	}

	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "ncpus", Value: "1", Raw: "default", Explicit: false,
		})
	}

	if spec.Queue == "" {
		spec.Queue = "default"
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "queue", Value: "default", Raw: "default", Explicit: false,
		})
	}
}

// validateRequiredFields checks that all required fields are present in strict mode.
// Required fields per CONTEXT.md:
//   - JobName (or -N)
//   - OutputFile (or -o)
//   - Resources: at least one of NodeCount, CpuCount, Memory
//   - Walltime (or -l walltime=)
func (p *pbsParser) validateRequiredFields(spec *ir.JobSpec, errors *hpcerrors.ErrorList) {
	// Find line numbers for directives (for error context)
	findDirectiveLine := func(key string) int {
		for _, d := range spec.Directives {
			if d.Key == key && d.Explicit {
				return d.Line
			}
		}
		return 0
	}

	// Check JobName
	if spec.JobName == "" {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "job-name",
			Message: "required field missing: job name (-N)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "job-name")
	}

	// Check OutputFile
	if spec.OutputFile == "" {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "output",
			Message: "required field missing: output file (-o)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "output")
	}

	// Check Walltime
	if spec.Resources.Walltime == 0 {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "walltime",
			Message: "required field missing: walltime (-l walltime=)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "walltime")
	}

	// Check Resources: at least one must be specified
	hasResources := spec.Resources.NodeCount > 0 ||
		spec.Resources.CpuCount > 0 ||
		spec.Resources.Memory != ""

	if !hasResources {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "resources",
			Message: "required: at least one resource specification (-l select=, -l nodes=, or -l mem=)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "resources")
	}

	// Validate resource values (invalid values in strict mode)
	if spec.Resources.NodeCount < 0 {
		line := findDirectiveLine("nodes")
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    line,
			Field:   "nodes",
			Message: "invalid value: node count cannot be negative",
			Raw:     strconv.Itoa(spec.Resources.NodeCount),
		})
	}

	if spec.Resources.CpuCount < 0 {
		line := findDirectiveLine("ncpus")
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    line,
			Field:   "ncpus",
			Message: "invalid value: CPU count cannot be negative",
			Raw:     strconv.Itoa(spec.Resources.CpuCount),
		})
	}

	if spec.Resources.GpuCount < 0 {
		line := findDirectiveLine("ngpus")
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    line,
			Field:   "ngpus",
			Message: "invalid value: GPU count cannot be negative",
			Raw:     strconv.Itoa(spec.Resources.GpuCount),
		})
	}
}

// Detect analyzes the input to determine if this parser can handle it.
// Returns the scheduler name, confidence score (0.0-1.0), reasons, and error.
func (p *pbsParser) Detect(r io.Reader) (string, float64, []string, error) {
	content, err := io.ReadAll(r)
	if err != nil {
		return "", 0, nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for detection",
			Err:     err,
		}
	}

	text := string(content)
	lines := strings.Split(text, "\n")
	totalLines := len(lines)

	pbsCount := 0
	reasons := []string{}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#PBS") {
			pbsCount++
			// Extract directive flag for reasons
			parts := strings.Fields(trimmed)
			if len(parts) >= 2 {
				reasons = append(reasons, parts[1])
			}
		}
	}

	if pbsCount == 0 {
		return "pbs", 0.0, []string{"no #PBS directives found"}, nil
	}

	// Confidence formula: ratio of #PBS lines to total lines, max 0.95
	confidence := float64(pbsCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}

	// Minimum confidence if we found at least one #PBS
	if confidence < 0.5 && pbsCount > 0 {
		confidence = 0.5
	}

	return "pbs", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
func (p *pbsParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
	var validationErrors []hpcerrors.ValidationError

	content, err := io.ReadAll(r)
	if err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for validation",
			Err:     err,
		}
	}

	lines := strings.Split(string(content), "\n")
	for lineNum, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#PBS") {
			continue
		}

		// Check for malformed directives (missing flag after #PBS)
		parts := strings.Fields(trimmed)
		if len(parts) < 2 {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   "PBS",
				Message: "directive has no flag",
				Value:   trimmed,
			})
			continue
		}

		// Extract directive flag
		directive := parts[1]

		// PBS flags must start with "-"
		if !strings.HasPrefix(directive, "-") {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   directive,
				Message: "PBS directive flag must start with '-'",
				Value:   trimmed,
			})
			continue
		}

		// Check for -l directive with no resource specification
		if directive == "-l" && len(parts) < 3 {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   "-l",
				Message: "resource directive -l requires a resource specification",
				Value:   trimmed,
			})
			continue
		}

		// Strict mode: check for unknown directives
		if p.strict {
			known := false
			for _, mapping := range pbsDirectives {
				// Extract just the flag letter (e.g., "-N" from "-N")
				if strings.HasPrefix(directive, mapping.PBSFlag[:2]) {
					known = true
					break
				}
			}
			if !known {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   directive,
					Message: "unknown PBS directive",
					Value:   directive,
				})
			}
		}
	}

	return validationErrors, nil
}

// parsePBSWalltime parses PBS walltime format (HH:MM:SS or DD:HH:MM:SS).
// Adapted from pkg/parser/pbs.go parsePBSWalltime().
func parsePBSWalltime(s string) time.Duration {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")

	switch len(parts) {
	case 1: // Seconds only
		sec, _ := strconv.Atoi(parts[0])
		return time.Duration(sec) * time.Second

	case 2: // MM:SS
		m, _ := strconv.Atoi(parts[0])
		sec, _ := strconv.Atoi(parts[1])
		return time.Duration(m)*time.Minute + time.Duration(sec)*time.Second

	case 3: // HH:MM:SS
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		sec, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour +
			time.Duration(m)*time.Minute +
			time.Duration(sec)*time.Second

	case 4: // DD:HH:MM:SS
		d, _ := strconv.Atoi(parts[0])
		h, _ := strconv.Atoi(parts[1])
		m, _ := strconv.Atoi(parts[2])
		sec, _ := strconv.Atoi(parts[3])
		return time.Duration(d)*24*time.Hour +
			time.Duration(h)*time.Hour +
			time.Duration(m)*time.Minute +
			time.Duration(sec)*time.Second

	default:
		return 0
	}
}

// expandPBSVariables expands PBS variables in paths.
// Adapted from pkg/parser/pbs.go expandPBSVariables().
// Note: variables are preserved in scheduler-native form for portability.
func expandPBSVariables(path string) string {
	// PBS variables → normalized equivalents
	replacements := map[string]string{
		"$PBS_JOBID":      "${PBS_JOBID}",
		"$PBS_JOBNAME":    "${PBS_JOBNAME}",
		"$PBS_O_WORKDIR":  "${PBS_O_WORKDIR}",
		"$PBS_ARRAYID":    "${PBS_ARRAYID}",
		"${PBS_JOBID}":    "${PBS_JOBID}",
		"${PBS_JOBNAME}":  "${PBS_JOBNAME}",
		"${PBS_O_WORKDIR}": "${PBS_O_WORKDIR}",
		"${PBS_ARRAYID}":  "${PBS_ARRAYID}",
	}

	for old, new := range replacements {
		path = strings.ReplaceAll(path, old, new)
	}

	return path
}

// parsePBSDependency converts PBS dependency format to a list of job IDs.
// PBS dependency format: "afterok:123456:123457" or "afterany:12345"
// Adapted from pkg/parser/pbs.go parsePBSDependency().
func parsePBSDependency(dep string) []string {
	// Remove "depend=" prefix if present
	dep = strings.TrimPrefix(dep, "depend=")

	// PBS dependency format: type:jobid1:jobid2:...
	// Extract job IDs (numeric parts only)
	parts := strings.Split(dep, ":")
	var jobIDs []string
	for _, part := range parts {
		// Skip type indicators (afterok, afterany, etc.)
		if _, err := strconv.Atoi(part); err == nil {
			jobIDs = append(jobIDs, part)
		}
	}
	return jobIDs
}

// mapPBSQueueToQOS maps PBS queue names to QOS levels.
// Adapted from pkg/parser/pbs.go mapPBSQueueToQOS().
func mapPBSQueueToQOS(queue string) string {
	queueLower := strings.ToLower(queue)

	switch {
	case strings.Contains(queueLower, "urgent") || strings.Contains(queueLower, "express"):
		return "urgent"
	case strings.Contains(queueLower, "high") || strings.Contains(queueLower, "priority"):
		return "high"
	case strings.Contains(queueLower, "gpu"):
		return "high"
	case strings.Contains(queueLower, "low") || strings.Contains(queueLower, "background"):
		return "low"
	default:
		return "normal"
	}
}
