# QuantumHPC - Architecture & Deployment Model

## Deployment Model: Per-Cloud, Not Cross-Cloud

### Reality Check ✅

**QuantumHPC is NOT multi-cloud compute abstraction.**

We provide:
- ✅ Scripts to deploy TO each cloud (AWS, Azure, GCP)
- ✅ Unified interface for managing clusters on ANY cloud
- ✅ Same QuantumHPC experience regardless of cloud choice

We do NOT provide:
- ❌ Cross-cloud compute federation
- ❌ Job scheduling across multiple clouds
- ❌ Abstract compute that magically works everywhere

### Customer Journey

**Step 1: Customer Chooses ONE Cloud**
```
Customer decides: "We're using AWS"
                  OR "We're using Azure"
                  OR "We're using GCP"
```

**Step 2: One-Time Cluster Provisioning (20-25 minutes)**
```bash
# Deploy ONCE to AWS
./scripts/setup-cluster.sh --provider aws --region us-east-1

# This takes 20-25 minutes and creates:
# - EKS cluster
# - Node groups (system, CPU, GPU)
# - FSx for Lustre
# - All Kubernetes operators
# - Monitoring stack
```

**Step 3: Cluster Runs 24/7 (Or Auto-Scales to Zero)**
```
Cluster is ALWAYS AVAILABLE
├── Control plane: Always running (AWS managed)
├── System nodes: Always running (2-4 nodes)
├── CPU nodes: Auto-scale 0-N (Karpenter/Autoscaler)
└── GPU nodes: Auto-scale 0-N (Karpenter/Autoscaler)
```

**Step 4: Submit Jobs (Seconds, Not Minutes)**
```bash
# Job submission: 2-5 seconds
quantum submit pytorch_train.sh

# If GPU nodes don't exist:
# - Karpenter provisions nodes: 2-3 minutes
# - Job starts: Total 3-4 minutes

# If GPU nodes already exist:
# - Job starts immediately: 5-10 seconds
```

---

## Persistent vs. Ephemeral Clusters

### Persistent Cluster (Recommended for Production)

**What Runs 24/7:**
- ✅ EKS/AKS/GKE control plane (managed by cloud)
- ✅ System nodes (2-4 nodes, ~$200/month)
- ✅ Kubernetes operators (Kueue, Training Operator, etc.)
- ✅ Monitoring (Prometheus, Grafana)

**What Auto-Scales:**
- ✅ CPU nodes: Scale to 0 when idle, up to N when busy
- ✅ GPU nodes: Scale to 0 when idle, up to N when busy

**Cost When Idle:**
- AWS: ~$200/month (control plane + system nodes only)
- Azure: ~$200/month
- GCP: ~$200/month

**Cost When Active (4x p4d.24xlarge, 40 hours/week):**
- AWS: ~$21,600/month
- Total = $21,800/month

**Advantage:**
- Jobs start in **seconds** if nodes exist
- Jobs start in **2-3 minutes** if Karpenter needs to provision nodes

### Ephemeral Cluster (Not Recommended)

**Create cluster every time:**
```bash
# Every time you want to run a job:
terraform apply  # 20-25 minutes
quantum submit job.sh
terraform destroy  # 10 minutes
```

**Why NOT to do this:**
- ⏱️ 20-25 min wait before EVERY job
- 💰 No cost savings (you pay for compute anyway)
- 🔧 Complex state management
- 🐛 Higher chance of errors

---

## Multi-Cloud Strategy

### Scenario 1: Single Cloud Customer (95% of customers)

```
Company: FinServ Bank
Choice: AWS only
Reason: Existing AWS infrastructure, compliance, expertise

Deployment:
├── Production: quantum-prod (us-east-1)
├── Staging: quantum-staging (us-west-2)
└── Dev: quantum-dev (us-east-1)

Cost: $3-5M/year (production workloads)
```

### Scenario 2: Multi-Cloud Customer (5% of customers)

```
Company: Global HFT Firm
Choice: AWS + GCP + Azure
Reason: Geographic arbitrage, cloud provider diversity, compliance

Deployment:
├── AWS (us-east-1): Primary production
├── GCP (us-central1): Backup + research
└── Azure (eastus): Compliance requirements (EU data)

Each cloud has its OWN separate QuantumHPC cluster.
Jobs do NOT move between clouds.
```

**Why Separate Clusters:**
- Each cloud has unique networking (EFA, InfiniBand, GPUDirect)
- Each cloud has unique storage (FSx, NetApp, Filestore)
- Data gravity: Moving data between clouds is slow & expensive
- Latency: Cross-cloud networking is 100x slower than intra-cloud

---

## Instance Type Coverage

### NVIDIA GPUs (All Supported)

| GPU | Memory | AWS | Azure | GCP | Use Case |
|-----|--------|-----|-------|-----|----------|
| **H100** | 80GB | p5.48xlarge | ND96isr H100 v5 | a3-highgpu-8g | LLM training, largest models |
| **A100 80GB** | 80GB | p4de.24xlarge | ND96asr v4 | - | Large model training |
| **A100 40GB** | 40GB | p4d.24xlarge | NC96ads A100 v4 | a2-highgpu-8g | Distributed training, HPC |
| **A10G** | 24GB | g5.48xlarge | - | - | Inference, medium training |
| **L4** | 24GB | g6.xlarge | - | g2-standard-4 | Latest inference, video AI |
| **T4** | 16GB | g4dn.xlarge | NC4as T4 v3 | n1-standard-4 | Budget inference |
| **V100** | 16/32GB | p3dn.24xlarge | NC24s v3 | n1-standard-32 | Legacy workloads |
| **L40S** | 48GB | - | - | - | High-end inference |

### AMD GPUs (Supported)

| GPU | Memory | Azure | Use Case |
|-----|--------|-------|----------|
| **MI300X** | 192GB | ND96isr MI300X v5 | Massive memory, LLM training |
| **MI250X** | 128GB | - | AMD alternative |

### AWS Custom Silicon (Supported)

| Chip | Use Case | Instance |
|------|----------|----------|
| **Trainium** | PyTorch training | trn1.32xlarge (16 chips) |
| **Inferentia 2** | Transformer inference | inf2.48xlarge (12 chips) |

### Google TPUs (Supported)

| TPU | Use Case | Instance |
|-----|----------|----------|
| **TPU v5** | JAX/TensorFlow | ct5lp-hightpu-4t |
| **TPU v4** | JAX/TensorFlow | Legacy |

### Intel GPUs (Roadmap)

| GPU | Status |
|-----|--------|
| **Gaudi 2** | Coming soon |
| **Gaudi 3** | Coming soon |
| **Data Center GPU Max** | Coming soon |

---

## Cost Optimization Strategy

### Auto-Scaling (Karpenter on AWS)

```yaml
# When idle (no jobs):
GPU nodes: 0
CPU nodes: 0
System nodes: 2-4
Cost: ~$200/month

# When job submitted requiring 32 GPUs:
Karpenter detects pending pods
↓
Provisions 4x p4d.24xlarge nodes (2-3 minutes)
↓
Job starts (32 GPUs available)
Cost: $32.77/hour × 4 = $131/hour

# When job completes:
Karpenter waits 5 minutes (configurable)
↓
No more GPU workloads
↓
Terminates GPU nodes
Cost: Back to $200/month
```

### Spot Instances (70% Savings)

```yaml
# CPU workloads (non-critical):
Use Spot Instances: m5.4xlarge spot @ $0.23/hour (vs $0.768 on-demand)
Savings: 70%

# GPU workloads (critical):
Use On-Demand: p4d.24xlarge @ $32.77/hour
Reason: Spot GPUs get interrupted, wasting hours of training
```

### Storage Optimization

```yaml
# FSx for Lustre (active training):
Cost: $0.14/GB-month
1.2 TB: $168/month

# S3 (archived datasets/checkpoints):
Cost: $0.023/GB-month
1.2 TB: $28/month

Savings: 83%

Strategy:
- Active training → FSx for Lustre
- Between training → Export to S3, delete FSx
- Next training → Create FSx from S3
```

---

## Slurm Compatibility

### What Users See (100% Slurm Compatible)

```bash
# Submit job (same as Slurm)
sbatch pytorch_train.sh

# Check queue
squeue

# Cancel job
scancel <job-id>

# View logs
cat slurm-<job-id>.out
```

### What Actually Happens (Kubernetes Backend)

```bash
sbatch pytorch_train.sh
↓
quantum submit pytorch_train.sh
↓
Parse #SBATCH directives
↓
Detect workload type (PyTorch)
↓
Translate to PyTorchJob
↓
Submit to Kubernetes
↓
Kueue queues job
↓
Karpenter provisions nodes (if needed)
↓
Training Operator schedules pods
↓
Job runs on Kubernetes
```

---

## Network Architecture

### AWS (EFA - Elastic Fabric Adapter)

```
p4d.24xlarge nodes
├── 400 Gbps EFA (AWS proprietary)
├── RDMA over Ethernet
├── Sub-2μs latency
└── 8x A100 GPUs with NVLink (600 GB/s)

Perfect for:
- Distributed training (NCCL)
- HPC simulations (MPI)
- Multi-node LLM training
```

### Azure (InfiniBand)

```
ND96asr_v4 nodes
├── 200 Gbps InfiniBand
├── RDMA (Remote Direct Memory Access)
├── Sub-2μs latency
└── 8x A100 GPUs with NVLink

Perfect for:
- HPC workloads (traditional)
- Multi-node training
- High-throughput computing
```

### GCP (GPUDirect)

```
a2-highgpu-8g nodes
├── 200 Gbps networking
├── GPUDirect RDMA
├── Google's network fabric
└── 8x A100 GPUs with NVLink

Perfect for:
- GPU-to-GPU communication
- Distributed training
- Google ecosystem (TPU compatibility)
```

**Key Point:** These networks are CLOUD-SPECIFIC and do NOT work across clouds.

---

## Storage Architecture

### AWS: FSx for Lustre

```yaml
Deployment Types:
  SCRATCH_1: 200 MB/s/TiB, no replication
  SCRATCH_2: 200 MB/s/TiB, auto-healing
  PERSISTENT_1: 50-200 MB/s/TiB, replicated
  PERSISTENT_2: 125-1000 MB/s/TiB, replicated

Features:
  - POSIX compliant
  - S3 integration (auto-import/export)
  - Sub-millisecond latency
  - Scales to 100+ TB
  - Perfect for: Checkpoints, datasets, logs

Cost:
  SCRATCH_2: $0.14/GB-month (1.2 TB = $168/month)
  PERSISTENT_2: $0.21/GB-month (1.2 TB = $252/month)
```

### Azure: Azure NetApp Files

```yaml
Service Levels:
  Standard: 16 MB/s per TiB
  Premium: 64 MB/s per TiB
  Ultra: 128 MB/s per TiB

Features:
  - NFSv3/NFSv4.1
  - Snapshot support
  - Cross-region replication
  - Enterprise-grade

Cost:
  Premium: $0.33/GB-month (1.2 TB = $396/month)
  Ultra: $0.65/GB-month (1.2 TB = $780/month)
```

### GCP: Filestore

```yaml
Tiers:
  BASIC_HDD: 60-180 MB/s
  BASIC_SSD: 180 MB/s to 1.2 GB/s
  HIGH_SCALE_SSD: 1.2 GB/s to 16 GB/s
  ENTERPRISE: SLA-backed, replicated

Features:
  - NFS
  - Automatic backups
  - High availability
  - Google Cloud integrated

Cost:
  HIGH_SCALE_SSD: $0.30/GB-month (1.2 TB = $360/month)
  ENTERPRISE: $0.40/GB-month (1.2 TB = $480/month)
```

---

## Summary

### What QuantumHPC IS:
✅ Slurm-compatible interface for Kubernetes
✅ Scripts to deploy clusters on AWS, Azure, or GCP
✅ Automatic workload translation (13 frameworks)
✅ Cost-optimized auto-scaling
✅ Production-ready infrastructure

### What QuantumHPC is NOT:
❌ Cross-cloud compute federation
❌ Magic abstraction that works everywhere identically
❌ Ephemeral clusters (customers run persistent clusters)

### Deployment Reality:
- Customer picks ONE cloud
- Provisions cluster ONCE (20-25 min)
- Cluster runs 24/7 with auto-scaling
- Jobs submit in SECONDS
- GPU nodes scale 0→N in 2-3 minutes

### Cost Reality:
- Idle: ~$200/month
- Active (40h/week, 4 GPU nodes): ~$22,000/month
- Active (24/7, 4 GPU nodes): ~$95,000/month

---

*Last Updated: 2025-10-05*
*Status: Architecture Clarified*
