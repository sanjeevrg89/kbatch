# QuantumHPC Quick Start Guide

Get up and running with the QuantumHPC Translator in **2 minutes**.

---

## Step 1: Install (30 seconds)

### From Source

```bash
git clone https://github.com/lifeiscrazy/quantumhpc.git
cd quantumhpc
go install ./cmd/translator
```

### Download Binary

```bash
# macOS (ARM64)
curl -L https://github.com/lifeiscrazy/quantumhpc/releases/latest/download/quantum-darwin-arm64 -o quantum
chmod +x quantum
sudo mv quantum /usr/local/bin/
```

Verify installation:
```bash
quantum version
```

---

## Step 2: Translate Your First Script (30 seconds)

### Your Existing Slurm Script

```bash
#!/bin/bash
#SBATCH --job-name=training
#SBATCH --nodes=2
#SBATCH --gpus-per-node=4
#SBATCH --time=01:00:00

python train.py --epochs 100
```

### Translate to Kubernetes

```bash
quantum translate train.sh > job.yaml
```

Output is ready-to-apply Kubernetes YAML.

---

## Step 3: Run on Kubernetes (1 minute)

```bash
# Apply the translated job
kubectl apply -f job.yaml

# Check status
kubectl get jobs

# View logs
kubectl logs -f job/training
```

---

## What Gets Translated

| Slurm Directive | Kubernetes Equivalent |
|-----------------|----------------------|
| `--job-name` | Job metadata.name |
| `--nodes` | parallelism + completions |
| `--gpus-per-node` | nvidia.com/gpu limits |
| `--time` | activeDeadlineSeconds |
| `--mem` | memory limits |
| `--partition` | nodeSelector/affinity |

---

## Framework Auto-Detection

The translator detects your framework and auto-configures:

```bash
# PyTorch DDP - auto-configures MASTER_ADDR, MASTER_PORT, WORLD_SIZE
quantum translate pytorch_train.sh

# TensorFlow - auto-configures TF_CONFIG
quantum translate tf_train.sh

# MPI - auto-generates hostfile
quantum translate mpi_job.sh
```

---

## Common Commands

```bash
# Translate a script
quantum translate <script.sh>

# Validate without translating
quantum validate <script.sh>

# Show what would be generated
quantum translate <script.sh> --dry-run

# Specify output scheduler format
quantum translate <script.sh> --scheduler=kueue
```

---

## Next Steps

1. **[Partner Integration](docs/PARTNER-INTEGRATION.md)** - Deploy on your cloud
2. **[Vision](VISION.md)** - Understand our strategy
3. **[Migration Guides](docs/)** - Migrate from specific schedulers

---

## Need Help?

- **Issues:** https://github.com/lifeiscrazy/quantumhpc/issues
- **Email:** support@quantumhpc.io
