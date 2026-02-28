package parser

import (
	"regexp"
	"strings"
)

// DetectionReason constants provide consistent reason strings for scheduler detection.
// These are returned in DetectionResult.Reasons to explain why a scheduler was chosen.
const (
	ReasonSBATCH       = "found #SBATCH directive"
	ReasonPBS          = "found #PBS directive"
	ReasonBSUB         = "found #BSUB directive"
	ReasonGridEngine   = "found #$ Grid Engine directive"
	ReasonHTCondor     = "found HTCondor submit file syntax"
	ReasonLoadLeveler  = "found #@ LoadLeveler directive"
	ReasonDAGMan       = "found DAGMan workflow syntax"
	ReasonNoDirectives = "no scheduler directives detected"
)

// Confidence thresholds for scheduler detection.
// These define the boundaries for low, medium, good, and high confidence.
//
//   - 0.0-0.3: Low confidence, likely unknown or ambiguous
//   - 0.3-0.6: Medium confidence, might be mixed or ambiguous
//   - 0.6-0.8: Good confidence, likely correct
//   - 0.8-1.0: High confidence, very likely correct
const (
	ConfidenceLow      = 0.3
	ConfidenceMedium   = 0.6
	ConfidenceGood     = 0.8
	ConfidenceHigh     = 1.0
)

// DetectionResult represents the outcome of scheduler auto-detection.
// It contains the detected scheduler type, confidence score, and reasoning.
//
// DetectionResult does NOT include alternative candidates (per design decision
// documented in CONTEXT.md) to keep the API simple.
type DetectionResult struct {
	// Scheduler is the detected scheduler name (e.g., "slurm", "pbs", "unknown")
	Scheduler string

	// Confidence is a score between 0.0 and 1.0 indicating detection certainty
	// See confidence thresholds for interpretation
	Confidence float64

	// Reasons explains why this scheduler was chosen
	Reasons []string

	// Error contains any error that occurred during detection
	Error error
}

// DetectScheduler analyzes content and returns the best matching scheduler.
// It iterates through all registered parsers, calls Detect() on each,
// and returns the result with the highest confidence score.
//
// Supported schedulers: Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler.
// HTCondor detection includes DAGMan workflow syntax recognition.
//
// Detection behavior:
//   - Returns highest confidence result
//   - If tie, prefers order of registration (map iteration order)
//   - If no confidence > 0.3, returns ("unknown", 0, reasons, nil)
//   - If registry is nil or has no parsers, returns error
//
// Example:
//
//	result := DetectScheduler(content, registry)
//	if result.Error != nil {
//	    // handle error
//	}
//	if result.Confidence < 0.3 {
//	    // low confidence, might need manual selection
//	}
func DetectScheduler(content string, registry *Registry) DetectionResult {
	// Validate registry
	if registry == nil || len(registry.parsers) == 0 {
		return DetectionResult{
			Scheduler:  "unknown",
			Confidence: 0,
			Reasons:    []string{"no parsers registered"},
			Error:      &NoParserError{Message: "no parsers registered"},
		}
	}

	var bestResult DetectionResult
	contentReader := strings.NewReader(content)

	// Try each registered parser
	for name, p := range registry.parsers {
		// Reset reader for each parser
		contentReader.Seek(0, 0)

		scheduler, confidence, reasons, err := p.Detect(contentReader)
		if err != nil {
			// Detection error for this parser, skip
			continue
		}

		// Track highest confidence
		if confidence > bestResult.Confidence {
			bestResult = DetectionResult{
				Scheduler:  scheduler,
				Confidence: confidence,
				Reasons:    reasons,
				Error:      nil,
			}
		}

		// Early exit on perfect match
		if confidence == 1.0 {
			break
		}

		// Use parser name if scheduler is empty
		if bestResult.Scheduler == "" && name != "" {
			bestResult.Scheduler = name
		}
	}

	// If no confident match, return unknown
	if bestResult.Confidence < ConfidenceLow {
		return DetectionResult{
			Scheduler:  "unknown",
			Confidence: 0,
			Reasons:    []string{ReasonNoDirectives},
			Error:      nil,
		}
	}

	return bestResult
}

// ScoreContent counts how many patterns match in the content and normalizes by content length.
// This provides a rough heuristic for scheduler-specific content density.
//
// The score is calculated as: (matching_patterns / total_patterns) * length_factor
// where length_factor adjusts for content size to prevent short files from
// having artificially high scores.
//
// Returns a score between 0.0 and 1.0.
//
// Example:
//
//	patterns := []string{"#SBATCH", "#SBATCH --nodes", "#SBATCH --cpus-per-task"}
//	score := ScoreContent(content, patterns)
//	// score indicates how Slurm-like the content is
func ScoreContent(content string, patterns []string) float64 {
	if len(patterns) == 0 || len(content) == 0 {
		return 0
	}

	// Count matching patterns
	matches := 0
	for _, pattern := range patterns {
		if strings.Contains(content, pattern) {
			matches++
		}
	}

	// Base score from pattern matches
	baseScore := float64(matches) / float64(len(patterns))

	// Adjust for content length
	// Longer files with matches are more confident
	lines := strings.Count(content, "\n") + 1
	lengthFactor := 1.0
	if lines < 5 {
		// Very short files get reduced confidence
		lengthFactor = 0.7
	} else if lines < 10 {
		lengthFactor = 0.85
	}

	score := baseScore * lengthFactor

	// Clamp to 0.0-1.0
	if score > 1.0 {
		score = 1.0
	}
	if score < 0 {
		score = 0
	}

	return score
}

// CountDirectives counts the number of scheduler-specific directives in content.
// This is useful for confidence scoring - more directives = higher confidence.
//
// Example:
//
//	count := CountDirectives(content, "#SBATCH")
//	// count is the number of #SBATCH lines
func CountDirectives(content, directive string) int {
	// Use regex to match directive at start of line (after optional whitespace)
	pattern := `(?m)^\s*` + regexp.QuoteMeta(directive)
	re := regexp.MustCompile(pattern)
	return len(re.FindAllString(content, -1))
}
