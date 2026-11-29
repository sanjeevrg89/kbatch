# Getting Started with kbatch

Parse any HPC job script. Get a Kubernetes manifest. Five minutes.

## 1. Install

```bash
brew install kbatch
```

No Homebrew? Use Go directly:

```bash
go install github.com/sanjeevrg89/kbatch/cmd/kbatch@latest
```

Verify the install:

```bash
kbatch --version
```

## 2. Parse Your First Script

Create a Slurm job script (or use an existing one):

```bash
cat > job.sh << 'EOF'
#!/bin/bash
#SBATCH --job-name=gpu-train
#SBATCH --nodes=2
#SBATCH --gres=gpu:A100:4
#SBATCH --mem=64G
#SBATCH --time=04:00:00

python -m torch.distributed.launch train.py
EOF
```

Parse it:

```bash
kbatch parse job.sh
```

kbatch auto-detects the scheduler (Slurm, PBS, LSF, Grid Engine, HTCondor, or LoadLeveler) and outputs a structured JobSpec as JSON.

## 3. Generate a Kubernetes Manifest

```bash
kbatch k8s job.sh
```

kbatch detects `torch.distributed` in the script body and generates a `PyTorchJob` manifest. To force a specific workload type:

```bash
kbatch k8s job.sh --type mpijob
```

Save to file:

```bash
kbatch k8s job.sh -o manifest.yaml
```

## 4. Run Intelligence Analysis

Before deploying, analyze your workload:

```bash
kbatch intelligence job.sh
```

kbatch runs 10 optimization modules -- framework strategy, memory prediction, security scan, cost estimation, checkpoint tuning, elastic scaling, data pipeline, profiling, and carbon footprint. The report tells you what to optimize before your workload touches a GPU.

Run specific modules:

```bash
kbatch intelligence job.sh --modules security,cost
```

## 5. Apply to Your Cluster

```bash
kubectl apply -f manifest.yaml
```

Verify the job:

```bash
kubectl get pytorchjobs
```

## What's Next

- [Installation](installation.md) -- all install methods including Docker and Python SDK
- [How kbatch Works](guides/how-kbatch-works.md) -- end-to-end walkthrough with architecture diagrams
- [Architecture](concepts/architecture.md) -- how the parser pipeline works
- [CLI Reference](reference/cli.md) -- every command and flag
- [Intelligence Guide](guides/intelligence.md) -- deep dive into all 10 optimization modules
- [Slurm to Kubernetes Guide](guides/slurm-to-kubernetes.md) -- the most common migration path
- [Supported Schedulers](concepts/supported-schedulers.md) -- all 6 input formats
- [Workload Types](concepts/workload-types.md) -- all 12 K8s output types
