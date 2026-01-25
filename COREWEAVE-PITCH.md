# Quantum: The Meta-Scheduler for Hybrid HPC/Kubernetes

## Executive Summary

**The insight:** Slurm is genuinely better for large-scale training. Kubernetes is better for inference. The industry needs a meta-scheduler that routes workloads to the right backend.

**Quantum provides:**
1. **Script Translation** - Run existing Slurm/LSF/PBS scripts unchanged
2. **Meta-Scheduling** - Route to optimal backend (Slurm, Kueue, Volcano, Armada)
3. **Unified Interface** - One CLI/API regardless of backend

**Positioning:** Quantum complements SUNK, not competes with it.

---

## The Industry Reality

### Why NVIDIA Acquired SchedMD (Slurm)

For large-scale training (256+ GPUs), Slurm outperforms Kubernetes:

| Capability | Slurm | Kubernetes + Kueue |
|------------|-------|-------------------|
| Topology awareness | Native (rack/switch/NVLink) | Limited |
| Backfill scheduling | Decades of optimization | Basic |
| Gang scheduling | Native, battle-tested | Bolt-on |
| Checkpoint/restart | Native integration | Application-level |
| 10,000+ node jobs | Proven (ORNL, NERSC) | Unproven |
| Scheduling latency | <100ms | 200-500ms |

**NVIDIA's vision:** Control hardware → software → scheduling → platform

### Why CoreWeave/Nebius Build SUNK/Slinky

- HPC customers have Slurm expertise and scripts
- Large training genuinely needs Slurm's capabilities
- Migration path: on-prem Slurm → cloud Slurm → ???

### The Gap Nobody Fills

**Who orchestrates across BOTH Slurm and Kubernetes?**

```
┌─────────────────────────────────────────────────────────────────────┐
│                         THE MISSING LAYER                           │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│   Customer submits job                                              │
│          │                                                          │
│          ▼                                                          │
│   ┌─────────────────────────────────────────────────────────────┐  │
│   │                    QUANTUM META-SCHEDULER                    │  │
│   │                                                              │  │
│   │   "256 GPUs + NVLink required + 2-week training"            │  │
│   │   → Route to Slurm (via SUNK)                               │  │
│   │                                                              │  │
│   │   "8 GPUs + 4-hour fine-tuning"                             │  │
│   │   → Route to Kueue                                          │  │
│   │                                                              │  │
│   │   "vLLM inference + autoscaling"                            │  │
│   │   → Route to Kueue + DRA                                    │  │
│   └─────────────────────────────────────────────────────────────┘  │
│          │                       │                       │          │
│          ▼                       ▼                       ▼          │
│   ┌─────────────┐        ┌─────────────┐        ┌─────────────┐    │
│   │    SUNK     │        │   VOLCANO   │        │    KUEUE    │    │
│   │   (Slurm)   │        │             │        │             │    │
│   └─────────────┘        └─────────────┘        └─────────────┘    │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

---

## Quantum's Value Proposition

### 1. Script Translation (Zero Migration)

```bash
# Customer's existing Slurm script (unchanged)
#!/bin/bash
#SBATCH --job-name=llama-70b
#SBATCH --nodes=32
#SBATCH --gpus-per-node=8
#SBATCH --time=14-00:00:00

torchrun --nnodes=32 --nproc_per_node=8 train.py

# Submit via Quantum
$ quantum submit llama-train.sh

⚛️  Analyzing workload...
   Script: Slurm (SBATCH)
   Framework: PyTorch distributed (torchrun)
   Resources: 32 nodes × 8 GPUs = 256 GPUs
   Duration: 14 days

🎯 Routing decision:
   Backend: Slurm (via SUNK)
   Reason: Large training (256 GPUs) + long duration → Slurm for topology awareness

✅ Submitted to Slurm queue: llama-70b-a1b2c3
```

### 2. Meta-Scheduler (Intelligent Routing)

**Three Core Workload Categories:**

| Category | Workload | Backend | Why |
|----------|----------|---------|-----|
| **TRAINING** | LLM pre-training (256+ GPUs) | **Slurm/SUNK** | Topology awareness, checkpointing, backfill |
| **TRAINING** | Fine-tuning (8-256 GPUs) | **Slurm/SUNK** | Consistent training stack |
| **TRAINING** | LoRA/small training (1-8 GPUs) | **Slurm/SUNK** | Same benefits, unified interface |
| **INFERENCE** | Real-time inference | **Native K8s** | HPA + Karpenter + DRA + MIG |
| **INFERENCE** | Batch inference | **Native K8s** | Autoscaling, time-slicing |
| **BATCH** | ETL pipelines | **Kueue/Armada** | Queue semantics, fair-share |
| **BATCH** | Spark/Dask jobs | **Yunikorn/Armada** | Hierarchical queues |
| **BATCH** | Multi-cluster batch | **Armada** | Cross-cluster scheduling |

**Key Insight:**
- **Training** → Slurm (topology, checkpointing)
- **Inference** → Native K8s scheduler (no batch scheduler needed!)
- **Batch** → Kueue/Armada/Volcano/Yunikorn (queue semantics)

### 3. Unified Interface

```bash
# Same CLI regardless of backend
quantum submit job.sh      # Auto-routes to best backend
quantum queue              # Shows jobs across all backends
quantum logs <job-id>      # Works for Slurm or K8s jobs
quantum cancel <job-id>    # Cancels on any backend
```

---

## Technical Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                      QUANTUM PLATFORM                               │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│  ┌───────────────────────────────────────────────────────────────┐ │
│  │                     SCRIPT PARSERS                             │ │
│  │  Slurm (#SBATCH) │ LSF (#BSUB) │ PBS (#PBS) │ GridEngine (#$) │ │
│  └───────────────────────────────────────────────────────────────┘ │
│                              │                                      │
│                              ▼                                      │
│  ┌───────────────────────────────────────────────────────────────┐ │
│  │                  FRAMEWORK DETECTION                           │ │
│  │  PyTorch │ TensorFlow │ JAX │ Ray │ Spark │ MPI │ vLLM │ ... │ │
│  └───────────────────────────────────────────────────────────────┘ │
│                              │                                      │
│                              ▼                                      │
│  ┌───────────────────────────────────────────────────────────────┐ │
│  │                   META-SCHEDULER                               │ │
│  │                                                                │ │
│  │   Workload Analysis:                                          │ │
│  │   ├─ GPU count, type, topology requirements                   │ │
│  │   ├─ Duration estimate                                        │ │
│  │   ├─ Framework characteristics                                │ │
│  │   └─ User preferences                                         │ │
│  │                                                                │ │
│  │   Routing Rules:                                              │ │
│  │   ├─ 256+ GPUs + topology → Slurm                            │ │
│  │   ├─ Gang scheduling needed → Volcano                         │ │
│  │   ├─ Inference + autoscaling → Kueue + DRA                   │ │
│  │   └─ Multi-cluster batch → Armada                            │ │
│  └───────────────────────────────────────────────────────────────┘ │
│                              │                                      │
│         ┌────────────────────┼────────────────────┐                │
│         ▼                    ▼                    ▼                │
│  ┌─────────────┐      ┌─────────────┐      ┌─────────────┐        │
│  │   SLURM     │      │   VOLCANO   │      │    KUEUE    │        │
│  │   (SUNK)    │      │             │      │             │        │
│  │             │      │             │      │             │        │
│  │ Large train │      │ Medium train│      │  Inference  │        │
│  │ 256+ GPUs   │      │  8-256 GPUs │      │  1-64 GPUs  │        │
│  └─────────────┘      └─────────────┘      └─────────────┘        │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

---

## What's Built (Production-Ready)

### Parsers (4 HPC schedulers)
| Parser | Status | Directives |
|--------|--------|------------|
| Slurm | ✅ Complete | #SBATCH |
| LSF | ✅ Complete | #BSUB |
| PBS | ✅ Complete | #PBS |
| Grid Engine | ✅ Complete | #$ |

### Translators (13 frameworks)
| Framework | Status | Output |
|-----------|--------|--------|
| PyTorch | ✅ | PyTorchJob |
| TensorFlow | ✅ | TFJob |
| JAX | ✅ | PyTorchJob (JAX mode) |
| XGBoost | ✅ | XGBoostJob |
| MPI | ✅ | MPIJob |
| Ray Train | ✅ | RayJob |
| Ray Serve | ✅ | RayService |
| Spark | ✅ | SparkApplication |
| Dask | ✅ | DaskJob |
| vLLM | ✅ | Deployment + Service |
| KServe | ✅ | InferenceService |
| Horovod | ✅ | MPIJob |
| DeepSpeed | ✅ | PyTorchJob |

### Meta-Scheduler (5 backends)
| Backend | Status | Best For |
|---------|--------|----------|
| Kueue | ✅ Driver complete | Inference, small training |
| Volcano | ✅ Driver complete | Gang scheduling, medium training |
| Armada | 🔄 In progress | Multi-cluster batch |
| Yunikorn | 🔄 In progress | Hierarchical queues |
| Slurm | 📋 Planned | Large training (via SUNK) |

---

## Why CoreWeave Should Care

### 1. Complements SUNK Investment

You're building SUNK for large-scale training. Quantum:
- Routes large jobs TO SUNK automatically
- Handles everything else (inference, small training) via K8s-native schedulers
- Provides unified interface across both

### 2. Accelerates Customer Migration

Without Quantum:
```
Customer Slurm script → Rewrite for SUNK → Rewrite for K8s inference
                        (6 months)          (6 more months)
```

With Quantum:
```
Customer Slurm script → Quantum → SUNK (training) + Kueue (inference)
                        (Day 1)
```

### 3. Competitive Moat

| Competitor | Script Translation | Meta-Scheduling | SUNK Integration |
|------------|-------------------|-----------------|------------------|
| Run.ai | ❌ Requires rewrite | ❌ Single scheduler | ❌ |
| SkyPilot | ❌ YAML required | ❌ Single scheduler | ❌ |
| **Quantum** | ✅ | ✅ | ✅ Planned |

---

## Integration with CoreWeave

### Phase 1: Complement (Now)
```
                    ┌─────────────┐
Customer ──────────►│   Quantum   │
                    └──────┬──────┘
                           │
              ┌────────────┼────────────┐
              ▼            ▼            ▼
         ┌────────┐   ┌────────┐   ┌────────┐
         │  SUNK  │   │ Volcano│   │ Kueue  │
         │(large) │   │ (med)  │   │(small) │
         └────────┘   └────────┘   └────────┘
```

### Phase 2: Integration (3-6 months)
- Quantum becomes CoreWeave's unified job submission interface
- Deep integration with SUNK for seamless routing
- CoreWeave-specific optimizations (node types, pricing)

### Phase 3: Product (6-12 months)
- "CoreWeave Workload Manager powered by Quantum"
- Offered as managed service to all CoreWeave customers
- Automatic cost optimization across instance types

---

## Business Model Options

### Option A: Acquisition
- CoreWeave acquires Quantum team + IP
- Integrate into CoreWeave platform
- Valuation: $50-100M (based on Run.ai precedent)

### Option B: Licensing
- CoreWeave licenses Quantum as embedded technology
- Revenue share on jobs processed
- $2-5M ARR potential

### Option C: Partnership
- Quantum runs as independent company
- CoreWeave as anchor customer + investor
- Expand to other clouds (Lambda, Nebius, etc.)

---

## Demo

```bash
# 1. Large training job → Routes to Slurm
$ quantum submit llama-pretrain.sh
⚛️  256 GPUs, 14-day training
🎯 Backend: Slurm (SUNK) - topology awareness required
✅ Submitted: slurm-job-12345

# 2. Fine-tuning job → Routes to Volcano
$ quantum submit finetune.sh
⚛️  32 GPUs, 8-hour training
🎯 Backend: Volcano - gang scheduling
✅ Submitted: volcanojob/finetune-a1b2c3

# 3. Inference deployment → Routes to Kueue
$ quantum submit serve-llama.sh
⚛️  8 GPUs, inference workload (vLLM detected)
🎯 Backend: Kueue - autoscaling enabled
✅ Submitted: deployment/llama-serve

# 4. Unified status across all backends
$ quantum queue
BACKEND   JOB ID              STATUS    GPUS  RUNTIME
slurm     slurm-job-12345     Running   256   2d 4h
volcano   finetune-a1b2c3     Running   32    1h 23m
kueue     llama-serve         Running   8     45m
```

---

## Next Steps

1. **Technical Demo** - Show Quantum on CoreWeave cluster
2. **SUNK Integration** - Build Slurm backend driver
3. **Customer Pilot** - Run real workloads through meta-scheduler
4. **Deal Discussion** - Acquisition, licensing, or partnership

---

## Contact

Ready to demonstrate the future of hybrid HPC/Kubernetes orchestration.

**The pitch:** "You build SUNK for large training. I build the layer that decides when to use it."
