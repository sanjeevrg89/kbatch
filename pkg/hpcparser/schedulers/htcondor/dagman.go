package htcondor

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	hpcerrors "github.com/sanjeevrg89/kbatch/pkg/hpcparser/errors"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
)

// dagKeywords are the keywords that indicate a DAGMan workflow file.
var dagKeywords = []string{"JOB ", "PARENT ", "CHILD ", "SCRIPT ", "VARS ", "RETRY ", "ABORT-DAG-ON ", "DOT ", "CATEGORY ", "MAXJOBS ", "CONFIG "}

// IsDAGManFile checks if the content represents a DAGMan workflow file.
// DAGMan files contain JOB, PARENT/CHILD, SCRIPT, and other DAG-specific keywords.
func IsDAGManFile(content string) bool {
	lines := strings.Split(content, "\n")
	dagScore := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		upper := strings.ToUpper(trimmed)
		for _, keyword := range dagKeywords {
			if strings.HasPrefix(upper, keyword) {
				dagScore++
				break
			}
		}
	}

	// Need at least 2 DAG keywords to be confident
	return dagScore >= 2
}

// DAGJob represents a single job in a DAGMan workflow.
type DAGJob struct {
	Name            string
	SubmitFile      string
	Dir             string
	Noop            bool
	Done            bool
	Priority        int
	Category        string
	Retry           int
	RetryUnlessExit int
	Vars            map[string]string
	Scripts         map[string]string // pre/post scripts
}

// ParseDAG parses a DAGMan workflow file and returns a JobSpec.
// The DAG structure is stored in Extensions for downstream processing.
func ParseDAG(r io.Reader) (*ir.JobSpec, error) {
	spec := &ir.JobSpec{
		SourceScheduler: "htcondor-dagman",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	spec.Extensions["dagman"] = true

	jobs := make(map[string]*DAGJob)
	// dependencies stores one entry per PARENT/CHILD line, each mapping
	// "parents" → []string and "children" → []string.
	var dependencies []map[string][]string
	// rawEdges stores individual [parent, child] pairs for DependencyExpr construction.
	var rawEdges [][]string

	scanner := bufio.NewScanner(r)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		upper := strings.ToUpper(trimmed)

		// JOB jobname submit_file [DIR directory] [NOOP] [DONE]
		if strings.HasPrefix(upper, "JOB ") {
			fields := strings.Fields(trimmed[4:])
			if len(fields) >= 2 {
				job := &DAGJob{
					Name:       fields[0],
					SubmitFile: fields[1],
					Vars:       make(map[string]string),
					Scripts:    make(map[string]string),
				}

				// Parse optional keywords
				for i := 2; i < len(fields); i++ {
					switch strings.ToUpper(fields[i]) {
					case "DIR":
						if i+1 < len(fields) {
							job.Dir = fields[i+1]
							i++
						}
					case "NOOP":
						job.Noop = true
					case "DONE":
						job.Done = true
					}
				}

				jobs[job.Name] = job
				spec.Directives = append(spec.Directives, ir.Directive{
					Line: lineNum, Key: "JOB", Value: job.Name, Raw: trimmed, Explicit: true,
				})
			}
		}

		// PARENT parent1 [parent2 ...] CHILD child1 [child2 ...]
		if strings.HasPrefix(upper, "PARENT ") {
			childIdx := strings.Index(upper, "CHILD ")
			if childIdx > 0 {
				parentPart := strings.TrimSpace(trimmed[7:childIdx])
				childPart := strings.TrimSpace(trimmed[childIdx+6:])
				parents := strings.Fields(parentPart)
				children := strings.Fields(childPart)

				// One structured entry per PARENT/CHILD line.
				entry := map[string][]string{
					"parents":  parents,
					"children": children,
				}
				dependencies = append(dependencies, entry)

				// Also track individual edges for DependencyExpr.
				for _, p := range parents {
					for _, c := range children {
						rawEdges = append(rawEdges, []string{p, c})
					}
				}

				spec.Directives = append(spec.Directives, ir.Directive{
					Line: lineNum, Key: "PARENT/CHILD", Value: trimmed[7:], Raw: trimmed, Explicit: true,
				})
			}
		}

		// SCRIPT PRE|POST jobname script [args]
		if strings.HasPrefix(upper, "SCRIPT ") {
			fields := strings.Fields(trimmed[7:])
			if len(fields) >= 3 {
				scriptType := strings.ToLower(fields[0]) // pre or post
				jobName := fields[1]
				scriptPath := strings.Join(fields[2:], " ")

				if job, ok := jobs[jobName]; ok {
					job.Scripts[scriptType] = scriptPath
				}

				spec.Directives = append(spec.Directives, ir.Directive{
					Line: lineNum, Key: "SCRIPT", Value: trimmed[7:], Raw: trimmed, Explicit: true,
				})
			}
		}

		// VARS jobname key="value" [key2="value2" ...]
		if strings.HasPrefix(upper, "VARS ") {
			fields := strings.Fields(trimmed[5:])
			if len(fields) >= 2 {
				jobName := fields[0]
				if job, ok := jobs[jobName]; ok {
					for _, kv := range fields[1:] {
						parts := strings.SplitN(kv, "=", 2)
						if len(parts) == 2 {
							key := parts[0]
							val := strings.Trim(parts[1], "\"")
							job.Vars[key] = val
						}
					}
				}

				spec.Directives = append(spec.Directives, ir.Directive{
					Line: lineNum, Key: "VARS", Value: trimmed[5:], Raw: trimmed, Explicit: true,
				})
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Line:    lineNum,
			Message: "failed to read DAGMan input",
			Err:     err,
		}
	}

	// Build a simplified jobs map (jobName → submitFile) for consumers.
	jobsSimple := make(map[string]string, len(jobs))
	for name, job := range jobs {
		jobsSimple[name] = job.SubmitFile
	}

	// Store DAG structure in Extensions.
	// "jobs" is the simplified name→submitFile map expected by callers.
	// "dagJobs" retains the full DAGJob detail.
	spec.Extensions["jobs"] = jobsSimple
	spec.Extensions["dagJobs"] = jobs
	spec.Extensions["dependencies"] = dependencies
	spec.Extensions["dagDependencies"] = dependencies
	spec.Extensions["dagJobCount"] = len(jobs)

	// Convert DAG edges to DependencyExpr: collect unique parent names as DepAfterOK leaves.
	// From each child's viewpoint, all parent jobs must complete before it starts.
	if len(rawEdges) > 0 {
		seen := map[string]bool{}
		var leaves []*ir.DependencyExpr
		for _, dep := range rawEdges {
			if len(dep) >= 2 {
				parent := dep[0]
				if !seen[parent] {
					seen[parent] = true
					leaves = append(leaves, &ir.DependencyExpr{
						Type:    ir.DepAfterOK,
						Targets: []string{parent},
					})
				}
			}
		}
		switch len(leaves) {
		case 1:
			spec.DependencyExpr = leaves[0]
		default:
			spec.DependencyExpr = &ir.DependencyExpr{
				Op:       ir.DependencyAnd,
				Children: leaves,
			}
		}
		if len(jobs) > 1 {
			spec.Directives = append(spec.Directives, ir.Directive{
				Key:   "DependencyExpr",
				Value: fmt.Sprintf("DAG has %d jobs; DependencyExpr captures parent dependencies as flat AND tree. Full graph in Extensions[\"dagDependencies\"]", len(jobs)),
			})
		}
	}

	// Set job name from DAG structure
	if len(jobs) > 0 {
		spec.JobName = "dagman-workflow"
	}

	return spec, nil
}
