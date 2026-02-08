package parser

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// Grid Engine directive regex patterns
var sgeRegex = map[string]*regexp.Regexp{
	"job-name":    regexp.MustCompile(`#\$\s+-N\s+(\S+)`),
	"queue":       regexp.MustCompile(`#\$\s+-q\s+(\S+)`),
	"pe":          regexp.MustCompile(`#\$\s+-pe\s+(\S+)\s+(\d+)`),                    // parallel environment and slots
	"l-h_rt":      regexp.MustCompile(`#\$\s+-l\s+h_rt=(\S+)`),                        // hard runtime limit
	"l-s_rt":      regexp.MustCompile(`#\$\s+-l\s+s_rt=(\S+)`),                        // soft runtime limit
	"l-h_vmem":    regexp.MustCompile(`#\$\s+-l\s+h_vmem=(\S+)`),                      // hard memory per slot
	"l-mem":       regexp.MustCompile(`#\$\s+-l\s+mem_free=(\S+)`),                    // free memory required
	"l-gpu":       regexp.MustCompile(`#\$\s+-l\s+gpu=(\d+)`),                         // GPU request
	"output":      regexp.MustCompile(`#\$\s+-o\s+(\S+)`),
	"error":       regexp.MustCompile(`#\$\s+-e\s+(\S+)`),
	"cwd":         regexp.MustCompile(`#\$\s+-cwd`),                                    // current working directory
	"merge":       regexp.MustCompile(`#\$\s+-j\s+y`),                                  // merge stdout and stderr
	"mail-user":   regexp.MustCompile(`#\$\s+-M\s+(\S+)`),
	"mail-type":   regexp.MustCompile(`#\$\s+-m\s+(\S+)`),
	"priority":    regexp.MustCompile(`#\$\s+-p\s+(-?\d+)`),
	"hold":        regexp.MustCompile(`#\$\s+-h`),                                      // submit in hold state
	"project":     regexp.MustCompile(`#\$\s+-P\s+(\S+)`),                              // project
	"account":     regexp.MustCompile(`#\$\s+-A\s+(\S+)`),                              // account
	"array":       regexp.MustCompile(`#\$\s+-t\s+(\S+)`),                              // array job
}

// ParseGridEngine parses a Grid Engine/SGE job script
func ParseGridEngine(scriptPath string) (*slurm.ParseResult, error) {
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

		if strings.HasPrefix(strings.TrimSpace(line), "#$") {
			parseSGELine(spec, line)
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

	// Detect workload type
	workloadType := slurm.DetectWorkloadType(spec.Script)

	return &slurm.ParseResult{
		Spec:         spec,
		WorkloadType: workloadType,
	}, nil
}

func parseSGELine(spec *slurm.JobSpec, line string) {
	// Job name
	if match := sgeRegex["job-name"].FindStringSubmatch(line); len(match) > 1 {
		spec.JobName = match[1]
		spec.Name = slurm.SanitizeJobName(match[1])
	}

	// Queue
	if match := sgeRegex["queue"].FindStringSubmatch(line); len(match) > 1 {
		spec.Partition = match[1]
		spec.QOS = mapSGEQueueToQOS(match[1])
	}

	// Parallel environment (PE)
	if match := sgeRegex["pe"].FindStringSubmatch(line); len(match) > 2 {
		peName := match[1]
		slots, _ := strconv.Atoi(match[2])

		// Common PE types: smp (shared memory), mpi (distributed), orte (OpenMPI)
		switch strings.ToLower(peName) {
		case "smp", "shared":
			// Single node, multiple cores
			spec.Nodes = 1
			spec.CPUsPerTask = slots
		case "mpi", "orte", "openmpi", "mpich":
			// Distributed across nodes
			// Assume 1 slot per node for simplicity (can be refined)
			spec.Nodes = slots
			spec.CPUsPerTask = 1
		default:
			// Generic: assume distributed
			spec.Nodes = slots
			spec.CPUsPerTask = 1
		}
	}

	// Hard runtime limit
	if match := sgeRegex["l-h_rt"].FindStringSubmatch(line); len(match) > 1 {
		spec.TimeLimit = parseSGETime(match[1])
	}

	// Soft runtime limit (use if hard not set)
	if spec.TimeLimit == 0 {
		if match := sgeRegex["l-s_rt"].FindStringSubmatch(line); len(match) > 1 {
			spec.TimeLimit = parseSGETime(match[1])
		}
	}

	// Memory per slot (h_vmem)
	if match := sgeRegex["l-h_vmem"].FindStringSubmatch(line); len(match) > 1 {
		spec.Memory = match[1]
	}

	// Free memory required
	if spec.Memory == "" {
		if match := sgeRegex["l-mem"].FindStringSubmatch(line); len(match) > 1 {
			spec.Memory = match[1]
		}
	}

	// GPU request
	if match := sgeRegex["l-gpu"].FindStringSubmatch(line); len(match) > 1 {
		gpus, _ := strconv.Atoi(match[1])
		spec.GPUsPerNode = gpus
	}

	// Output file
	if match := sgeRegex["output"].FindStringSubmatch(line); len(match) > 1 {
		spec.Output = expandSGEVariables(match[1])
	}

	// Error file
	if match := sgeRegex["error"].FindStringSubmatch(line); len(match) > 1 {
		spec.Error = expandSGEVariables(match[1])
	}

	// Current working directory
	if sgeRegex["cwd"].MatchString(line) {
		// Set flag to use current directory
		// Will be handled during job creation
	}

	// Merge stdout and stderr
	if sgeRegex["merge"].MatchString(line) {
		// Merge error into output
		spec.Error = spec.Output
	}

	// Mail user
	if match := sgeRegex["mail-user"].FindStringSubmatch(line); len(match) > 1 {
		spec.Email = match[1]
	}

	// Mail type (SGE: b=begin, e=end, a=abort, s=suspend, n=none)
	if match := sgeRegex["mail-type"].FindStringSubmatch(line); len(match) > 1 {
		spec.MailType = mapSGEMailType(match[1])
	}

	// Priority (SGE: -1023 to +1024, Slurm: 0-1000)
	if match := sgeRegex["priority"].FindStringSubmatch(line); len(match) > 1 {
		_, _ = strconv.Atoi(match[1])
		 // TODO: spec.Priority = int32((priority + 1024) * 1000 / 2047)
	}

	// Project
	if match := sgeRegex["project"].FindStringSubmatch(line); len(match) > 1 {
		spec.Account = match[1]
	}

	// Account (also treated as account, -P takes precedence if set after)
	if match := sgeRegex["account"].FindStringSubmatch(line); len(match) > 1 {
		spec.Account = match[1]
	}

	// Array job
	if match := sgeRegex["array"].FindStringSubmatch(line); len(match) > 1 {
		 // TODO: spec.Array = match[1]
	}

	// Hold (submit in hold state)
	if sgeRegex["hold"].MatchString(line) {
		// Set flag for hold state
		// Will be handled during submission
	}
}

// parseSGETime parses SGE time format (HH:MM:SS or seconds)
func parseSGETime(s string) time.Duration {
	s = strings.TrimSpace(s)

	// Try HH:MM:SS format
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		switch len(parts) {
		case 2: // MM:SS
			m, _ := strconv.Atoi(parts[0])
			sec, _ := strconv.Atoi(parts[1])
			return time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
		case 3: // HH:MM:SS
			h, _ := strconv.Atoi(parts[0])
			m, _ := strconv.Atoi(parts[1])
			sec, _ := strconv.Atoi(parts[2])
			return time.Duration(h)*time.Hour +
				time.Duration(m)*time.Minute +
				time.Duration(sec)*time.Second
		}
	}

	// Otherwise, treat as seconds
	seconds, _ := strconv.Atoi(s)
	return time.Duration(seconds) * time.Second
}

// expandSGEVariables expands SGE variables in paths
func expandSGEVariables(path string) string {
	// SGE variables → Slurm equivalents
	replacements := map[string]string{
		"$JOB_ID":       "${SLURM_JOB_ID}",
		"$JOB_NAME":     "${SLURM_JOB_NAME}",
		"$SGE_TASK_ID":  "${SLURM_ARRAY_TASK_ID}",
		"${JOB_ID}":     "${SLURM_JOB_ID}",
		"${JOB_NAME}":   "${SLURM_JOB_NAME}",
		"${SGE_TASK_ID}": "${SLURM_ARRAY_TASK_ID}",
	}

	for old, new := range replacements {
		path = strings.ReplaceAll(path, old, new)
	}

	return path
}

// mapSGEMailType converts SGE mail type to Slurm format
func mapSGEMailType(sgeType string) string {
	// SGE: b=begin, e=end, a=abort, s=suspend, n=none
	// Slurm: BEGIN, END, FAIL, ALL, NONE

	var types []string
	if strings.Contains(sgeType, "b") {
		types = append(types, "BEGIN")
	}
	if strings.Contains(sgeType, "e") {
		types = append(types, "END")
	}
	if strings.Contains(sgeType, "a") {
		types = append(types, "FAIL")
	}
	if strings.Contains(sgeType, "n") {
		return "NONE"
	}

	if len(types) == 0 {
		return "NONE"
	}
	return strings.Join(types, ",")
}

// mapSGEQueueToQOS maps SGE queue names to QOS levels
func mapSGEQueueToQOS(queue string) string {
	queueLower := strings.ToLower(queue)

	switch {
	case strings.Contains(queueLower, "urgent") || strings.Contains(queueLower, "express"):
		return "urgent"
	case strings.Contains(queueLower, "high") || strings.Contains(queueLower, "priority"):
		return "high"
	case strings.Contains(queueLower, "gpu"):
		return "high"
	case strings.Contains(queueLower, "low") || strings.Contains(queueLower, "idle"):
		return "low"
	default:
		return "normal"
	}
}
