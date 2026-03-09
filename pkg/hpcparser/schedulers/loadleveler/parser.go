package loadleveler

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

// loadlevelerParser implements the parser.Parser interface for LoadLeveler job scripts.
type loadlevelerParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a loadlevelerParser during construction.
type Option func(*loadlevelerParser)

// WithStrict enables strict parsing mode.
func WithStrict() Option {
	return func(p *loadlevelerParser) {
		p.strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *loadlevelerParser) {
		p.logger = l
	}
}

// NewParser creates a new LoadLeveler parser with the given options.
func NewParser(opts ...Option) *loadlevelerParser {
	p := &loadlevelerParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *loadlevelerParser) Name() string {
	return "loadleveler"
}

// llRegex matches LoadLeveler # @ directive lines.
// Format: # @ key = value or # @ queue
var llRegex = regexp.MustCompile(`^\s*#\s*@\s+(.+)$`)

// Parse reads a LoadLeveler job script and returns a unified JobSpec.
func (p *loadlevelerParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "loadleveler",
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

		if matches := llRegex.FindStringSubmatch(line); matches != nil {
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

// parseDirective parses a single # @ directive line.
func (p *loadlevelerParser) parseDirective(spec *ir.JobSpec, args, raw string, lineNum int, errors *hpcerrors.ErrorList) {
	args = strings.TrimSpace(args)

	// Handle bare "queue" directive (job step separator)
	if args == "queue" {
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "queue", Value: "", Raw: raw, Explicit: true,
		})
		return
	}

	// Parse key = value
	parts := strings.SplitN(args, "=", 2)
	if len(parts) != 2 {
		return
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	matched := false
	for _, mapping := range loadlevelerDirectives {
		if strings.EqualFold(mapping.LLKey, key) {
			matched = true
			p.applyMapping(spec, mapping, value, lineNum)
			break
		}
	}

	if !matched && p.strict {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Line:    lineNum,
			Field:   key,
			Message: "unknown or unsupported LoadLeveler directive",
			Raw:     raw,
		})
	}

	spec.Directives = append(spec.Directives, ir.Directive{
		Line: lineNum, Key: key, Value: value, Raw: raw, Explicit: true,
	})
}

// applyMapping applies a directive mapping to the JobSpec fields.
func (p *loadlevelerParser) applyMapping(spec *ir.JobSpec, mapping DirectiveMapping, value string, lineNum int) {
	switch mapping.JobSpecField {
	case "JobName":
		spec.JobName = value
	case "Queue":
		spec.Queue = value
	case "Account":
		spec.Account = value
	case "Resources.NodeCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.NodeCount = v
		}
	case "Resources.CpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.CpuCount = v
		}
	case "Resources.TasksPerNode":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.TasksPerNode = v
		}
	case "Resources.Walltime":
		spec.Resources.Walltime = parseTimeLimit(value)
	case "OutputFile":
		spec.OutputFile = value
	case "ErrorFile":
		spec.ErrorFile = value
	case "MailUser":
		spec.MailUser = value
	case "MailType":
		spec.MailType = value
	case "Dependencies":
		spec.Dependencies = append(spec.Dependencies, value)
	case "WorkingDirectory":
		spec.WorkingDirectory = value
	case "Constraints":
		spec.Constraints = value
	case "Extensions.JobType":
		spec.Extensions["jobType"] = value
	case "Extensions.Network":
		spec.Extensions["network"] = value
	}
}

// parseTimeLimit converts LoadLeveler time formats to time.Duration.
// LoadLeveler uses HH:MM:SS format.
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
func (p *loadlevelerParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
	}
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
	}
}

// Detect analyzes the input to determine if this parser can handle it.
func (p *loadlevelerParser) Detect(r io.Reader) (string, float64, []string, error) {
	content, err := io.ReadAll(r)
	if err != nil {
		return "", 0, nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for detection",
			Err:     err,
		}
	}

	lines := strings.Split(string(content), "\n")
	llCount := 0
	totalLines := len(lines)
	var reasons []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if llRegex.MatchString(trimmed) {
			llCount++
			reasons = append(reasons, trimmed)
		}
	}

	if llCount == 0 {
		return "loadleveler", 0.0, []string{"no # @ directives found"}, nil
	}

	confidence := float64(llCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}
	if confidence < 0.5 {
		confidence = 0.5
	}

	return "loadleveler", confidence, reasons, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
func (p *loadlevelerParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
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
	hasLL := false
	hasQueue := false

	for _, line := range lines {
		if llRegex.MatchString(line) {
			hasLL = true
			if strings.Contains(line, "queue") {
				hasQueue = true
			}
		}
	}

	if !hasLL {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "# @",
			Message: "no # @ directives found in script",
		})
	}

	if hasLL && !hasQueue {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "queue",
			Message: "missing required 'queue' directive",
		})
	}

	return validationErrors, nil
}
