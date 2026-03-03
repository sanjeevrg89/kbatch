# QuantumHPC Translator

[![CI](https://github.com/sanjeevrg89/quantumhpc/actions/workflows/test.yml/badge.svg)](https://github.com/sanjeevrg89/quantumhpc/actions/workflows/test.yml)
[![Coverage](https://codecov.io/gh/sanjeevrg89/quantumhpc/branch/main/graph/badge.svg)](https://codecov.io/gh/sanjeevrg89/quantumhpc)
[![Go Report Card](https://goreportcard.com/badge/github.com/sanjeevrg89/quantumhpc)](https://goreportcard.com/report/github.com/sanjeevrg89/quantumhpc)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)

**Your existing HPC scripts. Cloud-native Kubernetes. Zero YAML required.**

QuantumHPC Translator converts Slurm, PBS, LSF, and Grid Engine scripts into
Kubernetes workloads automatically. Deploy it on any cloud and let your users
bring their existing HPC workflows.

---

## Why QuantumHPC?

| Challenge | Without QuantumHPC | With QuantumHPC |
|-----------|-------------------|-----------------|
| Migration time | 6-12 months rewriting scripts | Days - scripts work unchanged |
| Training cost | Weeks of K8s training | Zero - teams use familiar commands |
| Risk | High - complete rewrite | Low - existing scripts proven |

**Key Benefits:**
- **Zero Learning Curve**: Users submit the same Slurm/PBS/LSF scripts they've used for years
- **Cloud Native**: Runs on any Kubernetes cluster - CoreWeave, Lambda Labs, Nebius, or your own
- **Production Ready**: Battle-tested translation engine supporting PyTorch, TensorFlow, JAX, and more

---

## Quick Start

```bash
# Install
go install github.com/sanjeevrg89/quantumhpc/cmd/translator@latest

# Or download binary
curl -L https://github.com/sanjeevrg89/quantumhpc/releases/latest/download/quantum-linux-amd64 -o quantum
chmod +x quantum

# Translate a Slurm script
quantum translate my-training-job.sh > job.yaml

# Apply to Kubernetes
kubectl apply -f job.yaml
```

---

## Example

**Your existing Slurm script (`train.sh`):**
```bash
#!/bin/bash
#SBATCH --job-name=ml-training
#SBATCH --nodes=4
#SBATCH --gpus-per-node=8
#SBATCH --time=24:00:00

python train.py --epochs 100
```

**Translate and run:**
```bash
quantum translate train.sh | kubectl apply -f -
```

---

## Supported Schedulers

| Scheduler | Directive | Status | Coverage |
|-----------|-----------|--------|----------|
| Slurm | `#SBATCH` | Stable | 95% of common directives |
| PBS/Torque | `#PBS` | Stable | 90% of common directives |
| LSF | `#BSUB` | Beta | 85% of common directives |
| Grid Engine | `#$` | Beta | 80% of common directives |

---

## Supported Frameworks

| Framework | Auto-Configuration |
|-----------|-------------------|
| PyTorch | DDP, DeepSpeed, FSDP |
| TensorFlow | MultiWorkerMirroredStrategy |
| JAX | pjit, pmap |
| Dask | Scheduler/Worker clusters |
| MPI | OpenMPI, MPICH |
| Ray | Head/Worker clusters |
| Spark | Driver/Executor |
| vLLM | LLM serving |

---

## CLI Commands

```bash
# Translate script to Kubernetes YAML
quantum translate <script.sh>

# Validate script without generating output
quantum validate <script.sh>

# Start API server
quantum serve

# Show version
quantum --version
```

---

## For Companies

**New to QuantumHPC?** Start here:

- **[Getting Started for Companies](docs/GETTING-STARTED-COMPANIES.md)** - Complete guide for enterprise adoption
- **[Quick Start Guide](QUICKSTART.md)** - 2-minute setup
- **[Migration Guides](docs/)** - From Slurm, PBS, LSF, Grid Engine

### Why Companies Choose QuantumHPC

1. **No Rewrite Required** - Existing HPC scripts work unchanged
2. **Gradual Migration** - Move workloads one at a time
3. **Team Productivity** - No Kubernetes training needed
4. **Cost Optimization** - Run on any cloud, avoid vendor lock-in

---

## For Cloud Partners

QuantumHPC uses an "Intel Inside" model - deploy it on your cloud and offer
"Slurm-compatible Kubernetes" to your customers.

**Partner Benefits:**
- "Slurm-compatible" marketing differentiation
- Reduced customer onboarding friction
- Enterprise credibility from HPC ecosystem

**Partner Configs Available:**
- [CoreWeave](deploy/partners/coreweave/)
- [Lambda Labs](deploy/partners/lambda/)
- [Nebius](deploy/partners/nebius/)

See [docs/PARTNER-INTEGRATION.md](docs/PARTNER-INTEGRATION.md) for integration details.

---

## Documentation

| Document | Description |
|----------|-------------|
| [Getting Started for Companies](docs/GETTING-STARTED-COMPANIES.md) | Enterprise adoption guide |
| [Quick Start](QUICKSTART.md) | 2-minute setup |
| [Partner Integration](docs/PARTNER-INTEGRATION.md) | Cloud partner guide |
| [Vision](VISION.md) | Product strategy |

---

## Installation

### From Source
```bash
git clone https://github.com/sanjeevrg89/quantumhpc.git
cd quantumhpc
go install ./cmd/translator
```

### Download Binary
```bash
# Linux (AMD64)
curl -L https://github.com/sanjeevrg89/quantumhpc/releases/latest/download/quantum-linux-amd64 -o quantum

# macOS (ARM64)
curl -L https://github.com/sanjeevrg89/quantumhpc/releases/latest/download/quantum-darwin-arm64 -o quantum

chmod +x quantum
sudo mv quantum /usr/local/bin/
```

### Docker
```bash
docker run --rm -v $(pwd):/workspace quantumhpc/translator:latest \
  quantum translate /workspace/script.sh
```

---

## Support

- **Issues**: https://github.com/sanjeevrg89/quantumhpc/issues
- **Email**: support@quantumhpc.io
- **Enterprise**: sales@quantumhpc.io

---

## CI/CD Pipeline

QuantumHPC uses GitHub Actions for continuous integration and deployment.

### Pipeline Features

| Feature | Description |
|---------|-------------|
| **Cross-platform testing** | Linux, macOS, Windows |
| **Coverage enforcement** | 95% parser, 80% overall |
| **Fuzzing** | Quick fuzz tests on PRs |
| **Linting** | golangci-lint integration |
| **Python SDK tests** | Python 3.9-3.12 matrix |

### Coverage Thresholds

| Package | Threshold | Enforcement |
|---------|-----------|-------------|
| `pkg/parser` | 95% | Blocking |
| Overall | 80% | Warning |

### Running Tests Locally

```bash
# Run all tests
make test

# Run tests with coverage
make test-coverage

# Enforce coverage thresholds
make coverage-enforce

# Generate HTML coverage report
make coverage-html
```

### PR Requirements

All pull requests must:
- Pass all tests on Linux, macOS, and Windows
- Meet parser coverage threshold (95%)
- Pass golangci-lint checks

---

## License

Apache 2.0 - See [LICENSE](LICENSE) for details.
