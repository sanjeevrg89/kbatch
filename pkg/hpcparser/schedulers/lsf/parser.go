// Package lsf provides an LSF scheduler parser implementing the hpcparser.Parser interface.
// This package parses BSUB directives from LSF job scripts and produces
// scheduler-agnostic JobSpec structures.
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

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// lsfParser implements the parser.Parser interface for LSF BSUB scripts.
type lsfParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures an lsfParser during construction.
type Option func(*lsfParser)

// WithStrict enables strict parsing mode (errors on unknown directives).
func WithStrict() Option {
	return func(p *lsfParser) {
		p.strict = true
	}
}

// WithLogger sets a custom logger for the parser.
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

// Regex patterns for parsing #BSUB directives
var bsubRegex = map[string]*regexp.Regexp{
	"job-name":   regexp.MustCompile(`#BSUB\s+-J\s+(\S+)`),
	"queue":      regexp.MustCompile(`#BSUB\s+-q\s+(\S+)`),
	"walltime":   regexp.MustCompile(`#BSUB\s+-W\s+(\S+)`),
	"cores":      regexp.MustCompile(`#BSUB\s+-n\s+(\d+)`),
	"memory":     regexp.MustCompile(`#BSUB\s+-M\s+(\d+)`),
	"memory-alt": regexp.MustCompile(`#BSUB\s+-R\s+"rusage\[mem=(\d+)\]"`),
	"span":       regexp.MustCompile(`#BSUB\s+-R\s+"span\[(?:ptile|hosts)=(\d+)\]"`),
	"gpu":        regexp.MustCompile(`#BSUB\s+-gpu\s+"num=(\d+)(?::mode=(\w+))?"`),
	"output":     regexp.MustCompile(`#BSUB\s+-o\s+(\S+)`),
	"error":      regexp.MustCompile(`#BSUB\s+-e\s+(\S+)`),
	"project":    regexp.MustCompile(`#BSUB\s+-P\s+(\S+)`),
	"group":      regexp.MustCompile(`#BSUB\s+-G\s+(\S+)`),
	"cwd":        regexp.MustCompile(`#BSUB\s+-cwd\s+(\S+)`),
	"exclusive":  regexp.MustCompile(`#BSUB\s+-x`),
	"dependency": regexp.MustCompile(`#BSUB\s+-w\s+'(.+)'`),
}

// Parse reads an LSF job script and returns a unified JobSpec.
// It implements the parser.Parser interface.
func (p *lsfParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "lsf",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	// totalCores tracks -n value so span can compute NodeCount later
	totalCores := 0

	p.logger.Debug("starting parse", "scheduler", "lsf", "strict", p.strict)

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

		// Parse BSUB directives
		if strings.HasPrefix(trimmed, "#BSUB") {
			p.parseDirective(spec, line, lineNum, &totalCores, &errors)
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

// parseDirective extracts BSUB directive values from a single line.
// It tracks line numbers and field context for all parsed directives.
// totalCores is passed by pointer to allow the span directive to refine NodeCount/CpuCount.
func (p *lsfParser) parseDirective(spec *ir.JobSpec, line string, lineNum int, totalCores *int, errors *hpcerrors.ErrorList) {
	// Track if any known directive matched
	matched := false

	// Job name: -J
	if m := bsubRegex["job-name"].FindStringSubmatch(line); m != nil {
		spec.JobName = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "job-name", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Queue: -q
	if m := bsubRegex["queue"].FindStringSubmatch(line); m != nil {
		spec.Queue = strings.TrimSpace(m[1])
		spec.QoS = mapLSFQueueToQOS(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "queue", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Walltime: -W (HH:MM or minutes)
	if m := bsubRegex["walltime"].FindStringSubmatch(line); m != nil {
		spec.Resources.Walltime = parseLSFWalltime(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "walltime", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Total cores: -n
	// This sets initial CpuCount; span directive refines it into NodeCount + CpuCount.
	if m := bsubRegex["cores"].FindStringSubmatch(line); m != nil {
		cores, _ := strconv.Atoi(m[1])
		*totalCores = cores
		spec.Resources.CpuCount = cores
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "cores", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Span directive: -R "span[ptile=N]" or -R "span[hosts=N]"
	// ptile = processors per node; used to derive NodeCount from total cores.
	// NodeCount = totalCores / ptile, CpuCount = ptile.
	if m := bsubRegex["span"].FindStringSubmatch(line); m != nil {
		ptile, _ := strconv.Atoi(m[1])
		if *totalCores > 0 && ptile > 0 {
			nodeCount := *totalCores / ptile
			if nodeCount < 1 {
				nodeCount = 1
			}
			spec.Resources.NodeCount = nodeCount
			spec.Resources.CpuCount = ptile
		} else if ptile > 0 {
			// No -n seen yet; store ptile as CpuCount, NodeCount will default to 1
			spec.Resources.CpuCount = ptile
		}
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "span", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Memory: -M (MB)
	if m := bsubRegex["memory"].FindStringSubmatch(line); m != nil {
		memMB, _ := strconv.Atoi(m[1])
		spec.Resources.Memory = fmt.Sprintf("%dM", memMB)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "memory", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Memory (alternative): -R "rusage[mem=N]"
	if m := bsubRegex["memory-alt"].FindStringSubmatch(line); m != nil {
		memMB, _ := strconv.Atoi(m[1])
		spec.Resources.Memory = fmt.Sprintf("%dM", memMB)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "memory-alt", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// GPU: -gpu "num=N[:mode=M]"
	if m := bsubRegex["gpu"].FindStringSubmatch(line); m != nil {
		gpus, _ := strconv.Atoi(m[1])
		spec.Resources.GpuCount = gpus
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "gpu", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Output file: -o
	if m := bsubRegex["output"].FindStringSubmatch(line); m != nil {
		spec.OutputFile = expandLSFVariables(strings.TrimSpace(m[1]))
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "output", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Error file: -e
	if m := bsubRegex["error"].FindStringSubmatch(line); m != nil {
		spec.ErrorFile = expandLSFVariables(strings.TrimSpace(m[1]))
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "error", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Project/Account: -P
	if m := bsubRegex["project"].FindStringSubmatch(line); m != nil {
		spec.Account = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "project", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Group (account fallback): -G
	if m := bsubRegex["group"].FindStringSubmatch(line); m != nil {
		if spec.Account == "" {
			spec.Account = strings.TrimSpace(m[1])
		}
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "group", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Working directory: -cwd
	if m := bsubRegex["cwd"].FindStringSubmatch(line); m != nil {
		spec.WorkingDirectory = strings.TrimSpace(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "cwd", Value: m[1], Raw: line, Explicit: true,
		})
		matched = true
	}

	// Exclusive node access: -x
	if bsubRegex["exclusive"].MatchString(line) {
		spec.Extensions["exclusive"] = true
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "exclusive", Value: "true", Raw: line, Explicit: true,
		})
		matched = true
	}

	// Dependency: -w 'expression'
	if m := bsubRegex["dependency"].FindStringSubmatch(line); m != nil {
		spec.Dependencies = parseLSFDependencies(m[1])
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "dependency", Value: m[1], Raw: line, Explicit: true,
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
			if idx := strings.Index(field, "="); idx > 0 {
				field = field[:idx]
			}
		}

		if p.strict {
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindError,
				Line:    lineNum,
				Field:   field,
				Message: "unknown or unsupported BSUB directive",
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
				Message: "unknown BSUB directive, ignoring",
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
func (p *lsfParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "nodes", Value: "1", Raw: "default", Explicit: false,
		})
	}

	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "cores", Value: "1", Raw: "default", Explicit: false,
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
//   - JobName (-J)
//   - OutputFile (-o)
//   - Resources: at least one of NodeCount, CpuCount, Memory
//   - Walltime (-W)
func (p *lsfParser) validateRequiredFields(spec *ir.JobSpec, errors *hpcerrors.ErrorList) {
	findDirectiveLine := func(key string) int {
		for _, d := range spec.Directives {
			if d.Key == key && d.Explicit {
				return d.Line
			}
		}
		return 0
	}

	if spec.JobName == "" {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "job-name",
			Message: "required field missing: job name (-J)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "job-name")
	}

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

	if spec.Resources.Walltime == 0 {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "walltime",
			Message: "required field missing: walltime (-W)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "walltime")
	}

	hasResources := spec.Resources.NodeCount > 0 ||
		spec.Resources.CpuCount > 0 ||
		spec.Resources.Memory != ""

	if !hasResources {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "resources",
			Message: "required: at least one resource specification (-n, -M, or -R)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "resources")
	}

	// Validate non-negative resource values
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
		line := findDirectiveLine("cores")
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    line,
			Field:   "cores",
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
func (p *lsfParser) Detect(r io.Reader) (string, float64, []string, error) {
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

	bsubCount := 0
	reasons := []string{}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#BSUB") {
			bsubCount++
			// Extract directive flag for reasons list
			parts := strings.Fields(trimmed)
			if len(parts) >= 2 {
				reasons = append(reasons, parts[1])
			}
		}
	}

	if bsubCount == 0 {
		return "lsf", 0.0, []string{"no BSUB directives found"}, nil
	}

	// Confidence formula: ratio of BSUB lines to total lines, max 0.95
	confidence := float64(bsubCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}

	// Minimum confidence if we found at least one BSUB directive
	if confidence < 0.5 {
		confidence = 0.5
	}

	return "lsf", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
func (p *lsfParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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
		if !strings.HasPrefix(trimmed, "#BSUB") {
			continue
		}

		// Check for malformed directives (no flag after #BSUB)
		parts := strings.Fields(trimmed)
		if len(parts) < 2 {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   "BSUB",
				Message: "directive has no value",
				Value:   trimmed,
			})
			continue
		}

		directive := parts[1]

		// Directive must start with -
		if !strings.HasPrefix(directive, "-") {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   directive,
				Message: "unknown directive format: expected flag starting with -",
				Value:   trimmed,
			})
			continue
		}

		// Strict mode: check for unknown directives
		if p.strict {
			known := false
			for _, mapping := range lsfDirectives {
				if strings.HasPrefix(directive, mapping.BSUBFlag) {
					known = true
					break
				}
			}
			// Also allow -R (resource request - complex and multi-use)
			if directive == "-R" || directive == "-n" || directive == "-W" ||
				directive == "-M" || directive == "-gpu" {
				known = true
			}
			if !known {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   directive,
					Message: "unknown BSUB directive",
					Value:   directive,
				})
			}
		}
	}

	return validationErrors, nil
}

// parseLSFWalltime parses LSF walltime format to a duration.
// Formats: HH:MM or just minutes.
func parseLSFWalltime(s string) time.Duration {
	s = strings.TrimSpace(s)

	// Try HH:MM format
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		if len(parts) == 2 {
			h, _ := strconv.Atoi(parts[0])
			m, _ := strconv.Atoi(parts[1])
			return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
		}
	}

	// Otherwise, treat as minutes
	minutes, _ := strconv.Atoi(s)
	return time.Duration(minutes) * time.Minute
}

// expandLSFVariables expands LSF-specific variables in path strings.
// %J is the LSF job ID (mapped to LSF_JOBID env var reference).
// %I is the job array index.
func expandLSFVariables(path string) string {
	// %J = Job ID
	path = strings.ReplaceAll(path, "%J", "${LSF_JOBID}")

	// %I = Job array index
	path = strings.ReplaceAll(path, "%I", "${LSF_JOBINDEX}")

	return path
}

// mapLSFQueueToQOS maps LSF queue names to QOS levels using heuristics.
func mapLSFQueueToQOS(queue string) string {
	queueLower := strings.ToLower(queue)

	switch {
	case strings.Contains(queueLower, "urgent") || strings.Contains(queueLower, "express"):
		return "urgent"
	// Check "low" before "priority" to handle "low-priority" correctly
	case strings.Contains(queueLower, "low") || strings.Contains(queueLower, "idle"):
		return "low"
	case strings.Contains(queueLower, "high") || strings.Contains(queueLower, "priority"):
		return "high"
	case strings.Contains(queueLower, "gpu"):
		return "high" // GPU queues typically have higher priority
	default:
		return "normal"
	}
}

// parseLSFDependencies parses an LSF dependency expression into a list of job IDs.
// LSF dependency format examples:
//
//	done(12345)           - wait for job 12345 to complete successfully
//	ended(12345) && ended(67890) - wait for both jobs
//
// We extract numeric job IDs from within parentheses.
func parseLSFDependencies(s string) []string {
	// Match job IDs inside parentheses: done(12345) or ended(67890)
	jobIDRegex := regexp.MustCompile(`\((\d+)\)`)
	matches := jobIDRegex.FindAllStringSubmatch(s, -1)

	var jobIDs []string
	for _, m := range matches {
		if len(m) > 1 {
			jobIDs = append(jobIDs, m[1])
		}
	}

	// If no parenthesized IDs found, try direct numeric IDs
	if len(jobIDs) == 0 {
		parts := strings.FieldsFunc(s, func(c rune) bool {
			return c == '&' || c == '|' || c == ' ' || c == ','
		})
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if _, err := strconv.Atoi(part); err == nil {
				jobIDs = append(jobIDs, part)
			}
		}
	}

	return jobIDs
}

// DetectWorkloadType analyzes the script body to determine workload type.
// This is content-based detection using known framework patterns.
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
		strings.Contains(scriptLower, "blaunch") { // LSF uses blaunch for MPI
		return WorkloadTypeMPI
	}

	// Default to generic batch
	return WorkloadTypeGenericBatch
}
