# Getting Started with QuantumHPC - For Companies

## What is QuantumHPC?

QuantumHPC is a **Slurm-to-Kubernetes translator** that lets your teams run existing HPC scripts on modern cloud infrastructure without learning Kubernetes or rewriting code.

**Your existing HPC scripts. Cloud-native Kubernetes. Zero YAML required.**

---

## Why Companies Choose QuantumHPC

| Challenge | Without QuantumHPC | With QuantumHPC |
|-----------|-------------------|-----------------|
| **Migration time** | 6-12 months rewriting scripts | Days - scripts work unchanged |
| **Training cost** | Weeks of K8s training | Zero - teams use familiar commands |
| **Risk** | High - complete rewrite | Low - existing scripts proven |
| **Productivity** | Months of downtime | Continuous - migrate gradually |

---

## How It Works

```
┌─────────────────────┐     ┌──────────────────────┐     ┌─────────────────────┐
│  Your Slurm Script  │ ──► │  QuantumHPC         │ ──► │  Kubernetes YAML    │
│  (unchanged)        │     │  Translator         │     │  (auto-generated)   │
└─────────────────────┘     └──────────────────────┘     └─────────────────────┘
```

### Example

**Your existing Slurm script (`train.sh`):**
```bash
#!/bin/bash
#SBATCH --job-name=ml-training
#SBATCH --nodes=4
#SBATCH --gpus-per-node=8
#SBATCH --time=24:00:00
#SBATCH --partition=gpu

python train.py --epochs 100
```

**Translate to Kubernetes:**
```bash
quantum translate train.sh > job.yaml
kubectl apply -f job.yaml
```

That's it. No YAML writing, no Kubernetes expertise required.

---

## Quick Start (5 Minutes)

### Step 1: Install

```bash
# Download binary
curl -L https://github.com/sanjeevrg89/quantumhpc/releases/latest/download/quantum-linux-amd64 -o quantum
chmod +x quantum
sudo mv quantum /usr/local/bin/

# Verify
quantum --version
```

### Step 2: Translate a Script

```bash
# Validate first
quantum validate your-script.sh

# Translate to Kubernetes YAML
quantum translate your-script.sh > k8s-job.yaml
```

### Step 3: Deploy

```bash
# Apply to your Kubernetes cluster
kubectl apply -f k8s-job.yaml

# Monitor
kubectl get jobs
kubectl logs -f job/your-job-name
```

---

## Supported Schedulers

QuantumHPC automatically detects your scheduler format:

| Scheduler | Directive | Status |
|-----------|-----------|--------|
| **Slurm** | `#SBATCH` | Production Ready |
| **PBS/Torque** | `#PBS` | Production Ready |
| **LSF** | `#BSUB` | Beta |
| **Grid Engine** | `#$` | Beta |

---

## Supported Workloads

### Machine Learning
- **PyTorch** - DDP, DeepSpeed, FSDP auto-configured
- **TensorFlow** - MultiWorkerMirroredStrategy
- **JAX** - pjit/pmap distributed training

### Distributed Computing
- **MPI** - OpenMPI, MPICH with hostfile generation
- **Ray** - Head/worker cluster auto-configured
- **Dask** - Scheduler/worker clusters
- **Spark** - Driver/executor setup

### Inference
- **vLLM** - LLM serving
- **Triton** - Model serving

---

## Deployment Options

### Option 1: CLI Tool (Simplest)

Install on any machine with kubectl access:

```bash
quantum translate script.sh | kubectl apply -f -
```

### Option 2: Kubernetes Deployment

Deploy as a service in your cluster:

```bash
kubectl apply -f deploy/kubernetes/
```

Then use the REST API:

```bash
curl -X POST http://quantum-translator:8080/v1/translate \
  -d @script.sh \
  -H "Content-Type: text/plain"
```

### Option 3: Partner Cloud (Recommended)

Deploy on your preferred cloud:

- **CoreWeave** - See [deploy/partners/coreweave/](../deploy/partners/coreweave/)
- **Lambda Labs** - See [deploy/partners/lambda/](../deploy/partners/lambda/)
- **Nebius** - See [deploy/partners/nebius/](../deploy/partners/nebius/)

---

## Migration Guide

### From On-Premises Slurm

1. **Export your scripts** from your Slurm cluster
2. **Install QuantumHPC** on a machine with kubectl access
3. **Validate each script**: `quantum validate script.sh`
4. **Translate**: `quantum translate script.sh > k8s-job.yaml`
5. **Deploy**: `kubectl apply -f k8s-job.yaml`
6. **Monitor**: `kubectl logs -f job/script-name`

### Common Mappings

| Slurm | Kubernetes |
|-------|------------|
| `sbatch job.sh` | `quantum translate job.sh \| kubectl apply -f -` |
| `squeue` | `kubectl get jobs` |
| `scancel 12345` | `kubectl delete job job-name` |
| `sacct -j 12345` | `kubectl describe job job-name` |
| `scontrol show job 12345` | `kubectl get job job-name -o yaml` |

---

## Enterprise Features

### Resource Management
- Automatic GPU scheduling
- Memory and CPU limits
- Time limits (activeDeadlineSeconds)
- Queue mapping (partition → Kueue)

### Multi-Tenancy
- Namespace isolation
- Account-based cost tracking
- Role-based access control

### Monitoring
- Job status tracking
- Log aggregation
- Cost attribution

---

## Pricing

### Open Source (Free)
- Full translation capabilities
- Community support
- All scheduler formats

### Enterprise
- Priority support
- Custom integrations
- Training and onboarding
- SLA guarantees

Contact: **sales@quantumhpc.io**

---

## Getting Help

- **Documentation**: [docs/](./)
- **Examples**: [examples/](../examples/)
- **Issues**: https://github.com/sanjeevrg89/quantumhpc/issues
- **Email**: support@quantumhpc.io

---

## Next Steps

1. **Try it** - Install and translate your first script (5 min)
2. **Evaluate** - Test with your actual workloads (1-2 days)
3. **Plan** - Work with us on migration strategy
4. **Migrate** - Gradual rollout with zero downtime

**Start now:**
```bash
curl -L https://github.com/sanjeevrg89/quantumhpc/releases/latest/download/quantum-linux-amd64 -o quantum
chmod +x quantum
./quantum translate your-first-script.sh
```
