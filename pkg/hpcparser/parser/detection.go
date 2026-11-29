package parser

import (
	"strings"
)

// DetectionInfo holds the results of a scheduler detection.
type DetectionInfo struct {
	// Scheduler is the detected scheduler name (e.g., "slurm", "pbs", "unknown").
	Scheduler string
	// Confidence is the detection confidence score (0.0 to 1.0).
	Confidence float64
	// Error is any error that occurred during detection.
	Error error
}

// DetectScheduler analyzes job script content and returns the most likely
// scheduler type based on directive patterns. It checks for common directive
// prefixes like #SBATCH (Slurm), #PBS (PBS), #BSUB (LSF), #$ (GridEngine),
// and key=value pairs (HTCondor).
//
// When a registry is provided, it uses the registry's parsers for detection.
// Otherwise, it uses built-in heuristic pattern matching.
//
// Returns a DetectionInfo with scheduler name, confidence, and any error.
func DetectScheduler(content string, registries ...*Registry) DetectionInfo {
	if len(registries) > 0 && registries[0] != nil {
		return detectWithRegistry(content, registries[0])
	}
	sched, conf := detectSchedulerBuiltin(content)
	return DetectionInfo{Scheduler: sched, Confidence: conf}
}

// detectWithRegistry uses registered parsers for detection.
func detectWithRegistry(content string, registry *Registry) DetectionInfo {
	registry.mu.RLock()
	defer registry.mu.RUnlock()

	bestScheduler := "unknown"
	bestConfidence := 0.0

	for name, p := range registry.parsers {
		reader := strings.NewReader(content)
		_, confidence, _, err := p.Detect(reader)
		if err != nil {
			continue
		}
		if confidence > bestConfidence {
			bestConfidence = confidence
			bestScheduler = name
		}
	}

	if bestConfidence == 0 {
		bestScheduler = "unknown"
	}

	return DetectionInfo{Scheduler: bestScheduler, Confidence: bestConfidence}
}

// detectSchedulerBuiltin analyzes job script content using built-in heuristics.
func detectSchedulerBuiltin(content string) (string, float64) {
	lines := strings.Split(content, "\n")

	scores := map[string]int{
		"slurm":       0,
		"pbs":         0,
		"lsf":         0,
		"gridengine":  0,
		"htcondor":    0,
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

	// Score based on directive count: 1→0.6, 3→0.8, 5+→0.9, 10+→0.95
	var confidence float64
	switch {
	case bestScore >= 10:
		confidence = 0.95
	case bestScore >= 5:
		confidence = 0.90
	case bestScore >= 3:
		confidence = 0.80
	case bestScore >= 1:
		confidence = 0.60
	}

	return bestScheduler, confidence
}

// IsShellScript checks whether the content starts with a shebang line,
// indicating it is a shell script rather than a submit description file.
func IsShellScript(content string) bool {
	return strings.HasPrefix(strings.TrimSpace(content), "#!")
}
