package skypilot

import (
	"bytes"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Warning represents a non-fatal issue encountered during conversion.
// Warnings inform the user about HPC features that don't translate directly
// to SkyPilot but don't prevent the conversion from completing.
type Warning struct {
	// Field is the JobSpec field that generated the warning.
	Field string

	// Message describes the translation limitation or concern.
	Message string
}

// String returns a human-readable representation of the warning.
func (w Warning) String() string {
	return fmt.Sprintf("[%s] %s", w.Field, w.Message)
}

// BuildYAMLDocument serializes a SkyTask into a SkyPilot-compatible YAML string.
// The output includes comments explaining the mapping from HPC directives
// and any warnings about features that required translation.
//
// Returns the YAML string, any warnings generated during serialization,
// and an error if serialization fails.
func BuildYAMLDocument(task *SkyTask, warnings []Warning) (string, error) {
	if task == nil {
		return "", &ConversionError{
			Field:   "task",
			Message: "nil SkyTask",
		}
	}

	var buf bytes.Buffer

	// Add header comment
	buf.WriteString("# SkyPilot task generated from HPC job script\n")
	if task.Name != "" {
		buf.WriteString(fmt.Sprintf("# Original job: %s\n", task.Name))
	}

	// Add warnings as comments
	if len(warnings) > 0 {
		buf.WriteString("#\n# Warnings:\n")
		for _, w := range warnings {
			buf.WriteString(fmt.Sprintf("#   [%s] %s\n", w.Field, w.Message))
		}
	}
	buf.WriteString("\n")

	// Serialize task to YAML
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(task); err != nil {
		return "", &ConversionError{
			Field:   "yaml",
			Message: "failed to encode SkyTask to YAML",
			Err:     err,
		}
	}
	if err := encoder.Close(); err != nil {
		return "", &ConversionError{
			Field:   "yaml",
			Message: "failed to close YAML encoder",
			Err:     err,
		}
	}

	return buf.String(), nil
}

// FormatWarnings returns all warnings as a single human-readable string,
// with each warning on its own line prefixed with a bullet point.
func FormatWarnings(warnings []Warning) string {
	if len(warnings) == 0 {
		return ""
	}
	var lines []string
	for _, w := range warnings {
		lines = append(lines, fmt.Sprintf("  - %s", w.String()))
	}
	return strings.Join(lines, "\n")
}
