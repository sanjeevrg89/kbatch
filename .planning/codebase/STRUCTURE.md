# Codebase Structure

**Analysis Date:** 2026-02-22

## Directory Layout

```
quantumhpc/
├── cmd/                     # Command-line entry points
│   ├── api-server/         # REST API server
│   ├── cloud-compare/      # Cloud cost comparison tool
│   ├── meta-scheduler/     # Advanced scheduling service
│   ├── quantum/            # Main CLI (quantum, sbatch, squeue)
│   ├── quantum-agent/      # Node-level agent
│   ├── simulation/         # Workload simulator
│   ├── status-sync/        # Multi-cluster status synchronization
│   ├── symphony2k8s/       # Symphony to K8s translator
│   └── translator/         # Job format translator
├── pkg/                    # Core packages and business logic
│   ├── api/                # API definitions and clients
│   ├── audit/              # Audit logging
│   ├── cloud/              # Cloud provider abstractions
│   │   ├── aws/            # AWS-specific implementations
│   │   ├── azure/         # Azure-specific implementations
│   │   ├── gcp/            # GCP-specific implementations
│   │   └── unified/       # Unified cloud interface
│   ├── config/             # Configuration management
│   ├── controllers/        # Kubernetes controllers
│   ├── jobs/               # Job tracking and lifecycle
│   ├── k8s/                # Kubernetes utilities
│   ├── metrics/            # Metrics and monitoring
│   ├── orchestration/      # Job orchestration logic
│   ├── parser/             # Script parsers
│   ├── quantumlink/        # Quantum computing integration
│   ├── registry/           # Resource registry
│   ├── relay/              # Message relay
│   ├── scheduler/          # Scheduling implementations
│   │   ├── advanced/       # Advanced scheduling features
│   │   ├── meta/           # Meta-scheduler
│   │   └── multikueue/     # Multi-cluster support
│   ├── security/           # Security and authorization
│   ├── slurm/              # Slurm compatibility
│   ├── sunk/               # SUNK integration
│   ├── symphony/           # Symphony integration
│   ├── translate/          # Job translation
│   ├── validate/           # Validation utilities
│   └── workflows/          # Workflow management
├── infrastructure/         # Infrastructure as Code
│   ├── aws/                # AWS infrastructure
│   ├── azure/             # Azure infrastructure
│   ├── backup/             # Backup configurations
│   ├── cilium/            # Cilium CNI
│   ├── clusters/           # Cluster configurations
│   ├── control-plane-gke/  # GKE control plane
│   ├── database/           # Database configurations
│   ├── dr/                # Disaster recovery
│   ├── foundation/         # Foundation services
│   ├── gcp/                # GCP infrastructure
│   ├── management/         # Management cluster
│   ├── monitoring/         # Monitoring stack
│   ├── oracle/            # Oracle Cloud
│   ├── production/         # Production environments
│   └── ...                # Other cloud providers
├── deploy/                 # Deployment artifacts
│   ├── container/          # Container configurations
│   ├── crds/              # Custom Resource Definitions
│   ├── grafana/           # Grafana dashboards
│   ├── helm/              # Helm charts
│   ├── kubernetes/        # Kubernetes manifests
│   ├── monitoring/        # Monitoring configurations
│   ├── partners/          # Partner integrations
│   ├── rbac/              # Role-based access control
│   └── webhook/           # Webhook configurations
├── k8s/                   # Kubernetes-specific configurations
│   ├── audit/             # Audit configurations
│   ├── monitoring/        # Monitoring configs
│   ├── rbac/              # RBAC configurations
│   └── sla/               # SLA configurations
├── sdk/                   # SDK and client libraries
│   ├── go/                # Go SDK
│   └── python/            # Python SDK
├── test/                  # Test suites
│   ├── benchmark/         # Performance benchmarks
│   ├── chaos/             # Chaos engineering
│   ├── e2e/               # End-to-end tests
│   ├── integration/       # Integration tests
│   ├── loadtest/          # Load testing
│   ├── pilot/             # Pilot programs
│   └── testutil/          # Test utilities
├── web/                   # Web UI components
├── website/               # Marketing and documentation website
├── docs/                  # Documentation
├── examples/              # Usage examples
└── scripts/               # Utility scripts
```

## Directory Purposes

**cmd/**: Contains all binary entry points. Each directory is a separate Go application with its own main.go. Clean separation of concerns between different services.

**pkg/**: Core library packages shared across all services. No circular dependencies. Well-defined interfaces between packages.

**infrastructure/**: Terraform configurations for provisioning cloud resources across providers. Versioned with infrastructure-as-code principles.

**deploy/**: All deployment artifacts including Helm charts, Kubernetes manifests, and configurations for different environments.

**k8s/**: Kubernetes-specific configurations that aren't part of the core application but are needed for cluster setup.

**sdk/**: Client libraries for integrating with QuantumHPC from other applications. Separate Go and Python SDKs.

**test/**: Comprehensive test suite organized by testing strategy. Includes performance, chaos engineering, and end-to-end tests.

**web/**: Frontend components if applicable. React/Vue components for web interface.

**docs/**: All documentation including user guides, API references, and architecture docs.

**examples/**: Real-world usage examples and templates for common scenarios.

## Key File Locations

**Entry Points:**
- `cmd/quantum/main.go`: Main CLI entry point
- `cmd/api-server/main.go`: REST API server
- `cmd/meta-scheduler/main.go`: Advanced scheduler

**Configuration:**
- `go.mod`: Go module dependencies
- `Makefile`: Build and deployment automation
- `Dockerfile.*`: Container configurations

**Core Logic:**
- `pkg/orchestration/controller.go`: Job orchestration controller
- `pkg/scheduler/kueue.go`: Kueue scheduler implementation
- `pkg/translate/`: Job translators
- `pkg/parser/universal.go`: Script parser

**Testing:**
- `test/e2e/`: End-to-end test scenarios
- `test/integration/`: Integration tests
- `test/benchmark/`: Performance benchmarks

## Naming Conventions

**Files:**
- Go: `snake_case.go` (e.g., `job_tracker.go`)
- Configs: `camelCase.yaml` or `kebab-case.yaml`
- Tests: `snake_case_test.go`
- Binaries: lowercase (e.g., `quantum`, `sbatch`)

**Directories:**
- All lowercase with hyphens (e.g., `job-tracker`, `cloud-provider`)
- Test directories: `test/` prefix (e.g., `test-e2e`)

**Packages:**
- Go: `snake_case` (e.g., `jobtracker`)
- Interfaces: `*able` suffix (e.g., `Scheduler`)

**Variables:**
- Go: `camelCase` with exported functions capitalized
- Structs: PascalCase (e.g., `JobSpec`)
- Constants: PascalCase (e.g., `JobStatePending`)

## Where to Add New Code

**New Feature:**
- Primary code: `pkg/[feature]/`
- Tests: `test/[feature]/`
- CLI command: `cmd/quantum/` (for quantum CLI)
- Documentation: `docs/features/[feature].md`

**New Cloud Provider:**
- Implementation: `pkg/cloud/[provider]/`
- Infrastructure: `infrastructure/[provider]/`
- Deployment: `deploy/kubernetes/[provider]/`
- Examples: `examples/[provider]/`

**New Scheduler:**
- Interface: `pkg/scheduler/interfaces.go`
- Implementation: `pkg/scheduler/[name]/`
- Configuration: `pkg/config/scheduler.go`
- Tests: `test/integration/scheduler/[name]/`

**New Job Translator:**
- Implementation: `pkg/translate/[framework]/`
- Configuration: `pkg/config/translate.go`
- Tests: `test/integration/translate/[framework]/`

**New CRD:**
- Definition: `deploy/crds/[name]crd.yaml`
- Controller: `pkg/controllers/[name]/`
- RBAC: `deploy/rbac/[name]-rbac.yaml`

## Special Directories

**archive/**: Deprecated or archived code. Not actively maintained but preserved for reference.

**.github/workflows/**: CI/CD pipeline configurations for GitHub Actions.

**scripts/**: Utility scripts for development, deployment, and maintenance.

**web/**: Frontend source code if web UI is implemented.

**k8s/**: Kubernetes-specific configurations separate from core application.

**infrastructure/**: Terraform configurations for infrastructure provisioning.

---

*Structure analysis: 2026-02-22*