// Package ir defines the intermediate representation for parsed HPC job scripts.
// The IR provides a scheduler-agnostic format that all parsers produce and all
// converters consume, enabling translation between any pair of HPC schedulers.
package ir

// Directive represents a single parsed directive from a job script.
// It preserves the original source information for provenance tracking
// and round-trip fidelity.
type Directive struct {
	// Line is the 1-based line number in the original script.
	// Zero indicates a default value not from the original script.
	Line int

	// Column is the 1-based column number where the directive starts.
	// Zero indicates column information is not available (backward compatible).
	Column int `json:"column,omitempty"`

	// EndColumn is the 1-based column number where the directive ends.
	// Zero indicates column information is not available (backward compatible).
	EndColumn int `json:"end_column,omitempty"`

	// Key is the normalized directive key (e.g., "--nodes", "-N", "request_cpus").
	Key string

	// Value is the parsed directive value as a string.
	Value string

	// Raw is the original line text before parsing.
	Raw string

	// Explicit indicates whether this directive was explicitly set in the script.
	// False means it was inferred as a permissive default.
	Explicit bool
}
