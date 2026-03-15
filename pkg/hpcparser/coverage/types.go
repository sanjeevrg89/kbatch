// Package coverage provides directive coverage reporting for HPC scheduler parsers.
//
// It defines the data structures for tracking which scheduler directives are
// supported, partially supported, ignored, or unsupported by each parser
// implementation, along with the mapping to JobSpec fields.
package coverage

// CoverageStatus indicates the level of support for a scheduler directive.
type CoverageStatus string

const (
	// StatusSupported indicates the directive is fully parsed and mapped.
	StatusSupported CoverageStatus = "supported"

	// StatusPartial indicates the directive is parsed but only some
	// options or values are handled.
	StatusPartial CoverageStatus = "partial"

	// StatusIgnored indicates the directive is recognized but intentionally
	// not mapped to any JobSpec field.
	StatusIgnored CoverageStatus = "ignored"

	// StatusUnsupported indicates the directive is not recognized or handled.
	StatusUnsupported CoverageStatus = "unsupported"
)

// DirectiveCoverage describes the coverage status of a single scheduler directive.
type DirectiveCoverage struct {
	// Directive is the canonical directive form (long form, e.g. "--nodes").
	Directive string `json:"directive"`

	// Aliases lists short forms or alternate spellings (e.g. ["-N"]).
	Aliases []string `json:"aliases,omitempty"`

	// Status indicates the level of support for this directive.
	Status CoverageStatus `json:"status"`

	// MapsTo is the JobSpec field path (e.g. "JobSpec.Resources.NodeCount").
	MapsTo string `json:"maps_to"`

	// Notes provides explanation for partial/ignored/unsupported status.
	Notes string `json:"notes,omitempty"`

	// Tested indicates whether test coverage exists for this directive.
	// Populated by the test scanner.
	Tested bool `json:"tested,omitempty"`
}
