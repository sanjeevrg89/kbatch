// Package v1 provides proto types for QuantumLink
// This is a minimal stub for compilation
package v1

// SchedulerRequest represents a scheduler request
type SchedulerRequest struct {
	JobID     string
	Priority  int32
	Namespace string
}

// SchedulerResponse represents a scheduler response
type SchedulerResponse struct {
	JobID       string
	ScheduledAt int64
}

// TopologyInfo represents topology information
type TopologyInfo struct {
	NodeID      string
	NUMADomain  string
	RDMADomain  string
	NVLink      bool
	NVSwitch    bool
}

// NodeTopology represents node topology
type NodeTopology struct {
	Nodes []TopologyInfo
}
