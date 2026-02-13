// Package grpc_health_v1 provides gRPC health checking protocol stubs
// This is a minimal stub for compilation
package grpc_health_v1

import (
	"context"

	"google.golang.org/grpc"
)

// HealthCheckRequest represents a health check request
type HealthCheckRequest struct {
	Service string
}

// HealthCheckResponse represents a health check response
type HealthCheckResponse struct {
	Status HealthCheckResponse_ServingStatus
}

// HealthCheckResponse_ServingStatus represents serving status
type HealthCheckResponse_ServingStatus int32

const (
	ServingStatusUnknown    HealthCheckResponse_ServingStatus = 0
	ServingStatusServing    HealthCheckResponse_ServingStatus = 1
	ServingStatusNotServing HealthCheckResponse_ServingStatus = 2
)

// HealthServer is the health check service interface
type HealthServer interface {
	Check(context.Context, *HealthCheckRequest) (*HealthCheckResponse, error)
	Watch(*HealthCheckRequest, Health_WatchServer) error
}

// Health_WatchServer is the watch server stream
type Health_WatchServer interface {
	Send(*HealthCheckResponse) error
	Context() context.Context
}

// UnimplementedHealthServer is the unimplemented health server
type UnimplementedHealthServer struct{}

func (UnimplementedHealthServer) Check(context.Context, *HealthCheckRequest) (*HealthCheckResponse, error) {
	return &HealthCheckResponse{Status: ServingStatusServing}, nil
}

func (UnimplementedHealthServer) Watch(*HealthCheckRequest, Health_WatchServer) error {
	return nil
}

// RegisterHealthServer registers the health server
func RegisterHealthServer(s *grpc.Server, srv HealthServer) {
	// Stub implementation - normally would register the service
}
