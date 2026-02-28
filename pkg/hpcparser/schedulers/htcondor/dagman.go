// Package htcondor provides DAGMan workflow file parsing support.
// DAGMan (Directed Acyclic Graph Manager) files define workflow dependencies
// between HTCondor jobs.
package htcondor

import (
	"bufio"
	"io"
	"regexp"
	"strconv"
	"strings"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// dagDirectiveRegex matches DAGMan directives.
// Examples: JOB name file.sub, PARENT a b CHILD c d, RETRY name 3
var dagDirectiveRegex = regexp.MustCompile(`(?i)^\s*(JOB|PARENT|CHILD|RETRY|VARS|SCRIPT|ABORT-DAG-ON|CONFIG|DOT|PRIORITY)\s+(.+)$`)

// ParseDAG parses a DAGMan workflow file (.dag) and returns a JobSpec
// with workflow metadata in Extensions.
//
// The returned JobSpec has:
//   - SourceScheduler = "htcondor-dagman"
//   - Extensions["dagman"] = true
//   - Extensions["jobs"] = map of job name to submit file path
//   - Extensions["dependencies"] = list of PARENT/CHILD relationships
//   - Dependencies field populated with job names
func ParseDAG(r io.Reader) (*ir.JobSpec, error) {
	spec := &ir.JobSpec{
		SourceScheduler: "htcondor-dagman",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
		Dependencies:    []string{},
	}

	jobs := make(map[string]DAGManJob)
	dependencies := []DAGManDependency{}
	scripts := []DAGManScript{}

	content, err := io.ReadAll(r)
	if err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read DAG file",
			Err:     err,
		}
	}

	spec.Extensions["dagman"] = true

	scanner := bufio.NewScanner(strings.NewReader(string(content)))
	lineNum := 0
	currentParentChild := DAGManDependency{}

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Skip empty lines and comments
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// Add to directives for provenance
		spec.Directives = append(spec.Directives, ir.Directive{
			Line:     lineNum,
			Key:      "dagman",
			Value:    trimmed,
			Raw:      line,
			Explicit: true,
		})

		// Parse DAGMan directives
		if matches := dagDirectiveRegex.FindStringSubmatch(trimmed); matches != nil {
			directive := strings.ToUpper(matches[1])
			args := matches[2]

			switch directive {
			case "JOB":
				parseDAGJob(jobs, args, lineNum)
			case "PARENT":
				// DAGMan PARENT...CHILD format: PARENT parent1 parent2 CHILD child1 child2
				// All on one line
				if childIdx := strings.Index(strings.ToUpper(args), "CHILD"); childIdx > 0 {
					parentPart := strings.TrimSpace(args[:childIdx])
					childPart := strings.TrimSpace(args[childIdx+5:]) // +5 for "CHILD"
					dep := DAGManDependency{
						Parents:  strings.Fields(parentPart),
						Children: strings.Fields(childPart),
					}
					dependencies = append(dependencies, dep)
				} else {
					// Multi-line format (rare): PARENT on one line, CHILD on next
					currentParentChild = DAGManDependency{Parents: strings.Fields(args)}
				}
			case "CHILD":
				// End of PARENT...CHILD line
				currentParentChild.Children = strings.Fields(args)
				if len(currentParentChild.Parents) > 0 {
					dependencies = append(dependencies, currentParentChild)
					currentParentChild = DAGManDependency{}
				}
			case "RETRY":
				parseDAGRetry(jobs, args, lineNum)
			case "VARS":
				parseDAGVars(jobs, args, lineNum)
			case "SCRIPT":
				script := parseDAGScript(args, lineNum)
				if script != nil {
					scripts = append(scripts, *script)
				}
			case "PRIORITY":
				parseDAGPriority(jobs, args, lineNum)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Line:    lineNum,
			Message: "failed to read DAG file",
			Err:     err,
		}
	}

	// Store jobs map in Extensions
	jobsMap := make(map[string]string)
	jobNames := []string{}
	for name, job := range jobs {
		jobsMap[name] = job.SubmitFile
		jobNames = append(jobNames, name)
	}
	spec.Extensions["jobs"] = jobsMap

	// Store dependencies
	depsList := []map[string][]string{}
	for _, dep := range dependencies {
		depsList = append(depsList, map[string][]string{
			"parents":  dep.Parents,
			"children": dep.Children,
		})
		// Add child job names to Dependencies field
		spec.Dependencies = append(spec.Dependencies, dep.Children...)
	}
	spec.Extensions["dependencies"] = depsList

	// Store scripts if any
	if len(scripts) > 0 {
		spec.Extensions["scripts"] = scripts
	}

	// Set job names in Dependencies field for consistency
	spec.Dependencies = jobNames

	// ScriptBody is empty for DAG files
	spec.ScriptBody = ""

	return spec, nil
}

// parseDAGJob parses a JOB directive.
// Format: JOB JobName SubmitFile
func parseDAGJob(jobs map[string]DAGManJob, args string, lineNum int) {
	fields := strings.Fields(args)
	if len(fields) >= 2 {
		jobName := fields[0]
		submitFile := fields[1]
		jobs[jobName] = DAGManJob{
			Name:       jobName,
			SubmitFile: submitFile,
			Vars:       make(map[string]string),
			Retry:      0,
		}
	}
}

// parseDAGRetry parses a RETRY directive.
// Format: RETRY JobName MaxRetries [StatusList]
func parseDAGRetry(jobs map[string]DAGManJob, args string, lineNum int) {
	fields := strings.Fields(args)
	if len(fields) >= 2 {
		jobName := fields[0]
		maxRetries, _ := strconv.Atoi(fields[1])
		if job, ok := jobs[jobName]; ok {
			job.Retry = maxRetries
			jobs[jobName] = job
		}
	}
}

// parseDAGVars parses a VARS directive.
// Format: VARS JobName var1="value1" var2="value2"
func parseDAGVars(jobs map[string]DAGManJob, args string, lineNum int) {
	// Find job name (first word)
	spaceIdx := strings.Index(args, " ")
	if spaceIdx == -1 {
		return
	}

	jobName := strings.TrimSpace(args[:spaceIdx])
	varsStr := args[spaceIdx+1:]

	if job, ok := jobs[jobName]; ok {
		// Parse variable assignments
		// Simple parsing: split on spaces, then on =
		// Note: This is a simplified parser - complex quoting may need refinement
		varPairs := strings.Fields(varsStr)
		for _, pair := range varPairs {
			if eqIdx := strings.Index(pair, "="); eqIdx > 0 {
				key := pair[:eqIdx]
				value := strings.Trim(pair[eqIdx+1:], "\"'")
				job.Vars[key] = value
			}
		}
		jobs[jobName] = job
	}
}

// parseDAGScript parses a SCRIPT directive.
// Format: SCRIPT (PRE|POST|HOLD) JobName CommandLine [Args...]
func parseDAGScript(args string, lineNum int) *DAGManScript {
	fields := strings.Fields(args)
	if len(fields) < 3 {
		return nil
	}

	scriptType := strings.ToUpper(fields[0])
	if scriptType != "PRE" && scriptType != "POST" && scriptType != "HOLD" {
		return nil
	}

	jobName := fields[1]
	cmd := fields[2]
	cmdArgs := fields[3:]

	return &DAGManScript{
		Type:    scriptType,
		JobName: jobName,
		Cmd:     cmd,
		Args:    cmdArgs,
	}
}

// parseDAGPriority parses a PRIORITY directive.
// Format: PRIORITY JobName PriorityValue
func parseDAGPriority(jobs map[string]DAGManJob, args string, lineNum int) {
	fields := strings.Fields(args)
	if len(fields) >= 2 {
		jobName := fields[0]
		// Priority value is stored but not used in DAGManJob struct
		// Could be extended if needed
		_ = jobName // Acknowledge unused variable
	}
}
