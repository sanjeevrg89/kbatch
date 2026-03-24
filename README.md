<div align="center">

# 🔥 Taksha

**Translate any HPC script to Kubernetes. One command.**

*Named after [Takshashila](https://en.wikipedia.org/wiki/Taxila) -- the world's first university,
where civilizations shared knowledge across boundaries.*

`taksha k8s job.sh` → your Slurm script just became a PyTorchJob.


[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![Tests](https://img.shields.io/badge/Tests-60%2F60_passing-brightgreen)]()

[Quick Start](#quick-start) · [K8s Translation](#kubernetes-translation) · [Cross-Scheduler](#cross-scheduler-conversion) · [Cloud Deploy](#cloud-deployment) · [Python SDK](#python-sdk)

</div>

---

## The Problem

You have thousands of Slurm scripts. You need Kubernetes. Rewriting them by hand is not an option.

## The Solution

```bash
$ taksha k8s train.sh
```

<details>
<summary>Output: a production-ready PyTorchJob manifest</summary>

```yaml
apiVersion: kubeflow.org/v1
kind: PyTorchJob
metadata:
  name: ml-training
  labels:
    kueue.x-k8s.io/queue-name: gpu
spec:
  pytorchReplicaSpecs:
    Master:
      replicas: 1
      template:
        spec:
          containers:
            - name: pytorch
              image: pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime
              resources:
                limits:
                  nvidia.com/gpu: "4"
                  memory: 64Gi
                requests:
                  nvidia.com/gpu: "4"
                  cpu: "8"
                  memory: 64Gi
    Worker:
      replicas: 1
      ...
```

</details>

---

## Before / After

```bash
# train.sh                              # taksha k8s train.sh
#!/bin/bash                              apiVersion: kubeflow.org/v1
#SBATCH --job-name=ml-training           kind: PyTorchJob
#SBATCH --nodes=2                        metadata:
#SBATCH --cpus-per-task=8                  name: ml-training
#SBATCH --gres=gpu:a100:4               spec:
#SBATCH --time=24:00:00                    pytorchReplicaSpecs:
#SBATCH --mem=64G                            Master:
#SBATCH --partition=gpu                        template:
                                                 spec:
srun python train.py --distributed                 containers:
                                                     - resources:
                                                         limits:
                                                           nvidia.com/gpu: "4"
```

Your `#SBATCH` directives become Kubernetes-native resource specs. GPU types, node counts, memory limits -- all mapped automatically.

---

## Quick Start

```bash
# Install
brew install sanjeevrg89/tap/taksha       # macOS/Linux
# or: go install github.com/lifeiscrazy/quantumhpc/cmd/hpcparser@latest

# Parse -- see what Taksha extracts from your script
taksha validate train.sh

# Translate -- get a K8s manifest
taksha k8s train.sh > job.yaml

# Apply
kubectl apply -f job.yaml
```

---

## What Taksha Understands

### Input: 6 HPC Schedulers

| Scheduler | Directive | Example |
|-----------|-----------|---------|
| **Slurm** | `#SBATCH` | `#SBATCH --gres=gpu:a100:4` |
| **PBS/Torque** | `#PBS` | `#PBS -l nodes=4:ppn=8` |
| **LSF** | `#BSUB` | `#BSUB -n 32 -R "span[ptile=8]"` |
| **Grid Engine** | `#$` | `#$ -pe mpi 16` |
| **HTCondor** | `key = value` | `request_gpus = 4` |
| **LoadLeveler** | `#@` | `#@ node = 4` |

### Output: 12 Kubernetes Workload Types

| Framework Detected | K8s Resource Generated | Trigger Pattern |
|--------------------|----------------------|-----------------|
| PyTorch DDP | `PyTorchJob` | `torch.distributed`, `torchrun` |
| TensorFlow | `TFJob` | `tf.distribute`, `tensorflow` |
| JAX | `JAXJob` | `jax.pmap`, `jax.distributed` |
| XGBoost | `XGBoostJob` | `xgboost.dask`, `xgb.train` |
| MPI | `MPIJob` | `mpirun`, `mpiexec` |
| Ray | `RayJob` | `ray.init`, `ray start` |
| Ray Serve | `RayService` | `ray.serve` |
| Spark | `SparkApplication` | `spark-submit`, `pyspark` |
| Dask | `DaskJob` | `dask.distributed` |
| vLLM | `Deployment` | `vllm serve`, `vllm.entrypoints` |
| KServe | `InferenceService` | `kserve`, model serving patterns |
| Generic | `Job` | Everything else |

---

## Kubernetes Translation

### PyTorch Training

```bash
$ taksha k8s pytorch_train.sh
```

```yaml
kind: PyTorchJob
spec:
  pytorchReplicaSpecs:
    Master:
      replicas: 1
    Worker:
      replicas: 3
      template:
        spec:
          containers:
            - resources:
                limits:
                  nvidia.com/gpu: "8"
```

### MPI Simulation

```bash
$ taksha k8s mpi_sim.sh
```

```yaml
kind: MPIJob
spec:
  slotsPerWorker: 8
  mpiReplicaSpecs:
    Launcher:
      replicas: 1
    Worker:
      replicas: 4
      template:
        spec:
          containers:
            - resources:
                limits:
                  nvidia.com/gpu: "8"
```

### Generic Batch

```bash
$ taksha k8s batch_job.sh
```

```yaml
kind: Job
spec:
  parallelism: 4
  completions: 4
  template:
    spec:
      containers:
        - resources:
            limits:
              cpu: "16"
              memory: 64Gi
```

---

## Cross-Scheduler Conversion

Translate between any of the 6 supported schedulers:

```bash
$ taksha convert --from slurm --to pbs train.sh
```

```bash
#!/bin/bash
#PBS -N ml-training
#PBS -l select=2:ncpus=8:ngpus=4:mem=64gb
#PBS -l walltime=24:00:00
#PBS -q gpu

srun python train.py --distributed
```

```bash
$ taksha convert --from slurm --to lsf train.sh
$ taksha convert --from pbs --to slurm sim.pbs
```

---

## Cloud Deployment

Deploy parsed HPC jobs to any cloud via [Sky Pilot](https://skypilot.readthedocs.io/):

```bash
$ taksha deploy train.sh --dry-run
```

```yaml
resources:
  cloud: aws
  accelerators: A100:4
  disk_size: 256

num_nodes: 2

setup: |
  pip install torch torchvision

run: |
  srun python train.py --distributed
```

```bash
$ taksha deploy train.sh          # Launch on cheapest cloud
$ taksha status                   # Check cluster status
$ taksha logs mycluster -f        # Stream logs
```

---

## Auto-Detection

Taksha identifies the scheduler from directive patterns -- no flags needed:

```bash
$ taksha detect train.sh
Scheduler: slurm (confidence: 98%)

$ taksha detect sim.pbs
Scheduler: pbs (confidence: 95%)

$ taksha detect job.sub
Scheduler: htcondor (confidence: 92%)
```

---

## Python SDK

```bash
pip install hpcparser
```

```python
from hpcparser import parse, detect, validate

# Detect scheduler type
result = detect(open("train.sh").read())
print(result.scheduler)       # "slurm"
print(result.confidence)      # 0.98

# Parse to structured spec
spec = parse(open("train.sh").read(), scheduler="slurm")
print(spec.job_name)          # "ml-training"
print(spec.gpu_count)         # 4
print(spec.node_count)        # 2

# Validate syntax
v = validate(open("train.sh").read())
print(v.valid)                # True
```

Async support included:

```python
import asyncio
from hpcparser import parse_async

spec = asyncio.run(parse_async(script))
```

---

## Install

**Homebrew** (macOS / Linux):

```bash
brew install sanjeevrg89/tap/taksha
```

**Go install**:

```bash
go install github.com/lifeiscrazy/quantumhpc/cmd/hpcparser@latest
```

**From source**:

```bash
git clone https://github.com/sanjeevrg89/quantumhpc.git
cd quantumhpc && make build   # binary at bin/taksha
```

**Python SDK**:

```bash
pip install hpcparser
```

**Docker**:

```bash
docker run --rm -v $(pwd):/scripts ghcr.io/sanjeevrg89/taksha k8s /scripts/train.sh
```

---

## Architecture

```
                        ┌──────────────┐
                        │  Any Script  │
                        │ Slurm / PBS  │
                        │ LSF / GE ... │
                        └──────┬───────┘
                               │
                        ┌──────▼───────┐
                        │    Parse     │  Auto-detect scheduler,
                        │   6 parsers  │  extract directives
                        └──────┬───────┘
                               │
                        ┌──────▼───────┐
                        │      IR      │  Unified intermediate
                        │              │  representation
                        └──────┬───────┘
                               │
              ┌────────────────┼────────────────┐
              │                │                │
       ┌──────▼──────┐ ┌──────▼──────┐ ┌───────▼──────┐
       │  K8s YAML   │ │ Cloud YAML  │ │  Other HPC   │
       │ 12 workload │ │  Sky Pilot  │ │  scheduler   │
       │   types     │ │ AWS/GCP/Az  │ │  PBS/LSF/... │
       └─────────────┘ └─────────────┘ └──────────────┘
```

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines. Run the test suite:

```bash
make test
```

---

## License

Apache 2.0 -- See [LICENSE](LICENSE) for details.
