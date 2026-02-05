# QuantumHPC

**World-class HPC scheduling on Kubernetes with zero migration friction.**

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go)](https://go.dev/)
[![Lines of Code](https://img.shields.io/badge/Lines-254K+-blue)](.)
[![Deployment](https://img.shields.io/badge/Deploy-CLI%20%7C%20Controller-green)](.)

---

## What is QuantumHPC?

QuantumHPC is a **universal HPC-to-Kubernetes translation layer** that lets you run existing HPC scripts on any Kubernetes cluster without modification. It automatically parses Slurm, LSF, PBS, and Grid Engine scripts and translates them to Kubernetes-native resources.

### Key Features

| Feature | Description |
|---------|-------------|
| **Zero-YAML Migration** | Your existing HPC scripts work unchanged |
| **Multi-Scheduler Support** | Volcano, Kueue, QuantumSlurm, Native K8s |
| **13 Framework Translators** | PyTorch, TensorFlow, Ray, MPI, Spark, Dask, and more |
| **Multi-Cloud** | AWS, Azure, GCP |
| **HPC-Optimized Scheduling** | NVLink, NVSwitch, NUMA, RDMA, Slurm compatibility |
| **Sub-4ms Latency** | World-class scheduling performance |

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
