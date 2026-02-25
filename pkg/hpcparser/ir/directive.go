package ir

import "fmt"

// Directive tracks source provenance for a parsed job directive.
// This enables quality features like line numbers, field context,
// and explicit vs defaulted value tracking.
type Directive struct {
	// Line is the line number in the source file (QUAL-01)
	Line int `json:"line" yaml:"line"`

	// Key is the directive name (e.g., "nodes", "time", "mem")
	Key string `json:"key" yaml:"key"`

	// Value is the parsed value from the directive
	Value string `json:"value" yaml:"value"`

	// Raw is the original text from the source file
	Raw string `json:"raw" yaml:"raw"`

	// Explicit is true if the value was explicitly parsed from source,
	// false if it was set to a default value (QUAL-03)
	Explicit bool `json:"explicit" yaml:"explicit"`
}

// String returns a human-readable representation for debugging.
// Format: "Line N: Key=Value"
func (d Directive) String() string {
	return fmt.Sprintf("Line %d: %s=%s", d.Line, d.Key, d.Value)
}
