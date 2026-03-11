package ir

// ResourceRequirement represents a parsed LSF -R resource requirement string.
// LSF resource requirements are complex expressions with multiple sections:
// select[], order[], rusage[], span[], and same[].
type ResourceRequirement struct {
	// Select is the boolean expression for host selection
	// (e.g., "type==Linux && mem>4000").
	Select string `json:"select,omitempty" yaml:"select,omitempty"`

	// Order specifies how matching hosts are sorted for allocation
	// (e.g., "r15s:pg" for load and paging).
	Order string `json:"order,omitempty" yaml:"order,omitempty"`

	// Rusage lists resource usage reservations with optional duration and decay.
	Rusage []RusageEntry `json:"rusage,omitempty" yaml:"rusage,omitempty"`

	// Span controls how tasks are distributed across hosts
	// (e.g., "span[hosts=1]" for all on one host).
	Span string `json:"span,omitempty" yaml:"span,omitempty"`

	// Same constrains allocation to hosts sharing the same resource value
	// (e.g., "same[model]" for homogeneous GPU types).
	Same string `json:"same,omitempty" yaml:"same,omitempty"`

	// Raw is the original -R string for round-trip preservation.
	Raw string `json:"raw,omitempty" yaml:"raw,omitempty"`
}

// RusageEntry represents a single resource usage reservation within an
// LSF -R rusage[] section. Each entry reserves a named resource with an
// amount, and optionally a duration and decay rate.
type RusageEntry struct {
	// Resource is the name of the reserved resource (e.g., "mem", "tmp", "ngpus").
	Resource string `json:"resource,omitempty" yaml:"resource,omitempty"`

	// Value is the amount of the resource to reserve (e.g., "4096", "2").
	Value string `json:"value,omitempty" yaml:"value,omitempty"`

	// Duration is the reservation duration in minutes. Zero means unlimited.
	Duration int `json:"duration,omitempty" yaml:"duration,omitempty"`

	// Decay controls whether the reservation decreases over time.
	// Zero means no decay.
	Decay int `json:"decay,omitempty" yaml:"decay,omitempty"`
}
