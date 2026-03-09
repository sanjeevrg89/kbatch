package htcondor

import (
	"io"
	"strings"

	hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
)

// htcondorKeyIndicators are key=value keys that strongly indicate an HTCondor submit file.
var htcondorKeyIndicators = []string{
	"executable", "universe", "queue", "request_cpus", "request_memory",
	"request_gpus", "request_disk", "should_transfer_files",
	"when_to_transfer_output", "transfer_input_files",
}

// Detect analyzes the input to determine if this parser can handle it.
// Returns the scheduler name, confidence score (0.0-1.0), reasons, and error.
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

	// Check for DAGMan format first
	if IsDAGManFile(text) {
		return "htcondor", 0.90, []string{"DAGMan workflow file"}, nil
	}

	lines := strings.Split(text, "\n")
	totalLines := len(lines)

	condorCount := 0
	reasons := []string{}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		lower := strings.ToLower(trimmed)

		// Check for HTCondor-specific keys
		for _, indicator := range htcondorKeyIndicators {
			if strings.HasPrefix(lower, indicator) && strings.Contains(lower, "=") {
				condorCount++
				reasons = append(reasons, indicator)
				break
			}
		}

		// Check for queue command
		if strings.HasPrefix(lower, "queue") {
			condorCount++
			reasons = append(reasons, "queue")
		}
	}

	if condorCount == 0 {
		return "htcondor", 0.0, []string{"no HTCondor directives found"}, nil
	}

	// Confidence formula
	confidence := float64(condorCount) / float64(totalLines)
	if confidence > 0.95 {
		confidence = 0.95
	}
	if confidence < 0.5 && condorCount > 0 {
		confidence = 0.5
	}

	return "htcondor", confidence, reasons, nil
}
