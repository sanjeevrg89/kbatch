// Package skypilot provides types and functions for converting HPC JobSpec
// resources to Sky Pilot equivalents and generating Sky Pilot YAML with
// provenance comments.
package skypilot

import "errors"

// Warning represents a non-fatal issue encountered during resource mapping.
// Unmappable HPC resources produce warnings rather than errors, allowing
// the conversion to proceed with partial results.
type Warning struct {
	// Field is the resource field that triggered the warning (e.g., "constraints")
	Field string

	// Message is a human-readable description of the issue
	Message string

	// Directive is the source raw directive text that produced this warning
	Directive string
}

// ErrSkyNotFound is returned when the sky CLI binary is not found on PATH.
var ErrSkyNotFound = errors.New("sky CLI not found: install SkyPilot with 'pip install skypilot'")
