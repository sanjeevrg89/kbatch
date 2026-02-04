# QuantumLink: Slurm-Kubernetes Admission Controller

**World-Class Distributed System Design**

**Author:** Distinguished/Staff Engineer
**Status:** Design Document v1.0
**Last Updated:** 2025-02-04

---

## Table of Contents

1. [Executive Summary](#executive-summary)
2. [System Requirements](#system-requirements)
3. [Architecture Overview](#architecture-overview)
4. [Component Design](#component-design)
5. [Data Model](#data-model)
6. [API Design](#api-design)
7. [Reliability & Availability](#reliability--availability)
8. [Observability](#observability)
9. [Security](#security)
10. [Performance](#performance)
11. [Operational Excellence](#operational-excellence)
12. [Implementation Roadmap](#implementation-roadmap)

---

## Executive Summary

### Problem Statement

Running Slurm on Kubernetes requires translating Slurm job specifications into Kubernetes resources while maintaining Slurm's scheduling semantics. Existing solutions (Slinky) are either proprietary or lack the scalability and reliability required for enterprise deployments.

### Solution: QuantumLink

**QuantumLink** is a production-grade admission controller that bridges Slurm and Kubernetes with the following characteristics:

- **Scalable:** Designed for 100,000+ nodes, 1M+ concurrent jobs
- **Reliable:** 99.99%+ availability with graceful degradation
- **Observable:** Complete request tracing, debugging visibility
- **Performant:** Sub-100ms admission decisions, 10K+ jobs/sec throughput
- **Extensible:** Plugin architecture for custom policies

### Key Differentiators vs Slinky

| Feature | Slinky | QuantumLink |
|---------|--------|-------------|
| **Scale** | ~1,000 nodes | 100,000+ nodes |
| **Throughput** | ~100 jobs/sec | 10,000+ jobs/sec |
| **Topology awareness** | Basic | Advanced (NVLink, NUMA, network) |
| **Multi-cluster** | No | Yes (federation) |
| **Observability** | Limited | Full tracing, metrics |
| **Extensibility** | Closed | Plugin architecture |
| **License** | Proprietary | Apache 2.0 |
| **Backpressure** | No | Yes (admission throttling) |

---

## System Requirements

### Functional Requirements

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-001 | Translate Slurm jobs to K8s Pods | P0 |
| FR-002 | Support job arrays (10K+ jobs) | P0 |
| FR-003 | Gang scheduling (all-or-nothing) | P0 |
| FR-004 | Topology-aware placement | P0 |
| FR-005 | Preemption support | P1 |
| FR-006 | Checkpoint/restart | P1 |
| FR-007 | Multi-cluster federation | P1 |
| FR-008 | Fair-share scheduling | P2 |
| FR-009 | Job priority inheritance | P2 |
| FR-010 | Resource reservation | P2 |

### Non-Functional Requirements

| ID | Requirement | Target | Measurement |
|----|-------------|--------|-------------|
| NFR-001 | Availability | 99.99% | Uptime monitoring |
| NFR-002 | Latency (p99) | <100ms | Admission decision time |
| NFR-003 | Throughput | 10K jobs/sec | Sustained load |
| NFR-004 | Scale | 100K nodes | Cluster size |
| NFR-005 | Concurrency | 1M jobs | Active jobs |
| NFR-006 | Data durability | 99.999999999% | Job state persistence |
| NFR-007 | Recovery time | <30 sec | Failover time |
| NFR-008 | Backpressure | Yes | Queue depth limits |

---

## Architecture Overview

### High-Level Architecture

```
┌─────────────────────────────────────────────────────────────────────────────────┐
│                           QUANTUMLINK CONTROL PLANE                           │
├─────────────────────────────────────────────────────────────────────────────────┤
│                                                                                  │
│  ┌─────────────────────────────────────────────────────────────────────────┐  │
│  │                         API Layer (gRPC + REST)                           │  │
│  │  • Job submission endpoint                                               │  │
│  │  • Job status queries                                                     │  │
│  │  • Cluster state queries                                                  │  │
│  │  • WebSocket for streaming logs                                          │  │
│  └─────────────────────────────────────────────────────────────────────────┘  │
│                                      │                                          │
│  ┌─────────────────────────────────────────────────────────────────────────┐  │
│  │                      Admission Control Layer                             │  │
│  │  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐              │  │
│  │  │  Job Validator │  │  Policy Engine │  │  Resource Calc │              │  │
│  │  │  • Syntax      │  │  • Quota       │  │  • CPU/GPU     │              │  │
│  │  │  • Semantics   │  │  • Fair-share  │  │  • Memory      │              │  │
│  │  │  • Permissions │  │  • Priority    │  │  • Storage     │              │  │
│  │  └────────────────┘  └────────────────┘  └────────────────┘              │  │
│  └─────────────────────────────────────────────────────────────────────────┘  │
│                                      │                                          │
│  ┌─────────────────────────────────────────────────────────────────────────┐  │
│  │                         Scheduler Layer                                  │  │
│  │  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐              │  │
│  │  │ Topology Aware │  │  Gang Schedule │  │  Preemption   │              │  │
│  │  │ • NVLink       │  │ • All-or-noth  │  │ • Spot inst   │              │  │
│  │  │ • NUMA         │  │ • Barrier      │  │ • Checkpoint   │              │  │
│  │  │ • Network      │  │ • Sync start   │  │ • Migration    │              │  │
│  │  └────────────────┘  └────────────────┘  └────────────────┘              │  │
│  └─────────────────────────────────────────────────────────────────────────┘  │
│                                      │                                          │
│  ┌─────────────────────────────────────────────────────────────────────────┐  │
│  │                         Execution Layer                                  │  │
│  │  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐              │  │
│  │  │ Pod Controller │  │ Service Accnt │  │ ConfigMap Mgr  │              │  │
│  │  │ • Create       │  │ • RBAC        │  │ • Config sync  │              │  │
│  │  │ • Update       │  │ • IAM         │  │ • Secrets      │              │  │
│  │  │ • Delete       │  │ • Policies    │  │ • Volumes      │              │  │
│  │  └────────────────┘  └────────────────┘  └────────────────┘              │  │
│  └─────────────────────────────────────────────────────────────────────────┘  │
│                                      │                                          │
│  ┌─────────────────────────────────────────────────────────────────────────┐  │
│  │                      State Synchronization Layer                        │  │
│  │  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐              │  │
│  │  │ Slurm Watcher  │  │ K8s Watcher    │  │ State Reconciler│              │  │
│  │  │ • Jobs         │  │ • Pods         │  │ • Bi-directional│              │  │
│  │  │ • Nodes        │  │ • Nodes        │  │ • Conflict res  │              │  │
│  │  │ • Partitions   │  │ • Events       │  │ • Idempotent    │              │  │
│  │  └────────────────┘  └────────────────┘  └────────────────┘              │  │
│  └─────────────────────────────────────────────────────────────────────────┘  │
│                                                                                  │
│  ┌─────────────────────────────────────────────────────────────────────────┐  │
│  │                           Data Layer                                     │  │
│  │  ┌────────────────┐  ┌────────────────┐  ┌────────────────┐              │  │
│  │  │ PostgreSQL     │  │ etcd           │  │ Redis Cache    │              │  │
│  │  │ • Job state    │  │ • Leader elect │  │ • Session      │              │  │
│  │  │ • Audit log    │  │ • Config store │  │ • Rate limit   │              │  │
│  │  │ • Metrics      │  │ • Coordination│  │ • Backpressure │              │  │
│  │  └────────────────┘  └────────────────┘  └────────────────┘              │  │
│  └─────────────────────────────────────────────────────────────────────────┘  │
│                                                                                  │
│  ┌─────────────────────────────────────────────────────────────────────────┐  │
│  │                        Plugin Architecture                               │  │
│  │  ┌────────────┐ ┌────────────┐ ┌────────────┐ ┌────────────┐              │  │
│  │  │ Validator  │ │ Scheduler  │ │Mutator     │ │Monitor     │              │  │
│  │  │ Plugins    │ │ Plugins    │ │ Plugins    │ │ Plugins    │              │  │
│  │  └────────────┘ └────────────┘ └────────────┘ └────────────┘              │  │
│  └─────────────────────────────────────────────────────────────────────────┘  │
│                                                                                  │
└─────────────────────────────────────────────────────────────────────────────────┘
                                      │
                                      ▼
┌─────────────────────────────────────────────────────────────────────────────────┐
│                           EXTERNAL SYSTEMS                                     │
├─────────────────────────────────────────────────────────────────────────────────┤
│                                                                                  │
│  ┌───────────────────┐  ┌───────────────────┐  ┌───────────────────┐              │
│  │   Slurm           │  │   Kubernetes      │  │   Monitoring      │              │
│  │  • slurmctld      │  │  • API Server     │  │  • Prometheus     │              │
│  │  • slurmrestd    │  │  • Scheduler      │  │  • Jaeger         │              │
│  │  • slurmd        │  │  • Controller     │  │  • Grafana        │              │
│  │                   │  │                   │  │                   │              │
│  └───────────────────┘  └───────────────────┘  └───────────────────┘              │
│                                                                                  │
└─────────────────────────────────────────────────────────────────────────────────┘
```

### Component Interaction

```
┌─────────────┐      ┌─────────────┐      ┌─────────────┐      ┌─────────────┐
│   Slurm     │      │  QuantumLink│      │ Kubernetes  │      │  Database   │
│   (Job)     │─────▶│ (Admission) │─────▶│   (Pods)    │      │  (State)    │
└─────────────┘      └─────────────┘      └─────────────┘      └─────────────┘
       │                    │                    │                    │
       │                    ▼                    ▼                    ▼
       │              ┌──────────┐        ┌──────────┐        ┌──────────┐
       │              │  Event   │        │  Event  │        │  Event  │
       │              │  Bus     │        │  Bus    │        │  Store  │
       │              └──────────┘        └──────────┘        └──────────┘
       │                    │                    │                    │
       ▼                    ▼                    ▼                    ▼
  ┌─────────┐        ┌─────────┐        ┌─────────┐        ┌─────────┐
  │ slurm   │        │ Watcher │        │ K8s     │        │ Reconcil│
  │ events │────────▶│ Sync    │◀───────│ events  │────────▶│ er      │
  └─────────┘        └─────────┘        └─────────┘        └─────────┘
```

---

## Component Design

### 1. API Layer

**Responsibility:** External interface for job submission and queries

**Design Principles:**
- Protocol-agnostic (gRPC + REST)
- Streaming for long-running operations
- Backpressure via flow control
- Circuit breaker for downstream failures

**API Specification:**

```protobuf
// api/v1/quantumlink.proto
syntax = "proto3";

package quantumlink.v1;

import "google/protobuf/timestamp.proto";
import "google/protobuf/empty.proto";

// JobSubmissionService handles job submission requests
service JobSubmissionService {
  // SubmitJob submits a new job to the system
  rpc SubmitJob(SubmitJobRequest) returns (SubmitJobResponse);

  // SubmitJobBatch submits multiple jobs atomically
  rpc SubmitJobBatch(SubmitJobBatchRequest) returns (SubmitJobBatchResponse);

  // GetJobStatus retrieves the current status of a job
  rpc GetJobStatus(GetJobStatusRequest) returns (GetJobStatusResponse);

  // ListJobs lists all jobs matching filter criteria
  rpc ListJobs(ListJobsRequest) returns (stream ListJobsResponse);

  // CancelJob cancels a running or pending job
  rpc CancelJob(CancelJobRequest) returns (google.protobuf.Empty);

  // HoldJob places a job on hold
  rpc HoldJob(HoldJobRequest) returns (google.protobuf.Empty);

  // ReleaseJob releases a held job
  rpc ReleaseJob(ReleaseJobRequest) returns (google.protobuf.Empty);

  // UpdateJob updates job parameters
  rpc UpdateJob(UpdateJobRequest) returns (google.protobuf.Empty);

  // JobEvents streams job state changes
  rpc JobEvents(JobEventsRequest) returns (stream JobEvent);
}

message SubmitJobRequest {
  // Job specification (from Slurm)
  JobSpec spec = 1;

  // Scheduling preferences
  SchedulingPolicy scheduling_policy = 2;

  // Resource requirements
  ResourceRequirements resources = 3;

  // Metadata
  map<string, string> labels = 4;
  map<string, string> annotations = 5;

  // Submission options
  SubmissionOptions options = 6;
}

message SubmitJobResponse {
  // Job identifier
  string job_id = 1;

  // Job state at submission time
  JobState state = 2;

  // Estimated start time (if available)
  google.protobuf.Timestamp estimated_start_time = 3;

  // Queue position
  int32 queue_position = 4;

  // Admission metadata
  AdmissionMetadata admission_metadata = 5;
}

message JobSpec {
  // Job name
  string name = 1;

  // Partition/queue
  string partition = 2;

  // Number of nodes
  int32 num_nodes = 3;

  // Number of tasks
  int32 num_tasks = 4;

  // CPUs per task
  int32 cpus_per_task = 5;

  // Memory per task (in MB)
  int64 memory_per_task_mb = 6;

  // GPUs per task
  int32 gpus_per_task = 7;

  // GPU type preference
  string gpu_type = 8;

  // Time limit
  google.protobuf.Duration time_limit = 9;

  // Command to execute
  repeated string command = 10;

  // Environment variables
  map<string, string> environment = 11;

  // Working directory
  string working_directory = 12;

  // Standard output file
  string stdout = 13;

  // Standard error file
  string stderr = 14;

  // Job array specification
  JobArraySpec job_array = 15;

  // Dependencies
  repeated JobDependency dependencies = 16;
}

message JobArraySpec {
  // Array size
  int32 size = 1;

  // Array index range
  int32 start_index = 2;
  int32 end_index = 3;

  // Concurrency limit
  int32 concurrency_limit = 4;
}

message JobDependency {
  // Dependency type
  enum DependencyType {
    AFTER = 0;
    AFTERANY = 1;
    AFTEROK = 2;
    AFTERNOTOK = 3;
  }

  DependencyType type = 1;
  string job_id = 2;
}

message SchedulingPolicy {
  // Priority (0-1000000, higher = more important)
  int32 priority = 1;

  // QoS level
  string qos = 2;

  // Reservation ID (if any)
  string reservation = 3;

  // Preemption policy
  enum PreemptionPolicy {
    OFF = 0;
    REQUEUE = 1;
    CANCEL = 2;
  }
  PreemptionPolicy preemption_policy = 4;

  // Constraint expressions
  repeated string constraints = 5;
}

message ResourceRequirements {
  // CPU requests
  int64 cpu_request_milli = 1;
  int64 cpu_limit_milli = 2;

  // Memory requests
  int64 memory_request_mb = 3;
  int64 memory_limit_mb = 4;

  // GPU requests
  int64 gpu_request = 5;
  int64 gpu_limit = 6;

  // Storage requests
  map<string, int64> storage_request_mb = 7;

  // Extended resources (e.g., custom accelerators)
  map<string, int64> extended_resources = 8;
}

message SubmissionOptions {
  // Immediate execution (skip queue)
  bool immediate = 1;

  // Hold on submission
  bool hold = 2;

  // Reboot on failure
  bool reboot_on_failure = 3;

  // Chdir to working directory
  bool chdir = 4;

  // Copy environment
  bool copy_environment = 5;
}

message AdmissionMetadata {
  // Admission timestamp
  google.protobuf.Timestamp admitted_at = 1;

  // Admission decision
  enum Decision {
    ADMITTED = 0;
    REJECTED = 1;
    DEFERRED = 2;
  }
  Decision decision = 2;

  // Rejection reason (if rejected)
  string rejection_reason = 3;

  // Scheduled resources
  ResourceAllocation allocation = 4;

  // Estimated queue time
  google.protobuf.Duration estimated_queue_time = 5;
}

message ResourceAllocation {
  // Allocated nodes
  repeated string nodes = 1;

  // Allocated CPUs per node
  repeated int32 cpus_per_node = 2;

  // Allocated GPUs per node
  repeated int32 gpus_per_node = 3;

  // Topology information
  TopologyInfo topology = 4;
}

message TopologyInfo {
  // Switch ID
  int32 switch_id = 1;

  // NVLink peers
  repeated int32 nvlink_peers = 2;

  // NUMA node
  int32 numa_node = 3;

  // PCIe distance
  int32 pci_distance = 4;
}

enum JobState {
  UNKNOWN = 0;
  PENDING = 1;
  RUNNING = 2;
  SUSPENDED = 3;
  COMPLETED = 4;
  CANCELLED = 5;
  FAILED = 6;
  TIMEOUT = 7;
  PREEMPTED = 8;
  BOOT_FAIL = 9;
  DEADLINE = 10;
  REVOKED = 11;
  SPECIAL_EXIT = 12;
}

message JobEvent {
  // Job identifier
  string job_id = 1;

  // Event type
  enum EventType {
    SUBMITTED = 0;
    PENDING = 1;
    RUNNING = 2;
  SUSPENDED = 3;
  COMPLETED = 4;
  CANCELLED = 5;
  FAILED = 6;
  PREEMPTED = 7;
  REQUEUED = 8;
  RESIZED = 9;
  }
  EventType event_type = 2;

  // Event timestamp
  google.protobuf.Timestamp timestamp = 3;

  // Event data
  map<string, string> data = 4;
}
```

**Implementation:**

```go
// pkg/quantumlink/api/server.go
package api

import (
    "context"
    "errors"
    "sync"

    "github.com/go-chi/chi/v5"
    "github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
    "google.golang.org/grpc"
    "google.golang.org/grpc/codes"
    "google.golang.org/grpc/status"
)

// Server implements both gRPC and REST API
type Server struct {
    mu            sync.RWMutex
    config        *Config
    jobService    *JobService
    clusterService *ClusterService
    eventStreamer *EventStreamer

    // gRPC server
    grpcServer *grpc.Server

    // REST gateway
    restServer *chi.Router

    // Dependencies
    admissionController *admission.Controller
    stateStore          *state.Store
    metrics             *metrics.Collector
}

type Config struct {
    // gRPC
    GRPCAddress string
    GRPCMaxRecvMsgSize int

    // REST
    RESTAddress string
    RESTTimeout time.Duration

    // Security
    TLSCertFile string
    TLSKeyFile  string
    AuthEnabled bool
    JWTSecret   string

    // Performance
    MaxConcurrentStreams int
    KeepaliveParams      keepalive.ServerParameters

    // Backpressure
    QueueDepth      int
    QueueTimeout    time.Duration
}

func NewServer(config *Config, deps *Dependencies) (*Server, error) {
    s := &Server{
        config:     config,
        jobService: NewJobService(deps.AdmissionController, deps.StateStore),
        clusterService: NewClusterService(deps.ClusterWatcher),
        eventStreamer: NewEventStreamer(deps.EventBus),
    }

    // Initialize gRPC server
    s.grpcServer = grpc.NewServer(
        grpc.MaxRecvMsgSize(config.GRPCMaxRecvMsgSize),
        grpc.MaxConcurrentStreams(uint32(config.MaxConcurrentStreams)),
        grpc.KeepaliveParams(config.KeepaliveParams),
        grpc.ChainUnaryInterceptor(
            s.loggingInterceptor,
            s.metricsInterceptor,
            s.authInterceptor,
            s.recoveryInterceptor,
            s.backpressureInterceptor,
        ),
    )

    // Register services
    pb.RegisterJobSubmissionServiceServer(s.grpcServer, s.jobService)
    pb.RegisterClusterInfoServiceServer(s.grpcServer, s.clusterService)

    // Initialize REST gateway
    mux := runtime.NewServeMux()
    if err := pb.RegisterJobSubmissionServiceHandlerServer(context.Background(), mux, s.grpcServer); err != nil {
        return nil, fmt.Errorf("failed to register job service handler: %w", err)
    }

    s.restServer = chi.NewRouter()
    s.restServer.Mount("/", mux)

    // Add REST-specific middleware
    s.restServer.Use(
        middleware.RequestID,
        middleware.Logger,
        middleware.Recoverer,
        middleware.Timeout(config.RESTTimeout),
        middleware.CORS,
    )

    return s, nil
}

func (s *Server) Start(ctx context.Context) error {
    g, ctx := errgroup.WithContext(ctx)

    // Start gRPC server
    g.Go(func() error {
        lis, err := net.Listen("tcp", s.config.GRPCAddress)
        if err != nil {
            return fmt.Errorf("failed to listen on %s: %w", s.config.GRPCAddress, err)
        }

        log.Infof("Starting gRPC server on %s", s.config.GRPCAddress)
        return s.grpcServer.Serve(lis)
    })

    // Start REST server
    g.Go(func() error {
        server := &http.Server{
            Addr:         s.config.RESTAddress,
            Handler:      s.restServer,
            ReadTimeout:  config.RESTTimeout,
            WriteTimeout: config.RESTTimeout,
            IdleTimeout:  60 * time.Second,
        }

        log.Infof("Starting REST server on %s", s.config.RESTAddress)
        return server.ListenAndServe()
    })

    return g.Wait()
}

func (s *Server) Shutdown(ctx context.Context) error {
    // Graceful shutdown
    s.grpcServer.GracefulStop()
    return nil
}

// Interceptors
func (s *Server) loggingInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
    start := time.Now()

    // Extract request ID
    requestID := getRequestID(ctx)

    log.WithFields(log.Fields{
        "request_id": requestID,
        "method":     info.FullMethod,
    }).Info("Handling gRPC request")

    resp, err := handler(ctx, req)

    duration := time.Since(start)

    if err != nil {
        log.WithFields(log.Fields{
            "request_id": requestID,
            "method":     info.FullMethod,
            "duration":   duration,
            "error":      err,
        }).Error("gRPC request failed")
    } else {
        log.WithFields(log.Fields{
            "request_id": requestID,
            "method":     info.FullMethod,
            "duration":   duration,
        }).Info("gRPC request completed")
    }

    return resp, err
}

func (s *Server) metricsInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
    start := time.Now()

    resp, err := handler(ctx, req)

    duration := time.Since(start)

    // Record metrics
    s.metrics.RecordAPICall(info.FullMethod, duration, err)

    return resp, err
}

func (s *Server) authInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
    if !s.config.AuthEnabled {
        return handler(ctx, req)
    }

    // Extract and validate token
    token, err := extractToken(ctx)
    if err != nil {
        return nil, status.Errorf(codes.Unauthenticated, "missing authentication token")
    }

    // Validate token
    claims, err := s.validateToken(token)
    if err != nil {
        return nil, status.Errorf(codes.Unauthenticated, "invalid token: %v", err)
    }

    // Add user context
    ctx = contextWithUser(ctx, claims)

    return handler(ctx, req)
}

func (s *Server) backpressureInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
    // Check queue depth
    if s.getQueueDepth() >= s.config.QueueDepth {
        return nil, status.Errorf(codes.ResourceExhausted, "system at capacity, please retry later")
    }

    return handler(ctx, req)
}
```

---

### 2. Admission Control Layer

**Responsibility:** Validate requests, enforce policies, calculate resources

**Design Principles:**
- Validation before state changes
- Policy as code
- Pluggable validators
- Fast-path for common cases

**Architecture:**

```
                    ┌─────────────────────────────────────┐
                    │         Admission Controller        │
                    ├─────────────────────────────────────┤
                    │                                     │
    ┌───────────────┼───────────────┐                   │
    │               │               │                   │
    ▼               ▼               ▼                   ▼
┌─────────┐   ┌─────────┐   ┌─────────┐   ┌─────────────────────────┐
│Validator│   │ Policy  │   │Resource │   │    Plugin Manager       │
│Chain    │   │Engine   │   │Calculator│   │                         │
└─────────┘   └─────────┘   └─────────┘   └─────────────────────────┘
    │               │               │                   │
    └───────────────┴───────────────┴───────────────────┘
                            │
                            ▼
                    ┌───────────────┐
                    │ Decision Engine│
                    └───────────────┘
                            │
            ┌───────────────┼───────────────┐
            ▼               ▼               ▼
       ┌─────────┐    ┌─────────┐    ┌─────────┐
       │ADMIT    │    │REJECT   │    │DEFER    │
       └─────────┘    └─────────┘    └─────────┘
```

**Implementation:**

```go
// pkg/quantumlink/admission/controller.go
package admission

import (
    "context"
    "fmt"
    "sync"

    "github.com/google/uuid"
   "go.uber.org/atomic"
)

// Controller handles admission requests
type Controller struct {
    mu             sync.RWMutex
    config         *Config
    validatorChain  *ValidatorChain
    policyEngine    *PolicyEngine
    resourceCalc    *ResourceCalculator
    pluginManager   *PluginManager
    decisionEngine  *DecisionEngine

    // Metrics
    metrics *AdmissionMetrics

    // Dependencies
    stateStore     *state.Store
    clusterWatcher *cluster.Watcher
    eventBus       *events.Bus
}

type Config struct {
    // Validation
    StrictValidation      bool
    ValidationTimeout     time.Duration

    // Policy
    PolicyRefreshInterval time.Duration
    PolicyCacheSize       int

    // Resources
    ResourceOvercommitPercent int

    // Backpressure
    MaxConcurrentAdmissions int
    AdmissionQueueDepth     int

    // Decision engine
    DecisionCacheSize       int
    DecisionCacheTTL        time.Duration
}

func NewController(config *Config, deps *Dependencies) (*Controller, error) {
    c := &Controller{
        config:      config,
        validatorChain: NewValidatorChain(),
        policyEngine:    NewPolicyEngine(config.PolicyCacheSize),
        resourceCalc:    NewResourceCalculator(),
        pluginManager:   NewPluginManager(),
        decisionEngine:  NewDecisionEngine(config.DecisionCacheSize),
        metrics:         NewAdmissionMetrics(),
        stateStore:      deps.StateStore,
        clusterWatcher:  deps.ClusterWatcher,
        eventBus:        deps.EventBus,
    }

    // Register built-in validators
    c.registerBuiltInValidators()

    // Register built-in policies
    c.registerBuiltInPolicies()

    // Start background processes
    go c.policyRefreshLoop()
    go c.metricsCollectionLoop()

    return c, nil
}

// AdmitRequest processes an admission request
func (c *Controller) AdmitRequest(ctx context.Context, req *Request) (*Response, error) {
    start := time.Now()

    // Generate request ID
    requestID := uuid.New().String()
    ctx = contextWithRequestID(ctx, requestID)

    // Record admission start
    c.metrics.AdmissionStarted(requestID, req)

    // Create response
    resp := &Response{
        RequestID: requestID,
        Timestamp: start,
    }

    // Run validator chain
    if err := c.validatorChain.Validate(ctx, req); err != nil {
        c.metrics.ValidationFailed(requestID, err)
        resp.Decision = DecisionReject
        resp.Reason = fmt.Sprintf("Validation failed: %v", err)
        return resp, nil
    }

    // Run policy engine
    policyResult, err := c.policyEngine.Evaluate(ctx, req)
    if err != nil {
        c.metrics.PolicyEvaluationFailed(requestID, err)
        resp.Decision = DecisionReject
        resp.Reason = fmt.Sprintf("Policy error: %v", err)
        return resp, nil
    }

    // Calculate resources
    resourceReq, err := c.resourceCalc.Calculate(ctx, req)
    if err != nil {
        c.metrics.ResourceCalculationFailed(requestID, err)
        resp.Decision = DecisionReject
        resp.Reason = fmt.Sprintf("Resource calculation failed: %v", err)
        return resp, nil
    }

    // Run decision engine
    decision := c.decisionEngine.Decide(ctx, &DecisionInput{
        Request:        req,
        PolicyResult:   policyResult,
        ResourceReq:    resourceReq,
        ClusterState:   c.clusterWatcher.GetState(),
    })

    resp.Decision = decision.Decision
    resp.Reason = decision.Reason
    resp.AssignedResources = decision.Resources
    resp.EstimatedStartTime = decision.EstimatedStartTime

    // Record metrics
    duration := time.Since(start)
    c.metrics.AdmissionCompleted(requestID, resp.Decision, duration)

    // Emit event
    c.eventBus.Publish(ctx, &events.AdmissionEvent{
        RequestID: requestID,
        Decision:  resp.Decision,
        Reason:    resp.Reason,
        Duration:  duration,
    })

    return resp, nil
}

// ValidatorChain runs validators in sequence
type ValidatorChain struct {
    mu          sync.RWMutex
    validators   []Validator
    fastPath     *FastPathValidator
    cache        *ValidatorCache
}

type Validator interface {
    Name() string
    Validate(ctx context.Context, req *Request) error
    Priority() int  // Lower = higher priority
}

type ValidatorCache struct {
    cache   map[string]*ValidationResult
    ttl      time.Duration
    mu       sync.RWMutex
}

func (c *Controller) registerBuiltInValidators() {
    // Syntax validator (highest priority)
    c.validatorChain.AddValidator(&SyntaxValidator{})

    // Semantics validator
    c.validatorChain.AddValidator(&SemanticsValidator{})

    // Permission validator
    c.validatorChain.AddValidator(&PermissionValidator{
        stateStore: c.stateStore,
    })

    // Quota validator
    c.validatorChain.AddValidator(&QuotaValidator{
        stateStore: c.stateStore,
    })

    // Resource availability validator
    c.validatorChain.AddValidator(&ResourceAvailabilityValidator{
        clusterWatcher: c.clusterWatcher,
    })

    // Constraint validator
    c.validatorChain.AddValidator(&ConstraintValidator{})
}

// PolicyEngine evaluates policies
type PolicyEngine struct {
    mu        sync.RWMutex
    policies  []Policy
    cache     *PolicyCache
    evaluator *PolicyEvaluator
}

type Policy interface {
    Name() string
    Evaluate(ctx context.Context, req *Request) (*PolicyResult, error)
    Priority() int
}

type PolicyResult struct {
    Allowed   bool
    Reason    string
    Overrides map[string]interface{}
}

func (c *Controller) registerBuiltInPolicies() {
    // Fair-share policy
    c.policyEngine.AddPolicy(&FairSharePolicy{
        stateStore: c.stateStore,
    })

    // Priority policy
    c.policyEngine.AddPolicy(&PriorityPolicy{})

    // Preemption policy
    c.policyEngine.AddPolicy(&PreemptionPolicy{
        clusterWatcher: c.clusterWatcher,
    })

    // QoS policy
    c.policyEngine.AddPolicy(&QoSPolicy{})

    // Reservation policy
    c.policyEngine.AddPolicy(&ReservationPolicy{
        stateStore: c.stateStore,
    })
}

// ResourceCalculator calculates resource requirements
type ResourceCalculator struct {
    mu            sync.RWMutex
    calculators   map[string]ResourceCalculatorFunc
    cache         *ResourceCache
}

type ResourceCalculatorFunc func(ctx context.Context, req *Request) (*ResourceRequirements, error)

func (c *Controller) registerResourceCalculators() {
    c.resourceCalc.Register("cpu", calculateCPUResources)
    c.resourceCalc.Register("memory", calculateMemoryResources)
    c.resourceCalc.Register("gpu", calculateGPUResources)
    c.resourceCalc.Register("storage", calculateStorageResources)
}

// DecisionEngine makes admission decisions
type DecisionEngine struct {
    mu            sync.RWMutex
    cache         *DecisionCache
    decisionFuncs  []DecisionFunc
}

type DecisionInput struct {
    Request      *Request
    PolicyResult *PolicyResult
    ResourceReq  *ResourceRequirements
    ClusterState *cluster.State
}

type DecisionOutput struct {
    Decision            Decision
    Reason              string
    Resources           *ResourceAllocation
    EstimatedStartTime  time.Time
    QueuePosition       int
}

type DecisionFunc func(ctx context.Context, input *DecisionInput) *DecisionOutput

func NewDecisionEngine(cacheSize int) *DecisionEngine {
    return &DecisionEngine{
        cache:        NewDecisionCache(cacheSize),
        decisionFuncs: []DecisionFunc{},
    }
}

func (d *DecisionEngine) Decide(ctx context.Context, input *DecisionInput) *DecisionOutput {
    // Check cache first
    if cached := d.cache.Get(input.Request.GetHash()); cached != nil {
        return cached
    }

    // Run decision functions in sequence
    for _, fn := range d.decisionFuncs {
        if output := fn(ctx, input); output != nil {
            d.cache.Put(input.Request.GetHash(), output)
            return output
        }
    }

    // Default decision
    return &DecisionOutput{
        Decision: DecisionDefer,
        Reason:   "No decision function matched",
    }
}
```

---

### 3. Scheduler Layer

**Responsibility:** Make scheduling decisions (topology, gang, preemption)

**Design Principles:**
- Plugin-based scheduler selection
- Topology-aware placement
- Gang scheduling guarantees
- Preemption with fairness

**Architecture:**

```
┌─────────────────────────────────────────────────────────────────┐
│                      Scheduler Registry                           │
├─────────────────────────────────────────────────────────────────┤
│                                                                  │
│  ┌────────────┐  ┌────────────┐  ┌────────────┐  ┌─────────┐  │
│  │ Topology   │  │   Gang     │  │ Preempt    │  │ Custom  │  │
│  │ Scheduler  │  │ Scheduler  │  │ Scheduler  │  │         │  │
│  └────────────┘  └────────────┘  └────────────┘  └─────────┘  │
│         │              │              │              │          │
│         └──────────────┴──────────────┴──────────────┘          │
│                           │                                   │
│                           ▼                                   │
│                  ┌──────────────────┐                          │
│                  │  Scheduler      │                          │
│                  │  Selector       │                          │
│                  └──────────────────┘                          │
└─────────────────────────────────────────────────────────────────┘
```

**Implementation:**

```go
// pkg/quantumlink/scheduler/registry.go
package scheduler

import (
    "context"
    "fmt"

    "go.uber.org/zap"
)

// Registry manages available schedulers
type Registry struct {
    mu           sync.RWMutex
    schedulers   map[string]Scheduler
    selector     SchedulerSelector
    logger       *zap.Logger
}

type Scheduler interface {
    Name() string
    CanSchedule(ctx context.Context, req *ScheduleRequest) bool
    Schedule(ctx context.Context, req *ScheduleRequest) (*ScheduleResult, error)
    Cleanup(ctx context.Context, allocation *Allocation) error
}

type ScheduleRequest struct {
    JobID          string
    JobSpec        *JobSpec
    ResourceReq    *ResourceRequirements
    Constraints    []Constraint
    Priority       int32
    Partition      string
    CurrentState   *ClusterState
}

type ScheduleResult struct {
    Scheduler      string
    Decision       ScheduleDecision
    Nodes          []string
    Resources      map[string]*NodeResources
    StartTime      time.Time
    Reason         string
}

type ScheduleDecision int

const (
    ScheduleAdmit    ScheduleDecision = iota
    ScheduleDefer
    ScheduleReject
    SchedulePreempt
)

type SchedulerSelector interface {
    Select(ctx context.Context, req *ScheduleRequest) (Scheduler, error)
}

func NewRegistry(logger *zap.Logger) *Registry {
    return &Registry{
        schedulers: make(map[string]Scheduler),
        logger:     logger,
    }
}

func (r *Registry) Register(scheduler Scheduler) error {
    r.mu.Lock()
    defer r.mu.Unlock()

    name := scheduler.Name()
    if _, exists := r.schedulers[name]; exists {
        return fmt.Errorf("scheduler %s already registered", name)
    }

    r.schedulers[name] = scheduler
    r.logger.Info("Registered scheduler", zap.String("name", name))

    return nil
}

func (r *Registry) Schedule(ctx context.Context, req *ScheduleRequest) (*ScheduleResult, error) {
    // Select appropriate scheduler
    scheduler, err := r.selector.Select(ctx, req)
    if err != nil {
        return nil, fmt.Errorf("scheduler selection failed: %w", err)
    }

    // Delegate to selected scheduler
    result, err := scheduler.Schedule(ctx, req)
    if err != nil {
        return nil, fmt.Errorf("scheduling failed: %w", err)
    }

    result.Scheduler = scheduler.Name()
    return result, nil
}

// TopologyScheduler implements topology-aware scheduling
type TopologyScheduler struct {
    mu        sync.RWMutex
    topoCache *TopologyCache
    resolver  *TopologyResolver
}

func NewTopologyScheduler(clusterWatcher *cluster.Watcher) *TopologyScheduler {
    return &TopologyScheduler{
        topoCache: NewTopologyCache(),
        resolver:  NewTopologyResolver(clusterWatcher),
    }
}

func (s *TopologyScheduler) Name() string {
    return "topology"
}

func (s *TopologyScheduler) CanSchedule(ctx context.Context, req *ScheduleRequest) bool {
    // Check if job requires topology awareness
    if req.ResourceReq.GPUs == 0 {
        return false
    }

    if req.ResourceReq.GPUs < 8 {
        // Small GPU jobs don't need topology awareness
        return false
    }

    // Check for topology constraints
    for _, constraint := range req.Constraints {
        if constraint.Type == ConstraintTopology {
            return true
        }
    }

    return false
}

func (s *TopologyScheduler) Schedule(ctx context.Context, req *ScheduleRequest) (*ScheduleResult, error) {
    // Build topology graph
    graph, err := s.resolver.BuildTopologyGraph(ctx, req.CurrentState)
    if err != nil {
        return nil, fmt.Errorf("failed to build topology graph: %w", err)
    }

    // Find optimal placement
    placement, err := s.findOptimalPlacement(ctx, req, graph)
    if err != nil {
        return nil, fmt.Errorf("failed to find placement: %w", err)
    }

    // Calculate placement score
    score := s.scorePlacement(placement)

    return &ScheduleResult{
        Decision: ScheduleAdmit,
        Nodes:    placement.Nodes,
        Resources: placement.Resources,
        Reason:   fmt.Sprintf("Topology-aware placement (score: %.2f)", score),
    }, nil
}

func (s *TopologyScheduler) findOptimalPlacement(ctx context.Context, req *ScheduleRequest, graph *TopologyGraph) (*Placement, error) {
    numNodes := req.JobSpec.NumNodes
    gpusPerNode := req.ResourceReq.GPUs / int64(numNodes)

    // Find NVLink domains
    nvlinkDomains := graph.FindNVLinkDomains(int(gpusPerNode), numNodes)

    if len(nvlinkDomains) == 0 {
        // No NVLink domains available, fall back to regular placement
        return s.findRegularPlacement(ctx, req, graph)
    }

    // Score each domain
    var bestDomain *NVLinkDomain
    bestScore := 0.0

    for _, domain := range nvlinkDomains {
        score := s.scoreNVLinkDomain(domain, req)
        if score > bestScore {
            bestScore = score
            bestDomain = domain
        }
    }

    if bestDomain == nil {
        return nil, fmt.Errorf("no suitable NVLink domain found")
    }

    // Create placement from best domain
    return &Placement{
        Nodes:     bestDomain.Nodes,
        Resources: bestDomain.Resources,
        Topology:  bestDomain.Topology,
    }, nil
}

func (s *TopologyScheduler) scoreNVLinkDomain(domain *NVLinkDomain, req *ScheduleRequest) float64 {
    score := 0.0

    // Factor 1: GPU availability (40%)
    availableGPUs := domain.AvailableGPUs()
    requiredGPUs := req.ResourceReq.GPUs
    availabilityScore := float64(availableGPUs) / float64(requiredGPUs)
    score += availabilityScore * 0.4

    // Factor 2: NVLink bandwidth (30%)
    nvlinkScore := domain.NVLinkBandwidthScore()
    score += nvlinkScore * 0.3

    // Factor 3: NUMA locality (20%)
    numaScore := domain.NUMALocalityScore()
    score += numaScore * 0.2

    // Factor 4: Network proximity (10%)
    networkScore := domain.NetworkProximityScore()
    score += networkScore * 0.1

    return score
}

// GangScheduler implements gang scheduling
type GangScheduler struct {
    mu              sync.RWMutex
    gangQueue       *GangQueue
    barrierSync     *BarrierSync
    timeout         time.Duration
    minGangSize     int
}

func NewGangScheduler(config *GangConfig) *GangScheduler {
    return &GangScheduler{
        gangQueue:   NewGangQueue(),
        barrierSync: NewBarrierSync(),
        timeout:     config.Timeout,
        minGangSize: config.MinGangSize,
    }
}

func (s *GangScheduler) Name() string {
    return "gang"
}

func (s *GangScheduler) CanSchedule(ctx context.Context, req *ScheduleRequest) bool {
    // Check if job requires gang scheduling
    for _, constraint := range req.Constraints {
        if constraint.Type == ConstraintGang {
            return true
        }
    }

    // MPI jobs typically need gang scheduling
    if req.JobSpec.NumTasks > 1 && req.JobSpec.NumNodes > 1 {
        return true
    }

    return false
}

func (s *GangScheduler) Schedule(ctx context.Context, req *ScheduleRequest) (*ScheduleResult, error) {
    // Create gang
    gang := NewGang(req.JobID, req.JobSpec.NumNodes, req.ResourceReq)

    // Add to queue
    s.gangQueue.Enqueue(gang)

    // Wait for barrier (all members ready)
    ready, err := s.barrierSync.Wait(ctx, gang, s.timeout)
    if err != nil {
        return nil, fmt.Errorf("gang synchronization failed: %w", err)
    }

    if !ready {
        return &ScheduleResult{
            Decision: ScheduleDefer,
            Reason:   "Gang not ready (waiting for all members)",
        }, nil
    }

    // All members ready, allocate
    allocation, err := s.allocateGang(ctx, gang)
    if err != nil {
        return nil, fmt.Errorf("gang allocation failed: %w", err)
    }

    return &ScheduleResult{
        Decision: ScheduleAdmit,
        Nodes:    allocation.Nodes,
        Resources: allocation.Resources,
        Reason:   "Gang scheduling: all members ready",
    }, nil
}

// PreemptiveScheduler implements preemption
type PreemptiveScheduler struct {
    mu              sync.RWMutex
    preemptor       *Preemptor
    policy          *PreemptionPolicy
    victimSelector  *VictimSelector
}

func (s *PreemptiveScheduler) Name() string {
    return "preemptive"
}

func (s *PreemptiveScheduler) Schedule(ctx context.Context, req *ScheduleRequest) (*ScheduleResult, error) {
    // Check if preemptive scheduling is allowed
    if !s.policy.CanPreempt(req) {
        return &ScheduleResult{
            Decision: ScheduleDefer,
            Reason:   "Preemption not allowed for this job",
        }, nil
    }

    // Find victims
    victims, err := s.victimSelector.Select(ctx, req)
    if err != nil {
        return nil, fmt.Errorf("victim selection failed: %w", err)
    }

    if len(victims) == 0 {
        return &ScheduleResult{
            Decision: ScheduleDefer,
            Reason:   "No suitable victims found for preemption",
        }, nil
    }

    // Preempt victims
    for _, victim := range victims {
        if err := s.preemptor.Preempt(ctx, victim); err != nil {
            return nil, fmt.Errorf("preemption failed for victim %s: %w", victim.JobID, err)
        }
    }

    // Allocate resources to preemptor
    allocation, err := s.allocateAfterPreemption(ctx, req, victims)
    if err != nil {
        // Rollback preemption
        s.rollbackPreemption(ctx, victims)
        return nil, fmt.Errorf("allocation failed after preemption: %w", err)
    }

    return &ScheduleResult{
        Decision: ScheduleAdmit,
        Nodes:    allocation.Nodes,
        Resources: allocation.Resources,
        Reason:   fmt.Sprintf("Preempted %d job(s)", len(victims)),
    }, nil
}
```

---

### 4. State Synchronization Layer

**Responsibility:** Keep Slurm and K8s state in sync

**Design Principles:**
- Event-driven architecture
- Bi-directional synchronization
- Conflict resolution
- Idempotent operations

**Architecture:**

```
┌─────────────────────────────────────────────────────────────────┐
│                    State Synchronization                          │
├─────────────────────────────────────────────────────────────────┤
│                                                                  │
│  ┌────────────────┐                    ┌────────────────┐          │
│  │  Slurm Watcher │                    │  K8s Watcher   │          │
│  │  • Jobs        │                    │  • Pods        │          │
│  │  • Nodes       │                    │  • Nodes       │          │
│  │  • Partitions  │                    │  • Events      │          │
│  └────────┬───────┘                    └───────┬────────┘          │
│           │                                   │                     │
│           │  Events                       │  Events              │
│           ▼                                   ▼                     │
│  ┌──────────────────────────────────────────────────────────────┐ │
│  │                     Event Bus (NATS JetStream)                  │ │
│  │  Topics: slurm.jobs, slurm.nodes, k8s.pods, k8s.nodes       │ │
│  └──────────────────────────────────────────────────────────────┘ │
│           │                                   │                     │
│           ▼                                   ▼                     │
│  ┌──────────────────────────────────────────────────────────────┐ │
│  │                    Reconciler                                  │ │
│  │  • Conflict detection                                            │ │
│  │  • State convergence                                             │ │
│  │  • Idempotent operations                                        │ │
│  └──────────────────────────────────────────────────────────────┘ │
│           │                                   │                     │
│           ▼                                   ▼                     │
│  ┌────────────────┐                    ┌────────────────┐          │
│  │   Slurm        │                    │    K8s         │          │
│  │   Writer       │                    │    Writer      │          │
│  │   • Update job  │                    │  • Create pod   │          │
│  │   • Update node │                    │  • Update pod   │          │
│  └────────────────┘                    └────────────────┘          │
│                                                                  │
└─────────────────────────────────────────────────────────────────┘
```

**Implementation:**

```go
// pkg/quantumlink/sync/reconciler.go
package sync

import (
    "context"
    "fmt"
    "sync"
    "time"

    "github.com/nats-io/nats.go"
    "go.uber.org/zap"
)

// Reconciler maintains state consistency between Slurm and K8s
type Reconciler struct {
    mu             sync.RWMutex
    config         *Config
    slurmWatcher   *SlurmWatcher
    k8sWatcher     *K8sWatcher
    eventBus       *nats.Conn
    stateStore     *state.Store
    conflictResolver *ConflictResolver

    // Reconciliation queues
    jobReconcileQueue chan *JobReconcileTask
    nodeReconcileQueue chan *NodeReconcileTask

    // Metrics
    metrics *ReconcilerMetrics

    logger *zap.Logger
}

type Config struct {
    // Watchers
    SlurmRefreshInterval  time.Duration
    K8sResyncInterval     time.Duration

    // Reconciliation
    ReconcileInterval     time.Duration
    MaxReconcileRetries   int
    ReconcileTimeout      time.Duration

    // Backpressure
    QueueDepth            int
    QueueWaitTimeout      time.Duration

    // Conflict resolution
    ConflictResolutionPolicy ConflictPolicy

    // State storage
    StateSyncInterval     time.Duration
    StateSnapshotInterval  time.Duration
}

type ConflictPolicy int

const (
    ConflictPolicySlurmWins ConflictPolicy = iota
    ConflictPolicyK8sWins
    ConflictPolicyTimestamp
    ConflictPolicyManual
)

func NewReconciler(config *Config, deps *Dependencies) (*Reconciler, error) {
    r := &Reconciler{
        config:             config,
        jobReconcileQueue:  make(chan *JobReconcileTask, config.QueueDepth),
        nodeReconcileQueue:  make(chan *NodeReconcileTask, config.QueueDepth),
        stateStore:         deps.StateStore,
        eventBus:           deps.EventBus,
        conflictResolver:   NewConflictResolver(config.ConflictResolutionPolicy),
        metrics:            NewReconcilerMetrics(),
        logger:             deps.Logger,
    }

    // Initialize watchers
    slurmWatcher, err := NewSlurmWatcher(config.SlurmRefreshInterval, deps.SlurmClient)
    if err != nil {
        return nil, fmt.Errorf("failed to create Slurm watcher: %w", err)
    }
    r.slurmWatcher = slurmWatcher

    k8sWatcher, err := NewK8sWatcher(config.K8sResyncInterval, deps.K8sClient)
    if err != nil {
        return nil, fmt.Errorf("failed to create K8s watcher: %w", err)
    }
    r.k8sWatcher = k8sWatcher

    // Subscribe to event bus
    r.setupEventSubscriptions()

    return r, nil
}

func (r *Reconciler) Run(ctx context.Context) error {
    g, ctx := errgroup.WithContext(ctx)

    // Start Slurm watcher
    g.Go(func() error {
        return r.slurmWatcher.Watch(ctx, r.handleSlurmEvent)
    })

    // Start K8s watcher
    g.Go(func() error {
        return r.k8sWatcher.Watch(ctx, r.handleK8sEvent)
    })

    // Start job reconciler
    g.Go(func() error {
        return r.runJobReconciler(ctx)
    })

    // Start node reconciler
    g.Go(func() error {
        return r.runNodeReconciler(ctx)
    })

    // Start periodic reconciliation
    g.Go(func() error {
        return r.runPeriodicReconciliation(ctx)
    })

    // Start state snapshotter
    g.Go(func() error {
        return r.runStateSnapshotter(ctx)
    })

    return g.Wait()
}

func (r *Reconciler) handleSlurmEvent(ctx context.Context, event *SlurmEvent) error {
    r.logger.Debug("Handling Slurm event",
        zap.String("type", event.Type),
        zap.String("job_id", event.JobID),
    )

    switch event.Type {
    case "job_submitted":
        return r.reconcileJobSubmitted(ctx, event)
    case "job_started":
        return r.reconcileJobStarted(ctx, event)
    case "job_completed":
        return r.reconcileJobCompleted(ctx, event)
    case "job_failed":
        return r.reconcileJobFailed(ctx, event)
    case "job_cancelled":
        return r.reconcileJobCancelled(ctx, event)
    case "node_added":
        return r.reconcileNodeAdded(ctx, event)
    case "node_removed":
        return r.reconcileNodeRemoved(ctx, event)
    case "node_updated":
        return r.reconcileNodeUpdated(ctx, event)
    default:
        r.logger.Warn("Unknown Slurm event type", zap.String("type", event.Type))
    }

    return nil
}

func (r *Reconciler) handleK8sEvent(ctx context.Context, event *K8sEvent) error {
    r.logger.Debug("Handling K8s event",
        zap.String("type", event.Type),
        zap.String("namespace", event.Namespace),
        zap.String("name", event.Name),
    )

    switch event.Type {
    case "pod_created":
        return r.reconcilePodCreated(ctx, event)
    case "pod_updated":
        return r.reconcilePodUpdated(ctx, event)
    case "pod_deleted":
        return r.reconcilePodDeleted(ctx, event)
    case "pod_failed":
        return r.reconcilePodFailed(ctx, event)
    case "node_ready":
        return r.reconcileNodeReady(ctx, event)
    case "node_not_ready":
        return r.reconcileNodeNotReady(ctx, event)
    default:
        r.logger.Warn("Unknown K8s event type", zap.String("type", event.Type))
    }

    return nil
}

func (r *Reconciler) reconcileJobSubmitted(ctx context.Context, event *SlurmEvent) error {
    // Get job details from Slurm
    job, err := r.slurmWatcher.GetJob(ctx, event.JobID)
    if err != nil {
        return fmt.Errorf("failed to get job from Slurm: %w", err)
    }

    // Check if K8s resources already exist
    exists, err := r.k8sWatcher.PodExists(ctx, job.K8sName())
    if err != nil {
        return fmt.Errorf("failed to check pod existence: %w", err)
    }

    if exists {
        // Pod already exists, check for state drift
        return r.reconcileJobStateDrift(ctx, job)
    }

    // Create K8s resources
    task := &JobReconcileTask{
        JobID:      job.ID,
        Action:     ReconcileActionCreate,
        RetryCount: 0,
    }

    select {
    case r.jobReconcileQueue <- task:
        r.metrics.TaskQueued("job", "create")
        return nil
    case <-time.After(r.config.QueueWaitTimeout):
        return fmt.Errorf("reconcile queue full")
    case <-ctx.Done():
        return ctx.Err()
    }
}

func (r *Reconciler) runJobReconciler(ctx context.Context) error {
    for {
        select {
        case <-ctx.Done():
            return ctx.Err()
        case task := <-r.jobReconcileQueue:
            if err := r.processJobReconcileTask(ctx, task); err != nil {
                r.logger.Error("Failed to process job reconcile task",
                    zap.String("job_id", task.JobID),
                    zap.Error(err),
                )

                // Retry logic
                if task.RetryCount < r.config.MaxReconcileRetries {
                    task.RetryCount++
                    go func() {
                        time.Sleep(calculateBackoff(task.RetryCount))
                        r.jobReconcileQueue <- task
                    }()
                }
            }
        }
    }
}

func (r *Reconciler) processJobReconcileTask(ctx context.Context, task *JobReconcileTask) error {
    ctx, cancel := context.WithTimeout(ctx, r.config.ReconcileTimeout)
    defer cancel()

    switch task.Action {
    case ReconcileActionCreate:
        return r.createK8sResourcesForJob(ctx, task.JobID)
    case ReconcileActionUpdate:
        return r.updateK8sResourcesForJob(ctx, task.JobID)
    case ReconcileActionDelete:
        return r.deleteK8sResourcesForJob(ctx, task.JobID)
    default:
        return fmt.Errorf("unknown reconcile action: %s", task.Action)
    }
}

// ConflictResolver handles state conflicts
type ConflictResolver struct {
    mu     sync.RWMutex
    policy ConflictPolicy
    store  *state.Store
}

func NewConflictResolver(policy ConflictPolicy) *ConflictResolver {
    return &ConflictResolver{
        policy: policy,
    }
}

func (r *ConflictResolver) ResolveJobStateConflict(ctx context.Context, slurmState, k8sState *JobState) (*JobState, error) {
    switch r.policy {
    case ConflictPolicySlurmWins:
        return slurmState, nil
    case ConflictPolicyK8sWins:
        return k8sState, nil
    case ConflictPolicyTimestamp:
        if slurmState.Timestamp.After(k8sState.Timestamp) {
            return slurmState, nil
        }
        return k8sState, nil
    case ConflictPolicyManual:
        // Escalate to manual resolution
        return nil, &ConflictError{
            Type:     ConflictJobState,
            Slurm:    slurmState,
            K8s:      k8sState,
            Requires: ManualIntervention,
        }
    default:
        return nil, fmt.Errorf("unknown conflict resolution policy: %d", r.policy)
    }
}
```

---

## Data Model

### State Storage Schema

```sql
-- Jobs table
CREATE TABLE jobs (
    id              UUID PRIMARY KEY,
    slurm_job_id    BIGINT UNIQUE,
    name            TEXT NOT NULL,
    partition       TEXT NOT NULL,
    user_id         TEXT NOT NULL,
    state           TEXT NOT NULL,
    priority        INTEGER NOT NULL,

    -- Scheduling
    submit_time     TIMESTAMP NOT NULL,
    start_time      TIMESTAMP,
    end_time        TIMESTAMP,
    estimated_start_time TIMESTAMP,

    -- Resources
    num_nodes       INTEGER NOT NULL,
    num_tasks       INTEGER NOT NULL,
    cpus_per_task   INTEGER NOT NULL,
    memory_per_task_mb BIGINT NOT NULL,
    gpus_per_task   INTEGER NOT NULL,

    -- K8s mapping
    k8s_namespace   TEXT,
    k8s_pod_name    TEXT,
    k8s_pod_uid     TEXT,

    -- Metadata
    labels          JSONB,
    annotations     JSONB,

    -- Audit
    created_at      TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMP NOT NULL DEFAULT NOW(),

    -- Indexes
    INDEX idx_jobs_state (state),
    INDEX idx_jobs_user (user_id),
    INDEX idx_jobs_partition (partition),
    INDEX idx_jobs_submit_time (submit_time)
);

-- Nodes table
CREATE TABLE nodes (
    id              UUID PRIMARY KEY,
    slurm_node_name TEXT UNIQUE,
    k8s_node_name   TEXT UNIQUE,
    hostname        TEXT NOT NULL,

    -- State
    state           TEXT NOT NULL,
    cpus            INTEGER NOT NULL,
    memory_mb       BIGINT NOT NULL,
    gpus            INTEGER NOT NULL,

    -- Topology
    switch_id       INTEGER,
    numa_nodes      INTEGER[],
    nvlink_peers    INTEGER[],

    -- Resources
    available_cpus  INTEGER NOT NULL,
    available_memory_mb BIGINT NOT NULL,
    available_gpus  INTEGER NOT NULL,

    -- Labels
    labels          JSONB,

    -- Audit
    created_at      TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMP NOT NULL DEFAULT NOW(),

    -- Indexes
    INDEX idx_nodes_state (state),
    INDEX idx_nodes_switch (switch_id)
);

-- Job allocations table
CREATE TABLE job_allocations (
    id              UUID PRIMARY KEY,
    job_id          UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    node_id         UUID NOT NULL REFERENCES nodes(id),

    -- Allocation details
    cpus            INTEGER NOT NULL,
    memory_mb       BIGINT NOT NULL,
    gpus            INTEGER NOT NULL,

    -- Topology
    numa_node       INTEGER,

    -- Audit
    allocated_at    TIMESTAMP NOT NULL DEFAULT NOW(),

    -- Indexes
    UNIQUE INDEX idx_job_allocations_job_node (job_id, node_id),
    INDEX idx_job_allocations_node (node_id)
);

-- Reconciliation log table
CREATE TABLE reconciliation_log (
    id              UUID PRIMARY KEY,
    entity_type     TEXT NOT NULL,
    entity_id       TEXT NOT NULL,
    event_type      TEXT NOT NULL,
    slurm_state     JSONB,
    k8s_state       JSONB,
    resolution      TEXT NOT NULL,

    -- Audit
    timestamp       TIMESTAMP NOT NULL DEFAULT NOW(),

    -- Indexes
    INDEX idx_reconc_log_entity (entity_type, entity_id),
    INDEX idx_reconc_log_timestamp (timestamp)
);
```

---

## API Design

### REST API Endpoints

```
POST   /v1/jobs/submit                    Submit a job
GET    /v1/jobs/{job_id}                  Get job status
GET    /v1/jobs                            List jobs
DELETE /v1/jobs/{job_id}                  Cancel job
POST   /v1/jobs/{job_id}/hold             Hold job
POST   /v1/jobs/{job_id}/release          Release job
PUT    /v1/jobs/{job_id}                  Update job
GET    /v1/jobs/{job_id}/events            Stream job events

GET    /v1/nodes                           List nodes
GET    /v1/nodes/{node_id}                 Get node details
GET    /v1/partitions                      List partitions
GET    /v1/partitions/{partition}          Get partition details

GET    /v1/cluster/info                    Get cluster info
GET    /v1/cluster/metrics                 Get cluster metrics
GET    /v1/cluster/health                  Get cluster health

GET    /v1/admission/policies              List admission policies
PUT    /v1/admission/policies/{name}       Update policy

GET    /v1/schedulers                      List schedulers
GET    /v1/schedulers/{name}               Get scheduler details
```

### gRPC Service Definitions

```protobuf
syntax = "proto3";

package quantumlink.v1;

import "google/protobuf/timestamp.proto";
import "google/protobuf/empty.proto";

// Job submission service
service JobService {
    rpc SubmitJob(SubmitJobRequest) returns (SubmitJobResponse);
    rpc GetJob(GetJobRequest) returns (Job);
    rpc ListJobs(ListJobsRequest) returns (stream Job);
    rpc CancelJob(CancelJobRequest) returns (google.protobuf.Empty);
    rpc HoldJob(HoldJobRequest) returns (google.protobuf.Empty);
    rpc ReleaseJob(ReleaseJobRequest) returns (google.protobuf.Empty);
    rpc UpdateJob(UpdateJobRequest) returns (google.protobuf.Empty);
}

// Cluster info service
service ClusterService {
    rpc GetClusterInfo(google.protobuf.Empty) returns (ClusterInfo);
    rpc GetNodes(google.protobuf.Empty) returns (stream Node);
    rpc GetPartitions(google.protobuf.Empty) returns (stream Partition);
}

// Admission service
service AdmissionService {
    rpc EvaluateAdmission(AdmissionRequest) returns (AdmissionResponse);
    rpc GetPolicies(google.protobuf.Empty) returns (stream Policy);
}

// Events service
service EventService {
    rpc SubscribeEvents(SubscribeRequest) returns (stream Event);
}
```

---

## Reliability & Availability

### High Availability Design

**slurmctld HA:**

```
┌─────────────────────────────────────────────────────────────────┐
│                    slurmctld High Availability                     │
├─────────────────────────────────────────────────────────────────┤
│                                                                  │
│  ┌───────────────┐           ┌───────────────┐                  │
│  │  Primary      │           │  Standby      │                  │
│  │  slurmctld    │           │  slurmctld    │                  │
│  └───────┬───────┘           └───────┬───────┘                  │
│          │                           │                            │
│          │  Heartbeat                │  Heartbeat             │
│          └─────────┬─────────────────┘                            │
│                    ▼                                              │
│          ┌───────────────────┐                                   │
│          │   Shared Storage   │                                   │
│          │   (PVC + NFS)       │                                   │
│          └───────────────────┘                                   │
│                                                                  │
└─────────────────────────────────────────────────────────────────┘
```

**Leader Election:**

```go
// pkg/quantumlink/ha/election.go
package ha

import (
    "context"
    "time"

    "go.etcd.io/etcd/client/v3/concurrency"
)

// Election manages leader election for slurmctld
type Election struct {
    mu          sync.RWMutex
    election    *election.Election
    campainer   *election.Campaign
    config      *Config
    onBecameLeader context.CancelFunc
    onLostLeader  func()
}

type Config struct {
    EtcdEndpoints   []string
    ElectionKey     string
    LeaseDuration   time.Duration
    RenewDeadline   time.Duration
    RetryPeriod     time.Duration
}

func NewElection(config *Config, callbacks *Callbacks) (*Election, error) {
    // Create etcd client
    client, err := clientv3.New(clientv3.Config{
        Endpoints:   config.EtcdEndpoints,
        DialTimeout: 5 * time.Second,
    })
    if err != nil {
        return nil, fmt.Errorf("failed to create etcd client: %w", err)
    }

    // Create session
    session, err := concurrency.NewSession(
        client,
        concurrency.WithTTL(int(config.LeaseDuration.Seconds())),
    )
    if err != nil {
        return nil, fmt.Errorf("failed to create session: %w", err)
    }

    e := &Election{
        config:   config,
        onLostLeader: callbacks.OnLostLeader,
    }

    // Create election
    e.election = concurrency.NewElection(
        session,
        config.ElectionKey,
    )

    return e, nil
}

func (e *Election) Run(ctx context.Context) error {
    // Campaign for leadership
    e.campainer = concurrency.NewCampaign(
        e.election,
        fmt.Sprintf("%s-campaign", e.config.ElectionKey),
    )

    for {
        // Campaign
        if err := e.campainer.Campaign(ctx, e); err != nil {
            return fmt.Errorf("campaign failed: %w", err)
        }

        // We are now leader
        leaderCtx, cancel := context.WithCancel(ctx)
        e.onBecameLeader = cancel

        // Start leader routines
        go e.leaderLoop(leaderCtx)

        // Wait for leadership loss
        select {
        case <-leaderCtx.Done():
            // Leadership lost
            if e.onLostLeader != nil {
                e.onLostLeader()
            }
            continue
        case <-ctx.Done():
            return nil
        }
    }
}

func (e *Election) leaderLoop(ctx context.Context) {
    ticker := time.NewTicker(time.Second)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            // Renew leadership
            if err := e.campainer.RenewLeader(ctx); err != nil {
                e.logger.Error("Failed to renew leadership", zap.Error(err))
                return
            }
        }
    }
}
```

---

## Observability

### Metrics Collection

```go
// pkg/quantumlink/metrics/collector.go
package metrics

import (
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promauto"
)

// Collector collects all metrics
type Collector struct {
    // API metrics
    APIRequestsTotal       *prometheus.CounterVec
    APILatency             prometheus.Histogram
    APIErrors               *prometheus.CounterVec

    // Admission metrics
    AdmissionsTotal        *prometheus.CounterVec
    AdmissionDecisions     *prometheus.CounterVec
    AdmissionLatency       prometheus.Histogram
    AdmissionQueueDepth    prometheus.Gauge

    // Scheduling metrics
    SchedulingDecisions    *prometheus.CounterVec
    SchedulingLatency      prometheus.Histogram

    // Reconciliation metrics
    ReconcileOperations    *prometheus.CounterVec
    ReconcileConflicts     *prometheus.CounterVec
    ReconcileLatency       prometheus.Histogram

    // State metrics
    ActiveJobs             prometheus.Gauge
    ActiveNodes            prometheus.Gauge
    QueueDepth             prometheus.Gauge
}

func NewCollector() *Collector {
    c := &Collector{
        // API metrics
        APIRequestsTotal: promauto.NewCounterVec(
            prometheus.CounterOpts{
                Name: "quantumlink_api_requests_total",
                Help: "Total number of API requests",
            },
            []string{"method", "status"},
        ),
        APILatency: promauto.NewHistogram(
            prometheus.HistogramOpts{
                Name:    "quantumlink_api_latency_seconds",
                Help:    "API request latency",
                Buckets: prometheus.DefBuckets,
            },
        ),
        APIErrors: promauto.NewCounterVec(
            prometheus.CounterOpts{
                Name: "quantumlink_api_errors_total",
                Help: "Total number of API errors",
            },
            []string{"method", "error_type"},
        ),

        // Admission metrics
        AdmissionsTotal: promauto.NewCounterVec(
            prometheus.CounterOpts{
                Name: "quantumlink_admissions_total",
                Help: "Total number of admission decisions",
            },
            []string{"decision"},
        ),
        AdmissionDecisions: promauto.NewCounterVec(
            prometheus.CounterOpts{
                Name: "quantumlink_admission_decisions_total",
                Help: "Total number of admission decisions by type",
            },
            []string{"decision", "reason"},
        ),
        AdmissionLatency: promauto.NewHistogram(
            prometheus.HistogramOpts{
                Name:    "quantumlink_admission_latency_seconds",
                Help:    "Admission decision latency",
                Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0, 10.0},
            },
        ),
        AdmissionQueueDepth: promauto.NewGauge(
            prometheus.GaugeOpts{
                Name: "quantumlink_admission_queue_depth",
                Help: "Current admission queue depth",
            },
        ),

        // State metrics
        ActiveJobs: promauto.NewGauge(
            prometheus.GaugeOpts{
                Name: "quantumlink_active_jobs",
                Help: "Number of active jobs",
            },
        ),
        ActiveNodes: promauto.NewGauge(
            prometheus.GaugeOpts{
                Name: "quantumlink_active_nodes",
                Help: "Number of active nodes",
            },
        ),
        QueueDepth: promauto.NewGauge(
            prometheus.GaugeOpts{
                Name: "quantumlink_queue_depth",
                Help: "Current queue depth",
            },
        ),
    }

    return c
}
```

---

## Implementation Roadmap

### Phase 1: Core Admission Controller (Weeks 1-4)

| Week | Deliverable | Success Criteria |
|------|-------------|-------------------|
| 1 | API server (gRPC + REST) | Can submit job via API |
| 2 | Validation chain | Rejects invalid requests |
| 3 | Policy engine | Enforces quotas |
| 4 | Resource calculator | Calculates GPU/CPU needs |

### Phase 2: State Synchronization (Weeks 5-8)

| Week | Deliverable | Success Criteria |
|------|-------------|-------------------|
| 5 | Slurm watcher | Detects job changes |
| 6 | K8s watcher | Detects pod changes |
| 7 | Reconciler | Syncs state bidirectionally |
| 8 | Conflict resolution | Handles state conflicts |

### Phase 3: Scheduling (Weeks 9-12)

| Week | Deliverable | Success Criteria |
|------|-------------|-------------------|
| 9 | Scheduler registry | Pluggable schedulers |
| 10 | Topology scheduler | NVLink-aware placement |
| 11 | Gang scheduler | All-or-nothing scheduling |
| 12 | Preemption scheduler | Can preempt lower priority jobs |

### Phase 4: Production Hardening (Weeks 13-16)

| Week | Deliverable | Success Criteria |
|------|-------------|-------------------|
| 13 | HA & leader election | Failover works |
| 14 | Backpressure | Handles load spikes |
| 15 | Observability | Full tracing + metrics |
| 16 | Load testing | 10K jobs/sec |

### Phase 5: Integration & Testing (Weeks 17-20)

| Week | Deliverable | Success Criteria |
|------|-------------|-------------------|
| 17 | slurmctld integration | Full integration |
| 18 | E2E testing | Real Slurm jobs work |
| 19 | Performance tuning | Meets SLA |
| 20 | Documentation | Complete docs |

---

## Success Criteria

### Technical Metrics

| Metric | Target | Measurement |
|--------|--------|-------------|
| **Throughput** | 10,000 jobs/sec | Load test |
| **Latency (p99)** | <100ms | Admission decision |
| **Availability** | 99.99% | Uptime monitoring |
| **Scale** | 100,000 nodes | Cluster size |
| **Recovery time** | <30 sec | Failover test |

### Acquisition Readiness

| Criterion | Target | How to Verify |
|-----------|--------|----------------|
| **Test coverage** | >80% | `go test -cover` |
| **Documentation** | Complete | All APIs documented |
| **Security audit** | Passed | Third-party audit |
| **Demo** | Working | Live demo for Nebius |

---

## Next Steps

1. **Review this design** with engineering team
2. **Set up dev environment** - GPU cluster for testing
3. **Start Phase 1** - Implement API server
4. **Weekly reviews** - Track progress against roadmap

**Status:** Design complete, ready to begin implementation
**Owner:** Distinguished/Staff Engineer
**Review:** Weekly technical design reviews
