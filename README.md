# Quantum

**Your HPC scripts. Any cloud. Zero YAML.**

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?logo=go)](https://go.dev/)
[![Lines of Code](https://img.shields.io/badge/Lines-63K+-blue)](.)

---

## The Quantum Moat

Quantum is the **only platform** that runs your existing Slurm scripts on Kubernetes while automatically routing large training to Slurm and inference to K8s-native schedulers.

```
                    HPC Script Support
                           |
                    ^      |
                    |      |    * QUANTUM
                    |      |    (Only player here)
                    |      |
        Run.ai *    |      |
                    |      |
        SkyPilot *  |      |
                    |      |
        -----------+------+--------------------->
                    |      |         Meta-Scheduler
                    |      |         (Slurm + K8s)
```

---

## Code Metrics

```
+---------------------------------------------------------------+
|                    QUANTUM CODEBASE                           |
+---------------------------------------------------------------+
|  Total Go Code:        63,386 lines                           |
|  Go Files:             162 files                              |
|  Packages:             55 packages                            |
+---------------------------------------------------------------+

+--------------------------------------+--------------------------+
|  CATEGORY                            |  LINES                   |
+--------------------------------------+--------------------------+
|  HPC Parsers (Slurm/LSF/PBS/GE)      |  4,065 lines             |
|  Framework Translators (13)          |  4,733 lines             |
|  Meta-Scheduler + ML Scheduler       |  9,060 lines             |
|  Cloud Providers (8)                 |  10,010 lines            |
|  Federation + Orchestration          |  2,903 lines             |
|  Enterprise Features                 |  5,713 lines             |
|  Marketplace + Sovereign             |  1,336 lines             |
+--------------------------------------+--------------------------+
```

---

## Unique Value Proposition

### 1. Script Translation (No competitor has this)

```
Slurm (#SBATCH)     --> Kubernetes
LSF (#BSUB)         --> Kubernetes
PBS (#PBS)          --> Kubernetes
Grid Engine (#$)    --> Kubernetes
```

### 2. Meta-Scheduler (Routes to optimal backend)

```
256+ GPUs, NVLink   --> Slurm (SUNK/Slinky)
Gang scheduling     --> Volcano
Batch training      --> Kueue
Inference           --> Native K8s (HPA+Karpenter)
```

### 3. Native ML Framework Translators (13)

PyTorch, TensorFlow, JAX, MPI, Ray, Spark, Dask, vLLM, KServe, Horovod, DeepSpeed, XGBoost, Triton

---

## Why This Matters

| Problem | Quantum Solution |
|---------|-----------------|
| "We have 10,000 Slurm scripts" | Run them unchanged on K8s |
| "K8s can't do large training" | Routes to Slurm automatically |
| "Which cloud is cheapest?" | Multi-cloud cost optimization |
| "Compliance requirements" | GDPR/HIPAA/FedRAMP modes |
| "GPU failures mid-training" | Checkpoint on preemption |

---

## Quick Start

```bash
# Install
curl -sSL https://get.quantumhpc.dev/install.sh | bash

# Submit your existing HPC script (zero changes required)
quantum submit train.sh

# Quantum automatically:
# 1. Detects workload type (PyTorch, MPI, Ray, etc.)
# 2. Routes to optimal backend (Slurm, Kueue, Volcano, Native K8s)
# 3. Selects cheapest cloud (AWS, GCP, Azure, CoreWeave, Lambda)
# 4. Handles failures, checkpointing, and scaling

# Monitor
quantum queue
quantum logs <job-id>
```

---

## Architecture

```
+---------------------------------------------------------------------+
|                         USER SCRIPTS                                |
|   sbatch train.sh  |  bsub job.sh  |  qsub sim.sh                  |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    QUANTUM PARSER LAYER                             |
|   Slurm Parser  |  LSF Parser  |  PBS Parser  |  GridEngine Parser |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    FRAMEWORK DETECTION                              |
|   PyTorch | TensorFlow | JAX | MPI | Ray | Spark | Dask | vLLM    |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    META-SCHEDULER                                   |
|                                                                     |
|   "256 GPUs + NVLink required"  --> Route to Slurm (SUNK)          |
|   "32 GPUs + gang scheduling"   --> Route to Volcano               |
|   "8 GPUs + batch training"     --> Route to Kueue                 |
|   "Inference workload"          --> Route to Native K8s + HPA      |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    MULTI-CLOUD ROUTER                               |
|   AWS | GCP | Azure | CoreWeave | Lambda Labs | Oracle | Crusoe    |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    EXECUTION                                        |
|   Karpenter Autoscaling | GPU Nodes | Results to S3/GCS/Azure     |
+---------------------------------------------------------------------+
```

---

## Enterprise Features

### Cost Optimization
- Real-time pricing across 8 cloud providers
- Spot instance management with automatic failover
- Up to 70% cost savings with provider arbitrage

### Compliance & Sovereignty
- **GDPR**: EU data residency enforcement
- **HIPAA**: Healthcare compliance mode
- **FedRAMP**: US Government cloud
- **Air-gapped**: Disconnected deployments

### Observability
- GPU health monitoring (DCGM integration)
- Training anomaly detection (NaN, gradient explosion)
- Experiment tracking with HPO support
- Cost tracking per team/project

### ML Scheduler
- Learns from historical job data
- Predicts runtime, memory, success probability
- Continuously improves routing decisions

### Federation
- Multi-cluster orchestration
- Cross-cloud job routing
- Automatic failover between clusters

---

## App Marketplace

One-click deployment of 25+ ML/HPC applications:

| Category | Apps |
|----------|------|
| **Training** | PyTorch, JAX, Unsloth, Axolotl, torchtune |
| **Inference** | vLLM, SGLang, TensorRT-LLM, LMDeploy, NIM, Triton |
| **Notebooks** | JupyterLab GPU, VS Code Server |
| **Data** | Ray, Spark, Dask |
| **MLOps** | MLflow, Weights & Biases, Label Studio |
| **Storage** | MinIO, NFS |
| **Databases** | PostgreSQL+pgvector, Redis, Qdrant, ChromaDB |

---

## Supported Workloads

### HPC Schedulers
- Slurm (#SBATCH)
- IBM Spectrum LSF (#BSUB)
- PBS/Torque (#PBS)
- Sun Grid Engine (#$)

### ML Frameworks
- PyTorch (DDP, FSDP, DeepSpeed)
- TensorFlow (MultiWorkerMirrored)
- JAX (pjit, mesh parallelism)
- Horovod
- XGBoost

### Distributed Computing
- Ray (Train, Serve, Tune)
- Apache Spark
- Dask
- MPI (OpenMPI, MPICH)

### Inference (2026)
- vLLM (PagedAttention)
- SGLang (RadixAttention)
- TensorRT-LLM (NVIDIA optimized)
- LMDeploy (TurboMind)
- NVIDIA NIM
- Triton Inference Server

---

## Multi-Cloud & Multi-Accelerator Support

| Provider | Status | Accelerators |
|----------|--------|--------------|
| **AWS** | Production | H100, A100, L4, Trainium2, Inferentia2, Gaudi2 |
| **GCP** | Production | H100, A100, L4, TPU v5p, TPU v5e |
| **Azure** | Production | H100, A100, MI300X, Gaudi2 |
| **CoreWeave** | Production | H200, H100, A100, L40S |
| **Lambda Labs** | Production | H100, A100 |
| **Oracle** | Production | H100, A100, MI300X |
| **Crusoe** | Production | H100, A100 |

### Supported Accelerators

| Vendor | Accelerators |
|--------|--------------|
| **NVIDIA** | H200, H100, A100, L40S, L4, B200 (Blackwell) |
| **AMD** | MI300X, MI300A, MI250X |
| **Google** | TPU v5p, TPU v5e, TPU v4 |
| **AWS** | Trainium2, Trainium1, Inferentia2 |
| **Intel** | Gaudi3, Gaudi2 |

---

## Deploy Infrastructure

```bash
# AWS
cd infrastructure/aws && terraform apply

# GCP
cd infrastructure/gcp && terraform apply

# Azure
cd infrastructure/azure && terraform apply
```

---

## Documentation

- **[Quick Start](QUICKSTART.md)** - Get running in 5 minutes
- **[Architecture](ARCHITECTURE.md)** - Technical deep dive
- **[Deployment Guide](docs/deployment.md)** - Production deployment
- **[Migration from Slurm](docs/migrate-from-slurm.md)**
- **[Migration from LSF](docs/migrate-from-lsf.md)**
- **[Migration from PBS](docs/migrate-from-pbs.md)**
- **[FAQ](FAQ.md)** - Frequently asked questions
- **[Troubleshooting](TROUBLESHOOTING.md)** - Common issues

---

## Contributing

We welcome contributions! See [CONTRIBUTING.md](CONTRIBUTING.md).

---

## License

MIT License - see [LICENSE](LICENSE) for details.

---

**Quantum** - The only platform that speaks HPC and Kubernetes.
