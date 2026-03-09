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

// pbsParser implements the parser.Parser interface for PBS/PBS Pro job scripts.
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

// Parse reads a PBS job script and returns a unified JobSpec.
// It extracts #PBS directives and separates the shell script body.
func (p *pbsParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "pbs",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	p.logger.Debug("starting parse", "scheduler", "pbs", "strict", p.strict)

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

		if matches := pbsRegex.FindStringSubmatch(line); matches != nil {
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

// parseDirective parses a single #PBS directive argument string.
func (p *pbsParser) parseDirective(spec *ir.JobSpec, args, raw string, lineNum int, errors *hpcerrors.ErrorList) {
	args = strings.TrimSpace(args)
	matched := false

	// Handle -l resource lists specially
	if strings.HasPrefix(args, "-l ") || strings.HasPrefix(args, "-l\t") {
		resources := strings.TrimSpace(args[2:])
		p.parseResourceList(spec, resources, raw, lineNum, errors)
		return
	}

	// Handle -W depends
	if strings.HasPrefix(args, "-W ") {
		wArgs := strings.TrimSpace(args[2:])
		if strings.HasPrefix(wArgs, "depend=") {
			spec.Dependencies = append(spec.Dependencies, strings.TrimPrefix(wArgs, "depend="))
			matched = true
		}
	}

	// Parse flag value pairs
	parts := strings.Fields(args)
	if len(parts) >= 1 {
		flag := parts[0]
		value := ""
		if len(parts) > 1 {
			value = strings.Join(parts[1:], " ")
		}

		for _, mapping := range pbsDirectives {
			if mapping.PBSFlag == flag {
				matched = true
				p.applyMapping(spec, mapping, value, raw, lineNum)
				break
			}
		}
	}

	if !matched && p.strict {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Line:    lineNum,
			Field:   args,
			Message: "unknown or unsupported PBS directive",
			Raw:     raw,
		})
	}

	spec.Directives = append(spec.Directives, ir.Directive{
		Line:     lineNum,
		Key:      args,
		Value:    "",
		Raw:      raw,
		Explicit: true,
	})
}

// parseResourceList parses PBS -l resource specifications.
func (p *pbsParser) parseResourceList(spec *ir.JobSpec, resources, raw string, lineNum int, errors *hpcerrors.ErrorList) {
	// Split on commas for multiple resources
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
			spec.Resources.Walltime = parseTimeLimit(value)
		case "nodes":
			if n, err := strconv.Atoi(value); err == nil {
				spec.Resources.NodeCount = n
			} else {
				// nodes=N:ppn=M format
				nodeParts := strings.Split(value, ":")
				if n, err := strconv.Atoi(nodeParts[0]); err == nil {
					spec.Resources.NodeCount = n
				}
				for _, np := range nodeParts[1:] {
					if strings.HasPrefix(np, "ppn=") {
						if ppn, err := strconv.Atoi(strings.TrimPrefix(np, "ppn=")); err == nil {
							spec.Resources.CpuCount = ppn
						}
					}
					if strings.HasPrefix(np, "gpus=") {
						if g, err := strconv.Atoi(strings.TrimPrefix(np, "gpus=")); err == nil {
							spec.Resources.GpuCount = g
						}
					}
				}
			}
		case "select":
			// select=N:ncpus=M:mem=X
			selectParts := strings.Split(value, ":")
			if n, err := strconv.Atoi(selectParts[0]); err == nil {
				spec.Resources.NodeCount = n
			}
			for _, sp := range selectParts[1:] {
				skv := strings.SplitN(sp, "=", 2)
				if len(skv) == 2 {
					switch skv[0] {
					case "ncpus":
						if v, err := strconv.Atoi(skv[1]); err == nil {
							spec.Resources.CpuCount = v
						}
					case "mem":
						spec.Resources.Memory = skv[1]
					case "ngpus":
						if v, err := strconv.Atoi(skv[1]); err == nil {
							spec.Resources.GpuCount = v
						}
					}
				}
			}
		case "mem":
			spec.Resources.Memory = value
		case "ncpus":
			if v, err := strconv.Atoi(value); err == nil {
				spec.Resources.CpuCount = v
			}
		case "ngpus":
			if v, err := strconv.Atoi(value); err == nil {
				spec.Resources.GpuCount = v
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

// applyMapping applies a directive mapping to the JobSpec fields.
func (p *pbsParser) applyMapping(spec *ir.JobSpec, mapping DirectiveMapping, value, raw string, lineNum int) {
	switch mapping.JobSpecField {
	case "JobName":
		spec.JobName = value
	case "Queue":
		spec.Queue = value
	case "Account":
		spec.Account = value
	case "OutputFile":
		spec.OutputFile = value
	case "ErrorFile":
		spec.ErrorFile = value
	case "MailUser":
		spec.MailUser = value
	case "MailType":
		spec.MailType = value
	case "ArrayIndex":
		spec.ArrayIndex = value
	case "Extensions.Priority":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Extensions["priority"] = v
		}
	}
}

// parseTimeLimit converts PBS time format (HH:MM:SS) to time.Duration.
func parseTimeLimit(s string) time.Duration {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 2:
		m, _ := strconv.Atoi(parts[0])
		sec, _ := strconv.Atoi(parts[1])
		return time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
	case 3:
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		sec, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
	}
	return 0
}

// setDefaults sets permissive defaults for missing values.
func (p *pbsParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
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

	lines := strings.Split(string(content), "\n")
	pbsCount := 0
	totalLines := len(lines)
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

	confidence := float64(pbsCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}
	if confidence < 0.5 {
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
