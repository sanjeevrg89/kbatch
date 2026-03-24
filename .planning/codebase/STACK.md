# Technology Stack

**Analysis Date:** 2026-02-22

## Languages

**Primary:**
- Go 1.25.0 - Core language used throughout the codebase for all main components

**Secondary:**
- Docker - Containerization for all components
- Kubernetes YAML - Infrastructure as code for deployments

## Runtime

**Environment:**
- Go 1.25.0
- Container runtime (Docker)

**Package Manager:**
- Go modules
- Lockfile: go.sum (present)

## Frameworks

**Core:**
- Chi v5 - Web framework used in API server (`pkg/api`, `cmd/api-server`)

**Testing:**
- Go testing framework - Native unit testing
- Testify v1.11.1 - Assertion library (`github.com/stretchr/testify`)

**Build/Dev:**
- Cobra v1.10.1 - CLI application framework (`cmd/quantum`)
- Makefile - Build automation

## Key Dependencies

**Critical:**
- Kubernetes client-go v0.35.0 - Kubernetes API interactions
- gRPC v1.78.0 - High-performance RPC framework
- grpc-gateway v2.27.3 - gRPC to HTTP JSON proxy

**Infrastructure:**
- Chi v5.2.5 - HTTP routing for REST APIs
- Cobra v1.10.1 - CLI command structure

**Cloud Providers:**
- AWS SDK v2 v1.41.1 - AWS cloud integration
- Azure SDK for Go - Azure cloud integration
- Google Cloud Storage SDK v1.57.0 - GCP cloud integration
- Oracle Cloud SDK v65.106.1 - Oracle cloud integration

## Configuration

**Environment:**
- Environment variables (standard Go env var pattern)
- Configuration files via Go struct patterns

**Build:**
- go.mod for dependency management
- Dockerfile for container builds
- Makefile for build automation

## Platform Requirements

**Development:**
- Go 1.25.0+
- Docker
- Kubernetes cluster for testing

**Production:**
- Kubernetes cluster for deployment
- Multi-cloud support (AWS, Azure, GCP, Oracle)

## Observability

**Monitoring:**
- Prometheus client library - Metrics collection
- OpenTelemetry v1.39.0 - Distributed tracing
- Jaeger exporters - Trace data collection
- Logrus v1.9.3 - Structured logging

**Health Checks:**
- Built-in health check endpoints in API server

---

*Stack analysis: 2026-02-22*
```