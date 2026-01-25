# Quantum - HPC on Kubernetes

## Mission
Build the world's best HPC-on-Kubernetes platform with zero migration friction for HPC users.

**Value Prop:** "Your existing HPC scripts. Cloud-native Kubernetes. Zero YAML required."

---

## Current Status (Day 13)

### ✅ Completed (65%)
- **Parser:** Slurm, LSF, PBS, Grid Engine support
- **Translators:** 13 frameworks (PyTorch, TensorFlow, Ray, MPI, Spark, Dask, etc.)
- **Scheduler:** Kueue integration (gang scheduling, priority, preemption)
- **CLI:** submit, queue, cancel, logs commands
- **Infrastructure:** AWS Terraform (EKS + 12 K8s operators)
- **Job Tracking:** Auto-bootstrap, status monitoring

### 🔄 In Progress (Next 2 Weeks - Beta Launch)
- [ ] Complete Azure/GCP Terraform configs
- [ ] End-to-end testing with live cluster
- [ ] Documentation (deployment + migration guides)
- [ ] Polish CLI (progress bars, better errors)

### 🔜 Future (Months 5-6 - GA)
- Multi-Kueue (cost-optimized multi-cluster dispatch)
- Enterprise features (RBAC, audit, cost allocation)
- Monitoring dashboards

---

## Tech Stack

| Component | Technology | Version |
|-----------|------------|---------|
| **Language** | Go | 1.21+ |
| **Scheduler** | Kueue | v0.14.0 |
| **Operators** | Training Operator, KubeRay, MPI, Spark, Dask | Latest |
| **Autoscaling** | Karpenter | v1.0+ |
| **Storage** | FSx for Lustre (AWS) | - |
| **Networking** | EFA (AWS) | - |
| **Cloud** | AWS (ready), Azure/GCP (WIP) | - |

---

## Quick Start

```bash
# 1. Deploy cluster (AWS)
cd infrastructure/aws
terraform init && terraform apply

# 2. Configure kubectl
aws eks update-kubeconfig --name quantum-prod --region us-east-1

# 3. Submit existing HPC script (zero changes!)
quantum submit pytorch_train.sh
⚛️ Detected: Slurm → PyTorch
✅ Submitted batch job 123456

# 4. Monitor
quantum queue
quantum logs 123456
```

---

## Architecture

```
┌─────────────────────────────────────┐
│   USER (Existing HPC Scripts)       │
│   sbatch, bsub, qsub → quantum CLI  │
└─────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────┐
│   PARSER (Auto-detect & Parse)      │
│   Slurm | LSF | PBS | Grid Engine   │
└─────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────┐
│   TRANSLATOR (HPC → K8s)            │
│   PyTorch | TF | Ray | MPI | ...    │
└─────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────┐
│   KUEUE (Scheduling + Queueing)     │
│   Gang scheduling | Priority | Quota │
└─────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────┐
│   KUBERNETES (EKS/AKS/GKE)          │
│   Karpenter autoscaling | GPU nodes │
└─────────────────────────────────────┘
```

---

## Project Structure

```
quantum/
├── cmd/quantum/          # CLI (submit, queue, cancel, logs)
├── pkg/
│   ├── slurm/           # Slurm parser
│   ├── parser/          # LSF, PBS, Grid Engine parsers
│   ├── translate/       # Framework translators (13 types)
│   ├── scheduler/       # Kueue integration
│   ├── k8s/             # Kubernetes client
│   ├── jobs/            # Job tracking
│   └── bootstrap/       # Auto-configuration
├── infrastructure/
│   ├── aws/             # EKS Terraform (ready)
│   ├── azure/           # AKS Terraform (WIP)
│   └── gcp/             # GKE Terraform (WIP)
└── test/fixtures/       # Sample HPC scripts
```

---

## Development Guidelines

### Code Style
- **Go:** Use standard formatting (`gofmt`, `golangci-lint`)
- **Tests:** Unit tests for parsers/translators, integration tests for E2E
- **Commits:** Conventional commits (`feat:`, `fix:`, `docs:`)

### Testing
```bash
make test        # Run unit tests
make build       # Build binary
make dev         # Build + test + install
```

### Priorities (Beta Launch)
1. **Correctness** - Parser must handle 95% of real-world scripts
2. **Simplicity** - Zero config for users, auto-bootstrap everything
3. **Speed** - Fast iteration, ship working code

---

## Key Decisions

### What's IN (MVP)
✅ Single-cluster deployment (covers 95% of customers)
✅ All major HPC schedulers (Slurm, LSF, PBS, Grid Engine)
✅ 13 ML/HPC frameworks
✅ AWS infrastructure (where most customers are)
✅ CLI-first (engineers love CLI)

### What's DEFERRED (Post-Beta)
❌ Multi-Kueue (automatic cross-cloud dispatch) → Month 5-6
❌ Web UI → Month 7+
❌ Spot instances → Month 4+
❌ ML cost optimization → Month 7+

---

## Success Metrics (6-Month Goal)

**Must-Have:**
- 2 paying customers (FinServ, $10K/month each)
- 500+ jobs submitted successfully
- 99%+ job success rate
- 40%+ cost savings proven

**Fundraising Target:**
- ARR: $240K
- Pipeline: $1.2M
- Seed round: $3-5M at $15-20M valuation

---

## Next Actions (Day 13-14)

1. **Testing**
   - Deploy AWS cluster end-to-end
   - Test all 18 workload types
   - Verify all 4 HPC parsers

2. **Azure/GCP**
   - Copy AWS Terraform configs
   - Adjust for AKS/GKE differences
   - Test deployments

3. **Documentation**
   - Write deployment guide
   - Create migration guides
   - Add troubleshooting section

4. **Polish**
   - Better error messages
   - Progress bars
   - `quantum status` command

---

## References

- **Detailed Status:** See `DAY11-12-STATUS.md` for complete progress
- **Architecture:** See `ARCHITECTURE.md` for technical details
- **Roadmap:** See `COMPLETE-VISION.md` for full 6-month plan
- **Day 13 Plan:** See `DAY13-CONTINUATION.md` for immediate next steps

---

*Last Updated: 2025-10-07*
*Status: 65% Complete - Beta Launch in 2 weeks*
