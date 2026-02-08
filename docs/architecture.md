# QuantumHPC Architecture

> **Version:** 1.0.0
> **Last Updated:** 2025-02-07
> **Status:** Stable

---

## Table of Contents

- [System Overview](#system-overview)
- [Core Components](#core-components)
- [Data Flow](#data-flow)
- [Scheduler Integration](#scheduler-integration)
- [Multi-Cloud Architecture](#multi-cloud-architecture)
- [Security Model](#security-model)
- [Scalability Design](#scalability-design)
- [Failure Recovery](#failure-recovery)

---

## System Overview

QuantumHPC is designed as a **cloud-native, microservices-based** scheduling platform that translates traditional HPC workloads into Kubernetes-native resources while providing intelligent routing across multiple schedulers and cloud providers.

### Design Principles

| Principle | Description |
|-----------|-------------|
| **Zero Migration Friction** | Existing HPC scripts work without modification |
| **Scheduler Agnostic** | Pluggable scheduler backend with intelligent routing |
| **Cloud Native** | Built on Kubernetes primitives and CRDs |
| **Multi-Cloud** | Unified API across all major cloud providers |
| **Enterprise Ready** | Security, observability, and compliance built-in |
| **Extensible** | Plugin architecture for custom schedulers and translators |

### Technology Stack

```
┌─────────────────────────────────────────────────────────────────────────┐
│                           Technology Stack                              │
├─────────────────────────────────────────────────────────────────────────┤
│  Control Plane     │ Kubernetes 1.28+, etcd, CRDs                      │
│  Data Plane        │ Containerd, CRI-O, GPU Drivers (NVIDIA, AMD)      │
│  Service Mesh      │ Istio, Linkerd (optional)                         │
│  Observability    │ Prometheus, Grafana, Loki, Tempo                   │
│  Storage           │ CSI drivers, PVC, S3, GCS, Azure Blob            │
│  Networking       │ CNI (Calico, Cilium, Flannel), SR-IOV, RDMA       │
│  Security         │ cert-manager, Vault, OPA (optional)               │
└─────────────────────────────────────────────────────────────────────────┘
```

---

## Core Components

### 1. CLI Gateway (`cmd/quantum`)

The primary user interface for job submission and management.

```go
// User submits: quantum submit job.sh
↓
// Parser Detection
pkg/parser/slurm.Parse(script)  // Detects #SBATCH
pkg/parser/lsf.Parse(script)     // Detects #BSUB
pkg/parser/pbs.Parse(script)     // Detects #PBS
pkg/parser/ge.Parse(script)      // Detects #QSUB
↓
// Framework Translation
pkg/translate/pytorch.Translate(job)  // Detects torch
pkg/translate/tensorflow.Translate(job) // Detects tf
// ... 11 more translators
↓
// Scheduler Routing
pkg/scheduler/registry.Route(job)  // Selects best scheduler
↓
// Cloud Placement (optional)
pkg/cloud/aws.Submit(job)     // AWS EKS/Batch
pkg/cloud/azure.Submit(job)   // Azure AKS/Batch
pkg/cloud/gcp.Submit(job)     // GCP GKE/Batch
```

**Key Responsibilities:**
- Parse HPC scripts and extract resource requirements
- Detect ML/DL frameworks automatically
- Route jobs to appropriate scheduler backend
- Handle multi-cloud submission
- Manage job lifecycle (submit, list, logs, cancel)

---

### 2. Scheduler Registry (`pkg/scheduler/`)

Intelligent routing layer that selects the optimal scheduler based on job characteristics.

#### Routing Decision Tree

```
Job Submission
       │
       ▼
┌──────────────────────┐
│ Has Gang Scheduling? │
│ (MPI, distributed)  │
└──────────┬───────────┘
           │ Yes
           ▼
    ┌─────────────┐
    │  Volcano    │
    └─────────────┘

           │ No
           ▼
┌──────────────────────┐
│ Requires Multi-Cluster│
│ or Quota Management? │
└──────────┬───────────┘
           │ Yes
           ▼
    ┌─────────────┐
    │   Kueue     │
    └─────────────┘

           │ No
           ▼
┌──────────────────────┐
│ Large Batch (>1000)  │
│ or Tight Coupling?   │
└──────────┬───────────┘
           │ Yes
           ▼
    ┌─────────────┐
    │QuantumSlurm │
    └─────────────┘

           │ No
           ▼
    ┌─────────────┐
    │  K8s Native │
    └─────────────┘
```

#### Configuration

```yaml
# config/scheduler-registry.yaml
apiVersion: quantumhpc.io/v1alpha1
kind: SchedulerRegistry
metadata:
  name: default
spec:
  defaultScheduler: kubernetes-native
  routingPolicy:
    - name: gang-scheduling
      scheduler: volcano
      matchExpressions:
        - key: quantumhpc.io/require-gang-scheduling
          operator: Exists
    - name: multi-cluster
      scheduler: kueue
      matchExpressions:
        - key: quantumhpc.io/require-multi-cluster
          operator: Exists
    - name: large-batch
      scheduler: quantumslurm
      matchExpressions:
        - key: quantumhpc.io/job-size
          operator: In
          values: ["large", "xlarge"]
```

---

### 3. State Synchronization (`pkg/orchestration/`)

Bi-directional synchronization between orchestrators and the central database.

```
┌─────────────────────────────────────────────────────────────────────────┐
│                        State Sync Controller                            │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  ┌─────────────┐     ┌─────────────┐     ┌─────────────┐              │
│  │   Slurm     │     │   Volcano   │     │    Kueue    │              │
│  │  Cluster    │     │   Cluster   │     │   Cluster   │              │
│  └──────┬──────┘     └──────┬──────┘     └──────┬──────┘              │
│         │                   │                   │                      │
│         └───────────────────┼───────────────────┘                      │
│                             │                                          │
│                    ┌────────▼────────┐                               │
│                    │ State Syncer     │                               │
│                    │ - Job Status     │                               │
│                    │ - Node Info      │                               │
│                    │ - Resource Usage │                               │
│                    └────────┬────────┘                               │
│                             │                                          │
│                    ┌────────▼────────┐                               │
│                    │  PostgreSQL DB   │                               │
│                    │  - Jobs          │                               │
│                    │  - Nodes         │                               │
│                    │  - Metrics       │                               │
│                    └─────────────────┘                               │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────┘
```

#### Conflict Resolution

When state conflicts are detected:

1. **Timestamp Comparison**: Most recent update wins
2. **Source Priority**: Human > API > Scheduler > Agent
3. **Merge Strategy**: Non-overlapping fields are merged
4. **Audit Trail**: All conflicts logged with resolution

---

### 4. Topology Manager (`pkg/scheduler/topology/`)

Hardware-aware scheduling for optimal performance.

#### Topology Levels

```
┌─────────────────────────────────────────────────────────────┐
│                       Data Center                            │
│  ┌───────────────────────────────────────────────────────┐  │
│  │                      Rack                              │  │
│  │  ┌────────────────────────────────────────────────┐  │  │
│  │  │                    Node                        │  │  │
│  │  │  ┌─────────┐  ┌─────────┐  ┌─────────┐     │  │  │
│  │  │  │ GPU 0   │  │ GPU 1   │  │ GPU 2   │     │  │  │
│  │  │  │ NVLink──│──│NVLink---│──│NVLink   │     │  │  │
│  │  │  └────┬────┘  └────┬────┘  └────┬────┘     │  │  │
│  │  │       └─────────┴─────────┘              │  │  │
│  │  │              NVSwitch                   │  │  │
│  │  └────────────────────────────────────────┘  │  │
│  └────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────┘
```

#### Placement Policies

| Policy | Description | Use Case |
|--------|-------------|----------|
| **NVLink-First** | Prefer GPUs with NVLink | Distributed training |
| **NUMA-Local** | Keep CPU-GPU on same NUMA node | Low-latency inference |
| **Rack-Local** | Keep pods in same rack | HPC tightly-coupled jobs |
| **Spread** | Distribute across failure domains | High availability |

---

## Scheduler Integration

### Volcano Integration

```yaml
apiVersion: batch.volcano.sh/v1alpha1
kind: Job
metadata:
  name: distributed-training
  annotations:
    quantumhpc.io/original-script: sbatch://job-12345
spec:
  minAvailable: 4
  schedulerName: volcano
  policies:
    - event: PodEvicted
      action: RestartJob
  tasks:
    - replicas: 4
      name: worker
      template:
        spec:
          containers:
          - name: trainer
            image: pytorch:latest
            resources:
              requests:
                nvidia.com/gpu: 4
```

### Kueue Integration

```yaml
apiVersion: kueue.x-k8s.io/v1beta1
kind: LocalQueue
metadata:
  name: training-jobs
  namespace: default
spec:
  clusterQueue: gpu-cluster
  stopPolicy: None
```

### QuantumSlurm Integration

```yaml
apiVersion: quantumhpc.io/v1alpha1
kind: SlurmJob
metadata:
  name: hpc-simulation
spec:
  cluster: "slurm-prod"
  partition: "gpu"
  nodes: 100
  tasksPerNode: 8
  exclusive: true
```

---

## Multi-Cloud Architecture

### Unified Cloud Interface

```go
type CloudProvider interface {
    // Submit a job to the cloud
    Submit(ctx context.Context, job *Job) (*JobStatus, error)

    // Get job status
    GetStatus(ctx context.Context, jobID string) (*JobStatus, error)

    // Cancel a job
    Cancel(ctx context.Context, jobID string) error

    // Get available resources
    GetResources(ctx context.Context) (*ResourceInfo, error)
}
```

### Provider Implementations

| Provider | Implementation | Features |
|----------|----------------|----------|
| **AWS** | `pkg/cloud/aws/` | EKS, Batch, Spot, Fargate |
| **Azure** | `pkg/cloud/azure/` | AKS, Batch VMs, Spot |
| **GCP** | `pkg/cloud/gcp/` | GKE, Preemptible, Batch |
| **CoreWeave** | `pkg/cloud/coreweave/` | Specialized GPU instances |
| **Crusoe** | `pkg/cloud/crusoe/` | Cost-optimized compute |
| **Lambda** | `pkg/cloud/lambda/` | High-performance GPU |
| **Oracle** | `pkg/cloud/oracle/` | OCI, flexible shapes |

### Cloud Cost Optimization

```yaml
# config/cost-optimizer.yaml
apiVersion: quantumhpc.io/v1alpha1
kind: CostOptimizer
spec:
  strategy: lowest-cost
  constraints:
    - maxSpotInstancePercentage: 80
    - preferredRegions: ["us-west-2", "us-east-1"]
  fallbackPolicy:
    - spot
    - on-demand
```

---

## Security Model

### Authentication Flow

```
┌─────────┐     Token      ┌─────────────┐     Validate      ┌───────────┐
│   CLI   │───────────────▶│ API Gateway │──────────────────▶│  JWT      │
│         │                 │             │                   │ Provider  │
└─────────┘                 └─────────────┘                   └───────────┘
     │                           │                                 │
     │                           ▼                                 ▼
     │                    ┌─────────────┐                   ┌───────────┐
     │                    │ RBAC Engine │                   │User Store │
     │                    └─────────────┘                   └───────────┘
     │                           │
     ▼                           ▼
┌─────────┐              ┌─────────────┐
│  K8s    │              │   Audit     │
│  API    │              │   Logger    │
└─────────┘              └─────────────┘
```

### Authorization Model

```yaml
# Role Definitions
apiVersion: quantumhpc.io/v1alpha1
kind: Role
metadata:
  name: operator
rules:
  - apiGroups: ["quantumhpc.io"]
    resources: ["jobs", "quotas", "schedulers"]
    verbs: ["get", "list", "create", "update", "delete"]
  - apiGroups: [""]
    resources: ["pods", "configmaps"]
    verbs: ["get", "list", "watch"]
```

### Audit Trail

Every action is logged with:
- Timestamp (UTC)
- User identity
- Action performed
- Resource affected
- IP address
- Result (success/failure)
- Hash chain entry for tamper detection

---

## Scalability Design

### Performance Targets

| Metric | Target | Current |
|--------|--------|---------|
| Job Submission Latency | < 5ms p99 | 3.78ms |
| Throughput | 100K jobs/sec | 264K theoretical |
| Cluster Size | 100K nodes | Tested to 10K |
| Scheduler Decisions | < 1ms | < 500μs |
| API Response Time | < 50ms p99 | 32ms |

### Horizontal Scaling

```
┌─────────────────────────────────────────────────────────┐
│                  Load Balancer                          │
│  (NGINX, Envoy, or Cloud LB)                            │
└───────────────────────┬─────────────────────────────────┘
                        │
        ┌───────────────┼───────────────┐
        │               │               │
┌───────▼───────┐ ┌────▼────┐ ┌───────▼───────┐
│   API Pod 1   │ │ API Pod 2│  │ API Pod N    │
│   (Gateway)   │ │(Gateway) │  │  (Gateway)   │
└───────┬───────┘ └────┬────┘ └───────┬───────┘
        │               │               │
        └───────────────┼───────────────┘
                        │
            ┌───────────▼────────────┐
            │   Shared PostgreSQL    │
            │   (or distributed DB)   │
            └────────────────────────┘
```

### State Management

- **Hot Data**: Redis cache for recent job status
- **Warm Data**: PostgreSQL for job history and configuration
- **Cold Data**: S3/GCS for archived logs and metrics

---

## Failure Recovery

### Component Failure Handling

| Component | Failure Mode | Recovery Strategy |
|-----------|--------------|-------------------|
| **API Gateway** | Crash | K8s restarts, stateless |
| **Scheduler** | Crash | Reconcile from DB state |
| **State Syncer** | Network | Exponential backoff, queue |
| **Database** | Outage | Read-only mode, cached data |
| **Cloud Provider** | API Error | Retry with fallback provider |

### High Availability Setup

```yaml
# config/ha.yaml
apiVersion: quantumhpc.io/v1alpha1
kind: HighAvailabilityConfig
metadata:
  name: ha-config
spec:
  replicas: 3
  podDisruptionBudget:
    minAvailable: 2
  database:
    primary: pg-0
    standbys: [pg-1, pg-2]
  etcd:
    clusterSize: 3
    quorum: 2
```

---

## Monitoring and Observability

### Key Metrics

```prometheus
# Job Metrics
quantumhpc_jobs_submitted_total{scheduler="volcano"}
quantumhpc_jobs_completed_total{status="success"}
quantumhpc_jobs_duration_seconds{quantile="0.99"}

# Scheduler Metrics
quantumhpc_scheduler_decision_duration_seconds
quantumhpc_scheduler_queue_depth
quantumhpc_scheduler_routing_decision{from="slurm", to="volcano"}

# Resource Metrics
quantumhpc_gpu_utilization{node="gpu-001"}
quantumhpc_nvlink_bandwidth_utilization
quantumhpc_numa_locality_ratio

# Cloud Provider Metrics
quantumhpc_cloud_api_requests_total{provider="aws", status="success"}
quantumhpc_cloud_cost_per_hour{provider="aws", instance="p4d.24xlarge"}
```

### Alerting Rules

```yaml
# config/alerts.yaml
groups:
  - name: quantumhpc-critical
    rules:
      - alert: HighJobFailureRate
        expr: rate(quantumhpc_jobs_failed_total[5m]) > 0.05
        annotations:
          summary: "Job failure rate above 5%"

      - alert: SchedulerDeadlock
        expr: quantumhpc_scheduler_queue_depth == 0
        for: 5m
        annotations:
          summary: "No jobs being scheduled"
```

---

## Next Steps

- [Deployment Guide](deployment.md)
- [Configuration Reference](configuration.md)
- [Troubleshooting](troubleshooting.md)
- [API Documentation](api/api-reference.md)
