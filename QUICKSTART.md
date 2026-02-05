# QuantumHPC Quick Start Guide

Get up and running with QuantumHPC in **5 minutes**.

---

## Step 1: Install QuantumHPC (1 minute)

### From Source

```bash
# Install Go 1.25+ if not available
# Clone and build
git clone https://github.com/sanjeevrg89/quantumhpc.git
cd quantumhpc
go install ./cmd/quantum

# Verify
quantum --version
```

### Download Binary

```bash
# macOS (ARM64)
curl -L https://github.com/sanjeevrg89/quantumhpc/releases/latest/download/quantum-darwin-arm64 -o quantum
chmod +x quantum
sudo mv quantum /usr/local/bin/
```

---

## Step 2: Setup Kubernetes (2 minutes)

### Option A: Local Kind Cluster (Development)

```bash
# Install kind
curl -Lo ./kind "https://kind.sigs.k8s.io/dl/v0.20.0/kind-darwin-arm64"
chmod +x ./kind
sudo mv ./kind /usr/local/bin/

# Create cluster
kind create cluster --name quantumhpc
```

### Option B: AWS EKS (Production)

```bash
# Install terraform and awscli first
# Then:
cd infrastructure/aws
terraform init
terraform apply
```

---

## Step 3: Submit Your First Job (30 seconds)

### Your Existing HPC Script

```bash
#!/bin/bash
#SBATCH --job-name=training --nodes=2 --gpus-per-node=4
#SBATCH --time=01:00:00

# Your training code here
python train.py --epochs 100
```

### Submit with QuantumHPC

```bash
# Submit the job
quantum submit train.sh

# Check status
quantum queue

# View logs
quantum logs <job-id>
```

---

## Common Use Cases

### PyTorch Training

```bash
# Your existing script works as-is
quantum submit pytorch_train.sh
```

### Multi-Cloud Deployment

```bash
# Run on Azure instead of default
quantum submit train.sh --cloud=azure

# Run on GCP
quantum submit train.sh --cloud=gcp
```

### Inference

```bash
quantum submit inference.sh --scheduler=kubernetes
```

---

## Configuration

### Config File (~/.quantum/config.yaml)

```yaml
default_scheduler: kueue
default_cloud: aws
namespace: default
enable_topology: true
```

### Environment Variables

```bash
export QUANTUM_CONFIG=~/.quantum/config.yaml
export KUBECONFIG=~/.kube/config
```

---

## Troubleshooting

### Installation Issues

```bash
# Check Go version
go version

# Ensure $GOPATH/bin is in PATH
echo $PATH
```

### Cluster Connection Issues

```bash
# Check kubectl
kubectl cluster-info

# Check config
kubectl config current-context
```

### Job Submission Issues

```bash
# Enable debug output
quantum submit script.sh --debug

# Check scheduler status
quantum status
```

---

## Next Steps

1. **[Deployment Guide](DEPLOYMENT-GUIDE.md)** - Production deployment
2. **[Migration Guides](docs/)** - Migrate from Slurm/LSF/PBS
3. **[Contributing](CONTRIBUTING.md)** - Contribute to QuantumHPC
4. **[CLI Reference](docs/api-reference.md)** - Full CLI documentation

---

## Support

- **Issues:** https://github.com/sanjeevrg89/quantumhpc/issues
- **Discussions:** https://github.com/sanjeevrg89/quantumhpc/discussions
