# Architecture

**Analysis Date:** 2026-02-22

## Pattern Overview

**Overall:** Multi-layered orchestrator with pluggable schedulers and cloud-agnostic design

**Key Characteristics:**
- Plugin-based architecture supporting multiple HPC schedulers (Slurm, LSF, PBS, Grid Engine)
- Kubernetes-native implementation using Kueue for workload orchestration
- Multi-cloud support with unified abstraction layer
- Meta-scheduler with intelligent workload routing
- Event-driven architecture with NATS messaging

## Layers

**API Layer (`cmd/`):**
- Purpose: CLI entry points and command processing
- Location: `cmd/`
- Contains: Main executable binaries (quantum, sbatch, squeue, etc.)
- Depends on: Core services, scheduler interfaces
- Used by: End users via CLI commands

**Core Services (`pkg/`):**
- Purpose: Business logic and coordination services
- Location: `pkg/`
- Contains: Job tracking, orchestration, translation, parsing
- Depends on: Scheduler interfaces, cloud providers, Kubernetes client
- Used by: API layer and schedulers

**Scheduler Abstractions (`pkg/scheduler/`):**
- Purpose: Unified scheduler interface implementation
- Location: `pkg/scheduler/`
- Contains: Kueue scheduler, meta-scheduler, multi-cluster support
- Depends on: Kubernetes API, core services
- Used by: Core services for job scheduling decisions

**Infrastructure Layer (`infrastructure/`):**
- Purpose: Cloud resource provisioning and management
- Location: `infrastructure/`
- Contains: Terraform configurations for AWS, Azure, GCP
- Depends on: Cloud provider APIs
- Used by: Deployment scripts and CI/CD

**Deployment Layer (`deploy/`, `k8s/`):**
- Purpose: Kubernetes manifests and deployment configurations
- Location: `deploy/`, `k8s/`
- Contains: Helm charts, CRDs, RBAC configurations
- Depends on: Kubernetes API, infrastructure layer
- Used by: Cluster administrators and CI/CD pipelines

## Data Flow

**Job Submission Flow:**

1. CLI (`cmd/quantum/main.go`) receives job submission
2. Universal parser (`pkg/parser/`) detects script format and parses directives
3. Core orchestrator (`pkg/orchestration/`) analyzes workload characteristics
4. Meta-scheduler (`pkg/scheduler/meta/`) selects optimal scheduling backend
5. Translator (`pkg/translate/`) converts to Kubernetes resources
6. Kueue scheduler (`pkg/scheduler/kueue.go`) submits to Kubernetes
7. Job tracker (`pkg/jobs/`) monitors execution state

**State Management:**
- Jobs tracked in Kubernetes Custom Resources (Workloads)
- State changes via Kubernetes events and controller reconciliation
- Cloud provider state tracked via provider-specific APIs
- Cross-cluster state synchronized via MultiKueue

## Key Abstractions

**Scheduler Interface:**
- Purpose: Unified interface for different scheduling backends
- Examples: `pkg/scheduler/types.go` - Scheduler interface definition
- Pattern: Interface segregation with concrete implementations

**Workload Translator:**
- Purpose: Converts HPC job specs to Kubernetes resources
- Examples: `pkg/translate/` - PyTorch, TensorFlow, Ray translators
- Pattern: Strategy pattern with workload-specific translators

**Cloud Provider Abstraction:**
- Purpose: Unified interface for multi-cloud operations
- Examples: `pkg/cloud/aws/`, `pkg/cloud/azure/`, `pkg/cloud/gcp/`
- Pattern: Factory pattern with provider-specific implementations

**Job Spec Parser:**
- Purpose: Universal parsing of HPC script formats
- Examples: `pkg/parser/` - Slurm, LSF, PBS, Grid Engine parsers
- Pattern: Template method pattern with format-specific implementations

## Entry Points

**CLI Entry Point (`cmd/quantum/main.go`):**
- Location: `cmd/quantum/main.go`
- Triggers: Job submission, queue management, job cancellation
- Responsibilities: CLI argument parsing, user interaction, error handling

**API Server (`cmd/api-server/`):**
- Location: `cmd/api-server/`
- Triggers: REST API requests
- Responsibilities: HTTP API for programmatic access

**Quantum Agent (`cmd/quantum-agent/`):**
- Location: `cmd/quantum-agent/`
- Triggers: Node-level operations
- Responsibilities: Node resource management, job execution

**Meta-Scheduler (`cmd/meta-scheduler/`):**
- Location: `cmd/meta-scheduler/`
- Triggers: Advanced scheduling decisions
- Responsibilities: Intelligent workload routing, optimization

## Error Handling

**Strategy:** Graceful degradation with clear user feedback

**Patterns:**
- Structured error types with context preservation
- Retries with exponential backoff for transient failures
- Circuit breakers for cloud provider outages
- Fallback schedulers when primary unavailable
- Detailed error messages with troubleshooting guidance

## Cross-Cutting Concerns

**Logging:** Structured logging with logrus, different levels for development/production
**Validation:** Comprehensive validation at parsing, scheduling, and submission stages
**Authentication:** RBAC with Kubernetes integration, cloud provider authentication
**Observability:** OpenTelemetry integration with metrics and tracing
**Security:**
- Pod security policies
- Network policies
- Secret management via Kubernetes Secrets
- Audit logging via `pkg/audit/`

---

*Architecture analysis: 2026-02-22*