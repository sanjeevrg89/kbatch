# Quantum

**Your HPC scripts. Any cloud. Zero YAML.**

**Deploy as CLI or Kubernetes Controller (Helm) - Your choice.**

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?logo=go)](https://go.dev/)
[![Lines of Code](https://img.shields.io/badge/Lines-71K+-blue)](.)
[![Deployment](https://img.shields.io/badge/Deploy-CLI%20%7C%20Helm%20%7C%20CRD-green)](.)
[![Cloud Providers](https://img.shields.io/badge/Clouds-12%20Providers-orange)](.)
[![Accelerators](https://img.shields.io/badge/Accelerators-NVIDIA%20%7C%20AMD%20%7C%20TPU%20%7C%20Trainium-purple)](.

---

## The Quantum Moat

Quantum is the **only platform** that runs your existing Slurm scripts on Kubernetes while automatically routing large training to Slurm (via SUNK/Slinky) and inference to K8s-native schedulers.

**Quantum complements SUNK/Slinky** - it's the meta-scheduler that decides when to use them.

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

### What Makes Quantum Different

| Capability | Run.ai | SkyPilot | Quantum |
|------------|--------|----------|---------|
| HPC Script Support | No (rewrite required) | No (YAML required) | **Yes (unchanged)** |
| Meta-Scheduler | Single backend | Single backend | **5 backends** |
| Slurm Integration | No | No | **Yes (via SUNK)** |
| Dynamic Cloud Pricing | No | Limited | **12 providers (API)** |
| KEDA Scale-to-Zero | No | No | **Yes** |
| QuantumJob CRD | N/A | No | **Yes (Helm deploy)** |

---

## Code Metrics

```
+---------------------------------------------------------------+
|                    QUANTUM CODEBASE                           |
+---------------------------------------------------------------+
|  Total Go Code:        71,000+ lines                          |
|  Go Files:             171 files                              |
|  Packages:             49 packages                            |
+---------------------------------------------------------------+

+--------------------------------------+--------------------------+
|  CATEGORY                            |  LINES                   |
+--------------------------------------+--------------------------+
|  HPC Parsers (Slurm/LSF/PBS/GE)      |  4,065 lines             |
|  Framework Translators (13)          |  4,733 lines             |
|  Meta-Scheduler (5 backends)         |  9,060 lines             |
|  Cloud Providers (12)                |  12,500 lines            |
|  Dynamic Pricing Service (API-based) |  1,200 lines             |
|  KEDA Autoscaling (Scale-to-Zero)    |  650 lines               |
|  Unified Orchestrator                |  850 lines               |
|  QuantumJob Controller + Webhook     |  2,500 lines             |
|  Enterprise Features                 |  5,713 lines             |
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
Inference           --> Native K8s (KEDA+HPA+Karpenter)
```

### 3. Native ML Framework Translators (13)

PyTorch, TensorFlow, JAX, MPI, Ray, Spark, Dask, vLLM, KServe, Horovod, DeepSpeed, XGBoost, Triton

---

## Why This Matters

| Problem | Quantum Solution |
|---------|-----------------|
| "We have 10,000 Slurm scripts" | Run them unchanged on K8s |
| "K8s can't do large training" | Routes to Slurm (SUNK/Slinky) automatically |
| "Which cloud is cheapest?" | Dynamic API-based pricing across 12 clouds |
| "Inference costs too much" | KEDA scale-to-zero autoscaling |
| "Compliance requirements" | GDPR/HIPAA/FedRAMP modes |
| "GPU failures mid-training" | Checkpoint on preemption |
| "We need K8s-native deployment" | QuantumJob CRD + Helm chart |
| "Multi-accelerator support" | NVIDIA, AMD, TPU, Trainium, Gaudi |

---

## Quick Start

### CLI Installation

```bash
# Install CLI
curl -sSL https://get.quantumhpc.dev/install.sh | bash

# Submit your existing HPC script (zero changes required)
quantum submit train.sh

# Quantum automatically:
# 1. Detects workload type (PyTorch, MPI, Ray, etc.)
# 2. Routes to optimal backend (Slurm, Kueue, Volcano, Native K8s)
# 3. Selects cheapest cloud (real-time API pricing)
# 4. Handles failures, checkpointing, and scaling

# Monitor
quantum queue
quantum logs <job-id>
```

### Production Deployment (Helm)

```bash
# Add Quantum Helm repo
helm repo add quantum https://charts.quantumhpc.io

# Install Quantum Control Plane
helm install quantum quantum/quantum \
  --namespace quantum-system \
  --create-namespace \
  --set database.password=<password>

# Submit jobs via QuantumJob CRD
kubectl apply -f - <<EOF
apiVersion: quantum.io/v1alpha1
kind: QuantumJob
metadata:
  name: my-training-job
spec:
  script: |
    #!/bin/bash
    #SBATCH --nodes=4
    #SBATCH --gpus-per-node=8
    torchrun --nproc_per_node=8 train.py
  costOptimization: true
  spotEnabled: true
EOF
```

---

## Architecture

```
+---------------------------------------------------------------------+
|                         USER INTERFACE                              |
|   CLI: quantum submit  |  API: POST /jobs  |  CRD: QuantumJob       |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    QUANTUM CONTROL PLANE                            |
|                    (Deployed via Helm)                              |
+---------------------------------------------------------------------+
|  API Server  |  QuantumJob Controller  |  Webhook  |  Status Sync  |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    UNIFIED ORCHESTRATOR                             |
+---------------------------------------------------------------------+
|  Meta-Scheduler  |  MultiKueue  |  Topology-Aware  |  GPU Sharing  |
|  Elastic Train   |  Inference   |  Multi-Accel     |  Dynamic Price|
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    SCHEDULING BACKENDS                              |
+---------------------------------------------------------------------+
|  Slurm/SUNK     |  Volcano      |  Kueue         |  Native K8s    |
|  (Large Train)  |  (Gang Sched) |  (Batch)       |  (Inference)   |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    MULTI-CLOUD ROUTER                               |
|  AWS | GCP | Azure | CoreWeave | Lambda | RunPod | Vast.AI | More  |
+---------------------------------------------------------------------+
                              |
                              v
+---------------------------------------------------------------------+
|                    EXECUTION + AUTOSCALING                          |
|  Karpenter  |  KEDA (Scale-to-Zero)  |  HPA  |  GPU Nodes          |
+---------------------------------------------------------------------+
```

---

## Enterprise Features

### Dynamic Cloud Pricing (12 Providers)

Real-time API-based pricing from:

| Category | Providers |
|----------|-----------|
| **Hyperscalers** | AWS, GCP, Azure |
| **GPU Specialists** | CoreWeave, Lambda Labs, RunPod, Vast.AI, Crusoe, Nebius |
| **Serverless** | Modal, Baseten |
| **Enterprise** | Oracle |

- Real-time spot price tracking
- Automatic cost-optimized routing
- Up to 70% savings with provider arbitrage

### KEDA Autoscaling (Inference)

- **Scale-to-Zero**: No cost when idle
- **Queue-based scaling**: Scale on request queue depth
- **Latency triggers**: Scale when p99 latency exceeds threshold
- **GPU utilization**: Scale based on DCGM metrics
- **vLLM/Triton optimized**: KV cache, pending requests metrics

### Elastic Training

- PyTorch Elastic (torchelastic)
- Spot-aware scaling with checkpointing
- Automatic worker recovery
- Min/Max worker bounds

### Topology-Aware Scheduling

- NVLink/NVSwitch optimization
- Same-rack placement preference
- 20-30% faster all-reduce operations

### Compliance & Sovereignty

- **GDPR**: EU data residency enforcement
- **HIPAA**: Healthcare compliance mode
- **FedRAMP**: US Government cloud
- **Air-gapped**: Disconnected deployments

---

## Multi-Cloud & Multi-Accelerator Support

### Cloud Providers (12)

| Provider | Status | Best For |
|----------|--------|----------|
| **AWS** | Production | H100, Trainium2, Inferentia2 |
| **GCP** | Production | H100, TPU v5p, TPU v5e |
| **Azure** | Production | H100, MI300X |
| **CoreWeave** | Production | H200, H100 (cheapest) |
| **Lambda Labs** | Production | H100, A100 |
| **RunPod** | Production | Consumer GPUs, flexibility |
| **Vast.AI** | Production | Marketplace, spot-like |
| **Crusoe** | Production | Sustainable compute |
| **Nebius** | Production | EU region |
| **Modal** | Production | Serverless inference |
| **Baseten** | Production | Model deployment |
| **Oracle** | Production | Enterprise, MI300X |

### Supported Accelerators

| Vendor | Accelerators |
|--------|--------------|
| **NVIDIA** | H200, H100, A100, L40S, L4, B200 (Blackwell) |
| **AMD** | MI300X, MI300A, MI250X |
| **Google** | TPU v5p, TPU v5e, TPU v4 |
| **AWS** | Trainium2, Trainium1, Inferentia2 |
| **Intel** | Gaudi3, Gaudi2 |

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

### Inference (2026 Frameworks)
- vLLM (PagedAttention)
- SGLang (RadixAttention)
- TensorRT-LLM (NVIDIA optimized)
- LMDeploy (TurboMind)
- NVIDIA NIM
- Triton Inference Server

---

## Deployment Options

Quantum offers **two deployment models** - use the CLI for quick starts, or deploy as a full Kubernetes controller for production.

### Option 1: CLI (Development & Quick Start)

```bash
# Install Quantum CLI
curl -sSL https://get.quantumhpc.dev/install.sh | bash

# Submit your existing HPC scripts directly
quantum submit train.sh      # Slurm script
quantum submit job.bsub      # LSF script
quantum submit job.pbs       # PBS script

# Monitor jobs
quantum queue
quantum logs <job-id>
quantum cancel <job-id>
```

### Option 2: Kubernetes Controller (Production - Helm)

Deploy Quantum as a **full Kubernetes-native control plane** with QuantumJob CRD:

```bash
# Add Quantum Helm repo
helm repo add quantum https://charts.quantumhpc.io
helm repo update

# Install Quantum Control Plane
helm install quantum quantum/quantum \
  --namespace quantum-system \
  --create-namespace \
  --set database.password=<password> \
  --set controller.replicas=3

# Components deployed:
# ├── API Server (REST + gRPC)
# ├── QuantumJob Controller (reconciles QuantumJob CRDs)
# ├── Admission Webhook (validation + mutation)
# ├── Status Sync Service (multi-cluster status)
# └── PostgreSQL (job tracking + audit log)
```

**Submit jobs via QuantumJob CRD:**

```yaml
apiVersion: quantum.io/v1alpha1
kind: QuantumJob
metadata:
  name: llama-finetune
  namespace: ml-team
spec:
  script: |
    #!/bin/bash
    #SBATCH --nodes=4
    #SBATCH --gpus-per-node=8
    #SBATCH --time=24:00:00
    torchrun --nproc_per_node=8 finetune.py --model llama-70b

  # Cost optimization
  costOptimization: true
  spotEnabled: true
  maxBudget: "1000.00"

  # Scheduling preferences
  preferredBackend: auto          # auto | slurm | kueue | volcano | native-k8s
  preferredCloud: cheapest        # cheapest | aws | gcp | coreweave | etc.

  # Accelerator preferences
  acceleratorType: nvidia-h100    # or: amd-mi300x, google-tpu-v5p, aws-trainium2
  acceleratorCount: 32

  # Reliability
  checkpointEnabled: true
  checkpointInterval: 30m
  elasticEnabled: true
  minWorkers: 2
  maxWorkers: 8
```

### Option 3: Infrastructure (Terraform)

```bash
# AWS EKS with GPU nodes + Karpenter
cd infrastructure/aws && terraform apply

# GCP GKE with GPU nodes + Autopilot
cd infrastructure/gcp && terraform apply

# Azure AKS with GPU nodes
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

---

## Summary

| What | Details |
|------|---------|
| **Code** | 71,000+ lines of Go |
| **Deployment** | CLI or Helm (QuantumJob CRD) |
| **HPC Parsers** | Slurm, LSF, PBS, Grid Engine |
| **ML Frameworks** | 13 (PyTorch, TensorFlow, JAX, Ray, vLLM, etc.) |
| **Meta-Scheduler** | 5 backends (Slurm, Kueue, Volcano, Native K8s, Armada) |
| **Cloud Providers** | 12 with dynamic API pricing |
| **Accelerators** | NVIDIA, AMD, Google TPU, AWS Trainium, Intel Gaudi |
| **Autoscaling** | KEDA (scale-to-zero) + HPA + Karpenter |
| **Enterprise** | GDPR, HIPAA, FedRAMP, checkpointing, elastic training |
