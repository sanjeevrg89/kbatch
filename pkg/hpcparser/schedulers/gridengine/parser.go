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

// gridengineParser implements the parser.Parser interface for Grid Engine job scripts.
type gridengineParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a gridengineParser during construction.
type Option func(*gridengineParser)

// WithStrict enables strict parsing mode.
func WithStrict() Option {
	return func(p *gridengineParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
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

// geRegex matches #$ directive lines used by Grid Engine.
var geRegex = regexp.MustCompile(`^\s*#\$\s+(.+)$`)

// Parse reads a Grid Engine job script and returns a unified JobSpec.
func (p *gridengineParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "gridengine",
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

		if matches := geRegex.FindStringSubmatch(line); matches != nil {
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

// parseDirective parses a single #$ directive argument string.
func (p *gridengineParser) parseDirective(spec *ir.JobSpec, args, raw string, lineNum int, errors *hpcerrors.ErrorList) {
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
	for _, mapping := range gridengineDirectives {
		if mapping.GEFlag == flag {
			matched = true
			switch mapping.Parser {
			case "pe":
				p.parsePE(spec, value, lineNum)
			case "resource_list":
				p.parseResourceList(spec, value, lineNum)
			case "cwd":
				spec.WorkingDirectory = "."
			default:
				p.applyMapping(spec, mapping, value)
			}
			break
		}
	}

	if !matched && p.strict {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Line:    lineNum,
			Field:   flag,
			Message: "unknown or unsupported Grid Engine directive",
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

// parsePE parses Grid Engine parallel environment specification.
// Format: -pe <env_name> <slots>
// For "smp" environments, slots map to CpuCount with 1 node.
// For "mpi" environments, slots map to NodeCount.
func (p *gridengineParser) parsePE(spec *ir.JobSpec, value string, lineNum int) {
	parts := strings.Fields(value)
	if len(parts) < 2 {
		return
	}
	envName := strings.ToLower(parts[0])
	slots, err := strconv.Atoi(parts[1])
	if err != nil {
		return
	}

	spec.Extensions["parallelEnvironment"] = envName
	spec.Extensions["slots"] = slots

	// Map PE to resources based on type
	switch {
	case strings.Contains(envName, "smp") || strings.Contains(envName, "threads"):
		spec.Resources.NodeCount = 1
		spec.Resources.CpuCount = slots
	case strings.Contains(envName, "mpi") || strings.Contains(envName, "orte"):
		spec.Resources.NodeCount = slots
		spec.Resources.CpuCount = 1
	default:
		spec.Resources.NodeCount = 1
		spec.Resources.CpuCount = slots
	}
}

// parseResourceList parses Grid Engine -l resource specifications.
// Format: -l h_rt=HH:MM:SS,mem_free=4G,h_vmem=8G
func (p *gridengineParser) parseResourceList(spec *ir.JobSpec, value string, lineNum int) {
	parts := strings.Split(value, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		val := strings.TrimSpace(kv[1])

		switch key {
		case "h_rt", "s_rt":
			spec.Resources.Walltime = parseTimeLimit(val)
		case "mem_free", "h_vmem", "s_vmem":
			spec.Resources.Memory = val
		case "gpu", "ngpus":
			if n, err := strconv.Atoi(val); err == nil {
				spec.Resources.GpuCount = n
			}
		default:
			spec.Extensions[key] = val
		}
	}
}

// applyMapping applies a simple directive mapping to JobSpec.
func (p *gridengineParser) applyMapping(spec *ir.JobSpec, mapping DirectiveMapping, value string) {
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
	case "Dependencies":
		spec.Dependencies = append(spec.Dependencies, strings.Split(value, ",")...)
	case "ArrayIndex":
		spec.ArrayIndex = value
	}
}

// parseTimeLimit converts Grid Engine time format (HH:MM:SS) to time.Duration.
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
func (p *gridengineParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
	}
}

// Detect analyzes the input to determine if this parser can handle it.
func (p *gridengineParser) Detect(r io.Reader) (string, float64, []string, error) {
	content, err := io.ReadAll(r)
	if err != nil {
		return "", 0, nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for detection",
			Err:     err,
		}
	}

	lines := strings.Split(string(content), "\n")
	geCount := 0
	totalLines := len(lines)
	var reasons []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#$") {
			geCount++
			reasons = append(reasons, trimmed)
		}
	}

	if geCount == 0 {
		return "gridengine", 0.0, []string{"no #$ directives found"}, nil
	}

	confidence := float64(geCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}
	if confidence < 0.5 {
		confidence = 0.5
	}

	return "gridengine", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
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
	hasGE := false

	for _, line := range lines {
		if geRegex.MatchString(line) {
			hasGE = true
		}
	}

	if !hasGE {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "#$",
			Message: "no #$ directives found in script",
		})
	}

	return validationErrors, nil
}
