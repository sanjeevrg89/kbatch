# QuantumHPC - Architecture

## Overview

QuantumHPC is a **universal HPC-to-Kubernetes translation layer** that enables running existing HPC scripts on any Kubernetes cluster without modification. It automatically parses Slurm, LSF, PBS, and Grid Engine scripts and translates them to Kubernetes-native resources.

---

## Code Metrics (2025-02-05)

```
+---------------------------------------------------------------+
|              QUANTUMHPC CODEBASE                              |
+---------------------------------------------------------------+
|  Total Go Code:        253,794 lines                          |
|  Go Files:             261 files                              |
|  Packages:             45+ packages                           |
|  CLI Commands:         8 entry points                         |
+---------------------------------------------------------------+

+--------------------------------------+--------------------------+
|  CATEGORY                            |  LINES                   |
+--------------------------------------+--------------------------+
|  HPC Parsers (Slurm/LSF/PBS/GE)      |  ~4,000 lines            |
|  Framework Translators (13)          |  ~5,000 lines            |
|  Scheduler Registry (4 backends)      |  ~8,000 lines            |
|  Cloud Providers (6)                  |  ~15,000 lines           |
|  QuantumLink Framework               |  ~12,000 lines           |
|  QuantumSlurm Bridge                 |  ~3,000 lines            |
|  Agent & Control Plane               |  ~10,000 lines           |
|  Enterprise Features                  |  ~8,000 lines            |
+--------------------------------------+--------------------------+
```

---

## System Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                     USER LAYER                                  │
│  Existing HPC Scripts (Slurm/LSF/PBS/Grid Engine)              │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│                     QUANTUM CLI                                  │
│  quantum submit | queue | logs | cancel                        │
│  sbatch | squeue | scancel (Slurm compatibility)               │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│                   PARSER LAYER                                  │
│  Auto-detect HPC scheduler & parse directives                   │
│  ┌─────────┬─────────┬─────────┬──────────────┐               │
│  │ Slurm   │ LSF     │ PBS     │ Grid Engine  │               │
│  └─────────┴─────────┴─────────┴──────────────┘               │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│                 TRANSLATOR LAYER                                │
│  Convert HPC jobs to Kubernetes-native workloads                │
│  ┌──────────┬──────────┬──────────┬──────────────┐             │
│  │ PyTorch  │ TensorF. │ Ray      │ MPI          │             │
│  │ Spark    │ Dask     │ JAX      │ vLLM         │             │
│  │ DeepSpd  │ Horovod  │ Kubeflow │ Inference    │             │
│  └──────────┴──────────┴──────────┴──────────────┘             │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│               QUANTUMLINK SCHEDULER REGISTRY                    │
│  Intelligent routing based on job size & requirements           │
│  ┌────────────────────────────────────────────────┐            │
│  │  Job Size Analysis:                            │            │
│  │  • Small (< 4 GPUs)    → Kubernetes Native    │            │
│  │  • Medium (4-32 GPUs)  → Kueue                │            │
│  │  • Large (32-256 GPUs) → QuantumSlurm         │            │
│  └────────────────────────────────────────────────┘            │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│                   KUBERNETES LAYER                               │
│  EKS | AKS | GKE | Oracle | CoreWeave | Crusoe                  │
│  • Karpenter Auto-scaling (0-N nodes)                          │
│  • Training Operator (PyTorchJob, TFJob, etc.)                  │
│  • Kueue (Gang scheduling, quota, priority)                     │
└─────────────────────────────────────────────────────────────────┘
```

---

## Components

### 1. CLI Commands (8 Entry Points)

| Command | Purpose | Location |
|---------|---------|----------|
| **quantum** | Main CLI - submit, queue, logs, cancel | `cmd/quantum/` |
| **quantum-agent** | Multi-cluster GPU orchestration | `cmd/quantum-agent/` |
| **api-server** | REST API service | `cmd/api-server/` |
| **simulation** | QuantumLink performance simulation | `cmd/simulation/` |
| **status-sync** | State synchronization service | `cmd/status-sync/` |
| **webhook** | Webhook handler | `cmd/webhook/` |
| **cloud-compare** | Cloud provider comparison | `cmd/cloud-compare/` |
| **agent** | Cluster agent | `cmd/agent/` |

### 2. HPC Parsers (4 Schedulers)

| Parser | Location | Directives |
|--------|----------|------------|
| **Slurm** | `pkg/slurm/` | `#SBATCH` |
| **LSF** | `pkg/parser/lsf.go` | `#BSUB` |
| **PBS** | `pkg/parser/pbs.go` | `#PBS` |
| **Grid Engine** | `pkg/parser/gridengine.go` | `#$` |

### 3. Framework Translators (13)

| Framework | Location | Command |
|-----------|----------|---------|
| PyTorch | `pkg/translate/pytorch.go` | `torch` |
| TensorFlow | `pkg/translate/tensorflow.go` | `tf` |
| Ray | `pkg/translate/ray.go` | `ray start` |
| MPI | `pkg/translate/mpi.go` | `mpirun` |
| Spark | `pkg/translate/spark.go` | `spark-submit` |
| Dask | `pkg/translate/dask.go` | `dask` |
| JAX | `pkg/translate/jax.go` | `python -m jax` |
| vLLM | `pkg/translate/vllm.go` | `vllm serve` |
| DeepSpeed | `pkg/translate/deepspeed.go` | `deepspeed` |
| Horovod | `pkg/translate/horovod.go` | `horovodrun` |
| Kubeflow | `pkg/translate/kubeflow.go` | `mpiexec` |
| Elastic | `pkg/translate/elastic.go` | `elastic train` |
| Inference | `pkg/translate/inference.go` | custom |

### 4. Scheduler Backends

| Scheduler | Use Case | GPU Range | Location |
|-----------|----------|-----------|----------|
| **Kubernetes Native** | Small jobs, inference | < 4 GPUs | `pkg/quantumlink/scheduler/kubernetes_scheduler.go` |
| **Kueue** | Gang scheduling, medium jobs | 4-32 GPUs | `pkg/quantumlink/scheduler/kueue_scheduler.go` |
| **QuantumSlurm** | Topology-aware, large jobs | 32-256 GPUs | `pkg/quantumlink/scheduler/quantumslurm_scheduler.go` |
| **Volcano** | Alternative gang scheduling | Any | `pkg/scheduler/volcano/` |

### 5. Cloud Providers (6+)

| Cloud | Provider | Location |
|-------|----------|----------|
| AWS | `pkg/cloud/aws/` | EKS + Karpenter + FSx + EFA |
| Azure | `pkg/cloud/azure/` | AKS + NetApp + InfiniBand |
| GCP | `pkg/cloud/gcp/` | GKE + Filestore + GVNic |
| Oracle | `pkg/cloud/oracle/` | OCI support |
| CoreWeave | `pkg/cloud/coreweave/` | Hyperconverged |
| Crusoe | `pkg/cloud/crusoe/` | Green cloud |

### 6. QuantumLink Framework

**Location:** `pkg/quantumlink/`

QuantumLink is the distributed scheduling framework that enables:

- **Multi-Scheduler Registry** - Intelligent backend selection
- **State Synchronization** - Cross-cluster coordination
- **Topology Awareness** - NVLink, NVSwitch, NUMA, RDMA optimization
- **Performance Simulation** - Real-world testing framework

```
pkg/quantumlink/
├── scheduler/
│   ├── registry.go           # Scheduler selection logic
│   ├── kubernetes_scheduler.go
│   ├── kueue_scheduler.go
│   ├── quantumslurm_scheduler.go
│   └── jobset_scheduler.go
├── sync/                     # State synchronization
├── topology/                 # Topology-aware scheduling
├── translator/               # Workload translation
├── testing/                  # Simulation framework
└── proto/                    # Protocol buffers
```

### 7. QuantumSlurm Bridge

**Location:** `pkg/quantumslurm/`

Full Slurm compatibility layer that:
- Translates Slurm protocols to Kubernetes
- Supports native Slurm commands
- Provides gang scheduling
- Maintains Slurm job semantics

---

## Data Flow

### Job Submission Flow

```
1. USER submits script
   └─> quantum submit train.sh

2. PARSER detects HPC scheduler
   └─> Slurm (#SBATCH) | LSF (#BSUB) | PBS (#PBS) | GE (#$)

3. EXTRACT job requirements
   └─> GPUs, nodes, memory, time, directives

4. DETECT framework type
   └─> PyTorch | TensorFlow | Ray | MPI | Spark | Dask | ...

5. TRANSLATE to Kubernetes workload
   └─> PyTorchJob | TFJob | RayCluster | MPIJob | ...

6. SCHEDULER REGISTRY routes job
   └─> Small → K8s Native
       Medium → Kueue (gang scheduling)
       Large → QuantumSlurm (topology-aware)

7. KUBERNETES executes
   └─> Karpenter provisions nodes (if needed)
       Training Operator schedules pods
       Job runs on GPU nodes

8. TRACK & MONITOR
   └─> quantum queue (status)
       quantum logs <job-id> (output)
```

---

## Deployment Model

### Per-Cloud Deployment

QuantumHPC is **NOT** cross-cloud compute federation. Each deployment is to a single cloud:

```
Customer chooses: AWS OR Azure OR GCP OR Oracle OR CoreWeave
                     ↓
        One-time cluster provisioning (20-25 min)
                     ↓
        Cluster runs 24/7 with auto-scaling
                     ↓
        Jobs submit in seconds, GPUs scale 0→N in 2-3 min
```

### Cluster Architecture

```
┌─────────────────────────────────────────────────────────┐
│                   KUBERNETES CLUSTER                     │
│  (EKS | AKS | GKE | OCI | CoreWeave)                    │
├─────────────────────────────────────────────────────────┤
│  CONTROL PLANE (Managed by Cloud)                        │
│  ┌───────────────────────────────────────────┐          │
│  │ API Server | Scheduler | Controller | ETCD │          │
│  └───────────────────────────────────────────┘          │
├─────────────────────────────────────────────────────────┤
│  SYSTEM NODES (2-4 nodes, ~$200/month)                  │
│  ┌───────────────────────────────────────────┐          │
│  │ Kueue | Training Operator | Karpenter     │          │
│  │ Prometheus | Grafana | Logging           │          │
│  └───────────────────────────────────────────┘          │
├─────────────────────────────────────────────────────────┤
│  GPU NODES (Auto-scale 0→N)                             │
│  ┌───────────────────────────────────────────┐          │
│  │ p4d.24xlarge (8x A100)                    │          │
│  │ p5.48xlarge (8x H100)                     │          │
│  │ ND96asr_v4 (Azure A100)                   │          │
│  │ a3-highgpu-8g (GCP A100)                  │          │
│  └───────────────────────────────────────────┘          │
└─────────────────────────────────────────────────────────┘
```

---

## Performance

### Scheduling Latency

| Metric | Result | World-Class Benchmark |
|--------|--------|----------------------|
| **Avg Submission Latency** | **3.78 ms** | < 10 ms ✓ |
| **P99 Latency** | **~5 ms** | < 100 ms ✓ |
| **Throughput** | **264K jobs/sec** | 10K jobs/sec ✓ |
| **Scale** | **100K nodes** | 100K nodes ✓ |

See `docs/BENCHMARK_ANALYSIS.md` for detailed performance analysis.

### Instance Coverage

| GPU | Memory | AWS | Azure | GCP | Use Case |
|-----|--------|-----|-------|-----|----------|
| H100 | 80GB | p5.48xlarge | ND96isr H100 v5 | a3-highgpu-8g | LLM training |
| A100 80GB | 80GB | p4de.24xlarge | ND96asr v4 | - | Large model training |
| A100 40GB | 40GB | p4d.24xlarge | NC96ads A100 v4 | a2-highgpu-8g | Distributed training |
| A10G | 24GB | g5.48xlarge | - | - | Inference |
| L4 | 24GB | g6.xlarge | - | g2-standard-4 | Latest inference |

---

## Cost Optimization

### Auto-Scaling Strategy

```yaml
Idle State:
  GPU nodes: 0
  CPU nodes: 0
  System nodes: 2-4
  Cost: ~$200/month

Job Submitted:
  Karpenter provisions nodes: 2-3 minutes
  Job starts on GPU nodes

Job Completed:
  Karpenter waits 5 minutes
  Terminates GPU nodes
  Cost: Back to ~$200/month
```

### Storage Optimization

```yaml
Active Training:
  FSx for Lustre: $0.14/GB-month
  1.2 TB: $168/month

Archived Data:
  S3: $0.023/GB-month
  1.2 TB: $28/month
  Savings: 83%
```

---

## Network Architecture

### AWS (EFA)
- 400 Gbps EFA
- RDMA over Ethernet
- Sub-2μs latency
- 8x A100 GPUs with NVLink (600 GB/s)

### Azure (InfiniBand)
- 200 Gbps InfiniBand
- RDMA support
- Sub-2μs latency
- 8x A100 GPUs with NVLink

### GCP (GPUDirect)
- 200 Gbps networking
- GPUDirect RDMA
- Google's network fabric
- 8x A100 GPUs with NVLink

---

## Key Features

| Feature | Description |
|---------|-------------|
| **Zero-YAML Migration** | Existing HPC scripts work unchanged |
| **Multi-Scheduler** | Best scheduler per job type |
| **Multi-Cloud** | AWS, Azure, GCP, Oracle, CoreWeave, Crusoe |
| **Topology Aware** | NVLink, NVSwitch, NUMA, RDMA optimization |
| **Auto-Scaling** | 0-N node scaling with Karpenter |
| **Cost Optimized** | 40-60% savings via intelligent scheduling |
| **Enterprise Ready** | RBAC, audit logging, monitoring |

---

## Documentation

- [README.md](README.md) - Project overview
- [QUICKSTART.md](QUICKSTART.md) - 5-minute quick start
- [TROUBLESHOOTING.md](TROUBLESHOOTING.md) - Common issues and solutions
- [DEPLOYMENT-GUIDE.md](DEPLOYMENT-GUIDE.md) - Production deployment
- [docs/BENCHMARK_ANALYSIS.md](docs/BENCHMARK_ANALYSIS.md) - Performance analysis
- [CONTRIBUTING.md](CONTRIBUTING.md) - Contribution guidelines

---

*Last Updated: 2025-02-05*
*Status: Production Ready*
