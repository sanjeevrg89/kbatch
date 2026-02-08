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

// PBS directive regex patterns
var pbsRegex = map[string]*regexp.Regexp{
	"job-name":    regexp.MustCompile(`#PBS\s+-N\s+(\S+)`),
	"queue":       regexp.MustCompile(`#PBS\s+-q\s+(\S+)`),
	"walltime":    regexp.MustCompile(`#PBS\s+-l\s+walltime=(\S+)`),
	"select":      regexp.MustCompile(`#PBS\s+-l\s+select=(\d+)((?::\S+)*)`), // Capture full resource string
	"nodes":       regexp.MustCompile(`#PBS\s+-l\s+nodes=(\d+)(?::ppn=(\d+))?(?::gpus=(\d+))?`),
	"mem":         regexp.MustCompile(`#PBS\s+-l\s+mem=(\S+)`),
	"output":      regexp.MustCompile(`#PBS\s+-o\s+(\S+)`),
	"error":       regexp.MustCompile(`#PBS\s+-e\s+(\S+)`),
	"account":     regexp.MustCompile(`#PBS\s+-A\s+(\S+)`),
	"project":     regexp.MustCompile(`#PBS\s+-P\s+(\S+)`),
	"mail-user":   regexp.MustCompile(`#PBS\s+-M\s+(\S+)`),
	"mail-type":   regexp.MustCompile(`#PBS\s+-m\s+(\S+)`),
	"priority":    regexp.MustCompile(`#PBS\s+-p\s+(-?\d+)`),
	"dependency":  regexp.MustCompile(`#PBS\s+-W\s+depend=(\S+)`),
	"array":       regexp.MustCompile(`#PBS\s+-J\s+(\S+)`),
}

// Resource extraction patterns for PBS select syntax
var pbsSelectResourcePatterns = map[string]*regexp.Regexp{
	"ncpus": regexp.MustCompile(`ncpus=(\d+)`),
	"mem":   regexp.MustCompile(`mem=([^:]+)`),
	"ngpus": regexp.MustCompile(`ngpus=(\d+)`),
	"mpiprocs": regexp.MustCompile(`mpiprocs=(\d+)`),
}

// ParsePBS parses a PBS/PBS Pro job script
func ParsePBS(scriptPath string) (*slurm.ParseResult, error) {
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

		if strings.HasPrefix(strings.TrimSpace(line), "#PBS") {
			parsePBSLine(spec, line)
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

func parsePBSLine(spec *slurm.JobSpec, line string) {
	// Job name
	if match := pbsRegex["job-name"].FindStringSubmatch(line); len(match) > 1 {
		spec.JobName = match[1]
		spec.Name = slurm.SanitizeJobName(match[1])
	}

	// Queue
	if match := pbsRegex["queue"].FindStringSubmatch(line); len(match) > 1 {
		spec.Partition = match[1]
		spec.QOS = mapPBSQueueToQOS(match[1])
	}

	// Walltime
	if match := pbsRegex["walltime"].FindStringSubmatch(line); len(match) > 1 {
		spec.TimeLimit = parsePBSWalltime(match[1])
	}

	// Select (PBS Pro style: select=N:ncpus=X:mem=YYgb:ngpus=Z)
	// Resources can be in any order, so we parse them individually
	if match := pbsRegex["select"].FindStringSubmatch(line); len(match) > 1 {
		nodes, _ := strconv.Atoi(match[1])
		spec.Nodes = nodes

		// Parse resources from the resource string (match[2] contains ":resource=value:...")
		resourceStr := match[2]
		if resourceStr != "" {
			// Extract ncpus
			if cpuMatch := pbsSelectResourcePatterns["ncpus"].FindStringSubmatch(resourceStr); len(cpuMatch) > 1 {
				cpus, _ := strconv.Atoi(cpuMatch[1])
				spec.CPUsPerTask = cpus
			}

			// Extract memory (stop at colon to separate from ngpus)
			if memMatch := pbsSelectResourcePatterns["mem"].FindStringSubmatch(resourceStr); len(memMatch) > 1 {
				spec.Memory = memMatch[1]
			}

			// Extract ngpus
			if gpuMatch := pbsSelectResourcePatterns["ngpus"].FindStringSubmatch(resourceStr); len(gpuMatch) > 1 {
				gpus, _ := strconv.Atoi(gpuMatch[1])
				spec.GPUsPerNode = gpus
			}
		}
	}

	// Nodes (classic PBS style: nodes=N:ppn=X:gpus=Y)
	if match := pbsRegex["nodes"].FindStringSubmatch(line); len(match) > 1 {
		nodes, _ := strconv.Atoi(match[1])
		spec.Nodes = nodes

		if len(match) > 2 && match[2] != "" {
			ppn, _ := strconv.Atoi(match[2])
			spec.CPUsPerTask = ppn
		}

		if len(match) > 3 && match[3] != "" {
			gpus, _ := strconv.Atoi(match[3])
			spec.GPUsPerNode = gpus
		}
	}

	// Memory (per job)
	if match := pbsRegex["mem"].FindStringSubmatch(line); len(match) > 1 {
		spec.Memory = match[1]
	}

	// Output file
	if match := pbsRegex["output"].FindStringSubmatch(line); len(match) > 1 {
		spec.Output = expandPBSVariables(match[1])
	}

	// Error file
	if match := pbsRegex["error"].FindStringSubmatch(line); len(match) > 1 {
		spec.Error = expandPBSVariables(match[1])
	}

	// Account
	if match := pbsRegex["account"].FindStringSubmatch(line); len(match) > 1 {
		spec.Account = match[1]
	}

	// Project (also treated as account, overwrites -A if set)
	if match := pbsRegex["project"].FindStringSubmatch(line); len(match) > 1 {
		spec.Account = match[1]
	}

	// Mail user
	if match := pbsRegex["mail-user"].FindStringSubmatch(line); len(match) > 1 {
		spec.Email = match[1]
	}

	// Mail type
	if match := pbsRegex["mail-type"].FindStringSubmatch(line); len(match) > 1 {
		spec.MailType = match[1]
	}

	// Priority
	if match := pbsRegex["priority"].FindStringSubmatch(line); len(match) > 1 {
		_, _ = strconv.Atoi(match[1])
		// TODO: Add Priority field to JobSpec
		// PBS priority range is -1024 to +1023, map to Slurm 0-1000
		// spec.Priority = int32((priority + 1024) * 1000 / 2047)
	}

	// Dependency
	if match := pbsRegex["dependency"].FindStringSubmatch(line); len(match) > 1 {
		spec.Dependency = parsePBSDependency(match[1])
	}

	// Array job
	if match := pbsRegex["array"].FindStringSubmatch(line); len(match) > 1 {
		 // TODO: spec.Array = match[1]
	}
}

// parsePBSWalltime parses PBS walltime format (HH:MM:SS or DD:HH:MM:SS)
func parsePBSWalltime(s string) time.Duration {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")

	switch len(parts) {
	case 1: // Seconds only
		sec, _ := strconv.Atoi(parts[0])
		return time.Duration(sec) * time.Second

	case 2: // MM:SS
		m, _ := strconv.Atoi(parts[0])
		s, _ := strconv.Atoi(parts[1])
		return time.Duration(m)*time.Minute + time.Duration(s)*time.Second

	case 3: // HH:MM:SS
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		s, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour +
			time.Duration(m)*time.Minute +
			time.Duration(s)*time.Second

	case 4: // DD:HH:MM:SS
		d, _ := strconv.Atoi(parts[0])
		h, _ := strconv.Atoi(parts[1])
		m, _ := strconv.Atoi(parts[2])
		s, _ := strconv.Atoi(parts[3])
		return time.Duration(d)*24*time.Hour +
			time.Duration(h)*time.Hour +
			time.Duration(m)*time.Minute +
			time.Duration(s)*time.Second

	default:
		return 0
	}
}

// expandPBSVariables expands PBS variables in paths
func expandPBSVariables(path string) string {
	// PBS variables → Slurm equivalents
	replacements := map[string]string{
		"$PBS_JOBID":   "${SLURM_JOB_ID}",
		"$PBS_JOBNAME": "${SLURM_JOB_NAME}",
		"$PBS_O_WORKDIR": "${SLURM_SUBMIT_DIR}",
		"$PBS_ARRAYID": "${SLURM_ARRAY_TASK_ID}",
		"${PBS_JOBID}": "${SLURM_JOB_ID}",
		"${PBS_JOBNAME}": "${SLURM_JOB_NAME}",
	}

	for old, new := range replacements {
		path = strings.ReplaceAll(path, old, new)
	}

	return path
}

// parsePBSDependency converts PBS dependency format to Slurm format
func parsePBSDependency(dep string) string {
	// PBS: depend=afterok:123456:123457
	// Slurm: afterok:123456:123457

	// Remove "depend=" prefix if present
	dep = strings.TrimPrefix(dep, "depend=")

	// PBS and Slurm use similar formats, so mostly pass-through
	return dep
}

// mapPBSQueueToQOS maps PBS queue names to QOS levels
func mapPBSQueueToQOS(queue string) string {
	queueLower := strings.ToLower(queue)

	switch {
	case strings.Contains(queueLower, "urgent") || strings.Contains(queueLower, "express"):
		return "urgent"
	case strings.Contains(queueLower, "high") || strings.Contains(queueLower, "priority"):
		return "high"
	case strings.Contains(queueLower, "gpu"):
		return "high"
	case strings.Contains(queueLower, "low") || strings.Contains(queueLower, "background"):
		return "low"
	default:
		return "normal"
	}
}
