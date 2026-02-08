package parser

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// LSF directive regex patterns
var lsfRegex = map[string]*regexp.Regexp{
	"job-name":      regexp.MustCompile(`#BSUB\s+-J\s+(\S+)`),
	"queue":         regexp.MustCompile(`#BSUB\s+-q\s+(\S+)`),
	"walltime":      regexp.MustCompile(`#BSUB\s+-W\s+(\S+)`),                      // HH:MM or minutes
	"cores":         regexp.MustCompile(`#BSUB\s+-n\s+(\d+)`),                      // number of cores
	"memory":        regexp.MustCompile(`#BSUB\s+-M\s+(\d+)`),                      // memory in MB
	"memory-alt":    regexp.MustCompile(`#BSUB\s+-R\s+"rusage\[mem=(\d+)\]"`),     // alternative memory syntax
	"span":          regexp.MustCompile(`#BSUB\s+-R\s+"span\[(?:ptile|hosts)=(\d+)\]"`), // processors per node or hosts
	"gpu":           regexp.MustCompile(`#BSUB\s+-gpu\s+"num=(\d+)(?::mode=(\w+))?"`),   // GPU request
	"output":        regexp.MustCompile(`#BSUB\s+-o\s+(\S+)`),
	"error":         regexp.MustCompile(`#BSUB\s+-e\s+(\S+)`),
	"project":       regexp.MustCompile(`#BSUB\s+-P\s+(\S+)`),                      // project/account
	"group":         regexp.MustCompile(`#BSUB\s+-G\s+(\S+)`),                      // user group
	"cwd":           regexp.MustCompile(`#BSUB\s+-cwd\s+(\S+)`),                    // working directory
	"exclusive":     regexp.MustCompile(`#BSUB\s+-x`),                               // exclusive node access
	"dependency":    regexp.MustCompile(`#BSUB\s+-w\s+'(.+)'`),                     // job dependency
}

// ParseLSF parses an LSF job script
func ParseLSF(scriptPath string) (*slurm.ParseResult, error) {
	file, err := os.Open(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open script: %w", err)
	}
	defer file.Close()

	spec := &slurm.JobSpec{
		Env:        make(map[string]string),
		SourceFile: scriptPath,
	}

	scriptLines := []string{}
	scanner := bufio.NewScanner(file)

	// Parse directives and script
	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(strings.TrimSpace(line), "#BSUB") {
			parseLSFLine(spec, line)
		} else if strings.HasPrefix(line, "#!") {
			// Skip shebang
			continue
		} else if strings.HasPrefix(line, "#") {
			// Regular comment
			continue
		} else {
			// Actual script content
			scriptLines = append(scriptLines, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading script: %w", err)
	}

	spec.Script = strings.Join(scriptLines, "\n")

	// Set defaults
	if spec.Name == "" {
		spec.Name = generateJobName(scriptPath)
	}
	if spec.JobName == "" {
		spec.JobName = spec.Name
	}
	if spec.Nodes == 0 {
		spec.Nodes = 1
	}
	if spec.Partition == "" {
		spec.Partition = "default-queue"
	}
	if spec.CPUsPerTask == 0 {
		spec.CPUsPerTask = 1
	}

	// Detect workload type from script content
	workloadType := slurm.DetectWorkloadType(spec.Script)

	return &slurm.ParseResult{
		Spec:         spec,
		WorkloadType: workloadType,
	}, nil
}

func parseLSFLine(spec *slurm.JobSpec, line string) {
	// Job name
	if match := lsfRegex["job-name"].FindStringSubmatch(line); len(match) > 1 {
		spec.JobName = match[1]
		spec.Name = slurm.SanitizeJobName(match[1])
	}

	// Queue
	if match := lsfRegex["queue"].FindStringSubmatch(line); len(match) > 1 {
		spec.Partition = match[1]
		spec.QOS = mapLSFQueueToQOS(match[1])
	}

	// Walltime
	if match := lsfRegex["walltime"].FindStringSubmatch(line); len(match) > 1 {
		spec.TimeLimit = parseLSFWalltime(match[1])
	}

	// Cores (total CPUs)
	if match := lsfRegex["cores"].FindStringSubmatch(line); len(match) > 1 {
		cores, _ := strconv.Atoi(match[1])
		// LSF -n specifies total cores, we need to figure out nodes
		// This will be refined with span directive
		spec.CPUsPerTask = cores
	}

	// Span (processors per node or hosts)
	if match := lsfRegex["span"].FindStringSubmatch(line); len(match) > 1 {
		ppn, _ := strconv.Atoi(match[1])
		// If we have total cores and ppn, calculate nodes
		if spec.CPUsPerTask > 0 && ppn > 0 {
			spec.Nodes = spec.CPUsPerTask / ppn
			spec.CPUsPerTask = ppn
			if spec.Nodes == 0 {
				spec.Nodes = 1
			}
		}
	}

	// Memory
	if match := lsfRegex["memory"].FindStringSubmatch(line); len(match) > 1 {
		memMB, _ := strconv.Atoi(match[1])
		spec.Memory = fmt.Sprintf("%dM", memMB)
	}

	// Memory (alternative syntax)
	if match := lsfRegex["memory-alt"].FindStringSubmatch(line); len(match) > 1 {
		memMB, _ := strconv.Atoi(match[1])
		spec.Memory = fmt.Sprintf("%dM", memMB)
	}

	// GPU
	if match := lsfRegex["gpu"].FindStringSubmatch(line); len(match) > 1 {
		gpus, _ := strconv.Atoi(match[1])
		spec.GPUsPerNode = gpus
	}

	// Output file
	if match := lsfRegex["output"].FindStringSubmatch(line); len(match) > 1 {
		spec.Output = expandLSFVariables(match[1])
	}

	// Error file
	if match := lsfRegex["error"].FindStringSubmatch(line); len(match) > 1 {
		spec.Error = expandLSFVariables(match[1])
	}

	// Project/Account
	if match := lsfRegex["project"].FindStringSubmatch(line); len(match) > 1 {
		spec.Account = match[1]
	}

	// Group (also treated as account)
	if match := lsfRegex["group"].FindStringSubmatch(line); len(match) > 1 {
		if spec.Account == "" {
			spec.Account = match[1]
		}
	}

	// Working directory
	if match := lsfRegex["cwd"].FindStringSubmatch(line); len(match) > 1 {
		spec.WorkDir = match[1]
	}

	// Exclusive node access
	if lsfRegex["exclusive"].MatchString(line) {
		spec.Exclusive = true
	}

	// Dependency
	if match := lsfRegex["dependency"].FindStringSubmatch(line); len(match) > 1 {
		spec.Dependency = match[1]
	}
}

// parseLSFWalltime parses LSF walltime format
// Formats: HH:MM or just minutes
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

// expandLSFVariables expands LSF variables in paths
func expandLSFVariables(path string) string {
	// %J = Job ID
	path = strings.ReplaceAll(path, "%J", "${SLURM_JOB_ID}")

	// %I = Job array index
	path = strings.ReplaceAll(path, "%I", "${SLURM_ARRAY_TASK_ID}")

	return path
}

// mapLSFQueueToQOS maps LSF queue names to QOS levels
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

// generateJobName creates a job name from script filename
func generateJobName(scriptPath string) string {
	base := filepath.Base(scriptPath)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	return slurm.SanitizeJobName(name)
}
