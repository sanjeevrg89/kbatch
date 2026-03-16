package ir

import (
	"fmt"
	"strings"
)

// maxExpandSize is the hard safety limit for Expand(). Array specs with more
// indices than this cannot be expanded to prevent unbounded memory allocation.
const maxExpandSize = 100_000

// ArrayRange represents a single contiguous range within an array job
// specification. Start and End are always serialized; Step is omitted when zero
// (meaning default step of 1).
type ArrayRange struct {
	// Start is the first index in the range (inclusive).
	Start int `json:"start" yaml:"start"`

	// End is the last index in the range (inclusive).
	End int `json:"end" yaml:"end"`

	// Step is the stride between indices. Zero or omitted means step of 1.
	Step int `json:"step,omitempty" yaml:"step,omitempty"`
}

// ArraySpec is the parsed representation of an array job specification.
// It captures multi-range definitions, throttle limits, and the original
// string for round-trip fidelity.
type ArraySpec struct {
	// Ranges is the list of index ranges that make up the array.
	Ranges []ArrayRange `json:"ranges,omitempty" yaml:"ranges,omitempty"`

	// Throttle is the maximum number of concurrently running array tasks.
	// Zero means unlimited.
	Throttle int `json:"throttle,omitempty" yaml:"throttle,omitempty"`

	// Name is the job name extracted from LSF-style "-J name[1-100]%10" syntax.
	Name string `json:"name,omitempty" yaml:"name,omitempty"`

	// Raw is the original array spec string for round-trip preservation.
	Raw string `json:"raw,omitempty" yaml:"raw,omitempty"`
}

// Expand returns all valid indices defined by the array spec. It returns an
// error if the total count exceeds maxExpandSize to prevent unbounded memory
// allocation. A nil receiver returns (nil, nil).
func (a *ArraySpec) Expand() ([]int, error) {
	if a == nil {
		return nil, nil
	}
	count := a.Count()
	if count > maxExpandSize {
		return nil, fmt.Errorf("array expansion too large: %d indices exceeds safety limit of %d", count, maxExpandSize)
	}
	if count == 0 {
		return nil, nil
	}
	indices := make([]int, 0, count)
	for _, r := range a.Ranges {
		step := r.Step
		if step <= 0 {
			step = 1
		}
		for i := r.Start; i <= r.End; i += step {
			indices = append(indices, i)
		}
	}
	return indices, nil
}

// Count returns the total number of indices without expanding them. It uses
// arithmetic only and never allocates. A nil receiver returns 0.
func (a *ArraySpec) Count() int {
	if a == nil {
		return 0
	}
	total := 0
	for _, r := range a.Ranges {
		step := r.Step
		if step <= 0 {
			step = 1
		}
		if r.End >= r.Start {
			total += (r.End-r.Start)/step + 1
		}
	}
	return total
}

// Validate returns a slice of human-readable warning strings for potential
// issues with the array specification. A nil receiver returns nil.
func (a *ArraySpec) Validate() []string {
	if a == nil {
		return nil
	}
	var warnings []string
	count := a.Count()

	if count > 10000 {
		warnings = append(warnings, fmt.Sprintf("array has %d indices; consider reducing for faster scheduling", count))
	}

	for _, r := range a.Ranges {
		if r.Start > r.End {
			warnings = append(warnings, fmt.Sprintf("range start %d > end %d produces no indices", r.Start, r.End))
		}
		if r.Step > 0 && r.Start+r.Step > r.End && r.Start <= r.End {
			warnings = append(warnings, fmt.Sprintf("range %d-%d with step %d produces only one index", r.Start, r.End, r.Step))
		}
	}

	if a.Throttle < 0 {
		warnings = append(warnings, fmt.Sprintf("negative throttle %d", a.Throttle))
	}
	if a.Throttle > 0 && a.Throttle > count {
		warnings = append(warnings, fmt.Sprintf("throttle %d exceeds array size %d", a.Throttle, count))
	}

	return warnings
}

// String re-serializes the array spec to a human-readable string. Single-index
// ranges (Start == End) serialize as just the index. Ranges with step > 1 use
// "start-end:step" notation. If Throttle > 0, "%throttle" is appended. A nil
// receiver returns "".
func (a *ArraySpec) String() string {
	if a == nil {
		return ""
	}
	parts := make([]string, 0, len(a.Ranges))
	for _, r := range a.Ranges {
		if r.Start == r.End {
			parts = append(parts, itoa(r.Start))
		} else if r.Step > 1 {
			parts = append(parts, itoa(r.Start)+"-"+itoa(r.End)+":"+itoa(r.Step))
		} else {
			parts = append(parts, itoa(r.Start)+"-"+itoa(r.End))
		}
	}
	s := strings.Join(parts, ",")
	if a.Throttle > 0 {
		s += "%" + itoa(a.Throttle)
	}
	return s
}
