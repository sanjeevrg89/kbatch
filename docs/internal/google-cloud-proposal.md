# Taksha: The Missing HPC Intelligence Layer for Kubernetes

**Internal Proposal — Google Cloud**
**Date:** 2026-04-24
**Author:** [Your Name]
**Status:** Draft

---

## TL;DR

AWS and Morgan Stanley just launched ORB through FINOS — a thin adapter connecting IBM Symphony to Kubernetes pods. Taksha is a complete HPC-to-Kubernetes intelligence platform that already supports 7 schedulers, 12 workload types, and 10 optimization modules. Google should sponsor Taksha as a CNCF project, making GKE the default destination for the $50B+ HPC cloud migration.

---

## The Opportunity

### Market Context

- **$50B+ HPC market** actively migrating to cloud (Hyperion Research, 2025)
- **73% of HPC sites** plan hybrid cloud within 2 years (IDC HPC Survey)
- The #1 barrier: **translating legacy HPC workloads** to cloud-native formats
- Financial services, life sciences, energy, and manufacturing are all moving

### Competitive Threat

On April 21, 2026, FINOS announced the **Open Resource Broker (ORB)** — contributed jointly by **Morgan Stanley and AWS**:

- Positioned as "universal API" for HPC scheduler → cloud provisioning
- AWS demonstrated HTC-Grid processing 30,000+ tasks/second
- Oracle joining with OpenGRIS plugin
- RBC contributing FiveSpot (idle compute reclamation)

**If we don't act, AWS becomes the default HPC cloud migration path.**

### Why This Is Google's Fight to Win

- **Google created Kubernetes** — every HPC job that runs on K8s can run on GKE
- **Google leads Kubeflow** — Taksha generates PyTorchJob, TFJob, JAXJob, all Kubeflow operators
- **AI/ML training is our strategic priority** — Taksha optimizes exactly these workloads
- **GKE already has HPC initiatives** — Taksha accelerates every HPC deal

---

## Taksha vs ORB: Technical Comparison

| Capability | ORB (FINOS/AWS) | Taksha |
|------------|-----------------|--------|
| **Schedulers supported** | 1 (IBM Symphony) | **7** (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler, Symphony) |
| **Cloud providers** | K8s pods only | **9** (AWS, GCP, Azure, CoreWeave, Lambda, RunPod, OCI, IBM, generic K8s) |
| **Workload types** | Generic pods | **12** K8s-native (PyTorchJob, TFJob, JAXJob, Ray, Spark, vLLM, MPI, Dask, KServe...) |
| **Intelligence** | None | **10 modules** (cost, GPU memory, security, carbon, checkpoint, elastic, profiling...) |
| **Cost optimization** | None | Multi-cloud price comparison with spot routing |
| **Security scanning** | None | Pre-flight vulnerability analysis |
| **Carbon awareness** | None | 9-region emissions DB, temporal shifting |
| **Cross-scheduler conversion** | None | Any scheduler → any scheduler (bidirectional) |
| **CLI commands** | Shell scripts | **18** production commands |
| **Test coverage** | Unknown | **700+ unit tests**, fuzz tests |
| **Maturity** | FINOS Incubating | Production-ready, Python SDK available |

**Bottom line:** ORB is plumbing. Taksha is plumbing + brains.

---

## The Proposal

### Option A: Google Cloud Adopts Taksha as Official HPC Migration Tool

- Integrate with GKE documentation and migration guides
- Bundle with Cloud HPC Toolkit
- Offer as part of GKE Enterprise
- Customer Engineering uses it in HPC migration engagements

### Option B: Google Sponsors Taksha as CNCF Sandbox Project

- Google sponsors CNCF Sandbox submission
- Positions Google as the HPC+K8s thought leader
- Community builds additional scheduler parsers and cloud integrations
- Counter-narrative to AWS-backed FINOS ORB

### Option C: Both (Recommended)

- Internal adoption for GKE HPC + external CNCF leadership
- Strongest competitive position: customers get a Google-supported migration tool
- Open-source community expands the ecosystem

---

## Strategic Fit

### GKE for HPC Alignment

GKE already positions for HPC workloads with:
- A3/A3+ GPU instances (H100, H200)
- GKE Batch API
- Cluster autoscaler for HPC
- NCCL/GPUDirect RDMA support

Taksha is the **missing migration accelerator**. Today, customers must manually rewrite HPC scripts for K8s. Taksha automates this.

### Kubeflow Ecosystem Synergy

Taksha generates workload manifests for Kubeflow operators that Google maintains:
- `PyTorchJob` → Training Operator
- `TFJob` → Training Operator
- `JAXJob` → Training Operator
- `MPIJob` → MPI Operator

Every Taksha translation creates a Kubeflow user.

### Cloud AI/ML Platform Story

Taksha's intelligence engine directly supports Google Cloud AI:
- **GPU memory prediction** → right-size A3 instances
- **Cost estimation** → show GCP savings vs on-prem
- **Framework optimization** → recommend FSDP/DDP for distributed training
- **Carbon-aware scheduling** → align with Google's sustainability commitments

### Customer Migration Pipeline

Every enterprise with Slurm/PBS/LSF clusters is a potential GKE customer. Taksha makes migration frictionless:

```bash
# Customer's existing Slurm script
$ cat train.sh
#!/bin/bash
#SBATCH --job-name=llama-finetune
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
#SBATCH --time=24:00:00
torchrun --nproc_per_node=8 train.py

# One command → GKE-ready
$ taksha k8s train.sh
# Generates a PyTorchJob manifest optimized for GKE

# Intelligence before deployment
$ taksha intelligence train.sh
# → GPU Memory: 74.2GB per device, recommend A100 80GB (A3)
# → Cost: GCP $108/hr vs AWS $104/hr vs Lambda $79/hr
# → Security: 0 issues
# → Carbon: us-central1 saves 340g CO2/hr vs us-east1
```

---

## The JobSpec IR as Open Standard

### What It Is

Taksha's **JobSpec Intermediate Representation** is a 200-field, scheduler-agnostic data model for describing HPC workloads. It preserves all semantics from any scheduler format losslessly.

### Why It Matters

Just as OCI standardized container images, JobSpec IR can standardize HPC job descriptions. This creates:

1. **Network effects** — more parsers → more users → more GKE deployments
2. **Ecosystem lock-in** — if JobSpec IR becomes the standard, Kubernetes (and GKE) becomes the natural execution platform
3. **Community contributions** — anyone can write a new scheduler parser or cloud translator

### Structure

```
JobSpec IR (8 sections, ~200 fields)
├── Identity (job name, scheduler, provenance)
├── Resources (nodes, CPUs, GPUs, memory, walltime)
├── I/O (output, error, working directory)
├── Scheduling (queue, account, QoS, constraints)
├── Notifications (mail user, mail type)
├── Dependencies (typed dependency DAG)
├── Script (body, environment, detected variables)
└── Extensions (scheduler-specific fields, lossless)
```

---

## The Ask

| Item | Details |
|------|---------|
| **Sponsor** | Staff+ engineer or PM from GKE or Cloud AI team |
| **Engineering** | 2-3 engineers for GKE-specific integration (Batch API, autoscaler hooks) |
| **KubeCon slot** | Presentation: "The Missing HPC Layer for Kubernetes" (KubeCon NA 2026) |
| **CNCF submission** | Google sponsors Sandbox proposal with Taksha team |
| **Customer pilots** | 2-3 GKE HPC customers for validation (finance, life sciences, energy) |

### Timeline

| Quarter | Milestone |
|---------|-----------|
| Q2 2026 | Internal review, sponsor identified |
| Q3 2026 | GKE integration prototype, customer pilots begin |
| Q4 2026 | KubeCon presentation, CNCF Sandbox submission |
| Q1 2027 | GA integration with GKE Enterprise, community growth |

---

## Appendix: Technical Architecture

### Pipeline Flow

```
HPC Script (any of 7 schedulers)
    ↓
Auto-Detection (7 parsers in parallel, confidence-scored)
    ↓
Parser (scheduler-specific → JobSpec IR)
    ↓
├─→ Kubernetes Translators (12 workload types)
├─→ Intelligence Engine (10 analysis modules)
├─→ Cloud Deployment (SkyPilot multi-cloud)
└─→ Cross-scheduler Conversion (any ↔ any)
```

### Scheduler Support Matrix

| Scheduler | Directive Format | Auto-Detection | Parse | Generate | Coverage |
|-----------|-----------------|----------------|-------|----------|----------|
| Slurm | `#SBATCH` | ✓ | ✓ | ✓ | ✓ |
| PBS/Torque | `#PBS` | ✓ | ✓ | ✓ | ✓ |
| LSF | `#BSUB` | ✓ | ✓ | ✓ | ✓ |
| Grid Engine | `#$` | ✓ | ✓ | ✓ | ✓ |
| HTCondor | `key=value` | ✓ | ✓ | ✓ | ✓ |
| LoadLeveler | `# @` | ✓ | ✓ | ✓ | ✓ |
| Symphony | `#SYM` | ✓ | ✓ | ✓ | ✓ |

### Intelligence Modules

| Module | What It Does | Business Value |
|--------|-------------|----------------|
| Framework Optimizer | Recommends distributed training strategy | Faster training convergence |
| GPU Memory Predictor | Estimates VRAM, OOM risk scoring | Avoid wasted GPU hours |
| Security Scanner | Static vulnerability analysis | Pre-deployment risk reduction |
| Cost Estimator | Multi-cloud price comparison | 20-40% cost savings |
| Checkpoint Strategy | Fault tolerance configuration | Reduced job restart costs |
| Elastic Training | Auto-scaling worker management | Spot instance utilization |
| Data Pipeline Optimizer | Bottleneck detection | Throughput improvement |
| Profiler | Framework-native profiling injection | Performance optimization |
| Cluster Router | Multi-cluster placement scoring | Optimal cloud selection |
| Carbon-Aware Scheduler | Emissions-optimized scheduling | ESG compliance |

---

## Risk Analysis

| Risk | Mitigation |
|------|------------|
| ORB gains momentum first | Taksha is technically superior today; speed of CNCF submission matters |
| FINOS ecosystem network effects | CNCF is 9x larger than FINOS; broader reach |
| SkyPilot dependency | Planned direct GKE integration removes this dependency |
| Adoption resistance | Customer pilots prove value before broader rollout |

---

## Conclusion

The HPC-to-cloud migration is happening. The question is whether it happens on AWS's terms (ORB) or on Kubernetes's terms (Taksha on GKE). Google created Kubernetes. Google leads Kubeflow. Google should lead HPC migration too.

Taksha is built, tested, and ready. It needs a home. Google Cloud is that home.
