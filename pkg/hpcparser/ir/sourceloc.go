package ir

import "fmt"

// SourceLoc represents a precise source location within an HPC job script.
// It captures both line/column positions and byte offset for flexible use
// by editors, CLI tools, and diagnostic formatters.
type SourceLoc struct {
	// Line is the 1-based line number in the source script.
	Line int `json:"line,omitempty"`

	// Column is the 1-based column number where the token starts.
	Column int `json:"column,omitempty"`

	// EndLine is the 1-based line number where the token ends.
	EndLine int `json:"end_line,omitempty"`

	// EndColumn is the 1-based column number where the token ends.
	EndColumn int `json:"end_column,omitempty"`

	// ByteOffset is the 0-based byte offset from the start of the input.
	ByteOffset int `json:"byte_offset,omitempty"`
}

// String returns the source location in "line:col" format for embedding in messages.
func (s SourceLoc) String() string {
	return fmt.Sprintf("%d:%d", s.Line, s.Column)
}

// IsZero returns true when the location is not populated (Line==0).
func (s SourceLoc) IsZero() bool {
	return s.Line == 0
}

// FieldOrigin maps JobSpec field paths (e.g., "JobName", "Resources.NodeCount")
// to their source locations in the original script. This enables precise
// "where did this value come from?" queries for IDE integration and debugging.
//
// When serialized to JSON, use json:"field_origin,omitempty" on the containing struct.
type FieldOrigin map[string]SourceLoc
