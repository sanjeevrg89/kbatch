// Package loadleveler provides an IBM LoadLeveler scheduler parser implementing the hpcparser.Parser interface.
// This package parses #@ directives from LoadLeveler job scripts and produces
// scheduler-agnostic JobSpec structures.
package loadleveler

import (
	"bufio"
	"io"
	"log/slog"
	"regexp"
	"strings"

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

// WithStrict enables strict parsing mode (errors on unknown directives).
func WithStrict() Option {
	return func(p *loadlevelerParser) {
		p.strict = true
	}
}

// WithLogger sets a custom logger for the parser.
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

// loadlevelerDirectiveRegex matches LoadLeveler directives in both formats:
// - #@ keyword = value
// - # @ keyword = value
// The regex handles optional whitespace between # and @
var loadlevelerDirectiveRegex = regexp.MustCompile(`#\s*@\s*(\w+)\s*=\s*(.+)`)

// Parse reads a LoadLeveler job script and returns a unified JobSpec.
// It implements the parser.Parser interface.
//
// LoadLeveler syntax: #@ keyword = value or # @ keyword = value
// Multi-step jobs: first step in JobSpec, additional steps in Extensions["steps"]
func (p *loadlevelerParser) Parse(r io.Reader) (*ir.JobSpec, error) {
	var errors hpcerrors.ErrorList
	spec := &ir.JobSpec{
		SourceScheduler: "loadleveler",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	p.logger.Debug("starting parse", "scheduler", "loadleveler", "strict", p.strict)

	scriptLines := []string{}
	scanner := bufio.NewScanner(r)
	lineNum := 0

	// Multi-step job handling
	var steps []JobStep
	currentStep := JobStep{
		Resources:   make(map[string]string),
		Environment: make(map[string]string),
	}
	inStep := false

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Skip shebang
		if lineNum == 1 && strings.HasPrefix(trimmed, "#!") {
			continue
		}

		// Check for LoadLeveler directive (#@ or # @)
		if matches := loadlevelerDirectiveRegex.FindStringSubmatch(trimmed); matches != nil {
			keyword := strings.ToLower(matches[1])
			value := strings.TrimSpace(matches[2])

			// Check for queue directive - marks end of a step
			if keyword == "queue" {
				if inStep {
					// Save current step and start a new one
					steps = append(steps, currentStep)
					currentStep = JobStep{
						Resources:   make(map[string]string),
						Environment: make(map[string]string),
					}
				}
				inStep = true
				spec.Extensions["queueAction"] = value

				spec.Directives = append(spec.Directives, ir.Directive{
					Line: lineNum, Key: "queue", Value: value, Raw: line, Explicit: true,
				})
				continue
			}

			// Parse the directive
			p.parseDirective(spec, &currentStep, keyword, value, line, lineNum, &errors)
			inStep = true
		} else if strings.HasPrefix(trimmed, "#") {
			// Regular comment, skip
			continue
		} else if trimmed != "" {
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

	// Save the last step if any
	if inStep && (currentStep.Executable != "" || currentStep.Name != "") {
		steps = append(steps, currentStep)
	}

	// Store script body
	spec.ScriptBody = strings.Join(scriptLines, "\n")

	// Store additional steps in Extensions (first step is in JobSpec)
	if len(steps) > 1 {
		spec.Extensions["steps"] = steps[1:]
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

// parseDirective extracts LoadLeveler directive values and assigns to JobSpec or JobStep.
func (p *loadlevelerParser) parseDirective(spec *ir.JobSpec, step *JobStep, keyword, value, rawLine string, lineNum int, errors *hpcerrors.ErrorList) {
	matched := true

	switch keyword {
	// Job identification
	case "job_name":
		spec.JobName = value
		step.Name = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "job_name", Value: value, Raw: rawLine, Explicit: true,
		})

	case "output":
		expanded := expandLLVariables(value)
		spec.OutputFile = expanded
		step.Output = expanded
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "output", Value: value, Raw: rawLine, Explicit: true,
		})

	case "error":
		expanded := expandLLVariables(value)
		spec.ErrorFile = expanded
		step.Error = expanded
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "error", Value: value, Raw: rawLine, Explicit: true,
		})

	case "input":
		spec.Extensions["inputFile"] = value
		step.Input = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "input", Value: value, Raw: rawLine, Explicit: true,
		})

	case "initialdir":
		spec.WorkingDirectory = value
		step.InitialDir = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "initialdir", Value: value, Raw: rawLine, Explicit: true,
		})

	case "executable":
		spec.Extensions["executable"] = value
		step.Executable = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "executable", Value: value, Raw: rawLine, Explicit: true,
		})

	case "arguments":
		spec.Extensions["arguments"] = value
		step.Arguments = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "arguments", Value: value, Raw: rawLine, Explicit: true,
		})

	// Queue and account
	case "class":
		spec.Queue = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "class", Value: value, Raw: rawLine, Explicit: true,
		})

	case "account_no":
		spec.Account = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "account_no", Value: value, Raw: rawLine, Explicit: true,
		})

	// Resources
	case "wall_clock_limit":
		spec.Resources.Walltime = parseWallClockLimit(value)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "wall_clock_limit", Value: value, Raw: rawLine, Explicit: true,
		})

	case "node", "nodes":
		spec.Resources.NodeCount = parseInt(value)
		step.Resources["nodes"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: keyword, Value: value, Raw: rawLine, Explicit: true,
		})

	case "total_tasks":
		spec.Resources.CpuCount = parseInt(value)
		step.Resources["total_tasks"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "total_tasks", Value: value, Raw: rawLine, Explicit: true,
		})

	case "tasks_per_node":
		spec.Extensions["tasksPerNode"] = parseInt(value)
		step.Resources["tasks_per_node"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "tasks_per_node", Value: value, Raw: rawLine, Explicit: true,
		})

	case "memory":
		spec.Resources.Memory = value
		step.Resources["memory"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "memory", Value: value, Raw: rawLine, Explicit: true,
		})

	// Notifications
	case "notification":
		mapped := mapNotification(value)
		spec.MailType = mapped
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "notification", Value: value, Raw: rawLine, Explicit: true,
		})

	case "notify_user":
		spec.MailUser = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "notify_user", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Job type
	case "job_type":
		spec.Extensions["jobType"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "job_type", Value: value, Raw: rawLine, Explicit: true,
		})

	case "blocking":
		spec.Extensions["blocking"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "blocking", Value: value, Raw: rawLine, Explicit: true,
		})

	case "blocking_unlimited":
		spec.Extensions["blockingUnlimited"] = parseBool(value)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "blocking_unlimited", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Data transfer
	case "bulkxfer":
		spec.Extensions["bulkXfer"] = parseBool(value)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "bulkxfer", Value: value, Raw: rawLine, Explicit: true,
		})

	case "grid_resource":
		spec.Extensions["gridResource"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "grid_resource", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Checkpoint
	case "checkpoint":
		spec.Extensions["checkpoint"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "checkpoint", Value: value, Raw: rawLine, Explicit: true,
		})

	case "checkpoint_dir":
		spec.Extensions["checkpointDir"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "checkpoint_dir", Value: value, Raw: rawLine, Explicit: true,
		})

	case "checkpoint_time":
		spec.Extensions["checkpointTime"] = parseWallClockLimit(value)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "checkpoint_time", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Environment
	case "environment":
		envMap := parseEnvironment(value)
		for k, v := range envMap {
			spec.Environment[k] = v
			step.Environment[k] = v
		}
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "environment", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Requirements and constraints
	case "requirements":
		spec.Extensions["requirements"] = value
		step.Requirements = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "requirements", Value: value, Raw: rawLine, Explicit: true,
		})

	case "preferences":
		spec.Extensions["preferences"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "preferences", Value: value, Raw: rawLine, Explicit: true,
		})

	case "machine":
		spec.Extensions["machine"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "machine", Value: value, Raw: rawLine, Explicit: true,
		})

	case "group":
		spec.Extensions["group"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "group", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Resource limits
	case "image_size":
		spec.Extensions["imageSize"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "image_size", Value: value, Raw: rawLine, Explicit: true,
		})

	case "user_priority":
		spec.Extensions["userPriority"] = parseInt(value)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "user_priority", Value: value, Raw: rawLine, Explicit: true,
		})

	case "max_processors":
		spec.Extensions["maxProcessors"] = parseInt(value)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "max_processors", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Additional resources
	case "resources":
		spec.Extensions["resources"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "resources", Value: value, Raw: rawLine, Explicit: true,
		})

	case "consumable":
		spec.Extensions["consumable"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "consumable", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Networking
	case "network":
		spec.Extensions["network"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "network", Value: value, Raw: rawLine, Explicit: true,
		})

	case "mp_network":
		spec.Extensions["mpNetwork"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mp_network", Value: value, Raw: rawLine, Explicit: true,
		})

	case "mp_instances":
		spec.Extensions["mpInstances"] = parseInt(value)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "mp_instances", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Shared memory
	case "shared_memory":
		spec.Extensions["sharedMemory"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "shared_memory", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Hold
	case "hold":
		spec.Extensions["hold"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "hold", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Project
	case "project_name":
		spec.Extensions["projectName"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "project_name", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Comment
	case "comment":
		spec.Extensions["comment"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "comment", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Remote
	case "remote_initialdir":
		spec.Extensions["remoteInitialDir"] = value
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "remote_initialdir", Value: value, Raw: rawLine, Explicit: true,
		})

	case "remote_execution":
		spec.Extensions["remoteExecution"] = parseBool(value)
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "remote_execution", Value: value, Raw: rawLine, Explicit: true,
		})

	// IBM-specific extensions - Dependency
	case "dependency":
		deps := parseLLDependency(value)
		spec.Dependencies = deps
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: lineNum, Key: "dependency", Value: value, Raw: rawLine, Explicit: true,
		})

	default:
		matched = false
	}

	// Handle unknown directives
	if !matched {
		if p.strict {
			// Strict mode: unknown directives are errors
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindError,
				Line:    lineNum,
				Field:   keyword,
				Message: "unknown or unsupported LoadLeveler directive",
				Raw:     rawLine,
			})
			p.logger.Warn("unknown directive (strict mode)",
				"line", lineNum,
				"field", keyword,
				"raw", rawLine,
			)
		} else {
			// Permissive mode: unknown directives are warnings
			errors.Add(hpcerrors.ParseError{
				Kind:    hpcerrors.KindWarning,
				Line:    lineNum,
				Field:   keyword,
				Message: "unknown LoadLeveler directive, ignoring",
				Raw:     rawLine,
			})
			p.logger.Debug("unknown directive (permissive mode)",
				"line", lineNum,
				"field", keyword,
				"raw", rawLine,
			)
		}
	}
}

// setDefaults sets permissive defaults for missing values with explicit=false.
func (p *loadlevelerParser) setDefaults(spec *ir.JobSpec) {
	if spec.Resources.NodeCount == 0 {
		spec.Resources.NodeCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "nodes", Value: "1", Raw: "default", Explicit: false,
		})
	}

	if spec.Resources.CpuCount == 0 {
		spec.Resources.CpuCount = 1
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "total_tasks", Value: "1", Raw: "default", Explicit: false,
		})
	}

	if spec.Queue == "" {
		spec.Queue = "default"
		spec.Directives = append(spec.Directives, ir.Directive{
			Line: 0, Key: "class", Value: "default", Raw: "default", Explicit: false,
		})
	}
}

// validateRequiredFields checks that all required fields are present in strict mode.
func (p *loadlevelerParser) validateRequiredFields(spec *ir.JobSpec, errors *hpcerrors.ErrorList) {
	// Check JobName
	if spec.JobName == "" {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "job_name",
			Message: "required field missing: job name (job_name)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "job_name")
	}

	// Check OutputFile
	if spec.OutputFile == "" {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "output",
			Message: "required field missing: output file (output)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "output")
	}

	// Check Walltime
	if spec.Resources.Walltime == 0 {
		errors.Add(hpcerrors.ParseError{
			Kind:    hpcerrors.KindValidationError,
			Line:    0,
			Field:   "wall_clock_limit",
			Message: "required field missing: walltime (wall_clock_limit)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "wall_clock_limit")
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
			Message: "required: at least one resource specification (nodes, total_tasks, or memory)",
			Raw:     "",
		})
		p.logger.Warn("missing required field", "field", "resources")
	}
}

// Validate checks the input for syntax and semantic errors without producing a JobSpec.
// Returns all validation issues found.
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
	for lineNum, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Check for LoadLeveler directive
		matches := loadlevelerDirectiveRegex.FindStringSubmatch(trimmed)
		if matches == nil {
			continue
		}

		keyword := strings.ToLower(matches[1])
		value := strings.TrimSpace(matches[2])

		// Check for empty value
		if value == "" {
			validationErrors = append(validationErrors, hpcerrors.ValidationError{
				Line:    lineNum + 1,
				Field:   keyword,
				Message: "directive has no value",
				Value:   trimmed,
			})
			continue
		}

		// Strict mode: check for unknown directives
		if p.strict {
			known := false
			for _, mapping := range loadlevelerDirectives {
				if mapping.LLKeyword == keyword {
					known = true
					break
				}
			}
			if !known {
				validationErrors = append(validationErrors, hpcerrors.ValidationError{
					Line:    lineNum + 1,
					Field:   keyword,
					Message: "unknown LoadLeveler directive",
					Value:   keyword,
				})
			}
		}
	}

	return validationErrors, nil
}

// Helper functions

// parseInt safely parses an integer, returning 0 on error.
func parseInt(s string) int {
	var result int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			result = result*10 + int(c-'0')
		}
	}
	return result
}

// parseBool parses a boolean value.
func parseBool(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "true" || s == "yes" || s == "1"
}

// parseEnvironment parses LoadLeveler environment specification.
// Format: "VAR1=value1;VAR2=value2" or "VAR1=value1,VAR2=value2"
func parseEnvironment(s string) map[string]string {
	result := make(map[string]string)

	// Try semicolon separator first
	pairs := strings.Split(s, ";")
	if len(pairs) == 1 {
		// Try comma separator
		pairs = strings.Split(s, ",")
	}

	for _, pair := range pairs {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) == 2 {
			result[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
		}
	}

	return result
}

// expandLLVariables expands LoadLeveler variables in paths.
func expandLLVariables(path string) string {
	// LoadLeveler variables - preserve in native form
	replacements := map[string]string{
		"$LOADL_STEP_ID":   "${LOADL_STEP_ID}",
		"$LOADL_JOB_NAME":  "${LOADL_JOB_NAME}",
		"$(LOADL_STEP_ID)": "${LOADL_STEP_ID}",
		"$(LOADL_JOB_NAME)": "${LOADL_JOB_NAME}",
		"${LOADL_STEP_ID}":  "${LOADL_STEP_ID}",
		"${LOADL_JOB_NAME}": "${LOADL_JOB_NAME}",
	}

	for old, new := range replacements {
		path = strings.ReplaceAll(path, old, new)
	}

	return path
}

// parseLLDependency parses LoadLeveler dependency format.
// LoadLevelor dependency format: "(JobA == 0) && (JobB == 0)"
func parseLLDependency(s string) []string {
	var jobIDs []string

	// Extract job names/IDs from expressions like "JobName == 0"
	// Simple extraction: look for identifiers before "==" or after "("
	parts := strings.Fields(s)
	for i, part := range parts {
		// Look for identifiers that might be job names
		if part != "&&" && part != "||" && part != "==" && part != "!=" &&
			!strings.HasPrefix(part, "(") && !strings.HasSuffix(part, ")") &&
			!strings.HasPrefix(part, "\"") {
			// Check if next part is == or != (indicating this is a job name)
			if i+1 < len(parts) && (parts[i+1] == "==" || parts[i+1] == "!=") {
				jobIDs = append(jobIDs, strings.Trim(part, "()"))
			}
		}
	}

	return jobIDs
}
