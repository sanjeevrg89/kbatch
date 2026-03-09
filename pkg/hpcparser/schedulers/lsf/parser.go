package lsf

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

// lsfParser implements the parser.Parser interface for LSF job scripts.
type lsfParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures an lsfParser during construction.
type Option func(*lsfParser)

// WithStrict enables strict parsing mode.
func WithStrict() Option {
	return func(p *lsfParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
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

// bsubRegex matches #BSUB directive lines.
var bsubRegex = regexp.MustCompile(`^\s*#BSUB\s+(.+)$`)

// Parse reads an LSF job script and returns a unified JobSpec.
func (p *lsfParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "lsf",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	scanner := bufio.NewScanner(r)
	lineNum := 0
	var scriptLines []string
	pastDirectives := false

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		if matches := bsubRegex.FindStringSubmatch(line); matches != nil {
			p.parseDirective(spec, matches[1], line, lineNum, &errors)
			continue
		}

		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			pastDirectives = true
		}
		if pastDirectives {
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
		p.setDefaults(spec)
	}

	if errors.HasErrors() {
		return spec, errors
	}

	return spec, nil
}

// parseDirective parses a single #BSUB directive argument string.
func (p *lsfParser) parseDirective(spec *ir.JobSpec, args, raw string, lineNum int, errors *hpcerrors.ErrorList) {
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

	matched := false
	for _, mapping := range lsfDirectives {
		if mapping.BSUBFlag == flag {
			matched = true
			p.applyMapping(spec, mapping, value, raw, lineNum)
			break
		}
	}

	if !matched && p.strict {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Line:    lineNum,
			Field:   flag,
			Message: "unknown or unsupported BSUB directive",
			Raw:     raw,
		})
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
func (p *lsfParser) applyMapping(spec *ir.JobSpec, mapping DirectiveMapping, value, raw string, lineNum int) {
	switch mapping.JobSpecField {
	case "JobName":
		spec.JobName = value
	case "Queue":
		spec.Queue = value
	case "Account":
		spec.Account = value
	case "Resources.CpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.CpuCount = v
		}
	case "Resources.Memory":
		spec.Resources.Memory = value
	case "Resources.Walltime":
		spec.Resources.Walltime = parseTimeLimit(value)
	case "Resources.GpuCount":
		spec.Resources.GpuCount = parseGPU(value)
	case "Constraints":
		spec.Constraints = value
	case "OutputFile":
		spec.OutputFile = value
	case "ErrorFile":
		spec.ErrorFile = value
	case "MailUser":
		spec.MailUser = value
	case "MailType":
		if spec.MailType != "" {
			spec.MailType += ","
		}
		spec.MailType += value
	case "Dependencies":
		spec.Dependencies = append(spec.Dependencies, value)
	}
}

// parseTimeLimit converts LSF time formats to time.Duration.
// LSF uses HH:MM or minutes.
func parseTimeLimit(s string) time.Duration {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 1:
		m, _ := strconv.Atoi(parts[0])
		return time.Duration(m) * time.Minute
	case 2:
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
	case 3:
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		sec, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
	}
	return 0
}

// parseGPU parses LSF GPU specification.
func parseGPU(value string) int {
	// Try parsing as num:N or just N
	value = strings.TrimSpace(value)
	if strings.Contains(value, "num=") {
		parts := strings.Split(value, ":")
		for _, p := range parts {
			if strings.HasPrefix(p, "num=") {
				if n, err := strconv.Atoi(strings.TrimPrefix(p, "num=")); err == nil {
					return n
				}
			}
		}
	}
	if n, err := strconv.Atoi(value); err == nil {
		return n
	}
	return 1
}

// setDefaults sets permissive defaults for missing values.
func (p *lsfParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
	}
}

// Detect analyzes the input to determine if this parser can handle it.
func (p *lsfParser) Detect(r io.Reader) (string, float64, []string, error) {
	content, err := io.ReadAll(r)
	if err != nil {
		return "", 0, nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for detection",
			Err:     err,
		}
	}

	lines := strings.Split(string(content), "\n")
	bsubCount := 0
	totalLines := len(lines)
	var reasons []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#BSUB") {
			bsubCount++
			reasons = append(reasons, trimmed)
		}
	}

	if bsubCount == 0 {
		return "lsf", 0.0, []string{"no #BSUB directives found"}, nil
	}

	confidence := float64(bsubCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}
	if confidence < 0.5 {
		confidence = 0.5
	}

	return "lsf", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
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
	hasBSUB := false

	for _, line := range lines {
		if bsubRegex.MatchString(line) {
			hasBSUB = true
		}
	}

	if !hasBSUB {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "#BSUB",
			Message: "no #BSUB directives found in script",
		})
	}

	return validationErrors, nil
}
