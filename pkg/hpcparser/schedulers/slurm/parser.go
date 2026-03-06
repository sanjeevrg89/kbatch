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

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// slurmParser implements the parser.Parser interface for Slurm SBATCH scripts.
type slurmParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a slurmParser during construction.
type Option func(*slurmParser)

// WithStrict enables strict parsing mode (errors on unknown directives).
func WithStrict() Option {
	return func(p *slurmParser) {
		p.strict = true
	}
}

// WithLogger sets a custom logger for the parser.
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

// Regex patterns for parsing #SBATCH directives
var sbatchRegex = map[string]*regexp.Regexp{
	"nodes":          regexp.MustCompile(`#SBATCH\s+(?:--nodes?|-N)\s*=?\s*(\d+)`),
	"gres":           regexp.MustCompile(`#SBATCH\s+--gres\s*=?\s*gpu(?::([a-zA-Z0-9_-]+))?:(\d+)`),
	"partition":      regexp.MustCompile(`#SBATCH\s+(?:--partition|-p)\s*=?\s*(\S+)`),
	"account":        regexp.MustCompile(`#SBATCH\s+(?:--account|-A)\s*=?\s*([\w-]+)`),
	"time":           regexp.MustCompile(`#SBATCH\s+(?:--time|-t)\s*=?\s*(\S+)`),
	"chdir":          regexp.MustCompile(`#SBATCH\s+(?:--chdir|-D)\s*=?\s*(.+)`),
	"job-name":       regexp.MustCompile(`#SBATCH\s+(?:--job-name|-J)\s*=?\s*(.+)`),
	"output":         regexp.MustCompile(`#SBATCH\s+(?:--output|-o)\s*=?\s*(.+)`),
	"error":          regexp.MustCompile(`#SBATCH\s+(?:--error|-e)\s*=?\s*(.+)`),
	"cpus-per-task":  regexp.MustCompile(`#SBATCH\s+(?:--cpus-per-task|-c)\s*=?\s*(\d+)`),
	"tasks-per-node": regexp.MustCompile(`#SBATCH\s+--ntasks-per-node\s*=?\s*(\d+)`),
	"mem":            regexp.MustCompile(`#SBATCH\s+--mem\s*=?\s*(\S+)`),
	"mail-user":      regexp.MustCompile(`#SBATCH\s+--mail-user\s*=?\s*(\S+)`),
	"mail-type":      regexp.MustCompile(`#SBATCH\s+--mail-type\s*=?\s*(\S+)`),
	"qos":            regexp.MustCompile(`#SBATCH\s+--qos\s*=?\s*(\S+)`),
	"dependency":     regexp.MustCompile(`#SBATCH\s+(?:--dependency|-d)\s*=?\s*(\S+)`),
	"exclusive":      regexp.MustCompile(`#SBATCH\s+--exclusive`),
	"requeue":        regexp.MustCompile(`#SBATCH\s+--requeue`),
	"constraint":     regexp.MustCompile(`#SBATCH\s+(?:--constraint|-C)\s*=?\s*(\S+)`),
	"begin":          regexp.MustCompile(`#SBATCH\s+--begin\s*=?\s*(\S+)`),
	"array":          regexp.MustCompile(`#SBATCH\s+(?:--array|-a)\s*=?\s*(\S+)`),
}

// Parse reads a Slurm job script and returns a unified JobSpec.
// It implements the parser.Parser interface.
func (p *slurmParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "slurm",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	p.logger.Debug("starting parse", "scheduler", "slurm", "strict", p.strict)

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

		// Parse SBATCH directives
		if strings.HasPrefix(trimmed, "#SBATCH") {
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

// parseDirective extracts SBATCH directive values from a single line.
// It tracks line numbers and field context for all parsed directives.
func (p *slurmParser) parseDirective(spec *ir.JobSpec, line string, lineNum int, errors *hpcerrors.ErrorList) {
	// Track if any known directive matched
	matched := false

	// Resources
	if m := sbatchRegex["nodes"].FindStringSubmatch(line); m != nil {
		val, _ := strconv.Atoi(m[1])
		spec.Resources.NodeCount = val
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "nodes", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	if m := sbatchRegex["gres"].FindStringSubmatch(line); m != nil {
		gpuType := m[1] // optional GPU type (e.g., "a100"), empty if just gpu:N
		val, _ := strconv.Atoi(m[2])
		spec.Resources.GpuCount = val
		spec.Resources.GpuType = gpuType
		directiveValue := fmt.Sprintf("gpu:%d", val)
		if gpuType != "" {
			directiveValue = fmt.Sprintf("gpu:%s:%d", gpuType, val)
		}
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "gres", Value: directiveValue, Raw: line, Explicit: true,
		})
		matched = true
	}

	if m := sbatchRegex["cpus-per-task"].FindStringSubmatch(line); m != nil {
		val, _ := strconv.Atoi(m[1])
		spec.Resources.CpuCount = val
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "cpus-per-task", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	if m := sbatchRegex["mem"].FindStringSubmatch(line); m != nil {
		spec.Resources.Memory = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mem", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	if m := sbatchRegex["time"].FindStringSubmatch(line); m != nil {
		spec.Resources.Walltime = parseTimeLimit(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "time", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Queue and account
	if m := sbatchRegex["partition"].FindStringSubmatch(line); m != nil {
		spec.Queue = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "partition", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	if m := sbatchRegex["account"].FindStringSubmatch(line); m != nil {
		spec.Account = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "account", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	if m := sbatchRegex["qos"].FindStringSubmatch(line); m != nil {
		spec.QoS = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "qos", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Job identification
	if m := sbatchRegex["job-name"].FindStringSubmatch(line); m != nil {
		spec.JobName = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "job-name", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Output and error files
	if m := sbatchRegex["output"].FindStringSubmatch(line); m != nil {
		spec.OutputFile = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "output", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	if m := sbatchRegex["error"].FindStringSubmatch(line); m != nil {
		spec.ErrorFile = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "error", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Working directory
	if m := sbatchRegex["chdir"].FindStringSubmatch(line); m != nil {
		spec.WorkingDirectory = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "chdir", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Email notifications
	if m := sbatchRegex["mail-user"].FindStringSubmatch(line); m != nil {
		spec.MailUser = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mail-user", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	if m := sbatchRegex["mail-type"].FindStringSubmatch(line); m != nil {
		spec.MailType = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mail-type", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Dependencies
	if m := sbatchRegex["dependency"].FindStringSubmatch(line); m != nil {
		deps := parseDependencies(m[1])
		spec.Dependencies = deps
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "dependency", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Constraints
	if m := sbatchRegex["constraint"].FindStringSubmatch(line); m != nil {
		spec.Constraints = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "constraint", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Boolean flags
	if sbatchRegex["exclusive"].MatchString(line) {
		spec.Extensions["exclusive"] = true
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "exclusive", Value: "true", Raw: line, Explicit: true,
		})
		matched = true
	}

	if sbatchRegex["requeue"].MatchString(line) {
		spec.Extensions["requeue"] = true
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "requeue", Value: "true", Raw: line, Explicit: true,
		})
		matched = true
	}

	// Begin time (deferred to Extensions)
	if m := sbatchRegex["begin"].FindStringSubmatch(line); m != nil {
		beginTime := parseBeginTime(m[1])
		spec.Extensions["beginTime"] = beginTime
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "begin", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Array jobs
	if m := sbatchRegex["array"].FindStringSubmatch(line); m != nil {
		spec.ArrayIndex = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "array", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Handle unknown directives
	if !matched {
		// Extract the directive name for error context
		trimmed := strings.TrimSpace(line)
		parts := strings.Fields(trimmed)
		field := "unknown"
		if len(parts) >= 2 {
			field = parts[1]
			// Extract just the flag part (before = if present)
			if idx := strings.Index(field, "="); idx > 0 {
				field = field[:idx]
			}
		}

		if p.strict {
			// Strict mode: unknown directives are errors
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindError,
				Line:    lineNum,
				Field:   field,
				Message: "unknown or unsupported SBATCH directive",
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
				Message: "unknown SBATCH directive, ignoring",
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
func (p *slurmParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "nodes", Value: "1", Raw: "default", Explicit: false,
		})
	}

	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "cpus-per-task", Value: "1", Raw: "default", Explicit: false,
		})
	}

	if spec.Queue == "" {
		spec.Queue = "default"
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "partition", Value: "default", Raw: "default", Explicit: false,
		})
	}
}

// validateRequiredFields checks that all required fields are present in strict mode.
// Required fields per CONTEXT.md:
//   - JobName (or --job-name/-J)
//   - OutputFile (or --output/-o)
//   - Resources: at least one of NodeCount, CpuCount, Memory
//   - Walltime (or --time/-t)
func (p *slurmParser) validateRequiredFields(spec *ir.JobSpec, errors *hpcerrors.ErrorList) {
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
			Message: "required field missing: job name (--job-name or -J)",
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
			Message: "required field missing: output file (--output or -o)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "output")
	}

	// Check Walltime
	if spec.Resources.Walltime == 0 {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "time",
			Message: "required field missing: walltime (--time or -t)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "time")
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
			Message: "required: at least one resource specification (--nodes, --cpus-per-task, or --mem)",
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
		line := findDirectiveLine("cpus-per-task")
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    line,
			Field:   "cpus-per-task",
			Message: "invalid value: CPU count cannot be negative",
			Raw:     strconv.Itoa(spec.Resources.CpuCount),
		})
	}

	if spec.Resources.GpuCount < 0 {
		line := findDirectiveLine("gres")
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    line,
			Field:   "gres",
			Message: "invalid value: GPU count cannot be negative",
			Raw:     strconv.Itoa(spec.Resources.GpuCount),
		})
	}
}

// Detect analyzes the input to determine if this parser can handle it.
// Returns the scheduler name, confidence score (0.0-1.0), reasons, and error.
func (p *slurmParser) Detect(r io.Reader) (string, float64, []string, error) {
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

	sbatchCount := 0
	reasons := []string{}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#SBATCH") {
			sbatchCount++
			// Extract directive name for reasons
			parts := strings.Fields(trimmed)
			if len(parts) >= 2 {
				reasons = append(reasons, parts[1])
			}
		}
	}

	if sbatchCount == 0 {
		return "slurm", 0.0, []string{"no SBATCH directives found"}, nil
	}

	// Confidence formula: ratio of SBATCH lines to total lines, max 0.95
	confidence := float64(sbatchCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}

	// Minimum confidence if we found at least one SBATCH
	if confidence < 0.5 && sbatchCount > 0 {
		confidence = 0.5
	}

	return "slurm", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
func (p *slurmParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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
		if !strings.HasPrefix(trimmed, "#SBATCH") {
			continue
		}

		// Check for malformed directives
		parts := strings.Fields(trimmed)
		if len(parts) < 2 {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   "SBATCH",
				Message: "directive has no value",
				Value:   trimmed,
			})
			continue
		}

		// Extract directive and value
		directive := parts[1]
		if strings.Contains(directive, "=") {
			// Format: --flag=value
			continue
		} else if len(parts) >= 3 {
			// Format: --flag value
			continue
		} else if !strings.HasPrefix(directive, "--") && !strings.HasPrefix(directive, "-") {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   directive,
				Message: "unknown directive format",
				Value:   trimmed,
			})
		}

		// Strict mode: check for unknown directives
		if p.strict {
			known := false
			for _, mapping := range slurmDirectives {
				if strings.HasPrefix(directive, mapping.SBATCHFlag) {
					known = true
					break
				}
			}
			if !known {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   directive,
					Message: "unknown SBATCH directive",
					Value:   directive,
				})
			}
		}
	}

	return validationErrors, nil
}

// parseTimeLimit converts Slurm time format to duration.
// Formats: MM, MM:SS, HH:MM:SS, DD-HH:MM:SS
func parseTimeLimit(s string) time.Duration {
	s = strings.TrimSpace(s)

	// DD-HH:MM:SS format
	if strings.Contains(s, "-") {
		parts := strings.Split(s, "-")
		days, _ := strconv.Atoi(parts[0])
		timePart := parts[1]
		dur := parseTimePart(timePart)
		return time.Duration(days)*24*time.Hour + dur
	}

	return parseTimePart(s)
}

// parseTimePart parses time components (HH:MM:SS, MM:SS, or MM).
func parseTimePart(s string) time.Duration {
	parts := strings.Split(s, ":")

	switch len(parts) {
	case 1: // MM (minutes)
		m, _ := strconv.Atoi(parts[0])
		return time.Duration(m) * time.Minute
	case 2: // MM:SS
		m, _ := strconv.Atoi(parts[0])
		s, _ := strconv.Atoi(parts[1])
		return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	case 3: // HH:MM:SS
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		s, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	default:
		return 0
	}
}

// parseBeginTime parses Slurm begin time formats.
// Supports: now+1hour, 16:00, 2024-12-25T10:00:00
func parseBeginTime(s string) time.Time {
	s = strings.TrimSpace(s)

	if strings.HasPrefix(s, "now") {
		// Parse relative time: now+1hour, now+30min
		if strings.Contains(s, "+") {
			// TODO: Parse relative offset
			return time.Now()
		}
		return time.Now()
	}

	// Try ISO format
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}

	// Try HH:MM format (today)
	if strings.Contains(s, ":") && !strings.Contains(s, "-") {
		parts := strings.Split(s, ":")
		if len(parts) == 2 {
			h, _ := strconv.Atoi(parts[0])
			m, _ := strconv.Atoi(parts[1])
			now := time.Now()
			return time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
		}
	}

	return time.Time{}
}

// parseDependencies extracts job IDs from dependency string.
// Example: "afterok:12345:67890" -> ["12345", "67890"]
func parseDependencies(s string) []string {
	// Common patterns: afterok:12345, afterany:12345:67890
	parts := strings.Split(s, ":")
	var jobIDs []string
	for _, part := range parts {
		// Skip type indicators (afterok, afterany, etc.)
		if _, err := strconv.Atoi(part); err == nil {
			jobIDs = append(jobIDs, part)
		}
	}
	return jobIDs
}

// DetectWorkloadType analyzes the script to determine workload type.
// This is Slurm-specific workload detection based on script content.
func DetectWorkloadType(script string) WorkloadType {
	scriptLower := strings.ToLower(script)

	// ML Training Frameworks (check most specific first)

	// JAX detection (check before TensorFlow since JAX often uses TF backend)
	if strings.Contains(scriptLower, "import jax") ||
		strings.Contains(scriptLower, "from jax") ||
		strings.Contains(scriptLower, "jax.distributed") {
		return WorkloadTypeJAX
	}

	// PyTorch detection
	if strings.Contains(scriptLower, "torch.distributed") ||
		strings.Contains(scriptLower, "torchrun") ||
		strings.Contains(scriptLower, "pytorch") ||
		strings.Contains(scriptLower, "import torch") {
		return WorkloadTypePyTorch
	}

	// TensorFlow detection
	if strings.Contains(scriptLower, "tensorflow") ||
		strings.Contains(scriptLower, "tf.distribute") ||
		strings.Contains(scriptLower, "import tensorflow") {
		return WorkloadTypeTensorFlow
	}

	// XGBoost detection
	if strings.Contains(scriptLower, "xgboost") ||
		strings.Contains(scriptLower, "import xgb") ||
		strings.Contains(scriptLower, "xgb.dask") {
		return WorkloadTypeXGBoost
	}

	// PaddlePaddle detection
	if strings.Contains(scriptLower, "paddle") ||
		strings.Contains(scriptLower, "import paddle") {
		return WorkloadTypePaddlePaddle
	}

	// Distributed Compute Frameworks

	// Ray Train (specific Ray training)
	if strings.Contains(scriptLower, "ray.train") ||
		strings.Contains(scriptLower, "from ray.train") ||
		strings.Contains(scriptLower, "train.torch.torchtrainer") {
		return WorkloadTypeRayTrain
	}

	// Ray Serve (inference)
	if strings.Contains(scriptLower, "ray.serve") ||
		strings.Contains(scriptLower, "from ray.serve") ||
		strings.Contains(scriptLower, "@serve.deployment") {
		return WorkloadTypeRayServe
	}

	// Ray (general - after specific Ray types)
	if strings.Contains(scriptLower, "ray start") ||
		strings.Contains(scriptLower, "ray.init") ||
		strings.Contains(scriptLower, "import ray") {
		return WorkloadTypeRay
	}

	// Dask detection
	if strings.Contains(scriptLower, "dask") ||
		strings.Contains(scriptLower, "import dask") ||
		strings.Contains(scriptLower, "from dask") {
		return WorkloadTypeDask
	}

	// Spark detection
	if strings.Contains(scriptLower, "spark-submit") ||
		strings.Contains(scriptLower, "pyspark") ||
		strings.Contains(scriptLower, "from pyspark") {
		return WorkloadTypeSpark
	}

	// Inference/Serving

	// vLLM detection
	if strings.Contains(scriptLower, "vllm") ||
		strings.Contains(scriptLower, "vllm.entrypoints") {
		return WorkloadTypevLLM
	}

	// KServe detection
	if strings.Contains(scriptLower, "kserve") ||
		strings.Contains(scriptLower, "inferenceservice") {
		return WorkloadTypeKServe
	}

	// Triton detection
	if strings.Contains(scriptLower, "tritonserver") ||
		(strings.Contains(scriptLower, "triton") && strings.Contains(scriptLower, "inference")) {
		return WorkloadTypeTriton
	}

	// HPC Simulations

	// OpenFOAM detection
	if strings.Contains(scriptLower, "openfoam") ||
		strings.Contains(scriptLower, "simplefoam") ||
		strings.Contains(scriptLower, "pisofoam") {
		return WorkloadTypeOpenFOAM
	}

	// GROMACS detection
	if strings.Contains(scriptLower, "gromacs") ||
		strings.Contains(scriptLower, "gmx") ||
		strings.Contains(scriptLower, "mdrun") {
		return WorkloadTypeGROMACS
	}

	// LAMMPS detection
	if strings.Contains(scriptLower, "lammps") ||
		strings.Contains(scriptLower, "lmp_") {
		return WorkloadTypeLAMMPS
	}

	// MPI detection (generic HPC)
	if strings.Contains(scriptLower, "mpirun") ||
		strings.Contains(scriptLower, "mpiexec") ||
		(strings.Contains(scriptLower, "srun") && strings.Contains(scriptLower, "mpi")) {
		return WorkloadTypeMPI
	}

	// Default to generic batch
	return WorkloadTypeGenericBatch
}
