// Package api provides type definitions for the API server
package api

import (
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	grpc_health_v1 "github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/proto/grpc_health_v1"
)

// Metrics holds metrics for the server
type Metrics struct {
	mu         sync.RWMutex
	apiCalls   map[string]int64
	queueDepth map[string]int
}

// NewMetrics creates a new metrics instance
func NewMetrics() *Metrics {
	return &Metrics{
		apiCalls:   make(map[string]int64),
		queueDepth: make(map[string]int),
	}
}

// RecordAPICall records an API call
func (m *Metrics) RecordAPICall(method string, duration time.Duration, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.apiCalls[method]++
}

// GetQueueDepth returns the current queue depth for a method
func (m *Metrics) GetQueueDepth(method string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.queueDepth[method]
}

// IncrementQueueDepth increments the queue depth for a method
func (m *Metrics) IncrementQueueDepth(method string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queueDepth[method]++
}

// DecrementQueueDepth decrements the queue depth for a method
func (m *Metrics) DecrementQueueDepth(method string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queueDepth[method]--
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
type ClusterService struct {
	ClusterWatcher interface{}
}

// NewClusterService creates a new cluster service
func NewClusterService(clusterWatcher interface{}) *ClusterService {
	return &ClusterService{
		ClusterWatcher: clusterWatcher,
	}
}

// AdmissionService handles admission operations
type AdmissionService struct {
	AdmissionController interface{}
	PolicyEngine        interface{}
}

// NewAdmissionService creates a new admission service
func NewAdmissionService(admissionController, policyEngine interface{}) *AdmissionService {
	return &AdmissionService{
		AdmissionController: admissionController,
		PolicyEngine:        policyEngine,
	}
}

// EventStreamer handles event streaming
type EventStreamer struct {
	EventBus interface{}
}

// NewEventStreamer creates a new event streamer
func NewEventStreamer(eventBus interface{}) *EventStreamer {
	return &EventStreamer{
		EventBus: eventBus,
	}
}

// Dependencies holds server dependencies
type Dependencies struct {
	StateStore           interface{}
	AdmissionController  interface{}
	EventBus             interface{}
	ClusterWatcher       interface{}
	PolicyEngine         interface{}
}

// Register functions for gRPC services
func RegisterJobServiceServer(s *grpc.Server, svc *JobService) {
	// Stub implementation
}

func RegisterClusterServiceServer(s *grpc.Server, svc *ClusterService) {
	// Stub implementation
}

func RegisterAdmissionServiceServer(s *grpc.Server, svc *AdmissionService) {
	// Stub implementation
}

func RegisterHealthServer(s *grpc.Server, svc interface{}) {
	grpc_health_v1.RegisterHealthServer(s, svc.(grpc_health_v1.HealthServer))
}

// Helper function to create transport credentials
func NewInsecureCredentials() credentials.TransportCredentials {
	return credentials.NewTLS(nil)
}
