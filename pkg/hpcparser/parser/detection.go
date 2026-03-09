package parser

import (
	"strings"
)

// DetectScheduler analyzes job script content and returns the most likely
// scheduler type based on directive patterns. It checks for common directive
// prefixes like #SBATCH (Slurm), #PBS (PBS), #BSUB (LSF), #$ (GridEngine),
// and key=value pairs (HTCondor).
//
// Returns the scheduler name as a lowercase string (e.g., "slurm", "pbs")
// and a confidence score between 0.0 and 1.0. Returns empty string and 0.0
// if no scheduler could be detected.
func DetectScheduler(content string) (string, float64) {
	lines := strings.Split(content, "\n")

	scores := map[string]int{
		"slurm":      0,
		"pbs":        0,
		"lsf":        0,
		"gridengine": 0,
		"htcondor":   0,
		"loadleveler": 0,
	}

	totalDirectiveLines := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || !strings.HasPrefix(trimmed, "#") && !strings.Contains(trimmed, "=") {
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "#SBATCH"):
			scores["slurm"]++
			totalDirectiveLines++
		case strings.HasPrefix(trimmed, "#PBS"):
			scores["pbs"]++
			totalDirectiveLines++
		case strings.HasPrefix(trimmed, "#BSUB"):
			scores["lsf"]++
			totalDirectiveLines++
		case strings.HasPrefix(trimmed, "#$"):
			scores["gridengine"]++
			totalDirectiveLines++
		case strings.HasPrefix(trimmed, "# @") || strings.HasPrefix(trimmed, "#@"):
			scores["loadleveler"]++
			totalDirectiveLines++
		}
	}

	// Check for HTCondor (key=value format without shell script headers)
	if totalDirectiveLines == 0 {
		htcondorIndicators := []string{"executable", "universe", "queue", "request_cpus", "request_memory"}
		for _, line := range lines {
			lower := strings.ToLower(strings.TrimSpace(line))
			for _, indicator := range htcondorIndicators {
				if strings.HasPrefix(lower, indicator) && strings.Contains(lower, "=") {
					scores["htcondor"]++
					totalDirectiveLines++
					break
				}
			}
		}
	}

	// Find the best match
	bestScheduler := ""
	bestScore := 0
	for scheduler, score := range scores {
		if score > bestScore {
			bestScore = score
			bestScheduler = scheduler
		}
	}

	if bestScore == 0 {
		return "", 0.0
	}

	confidence := float64(bestScore) / float64(totalDirectiveLines)
	if confidence > 0.95 {
		confidence = 0.95
	}

	return bestScheduler, confidence
}

// IsShellScript checks whether the content starts with a shebang line,
// indicating it is a shell script rather than a submit description file.
func IsShellScript(content string) bool {
	return strings.HasPrefix(strings.TrimSpace(content), "#!")
}
