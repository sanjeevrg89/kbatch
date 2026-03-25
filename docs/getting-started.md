# Getting Started with Taksha

Parse any HPC job script. Get a Kubernetes manifest. Five minutes.

## 1. Install

```bash
brew install taksha
```

No Homebrew? Use Go directly:

```bash
go install github.com/lifeiscrazy/quantumhpc/cmd/hpcparser@latest
```

Verify the install:

```bash
taksha --version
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
taksha parse job.sh
```

Taksha auto-detects the scheduler (Slurm, PBS, LSF, Grid Engine, HTCondor, or LoadLeveler) and outputs a structured JobSpec as JSON.

## 3. Generate a Kubernetes Manifest

```bash
taksha k8s job.sh
```

Taksha detects `torch.distributed` in the script body and generates a `PyTorchJob` manifest. To force a specific workload type:

```bash
taksha k8s job.sh --type mpijob
```

Save to file:

```bash
taksha k8s job.sh -o manifest.yaml
```

## 4. Apply to Your Cluster

```bash
kubectl apply -f manifest.yaml
```

Verify the job:

```bash
kubectl get pytorchjobs
```

## What's Next

- [Installation](installation.md) -- all install methods including Docker and Python SDK
- [Architecture](concepts/architecture.md) -- how the parser pipeline works
- [CLI Reference](reference/cli.md) -- every command and flag
- [Slurm to Kubernetes Guide](guides/slurm-to-kubernetes.md) -- the most common migration path
- [Supported Schedulers](concepts/supported-schedulers.md) -- all 6 input formats
- [Workload Types](concepts/workload-types.md) -- all 12 K8s output types
