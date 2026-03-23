// Package loadleveler provides an IBM LoadLeveler scheduler parser implementing the hpcparser.Parser interface.
// This file contains the detection logic for identifying LoadLeveler job scripts.
package loadleveler

import (
	"io"
	"regexp"
	"strings"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// loadlevelerSpecificKeywords are keywords that are unique to LoadLeveler
// and help distinguish it from PBS and Slurm.
var loadlevelerSpecificKeywords = []string{
	"job_type",
	"wall_clock_limit",
	"total_tasks",
	"tasks_per_node",
	"blocking",
	"account_no",
	"bulkxfer",
	"checkpoint",
	"initialdir",
	"class",
	"notify_user",
	"requirements",
	"preferences",
	"grid_resource",
	"consumable",
	"mp_network",
	"mp_instances",
	"shared_memory",
	"project_name",
	"remote_initialdir",
	"remote_execution",
}

// Detect analyzes the input to determine if this parser can handle it.
// Returns the scheduler name, confidence score (0.0-1.0), reasons, and error.
//
// Detection approach:
// 1. Look for #@ or # @ prefix patterns combined with LoadLeveler-specific keywords
// 2. Distinguish from PBS (#PBS) and Slurm (#SBATCH)
// 3. If PBS or Slurm directives are more prevalent, return confidence 0
//
// Confidence calculation:
// - If #@ directives found: 0.5 + (keywordMatches * 0.1), max 0.95
// - If PBS/SSBATCH more prevalent: 0
func (p *loadlevelerParser) Detect(r io.Reader) (string, float64, []string, error) {
	content, err := io.ReadAll(io.LimitReader(r, ir.MaxScriptSize+1))
	if err != nil {
		return "", 0, nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for detection",
			Err:     err,
		}
	}
	if len(content) > ir.MaxScriptSize {
		return "", 0, nil, ir.ErrScriptTooLarge
	}

	text := string(content)
	lines := strings.Split(text, "\n")

	llCount := 0
	pbsCount := 0
	slurmCount := 0
	keywordMatches := 0
	reasons := []string{}

	// Regex for LoadLeveler directives (#@ or # @)
	llDirectiveRegex := regexp.MustCompile(`#\s*@\s*(\w+)\s*=`)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Check for PBS directives
		if strings.HasPrefix(trimmed, "#PBS") {
			pbsCount++
			continue
		}

		// Check for Slurm directives
		if strings.HasPrefix(trimmed, "#SBATCH") {
			slurmCount++
			continue
		}

		// Check for LoadLeveler directives
		if matches := llDirectiveRegex.FindStringSubmatch(trimmed); matches != nil {
			llCount++
			keyword := strings.ToLower(matches[1])

			// Check for LoadLeveler-specific keywords
			for _, kw := range loadlevelerSpecificKeywords {
				if keyword == kw {
					keywordMatches++
					reasons = append(reasons, kw)
					break
				}
			}

			// Add the keyword to reasons if not already added
			found := false
			for _, r := range reasons {
				if r == keyword {
					found = true
					break
				}
			}
			if !found && len(reasons) < 10 {
				reasons = append(reasons, keyword)
			}
		}
	}

	// If PBS or Slurm is more prevalent, return 0 confidence
	if pbsCount > llCount || slurmCount > llCount {
		return "loadleveler", 0.0, []string{"PBS or Slurm directives detected"}, nil
	}

	// No LoadLeveler directives found
	if llCount == 0 {
		return "loadleveler", 0.0, []string{"no LoadLeveler directives found"}, nil
	}

	// Calculate confidence
	// Base confidence if we found #@ directives
	confidence := 0.5

	// Add confidence for each LoadLeveler-specific keyword matched
	confidence += float64(keywordMatches) * 0.1

	// Cap at 0.95
	if confidence > 0.95 {
		confidence = 0.95
	}

	// Deduplicate reasons
	uniqueReasons := []string{}
	seen := make(map[string]bool)
	for _, r := range reasons {
		if !seen[r] {
			seen[r] = true
			uniqueReasons = append(uniqueReasons, r)
		}
	}

	return "loadleveler", confidence, uniqueReasons, nil
}
