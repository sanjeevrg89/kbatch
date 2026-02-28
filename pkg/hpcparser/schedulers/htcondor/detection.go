// Package htcondor provides HTCondor submit file detection support.
// HTCondor files have NO unique prefix like #PBS or #SBATCH.
// Detection relies on keyword combinations and absence of shebang.
package htcondor

import (
	"io"
	"strings"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
)

// Detect analyzes the input to determine if this parser can handle it.
// HTCondor files have NO unique prefix like #PBS or #SBATCH.
// Detection relies on keyword combinations and absence of shebang.
//
// Confidence levels:
//   - 0.85: has universe, executable, queue, no shebang
//   - 0.7: has executable, queue, no shebang
//   - 0.9-0.95: DAGMan file detected (JOB and PARENT/CHILD directives)
//   - 0.0: has shebang (shell script, not HTCondor)
func (p *htcondorParser) Detect(r io.Reader) (string, float64, []string, error) {
	content, err := io.ReadAll(r)
	if err != nil {
		return "", 0, nil, &hpcerrors.ParseError{
			Kind:    hpcerrors.KindError,
			Message: "failed to read input for detection",
			Err:     err,
		}
	}

	text := string(content)
	return DetectContent(text)
}

// DetectContent analyzes string content to detect HTCondor submit files.
// This is a convenience function for testing and direct content analysis.
func DetectContent(text string) (string, float64, []string, error) {
	lines := strings.Split(text, "\n")
	reasons := []string{}

	hasShebang := false
	hasUniverse := false
	hasExecutable := false
	hasQueue := false
	hasOutput := false
	hasError := false
	hasDAGManJob := false
	hasDAGManDependency := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)

		// Check for shebang (disqualifies as HTCondor submit file)
		if strings.HasPrefix(trimmed, "#!") {
			hasShebang = true
		}

		// Check for HTCondor submit file keywords
		if strings.HasPrefix(lower, "universe") && strings.Contains(lower, "=") {
			hasUniverse = true
			reasons = append(reasons, "universe directive")
		}
		if strings.HasPrefix(lower, "executable") && strings.Contains(lower, "=") {
			hasExecutable = true
			reasons = append(reasons, "executable directive")
		}
		if strings.HasPrefix(lower, "queue") {
			hasQueue = true
			reasons = append(reasons, "queue directive")
		}
		if strings.HasPrefix(lower, "output") && strings.Contains(lower, "=") {
			hasOutput = true
		}
		if strings.HasPrefix(lower, "error") && strings.Contains(lower, "=") {
			hasError = true
		}

		// Check for DAGMan-specific keywords
		if strings.HasPrefix(lower, "job ") {
			hasDAGManJob = true
			reasons = append(reasons, "DAGMan JOB directive")
		}
		if strings.HasPrefix(lower, "parent ") || strings.HasPrefix(lower, "child ") {
			hasDAGManDependency = true
			reasons = append(reasons, "DAGMan PARENT/CHILD directive")
		}
	}

	// Calculate confidence
	confidence := 0.0

	// DAGMan detection - high confidence
	if hasDAGManJob && !hasShebang {
		confidence = 0.9
		if hasDAGManDependency {
			confidence = 0.95
		}
		return "htcondor", confidence, reasons, nil
	}

	// Submit file detection
	if hasShebang {
		// Shell scripts with shebang are NOT HTCondor submit files
		return "htcondor", 0.0, []string{"has shebang, likely shell script"}, nil
	}

	// High confidence: all key indicators present
	if hasUniverse && hasExecutable && hasQueue {
		confidence = 0.85
		return "htcondor", confidence, reasons, nil
	}

	// Medium-high confidence: executable and queue without shebang
	if hasExecutable && hasQueue {
		confidence = 0.7
		return "htcondor", confidence, reasons, nil
	}

	// Medium confidence: universe or executable with output/error
	if hasUniverse && (hasOutput || hasError) {
		confidence = 0.6
		return "htcondor", confidence, reasons, nil
	}

	// Low confidence
	if hasQueue || hasExecutable {
		confidence = 0.4
		return "htcondor", confidence, reasons, nil
	}

	// Not recognized
	return "htcondor", 0.0, []string{"no HTCondor indicators found"}, nil
}

// IsDAGManFile checks if the content represents a DAGMan workflow file.
// DAGMan files contain JOB, PARENT, CHILD, SCRIPT, RETRY, VARS directives.
func IsDAGManFile(content string) bool {
	lines := strings.Split(content, "\n")
	dagKeywords := 0
	submitKeywords := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(strings.ToLower(line))

		// DAGMan-specific keywords
		if strings.HasPrefix(trimmed, "job ") ||
			strings.HasPrefix(trimmed, "parent ") ||
			strings.HasPrefix(trimmed, "child ") ||
			strings.HasPrefix(trimmed, "script ") ||
			strings.HasPrefix(trimmed, "retry ") ||
			strings.HasPrefix(trimmed, "vars ") ||
			strings.HasPrefix(trimmed, "abort-dag-on ") ||
			strings.HasPrefix(trimmed, "config ") ||
			strings.HasPrefix(trimmed, "dot ") ||
			strings.HasPrefix(trimmed, "priority ") {
			dagKeywords++
		}

		// Submit file keywords
		if strings.HasPrefix(trimmed, "executable ") ||
			strings.HasPrefix(trimmed, "universe ") ||
			strings.HasPrefix(trimmed, "queue") {
			submitKeywords++
		}
	}

	// If we have more DAGMan keywords than submit keywords, it's a DAG file
	return dagKeywords > 0 && dagKeywords > submitKeywords
}
