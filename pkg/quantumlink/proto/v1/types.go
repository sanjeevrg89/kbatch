// Package v1 provides proto types for QuantumLink
// This is a minimal stub for compilation
package v1

import "context"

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

// Metrics holds metrics for the server
type Metrics struct{}

// NewMetrics creates a new metrics instance
func NewMetrics() *Metrics {
	return &Metrics{}
}

// JobService handles job-related operations
type JobService struct {
	StateStore           interface{}
	AdmissionController  interface{}
	EventBus             interface{}
}

// NewJobService creates a new job service
func NewJobService(stateStore, admissionController, eventBus interface{}) *JobService {
	return &JobService{
		StateStore:          stateStore,
		AdmissionController: admissionController,
		EventBus:            eventBus,
	}
}

// ClusterService handles cluster-related operations
type ClusterService struct{}

// AdmissionService handles admission operations
type AdmissionService struct{}

// EventStreamer handles event streaming
type EventStreamer struct{}

// Dependencies holds server dependencies
type Dependencies struct {
	StateStore          interface{}
	AdmissionController interface{}
	EventBus            interface{}
	JobService          *JobService
	ClusterService      *ClusterService
	AdmissionService    *AdmissionService
	EventStreamer       *EventStreamer
}

// SubmitJob submits a job (stub)
func (s *JobService) SubmitJob(ctx context.Context, req *SchedulerRequest) (*SchedulerResponse, error) {
	return &SchedulerResponse{
		JobID:       req.JobID,
		ScheduledAt: 0,
	}, nil
}

// Register functions for gRPC services (stubs)
func RegisterJobServiceServer(s interface{}, svc interface{}) {
	// Stub implementation
}

func RegisterClusterServiceServer(s interface{}, svc interface{}) {
	// Stub implementation
}

func RegisterAdmissionServiceServer(s interface{}, svc interface{}) {
	// Stub implementation
}
