package htcondor

import (
	"io"
	"strings"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// htcondorKeyIndicators are key=value keys that strongly indicate an HTCondor submit file.
var htcondorKeyIndicators = []string{
	"executable", "universe", "queue", "request_cpus", "request_memory",
	"request_gpus", "request_disk", "should_transfer_files",
	"when_to_transfer_output", "transfer_input_files",
}

// htcondorStrongIndicators are key=value keys unique to HTCondor (not shared by other schedulers).
// "universe" and "executable" are excluded here because they are tracked separately and
// already contribute their own bonus to avoid double-counting.
var htcondorStrongIndicators = []string{
	"request_cpus", "request_memory", "request_gpus", "request_disk",
	"should_transfer_files", "when_to_transfer_output", "transfer_input_files",
}

// Detect analyzes the input to determine if this parser can handle it.
// Returns the scheduler name, confidence score (0.0-1.0), reasons, and error.
func (p *htcondorParser) Detect(r io.Reader) (string, float64, []string, error) {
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

	// Check for DAGMan format first
	if IsDAGManFile(text) {
		return "htcondor", 0.90, []string{"DAGMan workflow file"}, nil
	}

	lines := strings.Split(text, "\n")

	hasExecutable := false
	hasUniverse := false
	hasQueue := false
	strongCount := 0
	reasons := []string{}
	reasonSeen := map[string]bool{}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		lower := strings.ToLower(trimmed)

		// Check for queue command (standalone, not a key=value)
		if strings.HasPrefix(lower, "queue") && !strings.Contains(lower, "=") {
			hasQueue = true
			if !reasonSeen["queue"] {
				reasons = append(reasons, "queue")
				reasonSeen["queue"] = true
			}
		}

		// Check for HTCondor-specific key=value indicators
		for _, indicator := range htcondorKeyIndicators {
			if strings.HasPrefix(lower, indicator) && strings.Contains(lower, "=") {
				if !reasonSeen[indicator] {
					reasons = append(reasons, indicator)
					reasonSeen[indicator] = true
				}
				switch indicator {
				case "executable":
					hasExecutable = true
				case "universe":
					hasUniverse = true
				}
				break
			}
		}

		// Count strong (HTCondor-unique) indicators
		for _, strong := range htcondorStrongIndicators {
			if strings.HasPrefix(lower, strong) && strings.Contains(lower, "=") {
				strongCount++
				break
			}
		}
	}

	if !hasExecutable && !hasUniverse && !hasQueue && strongCount == 0 {
		return "htcondor", 0.0, []string{"no HTCondor directives found"}, nil
	}

	// Feature-based confidence scoring.
	// Base: any matching indicator found → 0.4
	// +0.15 for executable present
	// +0.20 for universe present (HTCondor-unique keyword)
	// +0.15 for queue command present
	// +0.05 per additional strong indicator (cap at 0.10)
	confidence := 0.4
	if hasExecutable {
		confidence += 0.15
	}
	if hasUniverse {
		confidence += 0.20
	}
	if hasQueue {
		confidence += 0.15
	}
	extra := float64(strongCount) * 0.05
	if extra > 0.10 {
		extra = 0.10
	}
	confidence += extra

	if confidence > 0.95 {
		confidence = 0.95
	}

	return "htcondor", confidence, reasons, nil
}
