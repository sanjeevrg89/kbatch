# QuantumHPC

<div align="center">

**Enterprise-Grade HPC Scheduling for Kubernetes**

[![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go)](https://go.dev/)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-1.28+-326ce5.svg?logo=kubernetes)](https://kubernetes.io/)
[![CI/CD](https://img.shields.io/badge/CI%2FCD-Passing-green.svg)](https://github.com/quantum/quantumhpc/actions)
[![codecov](https://codecov.io/gh/quantum/quantumhpc/branch/main/graph/badge.svg)](https://codecov.io/gh/quantum/quantumhpc)
[![Documentation](https://img.shields.io/badge/docs-latest-4fc6ff.svg)](https://docs.quantumhpc.io)
[![Slack](https://img.shields.io/badge/Slack-community-purple.svg)](https://quantumhpc.io/slack)

**Zero-friction HPC-to-Kubernetes scheduling with intelligent multi-cloud orchestration**

[Features](#-features) • [Quick Start](#-quick-start) • [Documentation](#-documentation) • [Architecture](#-architecture) • [Contributing](#contributing)

</div>

---

## 🎯 What is QuantumHPC?

**QuantumHPC** is a production-grade, cloud-native scheduler that bridges traditional HPC workloads with modern Kubernetes infrastructure. It enables seamless execution of Slurm, LSF, PBS, and Grid Engine jobs on Kubernetes clusters with intelligent multi-scheduler routing and topology-aware GPU scheduling.

---

## 🌟 Why QuantumHPC?

| Traditional HPC | Kubernetes | **QuantumHPC** |
|:----------------|:-----------|:----------------|
| Static allocation, manual provisioning | Pod-centric, generic scheduling | **HPC-aware with gang scheduling & topology optimization** |
| Single scheduler vendor lock-in | Basic scheduler, limited features | **Intelligent multi-scheduler routing** |
| On-premises only | Cloud-native but cloud-specific | **Hybrid & multi-cloud with unified API** |
| Manual scaling, operator overhead | HPA/VPA but HPC-unaware | **Topology-aware autoscaling for GPU workloads** |
| Basic monitoring | Native metrics limited | **Enterprise SLA monitoring & audit trails** |
| Weeks to provision | Minutes but complex YAML | **Submit existing scripts unchanged** |

---

## ✨ Key Features

### 🚀 Zero-Friction Migration
- **Zero-YAML Migration**: Your existing HPC scripts work unchanged
- **13 Framework Translators**: PyTorch, TensorFlow, Ray, MPI, Spark, Dask, JAX, vLLM, DeepSpeed, Horovod, Kubeflow, Elastic, Inference
- **4 HPC Parser Support**: Slurm, LSF, PBS, Grid Engine scripts translated automatically

### 🎯 Intelligent Multi-Scheduler Routing
| Scheduler | Best For | Key Features |
|-----------|----------|--------------|
| **Volcano** | Gang scheduling (distributed training, MPI) | Production-ready gang scheduling, fair sharing, task topology |
| **Kueue** | Multi-tenant, multi-cluster | MultiKueue (cross-cluster), fair sharing, quota management, priority/preemption |
| **QuantumSlurm** | Large-scale HPC, simulations, genomics | High-throughput batch (μs decisions), tightly-coupled jobs |
| **Kubernetes Native** | Batch, training, inference | Simple scheduling with Karpenter auto-scaling |

### 🌐 Multi-Cloud Orchestration
Unified workload management across:
- **AWS** (EKS, Batch, EC2 Spot) - `pkg/cloud/aws/`
- **Google Cloud** (GKE, Preemptible, Batch) - `pkg/cloud/gcp/`
- **Azure** (AKS, Batch VMs) - `pkg/cloud/azure/`
- **CoreWeave** (Specialized GPU) - `pkg/cloud/coreweave/`
- **Crusoe** (Cost-optimized) - `pkg/cloud/crusoe/`
- **Lambda Labs** (High-performance GPU) - `pkg/cloud/lambda/`
- **Oracle Cloud** (OCI) - `pkg/cloud/oracle/`

### 🧠 Topology-Aware Scheduling
- **NVLink/NVSwitch** - Optimal GPU interconnect for distributed training
- **NUMA Affinity** - CPU-memory optimization for latency-sensitive workloads
- **Rack-Aware Placement** - Low-latency network topology
- **PCIe Topology** - Device locality awareness

### 🔒 Enterprise Security
- **RBAC** with default roles (admin, operator, user, viewer)
- **JWT Authentication** for secure API access
- **Audit Logging** with tamper-evident hash chains
- **API Key Management** with automatic rotation
- **Secrets Management** integration

### 📊 Observability & SLA
- **SLA Monitoring** with real-time SLO tracking
- **Prometheus Metrics** out of the box
- **Grafana Dashboards** for cluster insights
- **Audit Trails** for compliance (SOC2, HIPAA ready)

---

## 🏗️ Architecture

```
┌────────────────────────────────────────────────────────────────────────────┐
│                              QuantumHPC                                   │
│                        Enterprise HPC Scheduling                            │
├────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  ┌─────────────┐  ┌──────────────┐  ┌─────────────────┐  ┌─────────────┐  │
│  │   CLI/UI    │  │   Scheduler  │  │   State Sync    │  │   Metrics   │  │
│  │  Gateway    │  │   Registry   │  │   Controller    │  │  & Audit    │  │
│  └──────┬──────┘  └──────┬───────┘  └────────┬────────┘  └──────┬──────┘  │
│         │                │                   │                  │          │
│  ┌──────▼────────────────▼───────────────────▼──────────────────▼──────────┐ │
│  │                   QuantumLink API Gateway                           │ │
│  │           (Translation, Routing, Auth, Orchestration)                │ │
│  └───────────────────────────────┬──────────────────────────────────────┘ │
│                                  │                                         │
│  ┌───────────┬───────────┬───────┴────┬───────────┬───────────┬──────────┐│
│  │           │           │             │           │           │          ││
│  ▼          ▼           ▼             ▼           ▼           ▼          ▼│
│ ┌─────┐  ┌─────┐   ┌─────────┐   ┌─────┐   ┌─────────┐  ┌─────────┐ │
│ │Vol  │  │Kueue│   │Slurm    │   │K8s  │   │ Cloud   │  │External │ │
│ │cano │  │     │   │Backend  │   │Native│  │ Manager  │  │Clusters │ │
│ └─────┘  └─────┘   └─────────┘   └─────┘   └─────────┘  └─────────┘ │
│                                                                              │
└────────────────────────────────────────────────────────────────────────────┘
                                    │
                                    ▼
┌────────────────────────────────────────────────────────────────────────────┐
│                        Multi-Cloud GPU Clusters                            │
│  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐│
│  │   AWS   │ │  Azure  │ │   GCP   │ │CoreWeave│ │ Crusoe  │ │ Lambda  ││
│  │  EKS    │ │   AKS   │ │   GKE   │ │         │ │         │ │         ││
│  └─────────┘ └─────────┘ └─────────┘ └─────────┘ └─────────┘ └─────────┘│
└────────────────────────────────────────────────────────────────────────────┘
```

**See [docs/architecture.md](docs/architecture.md) for detailed system design.**

---

## Quick Start

### Prerequisites

- Go 1.25+
- Kubernetes cluster (or local k8s with kind/minikube)
- kubectl configured

### Install CLI

```bash
# Build from source
go install github.com/sanjeevrg89/quantumhpc/cmd/quantum@latest

# Or download binary
curl -L https://github.com/sanjeevrg89/quantumhpc/releases/latest/download/quantum-darwin-arm64 -o quantum
chmod +x quantum
mv quantum /usr/local/bin/
```

### Submit Your First Job

```bash
# Your existing Slurm script - no changes needed!
quantum submit my_training.sh

# Check queue
quantum queue

# View logs
quantum logs <job-id>
```

---

## Code Metrics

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
|  Scheduler Registry (3 schedulers)  |  ~8,000 lines            |
|  Cloud Providers (3)                 |  ~15,000 lines           |
|  QuantumLink Framework               |  ~12,000 lines           |
|  QuantumSlurm Bridge                 |  ~3,000 lines            |
|  Agent & Control Plane               |  ~10,000 lines           |
|  Enterprise Features                 |  ~8,000 lines            |
+--------------------------------------+--------------------------+
```

---

## Architecture

### HPC Script Support

QuantumHPC parses and translates these HPC schedulers:

| Scheduler | Parser | Command |
|-----------|--------|---------|
| **Slurm** | `pkg/slurm/` | `sbatch` |
| **LSF** | `pkg/parser/lsf.go` | `bsub` |
| **PBS** | `pkg/parser/pbs.go` | `qsub` |
| **Grid Engine** | `pkg/parser/gridengine.go` | `qsub` |

### Framework Translators (13)

| Framework | Translator | Command |
|-----------|-----------|---------|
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
| Elastic | `pkg/translate/elastic.go` `elastic train` |
| Inference | `pkg/translate/inference.go` | custom |

### Multi-Cloud Support

| Cloud | Provider |
|-------|----------|
| AWS | `pkg/cloud/aws/` |
| Azure | `pkg/cloud/azure/` |
| GCP | `pkg/cloud/gcp/` |

### Scheduler Registry

The `pkg/orchestration/scheduler_registry.go` intelligently routes jobs:

| Scheduler | Best For | Key Features |
|-----------|----------|--------------|
| **Volcano** | Gang scheduling (distributed training, MPI) | Production-ready gang scheduling, fair sharing, task topology |
| **Kueue** | Multi-tenant, multi-cluster | MultiKueue (cross-cluster), Fair Sharing, Priority/Preemption, Quota Management |
| **Kubernetes Native** | Batch, Training, Inference | Karpenter auto-scaling; simple scheduling |
| **QuantumSlurm** | Large-scale training, HPC, Simulations, Genomics | High-throughput batch (μs decisions), MPI/tightly-coupled jobs, Efficient resource packing |

**Note:** All schedulers can handle 1-N GPUs. The routing decision is based on job type and requirements (gang scheduling vs multi-cluster vs HPC/MPI), not arbitrary GPU limits. |

---

## Components

### Core Commands

| Command | Description |
|---------|-------------|
| `quantum` | Main CLI - submit, queue, logs |
| `quantum-agent` | Cluster agent for control plane |
| `api-server` | REST API server |
| `simulation` | Performance benchmarking tool |

### Packages

| Package | Description |
|---------|-------------|
| `pkg/slurm/` | Slurm parser |
| `pkg/parser/` | LSF, PBS, Grid Engine parsers |
| `pkg/translate/` | 13 framework translators |
| `pkg/scheduler/` | Kueue integration |
| `pkg/quantumlink/` | QuantumLink topology-aware scheduler |
| `pkg/quantumslurm/` | QuantumSlurm bridge |
| `pkg/cloud/` | Multi-cloud provider interfaces |
| `pkg/orchestration/` | Multi-cloud orchestration |
| `pkg/agent/` | Cluster agent |

---

## Performance

See `docs/BENCHMARK_ANALYSIS.md` for detailed performance analysis.

**Key Metrics:**
- **Submission Latency:** 3.78ms avg (p99 < 5ms)
- **Throughput:** 264K jobs/sec theoretical capacity
- **Scale:** 100K nodes supported
- **Topology:** NVLink, NVSwitch, NUMA, RDMA awareness

---

## Quick Reference

### CLI Commands

```bash
# Submit a job
quantum submit script.sh

# List jobs
quantum queue

# View logs
quantum logs <job-id>

# Cancel a job
quantum cancel <job-id>

# Multi-cloud routing
quantum submit script.sh --cloud=azure
```

### Environment Variables

```bash
export QUANTUM_CONFIG=~/.quantum/config.yaml
export KUBECONFIG=~/.kube/config
```

---

## Documentation

- [Installation Guide](QUICKSTART.md)
- [Deployment Guide](DEPLOYMENT-GUIDE.md)
- [Migration Guides](docs/)
- [Contributing](CONTRIBUTING.md)
- [Troubleshooting](TROUBLESHOOTING.md)

---

## License

MIT License - see [LICENSE](LICENSE) for details.

---

## Contributing

We welcome contributions! See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

**Primary Author:** sanjeevrg89
