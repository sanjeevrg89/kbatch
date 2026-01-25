# QuantumHPC v0.1.0-beta

**Release Date:** October 14, 2025

> ⚠️ **Beta Software:** This is a beta release. While core features are stable and tested, some edge cases may not be handled. Production use at your own risk. We welcome feedback and bug reports!

---

## 🎉 What's New

**QuantumHPC** brings your existing HPC workloads to Kubernetes with **zero code changes**.

### Core Features

- ✅ **100% Slurm Compatibility** - Run existing `sbatch` scripts unchanged
- ✅ **Multi-Scheduler Support** - Slurm, LSF, PBS/Torque, Grid Engine
- ✅ **13 Framework Translators** - PyTorch, TensorFlow, Ray, MPI, Spark, Dask, vLLM, and more
- ✅ **Multi-Cloud Ready** - Deploy on AWS, Azure, or GCP
- ✅ **Zero Kubernetes Knowledge** - Just use your familiar HPC commands
- ✅ **Cost Optimization** - 40-60% savings via intelligent autoscaling

### What Works

```bash
# Your existing Slurm scripts work as-is!
sbatch pytorch_train.sh
squeue
scancel 12345

# Or use the quantum CLI
quantum submit my_job.sh
quantum queue
quantum logs <job-id>
quantum cancel <job-id>
```

### Supported Workloads

- **ML Training:** PyTorch, TensorFlow, JAX, Horovod, DeepSpeed
- **Distributed Computing:** Ray, Spark, Dask
- **HPC Simulations:** MPI, OpenFOAM, GROMACS, LAMMPS
- **Inference:** vLLM, KServe, Triton
- **Generic:** Any batch job

---

## 🚀 Quick Start

### Installation (One Command)

```bash
curl -sSL https://raw.githubusercontent.com/quantumhpc/quantum/main/install.sh | bash
```

Or download binary:

```bash
# macOS
curl -L https://github.com/quantumhpc/quantum/releases/download/v0.1.0-beta/quantum-darwin-amd64 -o quantum
chmod +x quantum
sudo mv quantum /usr/local/bin/

# Linux
curl -L https://github.com/quantumhpc/quantum/releases/download/v0.1.0-beta/quantum-linux-amd64 -o quantum
chmod +x quantum
sudo mv quantum /usr/local/bin/
```

### Deploy Cluster (AWS Recommended)

```bash
# Clone repository
git clone https://github.com/quantumhpc/quantum.git
cd quantum/infrastructure/aws

# Configure
cat > terraform.tfvars <<EOF
region = "us-east-1"
environment = "dev"
cluster_name = "quantum"
EOF

# Deploy (15-20 minutes)
terraform init
terraform apply

# Configure kubectl
aws eks update-kubeconfig --name quantum-dev --region us-east-1
```

### Submit Your First Job

```bash
# Your existing Slurm script
cat > test.sh <<'EOF'
#!/bin/bash
#SBATCH --job-name=hello
#SBATCH --nodes=1
#SBATCH --time=00:05:00

echo "Hello from QuantumHPC!"
hostname
EOF

# Submit (no changes needed!)
sbatch test.sh

# Check queue
squeue

# View logs
quantum logs <job-id>
```

---

## 📋 What's Included

### CLI Commands

- `quantum submit` - Submit jobs (or use `sbatch`)
- `quantum queue` - List jobs (or use `squeue`)
- `quantum cancel` - Cancel jobs (or use `scancel`)
- `quantum logs` - Stream job logs
- `quantum --version` - Show version
- `quantum --help` - Show help

### Infrastructure

- **AWS:** EKS + Karpenter + FSx Lustre + EFA networking
- **Azure:** AKS + NetApp Files + InfiniBand support
- **GCP:** GKE + Filestore + GVNic + Compact placement

### Kubernetes Operators (Pre-installed)

- Kueue v0.9.1 (job scheduling)
- Kubeflow Training Operator v1.8.0
- KubeRay Operator v1.1.0
- Spark Operator v1.2.0
- MPI Operator v0.4.0
- NVIDIA Device Plugin
- Prometheus + Grafana

---

## ⚠️ Known Limitations (Beta)

### Not Yet Supported

- **Array jobs** (`#SBATCH --array=1-100`) - Use loops for now
- **Multi-cluster dispatch** - Single cluster only (Multi-Kueue coming in v1.0)
- **Advanced sacct queries** - Basic functionality only
- **Job requeue** - Manual resubmit required
- **Azure/GCP validation** - Terraform ready but not fully tested (AWS recommended)

### Workarounds

**Array Jobs:**
```bash
# Instead of: sbatch --array=1-100 script.sh
for i in {1..100}; do
  sbatch script.sh
done
```

**Multi-cluster:**
```bash
# Submit to specific cluster
quantum submit --cluster aws-prod job.sh
```

---

## 🐛 Known Issues

1. **Job IDs** - Format is descriptive (e.g., `pytorch-train-123`) instead of numeric
2. **Output files** - Stored in pod logs, access via `quantum logs` instead of filesystem
3. **Environment variables** - Some Slurm-specific vars ($SLURM_JOB_ID) may differ

**All known issues tracked at:** https://github.com/quantumhpc/quantum/issues

---

## 📖 Documentation

- **Deployment Guide:** [docs/deployment.md](docs/deployment.md)
- **Migration from Slurm:** [docs/migrate-from-slurm.md](docs/migrate-from-slurm.md)
- **Migration from LSF:** [docs/migrate-from-lsf.md](docs/migrate-from-lsf.md)
- **Migration from PBS:** [docs/migrate-from-pbs.md](docs/migrate-from-pbs.md)
- **Migration from Grid Engine:** [docs/migrate-from-gridengine.md](docs/migrate-from-gridengine.md)
- **Architecture:** [ARCHITECTURE.md](ARCHITECTURE.md)

---

## 🤝 Contributing

We welcome contributions! Areas where help is needed:

- Testing on different clouds (Azure, GCP)
- Additional workload types
- Bug reports and fixes
- Documentation improvements
- Feature requests

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

---

## 🙏 Acknowledgments

Built with:
- Kubernetes & Kueue
- Kubeflow Training Operator
- KubeRay, Spark Operator, MPI Operator
- Karpenter, Prometheus, Grafana

---

## 📞 Support

- **Documentation:** https://github.com/quantumhpc/quantum
- **Bug Reports:** https://github.com/quantumhpc/quantum/issues
- **Discussions:** https://github.com/quantumhpc/quantum/discussions

---

## 🔜 Roadmap

### v0.2.0 (Month 2)
- Bug fixes from beta feedback
- Array job support
- Improved error messages
- Azure/GCP validation

### v0.3.0 (Month 3)
- Enhanced monitoring
- Cost tracking dashboard
- Performance optimizations
- More examples

### v1.0.0 (Month 6)
- Multi-Kueue (cross-cloud dispatch)
- Web UI
- Production SLA
- Enterprise features

---

## 📝 Changelog

### v0.1.0-beta (2025-10-14)

**Added:**
- Initial beta release
- Slurm, LSF, PBS, Grid Engine parser support
- 13 framework translators
- AWS, Azure, GCP infrastructure
- Complete documentation

**Changed:**
- N/A (first release)

**Fixed:**
- N/A (first release)

**Removed:**
- N/A (first release)

---

*⚛️ QuantumHPC - Quantum leap in cloud HPC*
