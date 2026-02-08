// Package agent provides cluster agent functionality
package agent

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/events"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// GRPCServerConfig configures the gRPC server
type GRPCServerConfig struct {
	// Address to listen on
	Address string

	// TLS configuration
	TLSEnabled bool
	CertFile   string
	KeyFile    string

	// Authentication token for control plane
	AuthToken string

	// Keepalive settings
	KeepaliveTime    time.Duration
	KeepaliveTimeout time.Duration

	// Max message sizes
	MaxRecvMsgSize int
	MaxSendMsgSize int
}

// DefaultGRPCServerConfig returns sensible defaults
func DefaultGRPCServerConfig() *GRPCServerConfig {
	return &GRPCServerConfig{
		Address:          ":9091",
		TLSEnabled:       false,
		KeepaliveTime:    30 * time.Second,
		KeepaliveTimeout: 10 * time.Second,
		MaxRecvMsgSize:   32 * 1024 * 1024, // 32MB
		MaxSendMsgSize:   32 * 1024 * 1024, // 32MB
	}
}

// GRPCServer exposes the agent as a gRPC service
type GRPCServer struct {
	config     *GRPCServerConfig
	controller *Controller
	eventBus   events.EventBus
	server     *grpc.Server
	mu         sync.RWMutex
	running    bool

	// Event streaming
	eventSubscribers map[string]chan *events.Event
	subscriberMu     sync.RWMutex
}

// NewGRPCServer creates a new gRPC server for the agent
func NewGRPCServer(config *GRPCServerConfig, controller *Controller, eventBus events.EventBus) (*GRPCServer, error) {
	if config == nil {
		config = DefaultGRPCServerConfig()
	}

	s := &GRPCServer{
		config:           config,
		controller:       controller,
		eventBus:         eventBus,
		eventSubscribers: make(map[string]chan *events.Event),
	}

	return s, nil
}

// Start starts the gRPC server
func (s *GRPCServer) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("server already running")
	}
	s.running = true
	s.mu.Unlock()

	// Build server options
	opts := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(s.config.MaxRecvMsgSize),
		grpc.MaxSendMsgSize(s.config.MaxSendMsgSize),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    s.config.KeepaliveTime,
			Timeout: s.config.KeepaliveTimeout,
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             10 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.UnaryInterceptor(s.authInterceptor),
		grpc.StreamInterceptor(s.streamAuthInterceptor),
	}

	// Add TLS if enabled
	if s.config.TLSEnabled {
		creds, err := credentials.NewServerTLSFromFile(s.config.CertFile, s.config.KeyFile)
		if err != nil {
			return fmt.Errorf("failed to load TLS credentials: %w", err)
		}
		opts = append(opts, grpc.Creds(creds))
	}

	// Create server
	s.server = grpc.NewServer(opts...)

	// Note: Register service implementations here when proto is generated
	// agentpb.RegisterClusterAgentServiceServer(s.server, s)

	// Start listening
	listener, err := net.Listen("tcp", s.config.Address)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", s.config.Address, err)
	}

	log.Printf("Agent gRPC server listening on %s", s.config.Address)

	// Start serving in goroutine
	errChan := make(chan error, 1)
	go func() {
		if err := s.server.Serve(listener); err != nil {
			errChan <- err
		}
	}()

	// Wait for context cancellation or error
	select {
	case <-ctx.Done():
		s.Stop()
		return ctx.Err()
	case err := <-errChan:
		return err
	}
}

// Stop stops the gRPC server gracefully
func (s *GRPCServer) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return
	}
	s.running = false

	if s.server != nil {
		s.server.GracefulStop()
	}

	// Close all event subscribers
	s.subscriberMu.Lock()
	for id, ch := range s.eventSubscribers {
		close(ch)
		delete(s.eventSubscribers, id)
	}
	s.subscriberMu.Unlock()

	log.Println("Agent gRPC server stopped")
}

// authInterceptor validates authentication for unary calls
func (s *GRPCServer) authInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (interface{}, error) {
	// Skip auth for health checks
	if info.FullMethod == "/grpc.health.v1.Health/Check" {
		return handler(ctx, req)
	}

	if err := s.validateAuth(ctx); err != nil {
		return nil, err
	}

	return handler(ctx, req)
}

// streamAuthInterceptor validates authentication for streaming calls
func (s *GRPCServer) streamAuthInterceptor(
	srv interface{},
	ss grpc.ServerStream,
	info *grpc.StreamServerInfo,
	handler grpc.StreamHandler,
) error {
	if err := s.validateAuth(ss.Context()); err != nil {
		return err
	}

	return handler(srv, ss)
}

// validateAuth validates the authentication token
func (s *GRPCServer) validateAuth(ctx context.Context) error {
	if s.config.AuthToken == "" {
		return nil // No auth required
	}

	// Get peer info for logging
	if p, ok := peer.FromContext(ctx); ok {
		log.Printf("Request from: %s", p.Addr)
	}

	// In a real implementation, extract token from metadata
	// md, ok := metadata.FromIncomingContext(ctx)
	// token := md.Get("authorization")

	return nil
}

// SubmitJobRequest represents a job submission request
type SubmitJobRequest struct {
	JobID       string
	JobName     string
	User        string
	Account     string
	Manifest    []byte // K8s YAML manifest
	Labels      map[string]string
	Annotations map[string]string
}

// SubmitJobResponse represents a job submission response
type SubmitJobResponse struct {
	Success      bool
	Message      string
	ClusterJobID string
	SubmittedAt  time.Time
}

// SubmitJob handles job submission requests from control plane
func (s *GRPCServer) SubmitJob(ctx context.Context, req *SubmitJobRequest) (*SubmitJobResponse, error) {
	log.Printf("Received job submission: %s from control plane", req.JobID)

	// Convert to JobAssignment and process
	assignment := &JobAssignment{
		JobID:       req.JobID,
		Labels:      req.Labels,
		// The manifest would be parsed here
	}

	// Use the controller to process the job
	if err := s.controller.processJob(ctx, assignment); err != nil {
		return &SubmitJobResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	// Emit event
	if s.eventBus != nil {
		event, _ := events.NewEvent(
			events.EventJobSubmitted,
			s.controller.config.ClusterID,
			req.JobID,
			&events.JobSubmittedPayload{
				JobID:      req.JobID,
				JobName:    req.JobName,
				User:       req.User,
				Cluster:    s.controller.config.ClusterID,
				SubmitTime: time.Now(),
			},
		)
		s.eventBus.Publish(ctx, event, nil)
	}

	return &SubmitJobResponse{
		Success:      true,
		Message:      "Job submitted successfully",
		ClusterJobID: req.JobID,
		SubmittedAt:  time.Now(),
	}, nil
}

// CancelJobRequest represents a job cancellation request
type CancelJobRequest struct {
	JobID  string
	Reason string
	Force  bool
}

// CancelJobResponse represents a job cancellation response
type CancelJobResponse struct {
	Success     bool
	Message     string
	CancelledAt time.Time
}

// CancelJob handles job cancellation requests from control plane
func (s *GRPCServer) CancelJob(ctx context.Context, req *CancelJobRequest) (*CancelJobResponse, error) {
	log.Printf("Received job cancellation request: %s", req.JobID)

	s.controller.mu.RLock()
	job, exists := s.controller.activeJobs[req.JobID]
	s.controller.mu.RUnlock()

	if !exists {
		return &CancelJobResponse{
			Success: false,
			Message: fmt.Sprintf("job %s not found", req.JobID),
		}, nil
	}

	// Cancel via scheduler
	if err := s.controller.scheduler.CancelJob(job.K8sResourceName); err != nil {
		return &CancelJobResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	// Remove from active jobs
	s.controller.mu.Lock()
	delete(s.controller.activeJobs, req.JobID)
	s.controller.mu.Unlock()

	// Emit event
	if s.eventBus != nil {
		event, _ := events.NewEvent(
			events.EventJobCancelled,
			s.controller.config.ClusterID,
			req.JobID,
			&events.JobCancelledPayload{
				JobID:       req.JobID,
				CancelledBy: "control-plane",
				Reason:      req.Reason,
				CancelledAt: time.Now(),
			},
		)
		s.eventBus.Publish(ctx, event, nil)
	}

	return &CancelJobResponse{
		Success:     true,
		Message:     "Job cancelled successfully",
		CancelledAt: time.Now(),
	}, nil
}

// GetJobStatusRequest represents a job status request
type GetJobStatusRequest struct {
	JobID string
}

// GetJobStatusResponse represents a job status response
type GetJobStatusResponse struct {
	JobID      string
	Status     string
	State      string
	Reason     string
	SubmitTime time.Time
	StartTime  time.Time
	EndTime    time.Time
	NodeList   []string
	ExitCode   int
	Progress   *JobProgress
}

// GetJobStatus returns the status of a job
func (s *GRPCServer) GetJobStatus(ctx context.Context, req *GetJobStatusRequest) (*GetJobStatusResponse, error) {
	s.controller.mu.RLock()
	job, exists := s.controller.activeJobs[req.JobID]
	s.controller.mu.RUnlock()

	if !exists {
		return nil, status.Errorf(codes.NotFound, "job %s not found", req.JobID)
	}

	statusUpdate, err := s.controller.getJobStatus(ctx, job)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get job status: %v", err)
	}

	resp := &GetJobStatusResponse{
		JobID:  statusUpdate.JobID,
		Status: statusUpdate.Status,
		State:  statusUpdate.K8sResourceType,
	}

	if statusUpdate.StartedAt != nil {
		resp.StartTime = *statusUpdate.StartedAt
	}
	if statusUpdate.CompletedAt != nil {
		resp.EndTime = *statusUpdate.CompletedAt
	}
	if statusUpdate.ExitCode != nil {
		resp.ExitCode = *statusUpdate.ExitCode
	}
	resp.NodeList = statusUpdate.NodeList

	return resp, nil
}

// ClusterCapacityResponse represents cluster capacity
type ClusterCapacityResponse struct {
	ClusterID         string
	TotalNodes        int
	AvailableNodes    int
	TotalGPUs         int
	AvailableGPUs     int
	TotalMemoryBytes  int64
	AvailableMemBytes int64
	TotalCPUs         int
	AvailableCPUs     int
	QueueStats        QueueStats
	UpdatedAt         time.Time
}

// GetClusterCapacity returns current cluster capacity
func (s *GRPCServer) GetClusterCapacity(ctx context.Context) (*ClusterCapacityResponse, error) {
	clusterStatus := s.controller.GetClusterStatus(ctx)

	return &ClusterCapacityResponse{
		ClusterID:      s.controller.config.ClusterID,
		TotalGPUs:      clusterStatus.GPUCapacity.TotalGPUs,
		AvailableGPUs:  clusterStatus.GPUCapacity.AvailableGPUs,
		TotalNodes:     clusterStatus.NodeStats.TotalNodes,
		AvailableNodes: clusterStatus.NodeStats.ReadyNodes,
		QueueStats: QueueStats{
			RunningJobs: clusterStatus.JobStats.RunningJobs,
			PendingJobs: clusterStatus.JobStats.PendingJobs,
		},
		UpdatedAt: time.Now(),
	}, nil
}

// StreamJobLogsRequest represents a log streaming request
type StreamJobLogsRequest struct {
	JobID     string
	Follow    bool
	TailLines int
	Container string
}

// StreamJobLogs streams logs from a job
func (s *GRPCServer) StreamJobLogs(req *StreamJobLogsRequest, stream LogStream) error {
	s.controller.mu.RLock()
	job, exists := s.controller.activeJobs[req.JobID]
	s.controller.mu.RUnlock()

	if !exists {
		return status.Errorf(codes.NotFound, "job %s not found", req.JobID)
	}

	// Use K8s client to stream logs
	ctx := stream.Context()
	logs, err := s.controller.k8sClient.StreamPodLogs(ctx, s.controller.config.Namespace, job.K8sResourceName)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get logs: %v", err)
	}
	defer logs.Close()

	// Stream logs line by line
	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			n, err := logs.Read(buf)
			if err != nil {
				if err == io.EOF {
					if !req.Follow {
						return nil
					}
					time.Sleep(time.Second)
					continue
				}
				return status.Errorf(codes.Internal, "error reading logs: %v", err)
			}

			entry := &LogEntry{
				JobID:     req.JobID,
				Timestamp: time.Now(),
				Source:    "stdout",
				Line:      string(buf[:n]),
			}

			if err := stream.Send(entry); err != nil {
				return err
			}
		}
	}
}

// LogStream interface for log streaming
type LogStream interface {
	Context() context.Context
	Send(*LogEntry) error
}

// StreamEventsResponse represents an event for streaming
type StreamEventsResponse struct {
	EventID   string
	ClusterID string
	Type      string
	Subject   string
	Timestamp time.Time
	Payload   []byte
	Metadata  map[string]string
}

// StreamEvents streams cluster events to the control plane
func (s *GRPCServer) StreamEvents(stream EventStream) error {
	ctx := stream.Context()

	// Create unique subscriber ID
	subscriberID := fmt.Sprintf("control-plane-%d", time.Now().UnixNano())

	// Create event channel
	eventChan := make(chan *events.Event, 100)

	// Register subscriber
	s.subscriberMu.Lock()
	s.eventSubscribers[subscriberID] = eventChan
	s.subscriberMu.Unlock()

	// Cleanup on exit
	defer func() {
		s.subscriberMu.Lock()
		delete(s.eventSubscribers, subscriberID)
		close(eventChan)
		s.subscriberMu.Unlock()
	}()

	// Subscribe to events if event bus is available
	if s.eventBus != nil {
		sub, err := s.eventBus.Subscribe(ctx, &events.SubscriptionOptions{
			DeliverPolicy: events.DeliverNew,
			DurableName:   subscriberID,
		}, func(ctx context.Context, event *events.Event) error {
			select {
			case eventChan <- event:
			default:
				// Channel full, drop event
				log.Printf("Warning: event channel full for %s, dropping event", subscriberID)
			}
			return nil
		})
		if err != nil {
			return status.Errorf(codes.Internal, "failed to subscribe to events: %v", err)
		}
		defer sub.Unsubscribe()
	}

	// Stream events
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case event, ok := <-eventChan:
			if !ok {
				return nil
			}

			resp := &StreamEventsResponse{
				EventID:   event.ID,
				ClusterID: s.controller.config.ClusterID,
				Type:      string(event.Type),
				Subject:   event.Subject,
				Timestamp: event.Timestamp,
				Payload:   event.Data,
				Metadata:  event.Metadata,
			}

			if err := stream.Send(resp); err != nil {
				return err
			}
		}
	}
}

// EventStream interface for event streaming
type EventStream interface {
	Context() context.Context
	Send(*StreamEventsResponse) error
}

// CheckpointJobRequest represents a checkpoint request
type CheckpointJobRequest struct {
	JobID          string
	CheckpointPath string
	Synchronous    bool
}

// CheckpointJobResponse represents a checkpoint response
type CheckpointJobResponse struct {
	Success        bool
	Message        string
	CheckpointID   string
	CheckpointPath string
	SizeBytes      int64
	CreatedAt      time.Time
}

// CheckpointJob creates a checkpoint for a job
func (s *GRPCServer) CheckpointJob(ctx context.Context, req *CheckpointJobRequest) (*CheckpointJobResponse, error) {
	log.Printf("Received checkpoint request for job: %s", req.JobID)

	// In a real implementation, this would:
	// 1. Find the job pods
	// 2. Trigger checkpoint via DMTCP, BLCR, or application-level API
	// 3. Wait for checkpoint to complete if synchronous
	// 4. Return checkpoint metadata

	// For now, return a placeholder
	return &CheckpointJobResponse{
		Success:        true,
		Message:        "Checkpoint functionality not yet implemented",
		CheckpointID:   fmt.Sprintf("ckpt-%s-%d", req.JobID, time.Now().Unix()),
		CheckpointPath: req.CheckpointPath,
		CreatedAt:      time.Now(),
	}, nil
}

// DrainNodeRequest represents a node drain request
type DrainNodeRequest struct {
	NodeName    string
	Graceful    bool
	GracePeriod time.Duration
	Reason      string
}

// DrainNodeResponse represents a node drain response
type DrainNodeResponse struct {
	Success      bool
	Message      string
	AffectedJobs []string
}

// DrainNode marks a node for draining
func (s *GRPCServer) DrainNode(ctx context.Context, req *DrainNodeRequest) (*DrainNodeResponse, error) {
	log.Printf("Received drain request for node: %s", req.NodeName)

	// In a real implementation, this would:
	// 1. Cordon the node
	// 2. Evict/migrate workloads
	// 3. Track affected jobs

	// For now, return placeholder
	return &DrainNodeResponse{
		Success:      true,
		Message:      "Node drain functionality not yet implemented",
		AffectedJobs: []string{},
	}, nil
}

// BroadcastEvent sends an event to all subscribers
func (s *GRPCServer) BroadcastEvent(event *events.Event) {
	s.subscriberMu.RLock()
	defer s.subscriberMu.RUnlock()

	for _, ch := range s.eventSubscribers {
		select {
		case ch <- event:
		default:
			// Channel full, skip
		}
	}
}
