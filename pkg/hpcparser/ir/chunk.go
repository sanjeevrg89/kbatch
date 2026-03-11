package ir

// Chunk represents a single PBS heterogeneous resource chunk from a
// select= directive. PBS allows multiple chunks separated by "+" to
// request different resource configurations in a single job.
type Chunk struct {
	// Count is the number of this chunk type requested (the N in Nchunk).
	Count int `json:"count,omitempty" yaml:"count,omitempty"`

	// NCpus is the number of CPUs per chunk.
	NCpus int `json:"ncpus,omitempty" yaml:"ncpus,omitempty"`

	// Mem is the memory requirement as a string (e.g., "4gb", "2048mb").
	Mem string `json:"mem,omitempty" yaml:"mem,omitempty"`

	// NGpus is the number of GPUs per chunk.
	NGpus int `json:"ngpus,omitempty" yaml:"ngpus,omitempty"`

	// MpiProcs is the number of MPI processes per chunk.
	MpiProcs int `json:"mpiprocs,omitempty" yaml:"mpiprocs,omitempty"`

	// Custom holds additional resource key-value pairs not covered by
	// the named fields (e.g., "arch=linux", "interconnect=hdr").
	Custom map[string]string `json:"custom,omitempty" yaml:"custom,omitempty"`
}

// PlacementType represents a PBS placement arrangement directive.
type PlacementType string

const (
	// PlacementPack places all chunks on as few nodes as possible.
	PlacementPack PlacementType = "pack"

	// PlacementScatter places each chunk on a different node.
	PlacementScatter PlacementType = "scatter"

	// PlacementFree allows the scheduler to place chunks freely.
	PlacementFree PlacementType = "free"

	// PlacementExcl requests exclusive use of the allocated nodes.
	PlacementExcl PlacementType = "excl"
)

// Placement represents a parsed PBS -l place= directive, controlling how
// chunks are distributed across nodes.
type Placement struct {
	// Arrangement is the placement strategy (pack, scatter, free, excl).
	Arrangement PlacementType `json:"arrangement,omitempty" yaml:"arrangement,omitempty"`

	// Sharing controls whether resources are shared with other jobs
	// (e.g., "excl", "shared", "exclhost").
	Sharing string `json:"sharing,omitempty" yaml:"sharing,omitempty"`

	// GroupBy constrains chunk placement to nodes sharing a common resource
	// (e.g., "group=host", "group=switch").
	GroupBy string `json:"group_by,omitempty" yaml:"group_by,omitempty"`
}
