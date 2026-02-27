// Package gridengine provides a Grid Engine/SGE scheduler parser implementing the hpcparser.Parser interface.
// This package parses #$ directives from Grid Engine/SGE job scripts and produces
// scheduler-agnostic JobSpec structures.
package gridengine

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

// gridengineParser implements the parser.Parser interface for Grid Engine/SGE scripts.
type gridengineParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a gridengineParser during construction.
type Option func(*gridengineParser)

// WithStrict enables strict parsing mode (errors on unknown directives).
func WithStrict() Option {
	return func(p *gridengineParser) {
		p.strict = true
	}
}

// WithLogger sets a custom logger for the parser.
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

// Regex patterns for parsing #$ directives.
// Note: #$ is also valid shell comment syntax ($$=$shell_pid prefix).
// All patterns must be specific enough to avoid matching arbitrary shell lines.
var sgeRegex = map[string]*regexp.Regexp{
	"job-name":  regexp.MustCompile(`#\$\s+-N\s+(\S+)`),
	"queue":     regexp.MustCompile(`#\$\s+-q\s+(\S+)`),
	"pe":        regexp.MustCompile(`#\$\s+-pe\s+(\S+)\s+(\d+)`),   // parallel environment and slots
	"l-h_rt":   regexp.MustCompile(`#\$\s+-l\s+h_rt=(\S+)`),        // hard runtime limit
	"l-s_rt":   regexp.MustCompile(`#\$\s+-l\s+s_rt=(\S+)`),        // soft runtime limit
	"l-h_vmem": regexp.MustCompile(`#\$\s+-l\s+h_vmem=(\S+)`),      // hard memory per slot
	"l-mem":    regexp.MustCompile(`#\$\s+-l\s+mem_free=(\S+)`),     // free memory required
	"l-gpu":    regexp.MustCompile(`#\$\s+-l\s+gpu=(\d+)`),          // GPU request
	"output":   regexp.MustCompile(`#\$\s+-o\s+(\S+)`),
	"error":    regexp.MustCompile(`#\$\s+-e\s+(\S+)`),
	"cwd":      regexp.MustCompile(`#\$\s+-cwd`),                    // current working directory flag
	"merge":    regexp.MustCompile(`#\$\s+-j\s+y`),                  // merge stdout and stderr
	"mail-user": regexp.MustCompile(`#\$\s+-M\s+(\S+)`),
	"mail-type": regexp.MustCompile(`#\$\s+-m\s+(\S+)`),
	"priority": regexp.MustCompile(`#\$\s+-p\s+(-?\d+)`),
	"hold":     regexp.MustCompile(`#\$\s+-h`),                      // submit in hold state
	"project":  regexp.MustCompile(`#\$\s+-P\s+(\S+)`),              // project (takes precedence)
	"account":  regexp.MustCompile(`#\$\s+-A\s+(\S+)`),              // account
	"array":    regexp.MustCompile(`#\$\s+-t\s+(\S+)`),              // array job range
}

// sgeKnownFlags is the set of SGE-specific flags that can follow #$ to indicate
// a genuine SGE directive (as opposed to an arbitrary shell comment starting with #$).
var sgeKnownFlags = []string{
	"-N", "-q", "-pe", "-l", "-o", "-e", "-cwd", "-j", "-M", "-m",
	"-p", "-h", "-P", "-A", "-t", "-v", "-V", "-S", "-b", "-r",
	"-hold_jid", "-hold_jid_ad", "-wd", "-tc", "-w",
}

// Parse reads a Grid Engine job script and returns a unified JobSpec.
// It implements the parser.Parser interface.
func (p *gridengineParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "gridengine",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	p.logger.Debug("starting parse", "scheduler", "gridengine", "strict", p.strict)

	scriptLines := []string{}
	scanner := bufio.NewScanner(r)
	lineNum := 0
	mergeOutputToError := false

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Skip shebang
		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		// Check for #$ directives - must also have a known SGE flag
		if strings.HasPrefix(trimmed, "#$") {
			if isSGEDirective(trimmed) {
				p.parseDirective(spec, line, trimmed, lineNum, &errors, &mergeOutputToError)
			}
			// If not a recognized SGE directive, treat as shell comment (skip)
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

	// Handle -j y (merge stderr to stdout): set ErrorFile = OutputFile
	if mergeOutputToError && spec.OutputFile != "" {
		spec.ErrorFile = spec.OutputFile
	}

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

// isSGEDirective checks if a line starting with #$ is a genuine SGE directive
// by checking whether it's followed by a known SGE flag.
// This prevents #$ shell comment syntax from being mistaken for SGE directives.
func isSGEDirective(trimmed string) bool {
	// After #$, there must be whitespace then a known SGE flag
	rest := strings.TrimPrefix(trimmed, "#$")
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return false
	}

	for _, flag := range sgeKnownFlags {
		if rest == flag || strings.HasPrefix(rest, flag+" ") || strings.HasPrefix(rest, flag+"\t") {
			return true
		}
	}

	return false
}

// parseDirective extracts #$ directive values from a single line.
// It tracks line numbers and field context for all parsed directives.
func (p *gridengineParser) parseDirective(
	spec *ir.JobSpec,
	line, trimmed string,
	lineNum int,
	errors *hpcerrors.ErrorList,
	mergeOutput *bool,
) {
	matched := false

	// Job name (-N)
	if m := sgeRegex["job-name"].FindStringSubmatch(line); m != nil {
		spec.JobName = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "job-name", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Queue (-q)
	if m := sgeRegex["queue"].FindStringSubmatch(line); m != nil {
		spec.Queue = strings.TrimSpace(m[1])
		spec.QoS = mapSGEQueueToQOS(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "queue", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Parallel environment (-pe <name> <slots>)
	if m := sgeRegex["pe"].FindStringSubmatch(line); m != nil {
		peName := strings.ToLower(strings.TrimSpace(m[1]))
		slots, _ := strconv.Atoi(m[2])

		switch peName {
		case "smp", "shared":
			// Single node, multiple cores
			spec.Resources.NodeCount = 1
			spec.Resources.CpuCount = slots
		case "mpi", "orte", "openmpi", "mpich":
			// Distributed across nodes: 1 CPU per node (simplified assumption)
			spec.Resources.NodeCount = slots
			spec.Resources.CpuCount = 1
		default:
			// Unknown PE: assume distributed
			spec.Resources.NodeCount = slots
			spec.Resources.CpuCount = 1
		}

		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "pe", Value: m[1] + " " + m[2], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Hard runtime limit (-l h_rt=)
	if m := sgeRegex["l-h_rt"].FindStringSubmatch(line); m != nil {
		spec.Resources.Walltime = parseSGETime(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "h_rt", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Soft runtime limit (-l s_rt=) - only if hard runtime not already set
	if spec.Resources.Walltime == 0 {
		if m := sgeRegex["l-s_rt"].FindStringSubmatch(line); m != nil {
			spec.Resources.Walltime = parseSGETime(m[1])
			spec.Directives = append(spec.Directives, ir.Directive{
				Line: lineNum, Key: "s_rt", Value: m[1], Raw: line, Explicit: true,
			})
			matched = true
		}
	}

	// Hard memory per slot (-l h_vmem=)
	if m := sgeRegex["l-h_vmem"].FindStringSubmatch(line); m != nil {
		spec.Resources.Memory = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "h_vmem", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Free memory required (-l mem_free=) - only if h_vmem not already set
	if spec.Resources.Memory == "" {
		if m := sgeRegex["l-mem"].FindStringSubmatch(line); m != nil {
			spec.Resources.Memory = strings.TrimSpace(m[1])
			spec.Directives = append(spec.Directives, ir.Directive{
				Line: lineNum, Key: "mem_free", Value: m[1], Raw: line, Explicit: true,
			})
			matched = true
		}
	}

	// GPU request (-l gpu=)
	if m := sgeRegex["l-gpu"].FindStringSubmatch(line); m != nil {
		gpus, _ := strconv.Atoi(m[1])
		spec.Resources.GpuCount = gpus
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "gpu", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Output file (-o)
	if m := sgeRegex["output"].FindStringSubmatch(line); m != nil {
		spec.OutputFile = expandSGEVariables(strings.TrimSpace(m[1]))
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "output", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Error file (-e)
	if m := sgeRegex["error"].FindStringSubmatch(line); m != nil {
		spec.ErrorFile = expandSGEVariables(strings.TrimSpace(m[1]))
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "error", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Current working directory flag (-cwd)
	if sgeRegex["cwd"].MatchString(line) {
		spec.Extensions["cwd"] = true
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "cwd", Value: "true", Raw: line, Explicit: true,
		})
		matched = true
	}

	// Merge stdout and stderr (-j y)
	// Defer actual merge until after output file is parsed
	if sgeRegex["merge"].MatchString(line) {
		*mergeOutput = true
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "merge", Value: "y", Raw: line, Explicit: true,
		})
		matched = true
	}

	// Mail user (-M)
	if m := sgeRegex["mail-user"].FindStringSubmatch(line); m != nil {
		spec.MailUser = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mail-user", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Mail type (-m) - SGE: b=begin, e=end, a=abort, s=suspend, n=none
	if m := sgeRegex["mail-type"].FindStringSubmatch(line); m != nil {
		spec.MailType = mapSGEMailType(strings.TrimSpace(m[1]))
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mail-type", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Priority (-p) - SGE: -1023 to +1024
	if m := sgeRegex["priority"].FindStringSubmatch(line); m != nil {
		priority, _ := strconv.Atoi(m[1])
		spec.Extensions["priority"] = priority
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "priority", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Hold state (-h)
	if sgeRegex["hold"].MatchString(line) {
		spec.Extensions["hold"] = true
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "hold", Value: "true", Raw: line, Explicit: true,
		})
		matched = true
	}

	// Project (-P) - takes precedence over account (-A)
	if m := sgeRegex["project"].FindStringSubmatch(line); m != nil {
		spec.Account = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "project", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Account (-A)
	if m := sgeRegex["account"].FindStringSubmatch(line); m != nil {
		// Only set if project (-P) has not been set, to preserve -P precedence
		// (If -A comes after -P, -A will overwrite; if -P comes after -A, -P overwrites.)
		// Matching original behavior: last one wins.
		spec.Account = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "account", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Array job (-t range)
	if m := sgeRegex["array"].FindStringSubmatch(line); m != nil {
		spec.ArrayIndex = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "array", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Handle unknown directives
	if !matched {
		parts := strings.Fields(trimmed)
		field := "unknown"
		if len(parts) >= 2 {
			field = parts[1]
			if idx := strings.Index(field, "="); idx > 0 {
				field = field[:idx]
			}
		}

		if p.strict {
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindError,
				Line:    lineNum,
				Field:   field,
				Message: "unknown or unsupported SGE directive",
				Raw:     trimmed,
			})
			p.logger.Warn("unknown directive (strict mode)",
				"line", lineNum,
				"field", field,
				"raw", trimmed,
			)
		} else {
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindWarning,
				Line:    lineNum,
				Field:   field,
				Message: "unknown SGE directive, ignoring",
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
func (p *gridengineParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "nodes", Value: "1", Raw: "default", Explicit: false,
		})
	}

	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "cpus", Value: "1", Raw: "default", Explicit: false,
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
// Required fields for strict SGE validation:
//   - JobName (-N)
//   - OutputFile (-o)
//   - Resources: at least one of NodeCount, CpuCount, Memory
//   - Walltime (-l h_rt= or -l s_rt=)
func (p *gridengineParser) validateRequiredFields(spec *ir.JobSpec, errors *hpcerrors.ErrorList) {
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
			Message: "required field missing: runtime limit (-l h_rt= or -l s_rt=)",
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
			Message: "required: at least one resource specification (-pe, -l h_vmem=, or -l mem_free=)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "resources")
	}

	// Validate resource values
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
		line := findDirectiveLine("cpus")
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    line,
			Field:   "cpus",
			Message: "invalid value: CPU count cannot be negative",
			Raw:     strconv.Itoa(spec.Resources.CpuCount),
		})
	}

	if spec.Resources.GpuCount < 0 {
		line := findDirectiveLine("gpu")
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    line,
			Field:   "gpu",
			Message: "invalid value: GPU count cannot be negative",
			Raw:     strconv.Itoa(spec.Resources.GpuCount),
		})
	}
}

// Detect analyzes the input to determine if this parser can handle it.
// Returns the scheduler name, confidence score (0.0-1.0), reasons, and error.
//
// IMPORTANT: #$ is also valid shell comment syntax (e.g., "# $variable").
// This function only counts lines where #$ is followed by a known SGE flag
// to avoid false positives.
func (p *gridengineParser) Detect(r io.Reader) (string, float64, []string, error) {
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

	sgeCount := 0
	reasons := []string{}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#$") {
			continue
		}

		// Only count as SGE directive if followed by a known SGE flag
		if !isSGEDirective(trimmed) {
			continue
		}

		sgeCount++

		// Extract flag name for reasons
		rest := strings.TrimPrefix(trimmed, "#$")
		rest = strings.TrimSpace(rest)
		parts := strings.Fields(rest)
		if len(parts) >= 1 {
			reasons = append(reasons, parts[0])
		}
	}

	if sgeCount == 0 {
		return "gridengine", 0.0, []string{"no SGE directives found"}, nil
	}

	// Confidence formula: ratio of SGE directive lines to total lines, max 0.95
	confidence := float64(sgeCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}

	// Minimum confidence if we found at least one valid SGE directive
	if confidence < 0.5 {
		confidence = 0.5
	}

	return "gridengine", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
func (p *gridengineParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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

		// Only process lines that start with #$
		if !strings.HasPrefix(trimmed, "#$") {
			continue
		}

		// Check for malformed directives: #$ with no flag at all
		rest := strings.TrimPrefix(trimmed, "#$")
		rest = strings.TrimSpace(rest)
		if rest == "" {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   "#$",
				Message: "directive has no value",
				Value:   trimmed,
			})
			continue
		}

		// Check that the next token is a flag (starts with -)
		parts := strings.Fields(rest)
		if len(parts) == 0 {
			continue
		}

		directive := parts[0]
		if !strings.HasPrefix(directive, "-") {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   directive,
				Message: "SGE directive flag must start with '-'",
				Value:   trimmed,
			})
			continue
		}

		// In strict mode, check for unknown directives
		if p.strict {
			known := false
			for _, flag := range sgeKnownFlags {
				if directive == flag {
					known = true
					break
				}
			}
			if !known {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   directive,
					Message: "unknown SGE directive",
					Value:   directive,
				})
			}
		}
	}

	return validationErrors, nil
}

// parseSGETime parses SGE time format to a duration.
// Supported formats: HH:MM:SS, MM:SS, or plain seconds.
func parseSGETime(s string) time.Duration {
	s = strings.TrimSpace(s)

	// Try HH:MM:SS or MM:SS format
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		switch len(parts) {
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
		}
	}

	// Plain seconds
	seconds, _ := strconv.Atoi(s)
	return time.Duration(seconds) * time.Second
}

// expandSGEVariables expands SGE environment variables to their portable equivalents.
// SGE-specific variables are mapped to common equivalents for portability.
func expandSGEVariables(path string) string {
	replacements := map[string]string{
		"$JOB_ID":        "${SLURM_JOB_ID}",
		"$JOB_NAME":      "${SLURM_JOB_NAME}",
		"$SGE_TASK_ID":   "${SLURM_ARRAY_TASK_ID}",
		"${JOB_ID}":      "${SLURM_JOB_ID}",
		"${JOB_NAME}":    "${SLURM_JOB_NAME}",
		"${SGE_TASK_ID}": "${SLURM_ARRAY_TASK_ID}",
	}

	for old, newVal := range replacements {
		path = strings.ReplaceAll(path, old, newVal)
	}

	return path
}

// mapSGEMailType converts SGE mail type flags to a normalized string.
// SGE: b=begin, e=end, a=abort, s=suspend, n=none
// Output: comma-separated list of BEGIN, END, FAIL, NONE
func mapSGEMailType(sgeType string) string {
	var types []string

	if strings.Contains(sgeType, "n") {
		return "NONE"
	}
	if strings.Contains(sgeType, "b") {
		types = append(types, "BEGIN")
	}
	if strings.Contains(sgeType, "e") {
		types = append(types, "END")
	}
	if strings.Contains(sgeType, "a") {
		types = append(types, "FAIL")
	}
	if strings.Contains(sgeType, "s") {
		types = append(types, "SUSPEND")
	}

	if len(types) == 0 {
		return "NONE"
	}

	return strings.Join(types, ",")
}

// mapSGEQueueToQOS maps SGE queue names to QOS levels using naming conventions.
// This is heuristic-based and may not match all site configurations.
func mapSGEQueueToQOS(queue string) string {
	queueLower := strings.ToLower(queue)

	switch {
	case strings.Contains(queueLower, "urgent") || strings.Contains(queueLower, "express"):
		return "urgent"
	case strings.Contains(queueLower, "high") || strings.Contains(queueLower, "priority"):
		return "high"
	case strings.Contains(queueLower, "gpu"):
		return "high"
	case strings.Contains(queueLower, "low") || strings.Contains(queueLower, "idle"):
		return "low"
	default:
		return "normal"
	}
}
