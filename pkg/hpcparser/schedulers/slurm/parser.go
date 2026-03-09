// Package slurm provides a Slurm scheduler parser implementing the hpcparser.Parser interface.
// This package parses SBATCH directives from Slurm job scripts and produces
// scheduler-agnostic JobSpec structures.
package slurm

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

// slurmParser implements the parser.Parser interface for Slurm job scripts.
type slurmParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a slurmParser during construction.
type Option func(*slurmParser)

// WithStrict enables strict parsing mode where unknown directives cause errors.
func WithStrict() Option {
	return func(p *slurmParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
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

// sbatchRegex matches #SBATCH directive lines with optional flag and value.
var sbatchRegex = regexp.MustCompile(`^\s*#SBATCH\s+(.+)$`)

// isNonDirectiveComment returns true if the line is a shell comment but NOT an #SBATCH directive.
func isNonDirectiveComment(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#SBATCH")
}

// Parse reads a Slurm job script and returns a unified JobSpec.
// It extracts #SBATCH directives and separates the shell script body.
func (p *slurmParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "slurm",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	p.logger.Debug("starting parse", "scheduler", "slurm", "strict", p.strict)

	scanner := bufio.NewScanner(r)
	lineNum := 0
	var scriptLines []string
	pastDirectives := false

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Skip shebang
		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		// Parse SBATCH directives
		if matches := sbatchRegex.FindStringSubmatch(line); matches != nil {
			p.parseDirective(spec, matches[1], line, lineNum, &errors)
			continue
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

	// Set permissive defaults
	if !p.strict {
		p.setDefaults(spec)
	}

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

// parseDirective parses a single #SBATCH directive argument string.
func (p *slurmParser) parseDirective(spec *ir.JobSpec, args, raw string, lineNum int, errors *hpcerrors.ErrorList) {
	args = strings.TrimSpace(args)

	// Split on = for --key=value or use space for --key value
	var flag, value string
	if strings.Contains(args, "=") {
		parts := strings.SplitN(args, "=", 2)
		flag = strings.TrimSpace(parts[0])
		value = strings.TrimSpace(parts[1])
	} else {
		parts := strings.Fields(args)
		flag = parts[0]
		if len(parts) > 1 {
			value = strings.Join(parts[1:], " ")
		}
	}

	matched := false
	for _, mapping := range slurmDirectives {
		if mapping.SBATCHFlag == flag {
			matched = true
			p.applyMapping(spec, mapping, value, raw, lineNum)
			break
		}
	}

	if !matched {
		if p.strict {
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindError,
				Line:    lineNum,
				Field:   flag,
				Message: "unknown or unsupported SBATCH directive",
				Raw:     raw,
			})
		} else {
			// Store unknown directives in Extensions
			spec.Extensions[flag] = value
		}
	}

	spec.Directives = append(spec.Directives, ir.Directive{
		Line:     lineNum,
		Key:      flag,
		Value:    value,
		Raw:      raw,
		Explicit: true,
	})
}

// applyMapping applies a directive mapping to the JobSpec fields.
func (p *slurmParser) applyMapping(spec *ir.JobSpec, mapping DirectiveMapping, value, raw string, lineNum int) {
	switch mapping.JobSpecField {
	case "Resources.NodeCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.NodeCount = v
		}
	case "Resources.CpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.CpuCount = v
		}
	case "Resources.Memory":
		spec.Resources.Memory = value
	case "Resources.GpuCount":
		spec.Resources.GpuCount = parseGPU(value, spec)
	case "Resources.Walltime":
		spec.Resources.Walltime = parseTimeLimit(value)
	case "Queue":
		spec.Queue = value
	case "Account":
		spec.Account = value
	case "QoS":
		spec.QoS = value
	case "JobName":
		spec.JobName = value
	case "OutputFile":
		spec.OutputFile = value
	case "ErrorFile":
		spec.ErrorFile = value
	case "WorkingDirectory":
		spec.WorkingDirectory = value
	case "MailUser":
		spec.MailUser = value
	case "MailType":
		spec.MailType = value
	case "Dependencies":
		spec.Dependencies = append(spec.Dependencies, value)
	case "Constraints":
		spec.Constraints = value
	case "ArrayIndex":
		spec.ArrayIndex = value
	case "Extensions.Exclusive":
		spec.Extensions["exclusive"] = true
	case "Extensions.Requeue":
		spec.Extensions["requeue"] = true
	case "Extensions.BeginTime":
		spec.Extensions["beginTime"] = value
	}
}

// parseGPU parses the --gres=gpu:N or --gres=gpu:type:N syntax.
func parseGPU(value string, spec *ir.JobSpec) int {
	// Format: gpu:N or gpu:type:N
	parts := strings.Split(value, ":")
	switch len(parts) {
	case 1:
		// Just "gpu"
		return 1
	case 2:
		// gpu:N or gpu:type
		if n, err := strconv.Atoi(parts[1]); err == nil {
			return n
		}
		// gpu:type (assume 1)
		spec.Resources.GpuType = parts[1]
		return 1
	case 3:
		// gpu:type:N
		spec.Resources.GpuType = parts[1]
		if n, err := strconv.Atoi(parts[2]); err == nil {
			return n
		}
		return 1
	default:
		return 1
	}
}

// parseTimeLimit converts Slurm time formats to time.Duration.
// Supported formats: MM, MM:SS, HH:MM:SS, D-HH:MM:SS, D-HH.
func parseTimeLimit(s string) time.Duration {
	s = strings.TrimSpace(s)

	// D-HH:MM:SS or D-HH
	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		days, _ := strconv.Atoi(parts[0])
		dur := time.Duration(days) * 24 * time.Hour
		if len(parts) > 1 {
			dur += parseTimeLimit(parts[1])
		}
		return dur
	}

	parts := strings.Split(s, ":")
	switch len(parts) {
	case 1:
		// Minutes only
		m, _ := strconv.Atoi(parts[0])
		return time.Duration(m) * time.Minute
	case 2:
		// MM:SS
		m, _ := strconv.Atoi(parts[0])
		sec, _ := strconv.Atoi(parts[1])
		return time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
	case 3:
		// HH:MM:SS
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		sec, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
	}

	return 0
}

// setDefaults sets permissive defaults for missing values.
func (p *slurmParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "--nodes", Value: "1", Raw: "default", Explicit: false,
		})
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "--cpus-per-task", Value: "1", Raw: "default", Explicit: false,
		})
	}
}

// slurmKeyIndicators are directive prefixes that strongly indicate a Slurm script.
var slurmKeyIndicators = []string{
	"#SBATCH",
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

	lines := strings.Split(string(content), "\n")
	slurmCount := 0
	totalLines := len(lines)
	var reasons []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#SBATCH") {
			slurmCount++
			reasons = append(reasons, trimmed)
		}
	}

	if slurmCount == 0 {
		return "slurm", 0.0, []string{"no #SBATCH directives found"}, nil
	}

	confidence := float64(slurmCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}
	if confidence < 0.5 && slurmCount > 0 {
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
	hasSbatch := false

	for lineNum, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#!") {
			continue
		}

		if matches := sbatchRegex.FindStringSubmatch(line); matches != nil {
			hasSbatch = true
			args := strings.TrimSpace(matches[1])

			// Check for known directives
			var flag string
			if strings.Contains(args, "=") {
				flag = strings.TrimSpace(strings.SplitN(args, "=", 2)[0])
			} else {
				flag = strings.Fields(args)[0]
			}

			if p.strict {
				known := false
				for _, mapping := range slurmDirectives {
					if mapping.SBATCHFlag == flag {
						known = true
						break
					}
				}
				if !known {
					validationErrors = append(validationErrors, hpcerrors.ValidationError{
						Line:    lineNum + 1,
						Field:   flag,
						Message: "unknown SBATCH directive",
						Value:   trimmed,
					})
				}
			}
		}
	}

	if !hasSbatch {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "#SBATCH",
			Message: "no #SBATCH directives found in script",
			Value:   "",
		})
	}

	return validationErrors, nil
}

// DetectWorkloadType analyzes the script body to determine the workload type.
// This is content-based detection using known framework patterns.
func DetectWorkloadType(script string) WorkloadType {
	scriptLower := strings.ToLower(script)

	// JAX detection
	if strings.Contains(scriptLower, "import jax") || strings.Contains(scriptLower, "from jax") {
		return WorkloadTypeJAX
	}
	// PyTorch detection
	if strings.Contains(scriptLower, "torch.distributed") || strings.Contains(scriptLower, "torchrun") || strings.Contains(scriptLower, "import torch") {
		return WorkloadTypePyTorch
	}
	// TensorFlow detection
	if strings.Contains(scriptLower, "tensorflow") || strings.Contains(scriptLower, "tf.distribute") {
		return WorkloadTypeTensorFlow
	}
	// MPI detection
	if strings.Contains(scriptLower, "mpirun") || strings.Contains(scriptLower, "mpiexec") || strings.Contains(scriptLower, "srun") {
		return WorkloadTypeMPI
	}
	// vLLM detection
	if strings.Contains(scriptLower, "vllm") {
		return WorkloadTypevLLM
	}
	// Ray detection
	if strings.Contains(scriptLower, "ray start") || strings.Contains(scriptLower, "import ray") {
		return WorkloadTypeRay
	}

	return WorkloadTypeGenericBatch
}
