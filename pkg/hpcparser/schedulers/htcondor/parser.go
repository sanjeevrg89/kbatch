// Package htcondor provides an HTCondor scheduler parser implementing the hpcparser.Parser interface.
// This package parses HTCondor submit files (.sub, .condor) and DAGMan workflow files (.dag),
// producing scheduler-agnostic JobSpec structures.
package htcondor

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

// htcondorParser implements the parser.Parser interface for HTCondor submit files.
type htcondorParser struct {
	strict bool
	logger *slog.Logger
}

// Option configures a htcondorParser during construction.
type Option func(*htcondorParser)

// WithStrict enables strict parsing mode (errors on unknown directives).
func WithStrict() Option {
	return func(p *htcondorParser) {
		p.strict = true
	}
}

// WithLogger sets a custom logger for the parser.
func WithLogger(l *slog.Logger) Option {
	return func(p *htcondorParser) {
		p.logger = l
	}
}

// NewParser creates a new HTCondor parser with the given options.
func NewParser(opts ...Option) *htcondorParser {
	p := &htcondorParser{
		strict: false,
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the scheduler name this parser handles.
func (p *htcondorParser) Name() string {
	return "htcondor"
}

// keyValuePairRegex matches HTCondor key=value syntax.
// HTCondor keys are case-insensitive. Values may be quoted or unquoted.
// Examples: executable = myprogram, output="result.txt", arguments = -v -i input.dat
var keyValuePairRegex = regexp.MustCompile(`(?i)^\s*(\w+)\s*=\s*(.+)$`)

// queueRegex matches HTCondor queue command variants.
// Examples: queue, queue 10, queue var in (a b c), queue matching files *.dat
var queueRegex = regexp.MustCompile(`(?i)^\s*queue\s*(.*)$`)

// commentRegex matches HTCondor comments (lines starting with #).
var commentRegex = regexp.MustCompile(`^\s*#`)

// Parse reads an HTCondor submit file and returns a unified JobSpec.
// HTCondor submit files use ClassAd key=value syntax, not shell script directives.
// The ScriptBody is left empty for HTCondor - executable and arguments are stored in Extensions.
func (p *htcondorParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "htcondor",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	p.logger.Debug("starting parse", "scheduler", "htcondor", "strict", p.strict)

	// Read all content to check for DAGMan format
	content, err := io.ReadAll(r)
	if err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input",
			Err:     err,
		}
	}

	text := string(content)

	// Check if this is a DAGMan workflow file
	if p.isDAGManFile(text) {
		return p.parseDAGContent(text)
	}

	// Parse as regular submit file
	scanner := bufio.NewScanner(strings.NewReader(text))
	lineNum := 0
	queueCount := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Skip empty lines and comments
		if trimmed == "" || commentRegex.MatchString(trimmed) {
			continue
		}

		// Handle queue command
		if matches := queueRegex.FindStringSubmatch(trimmed); matches != nil {
			queueCount++
			p.parseQueueCommand(spec, matches[1], lineNum, &errors)
			continue
		}

		// Parse key=value pairs
		if matches := keyValuePairRegex.FindStringSubmatch(trimmed); matches != nil {
			key := strings.ToLower(matches[1])
			value := p.unquoteValue(strings.TrimSpace(matches[2]))
			p.parseKeyValue(spec, key, value, line, lineNum, &errors)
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

	// HTCondor: ScriptBody is left empty (not shell scripts)
	spec.ScriptBody = ""

	// Store queue count in Extensions
	if queueCount > 0 {
		spec.Extensions["queueCount"] = queueCount
	}

	// Map universe to workload type
	if universe, ok := spec.Extensions["universe"].(string); ok {
		u := ParseUniverse(universe)
		workload := mapUniverseToWorkload(u)
		spec.Extensions["workloadType"] = workload.String()
	}

	// Set permissive defaults with explicit=false (only in permissive mode)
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

// parseKeyValue parses a single key=value pair from the submit file.
func (p *htcondorParser) parseKeyValue(spec *ir.JobSpec, key, value, raw string, lineNum int, errors *hpcerrors.ErrorList) {
	// Track if key was recognized
	matched := false

	for _, mapping := range htcondorDirectives {
		if strings.EqualFold(mapping.HTCondorKey, key) {
			matched = true
			p.applyMapping(spec, mapping, value, raw, lineNum)
			break
		}
	}

	// Handle unrecognized keys
	if !matched {
		if p.strict {
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindError,
				Line:    lineNum,
				Field:   key,
				Message: "unknown or unsupported HTCondor directive",
				Raw:     raw,
			})
			p.logger.Warn("unknown directive (strict mode)",
				"line", lineNum,
				"key", key,
				"raw", raw,
			)
		} else {
			// Permissive mode: store in Extensions
			spec.Extensions[key] = value
			p.logger.Debug("unknown directive stored in Extensions",
				"line", lineNum,
				"key", key,
			)
		}
	}

	// Always add to Directives for provenance
	spec.Directives = append(spec.Directives, ir.Directive{
		Line:     lineNum,
		Key:      key,
		Value:    value,
		Raw:      raw,
		Explicit: true,
	})
}

// applyMapping applies a directive mapping to the JobSpec.
func (p *htcondorParser) applyMapping(spec *ir.JobSpec, mapping DirectiveMapping, value, raw string, lineNum int) {
	switch mapping.JobSpecField {
	// Resources
	case "Resources.CpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.CpuCount = v
		}
	case "Resources.Memory":
		spec.Resources.Memory = value
	case "Resources.GpuCount":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Resources.GpuCount = v
		}

	// Job identification
	case "JobName":
		spec.JobName = value

	// Output and error files
	case "OutputFile":
		spec.OutputFile = value
	case "ErrorFile":
		spec.ErrorFile = value

	// Working directory
	case "WorkingDirectory":
		spec.WorkingDirectory = value

	// Account
	case "Account":
		spec.Account = value

	// Constraints
	case "Constraints":
		spec.Constraints = value

	// Email
	case "MailUser":
		spec.MailUser = value
	case "MailType":
		spec.MailType = value

	// Environment
	case "Environment":
		p.parseEnvironment(spec, value)

	// Extensions
	case "Extensions.Executable":
		spec.Extensions["executable"] = value
	case "Extensions.Arguments":
		spec.Extensions["arguments"] = value
	case "Extensions.Universe":
		spec.Extensions["universe"] = strings.ToLower(value)
	case "Extensions.LogFile":
		spec.Extensions["logFile"] = value
	case "Extensions.RequestDisk":
		spec.Extensions["requestDisk"] = value
	case "Extensions.Rank":
		spec.Extensions["rank"] = value
	case "Extensions.ShouldTransferFiles":
		spec.Extensions["shouldTransferFiles"] = value
	case "Extensions.WhenToTransferOutput":
		spec.Extensions["whenToTransferOutput"] = value
	case "Extensions.TransferInputFiles":
		spec.Extensions["transferInputFiles"] = value
	case "Extensions.TransferOutputFiles":
		spec.Extensions["transferOutputFiles"] = value
	case "Extensions.TransferOutputRemaps":
		spec.Extensions["transferOutputRemaps"] = value
	case "Extensions.PeriodicHold":
		spec.Extensions["periodicHold"] = value
	case "Extensions.PeriodicRelease":
		spec.Extensions["periodicRelease"] = value
	case "Extensions.PeriodicRemove":
		spec.Extensions["periodicRemove"] = value
	case "Extensions.MaxRetries":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Extensions["maxRetries"] = v
		}
	case "Extensions.Priority":
		if v, err := strconv.Atoi(value); err == nil {
			spec.Extensions["priority"] = v
		}
	case "Extensions.ContainerImage":
		spec.Extensions["containerImage"] = value
	}
}

// parseQueueCommand handles the various queue command variants.
// queue          - queue 1 job
// queue N        - queue N jobs
// queue var in (list) - queue one job per list item, setting $(var)
// queue matching files pattern - queue one job per matching file
func (p *htcondorParser) parseQueueCommand(spec *ir.JobSpec, args string, lineNum int, errors *hpcerrors.ErrorList) {
	args = strings.TrimSpace(args)
	spec.Directives = append(spec.Directives, ir.Directive{
		Line:     lineNum,
		Key:      "queue",
		Value:    args,
		Raw:      "queue " + args,
		Explicit: true,
	})

	// Queue with no args = queue 1
	if args == "" {
		spec.Extensions["queue"] = 1
		return
	}

	// Queue N (just a number)
	if n, err := strconv.Atoi(args); err == nil {
		spec.Extensions["queue"] = n
		return
	}

	// Queue var in (list)
	if strings.Contains(args, " in ") {
		parts := strings.SplitN(args, " in ", 2)
		if len(parts) == 2 {
			varName := strings.TrimSpace(parts[0])
			listStr := strings.TrimSpace(parts[1])
			// Remove parentheses if present
			listStr = strings.Trim(listStr, "()")
			items := strings.Fields(listStr)
			spec.Extensions["queueVar"] = varName
			spec.Extensions["queueItems"] = items
			spec.Extensions["queue"] = len(items)
		}
		return
	}

	// Queue matching files - store as string for later processing
	if strings.HasPrefix(args, "matching") {
		spec.Extensions["queueMatching"] = strings.TrimPrefix(args, "matching")
		return
	}

	// Unknown queue format - store as-is
	spec.Extensions["queueRaw"] = args
}

// parseEnvironment parses HTCondor environment string.
// Format: "VAR1=value1 VAR2=value2" or quote-enclosed
func (p *htcondorParser) parseEnvironment(spec *ir.JobSpec, value string) {
	// HTCondor environment can be space-separated key=value pairs
	// or semicolon-separated
	var pairs []string
	if strings.Contains(value, ";") {
		pairs = strings.Split(value, ";")
	} else {
		pairs = strings.Fields(value)
	}

	for _, pair := range pairs {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			spec.Environment[key] = p.unquoteValue(val)
		}
	}
}

// unquoteValue removes surrounding quotes from a value if present.
func (p *htcondorParser) unquoteValue(value string) string {
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') ||
			(value[0] == '\'' && value[len(value)-1] == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}

// setDefaults sets permissive defaults for missing values with explicit=false.
func (p *htcondorParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "requestcpus", Value: "1", Raw: "default", Explicit: false,
		})
	}

	// Set default universe if not specified
	if _, ok := spec.Extensions["universe"]; !ok {
		spec.Extensions["universe"] = "vanilla"
		spec.Extensions["workloadType"] = WorkloadTypeGeneric.String()
	}
}

// isDAGManFile checks if the content represents a DAGMan workflow file.
func (p *htcondorParser) isDAGManFile(content string) bool {
	lines := strings.Split(content, "\n")
	dagKeywords := 0
	submitKeywords := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(strings.ToLower(line))

		// DAGMan-specific keywords
		if strings.HasPrefix(trimmed, "job ") ||
			strings.HasPrefix(trimmed, "parent ") ||
			strings.HasPrefix(trimmed, "child ") ||
			strings.HasPrefix(trimmed, "script ") ||
			strings.HasPrefix(trimmed, "retry ") ||
			strings.HasPrefix(trimmed, "vars ") ||
			strings.HasPrefix(trimmed, "abort-dag-on ") ||
			strings.HasPrefix(trimmed, "config ") ||
			strings.HasPrefix(trimmed, "dot ") ||
			strings.HasPrefix(trimmed, "priority ") {
			dagKeywords++
		}

		// Submit file keywords
		if strings.HasPrefix(trimmed, "executable ") ||
			strings.HasPrefix(trimmed, "universe ") ||
			strings.HasPrefix(trimmed, "queue") {
			submitKeywords++
		}
	}

	// If we have more DAGMan keywords than submit keywords, it's a DAG file
	return dagKeywords > 0 && dagKeywords > submitKeywords
}

// parseDAGContent parses a DAGMan workflow file content.
func (p *htcondorParser) parseDAGContent(content string) (*ir.JobSpec, error) {
	return ParseDAG(strings.NewReader(content))
}

// Detect analyzes the input to determine if this parser can handle it.
// HTCondor files have NO unique prefix like #PBS or #SBATCH.
// Detection relies on keyword combinations and absence of shebang.
func (p *htcondorParser) Detect(r io.Reader) (string, float64, []string, error) {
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
	reasons := []string{}

	hasShebang := false
	hasUniverse := false
	hasExecutable := false
	hasQueue := false
	hasOutput := false
	hasError := false
	hasDAGManJob := false
	hasDAGManDependency := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)

		// Check for shebang (disqualifies as HTCondor submit file)
		if strings.HasPrefix(trimmed, "#!") {
			hasShebang = true
		}

		// Check for HTCondor submit file keywords
		if strings.HasPrefix(lower, "universe") && strings.Contains(lower, "=") {
			hasUniverse = true
			reasons = append(reasons, "universe directive")
		}
		if strings.HasPrefix(lower, "executable") && strings.Contains(lower, "=") {
			hasExecutable = true
			reasons = append(reasons, "executable directive")
		}
		if strings.HasPrefix(lower, "queue") {
			hasQueue = true
			reasons = append(reasons, "queue directive")
		}
		if strings.HasPrefix(lower, "output") && strings.Contains(lower, "=") {
			hasOutput = true
		}
		if strings.HasPrefix(lower, "error") && strings.Contains(lower, "=") {
			hasError = true
		}

		// Check for DAGMan-specific keywords
		if strings.HasPrefix(lower, "job ") {
			hasDAGManJob = true
			reasons = append(reasons, "DAGMan JOB directive")
		}
		if strings.HasPrefix(lower, "parent ") || strings.HasPrefix(lower, "child ") {
			hasDAGManDependency = true
			reasons = append(reasons, "DAGMan PARENT/CHILD directive")
		}
	}

	// Calculate confidence
	confidence := 0.0

	// DAGMan detection - high confidence
	if hasDAGManJob && !hasShebang {
		confidence = 0.9
		if hasDAGManDependency {
			confidence = 0.95
		}
		return "htcondor", confidence, reasons, nil
	}

	// Submit file detection
	if hasShebang {
		// Shell scripts with shebang are NOT HTCondor submit files
		return "htcondor", 0.0, []string{"has shebang, likely shell script"}, nil
	}

	// High confidence: all key indicators present
	if hasUniverse && hasExecutable && hasQueue {
		confidence = 0.85
		return "htcondor", confidence, reasons, nil
	}

	// Medium-high confidence: executable and queue without shebang
	if hasExecutable && hasQueue {
		confidence = 0.7
		return "htcondor", confidence, reasons, nil
	}

	// Medium confidence: universe or executable with output/error
	if hasUniverse && (hasOutput || hasError) {
		confidence = 0.6
		return "htcondor", confidence, reasons, nil
	}

	// Low confidence
	if hasQueue || hasExecutable {
		confidence = 0.4
		return "htcondor", confidence, reasons, nil
	}

	// Not recognized
	return "htcondor", 0.0, []string{"no HTCondor indicators found"}, nil
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
func (p *htcondorParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
	var validationErrors []hpcerrors.ValidationError

	content, err := io.ReadAll(r)
	if err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for validation",
			Err:     err,
		}
	}

	text := string(content)

	// Check if this is a DAGMan file
	if p.isDAGManFile(text) {
		return p.validateDAG(text)
	}

	lines := strings.Split(text, "\n")
	hasExecutable := false
	hasQueue := false

	for lineNum, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || commentRegex.MatchString(trimmed) {
			continue
		}

		// Check for key=value syntax
		if !queueRegex.MatchString(trimmed) {
			if !keyValuePairRegex.MatchString(trimmed) {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   "syntax",
					Message: "line is not a valid key=value pair or queue command",
					Value:   trimmed,
				})
				continue
			}
		}

		// Track required fields
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "executable") && strings.Contains(lower, "=") {
			hasExecutable = true
		}
		if strings.HasPrefix(lower, "queue") {
			hasQueue = true
		}

		// Strict mode: check for unknown keys
		if p.strict {
			if matches := keyValuePairRegex.FindStringSubmatch(trimmed); matches != nil {
				key := strings.ToLower(matches[1])
				known := false
				for _, mapping := range htcondorDirectives {
					if strings.EqualFold(mapping.HTCondorKey, key) {
						known = true
						break
					}
				}
				if !known {
					validationErrors = append(validationErrors, hpcerrors.ValidationError{
						Line:    lineNum + 1,
						Field:   key,
						Message: "unknown HTCondor directive",
						Value:   trimmed,
					})
				}
			}
		}
	}

	// Check for required fields
	if !hasExecutable {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "executable",
			Message: "required field missing: executable",
			Value:   "",
		})
	}

	if !hasQueue {
		validationErrors = append(validationErrors, hpcerrors.ValidationError{
			Line:    0,
			Field:   "queue",
			Message: "required field missing: queue command",
			Value:   "",
		})
	}

	return validationErrors, nil
}

// validateDAG validates a DAGMan workflow file.
func (p *htcondorParser) validateDAG(content string) ([]hpcerrors.ValidationError, error) {
	var validationErrors []hpcerrors.ValidationError

	lines := strings.Split(content, "\n")
	definedJobs := make(map[string]bool)

	for lineNum, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		lower := strings.ToLower(trimmed)

		// Parse JOB definitions
		if strings.HasPrefix(lower, "job ") {
			fields := strings.Fields(trimmed[4:])
			if len(fields) < 2 {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   "JOB",
					Message: "JOB directive requires job name and submit file",
					Value:   trimmed,
				})
			} else {
				jobName := fields[0]
				definedJobs[jobName] = true
			}
		}

		// Validate PARENT/CHILD references
		if strings.HasPrefix(lower, "parent ") || strings.HasPrefix(lower, "child ") {
			// PARENT/CHILD syntax: PARENT parent1 parent2 CHILD child1 child2
			// This is complex - just validate it has both PARENT and CHILD
			if !strings.Contains(lower, "parent") || !strings.Contains(lower, "child") {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   "PARENT/CHILD",
					Message: "dependency line must contain both PARENT and CHILD keywords",
					Value:   trimmed,
				})
			}
		}
	}

	return validationErrors, nil
}

// parseTimeLimit converts HTCondor time format to duration.
// HTCondor typically uses seconds for timeouts.
func parseTimeLimit(s string) time.Duration {
	s = strings.TrimSpace(s)

	// Try parsing as seconds
	if secs, err := strconv.Atoi(s); err == nil {
		return time.Duration(secs) * time.Second
	}

	// Try HH:MM:SS format
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 2: // MM:SS
		m, _ := strconv.Atoi(parts[0])
		s, _ := strconv.Atoi(parts[1])
		return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	case 3: // HH:MM:SS
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		s, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	}

	return 0
}
