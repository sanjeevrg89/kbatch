<div align="center">

# Taksha

**The intelligent HPC-to-Kubernetes platform.**

*Named after [Takshashila](https://en.wikipedia.org/wiki/Taxila) -- the world's first university,
where civilizations shared knowledge across boundaries.*

Taksha doesn't just translate your Slurm scripts. It understands them --
predicting memory failures, optimizing parallel strategies, scanning for
vulnerabilities, estimating costs across clouds, and scheduling for minimal
carbon footprint. All before your workload touches a GPU.

[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![Tests](https://img.shields.io/badge/Tests-700%2B_passing-brightgreen)]()
[![Intelligence](https://img.shields.io/badge/Intelligence-10_modules-blueviolet)]()

[Quick Start](#quick-start) · [Intelligence](#intelligence-engine) · [K8s Translation](#kubernetes-translation) · [Cloud Deploy](#cloud-deployment) · [Architecture](#architecture)

</div>

---

## Why Taksha

Other tools translate HPC scripts. Taksha is the only platform that **thinks about your workload** -- analyzing it through 10 intelligence modules before generating a single line of YAML.

| Capability | Others | Taksha |
|---|---|---|
| Parse HPC directives | Yes | Yes -- 6 schedulers, 12 K8s targets |
| Detect framework | Basic | Deep -- inspects imports, model size, data patterns |
| Optimize parallel strategy | No | FSDP/DDP/ZeRO/Pipeline/Tensor selection |
| Predict GPU memory | No | VRAM estimation with OOM risk scoring |
| Security scanning | No | Credential detection, injection, dependency analysis |
| Cost estimation | No | 5-cloud comparison with spot pricing |
| Checkpoint tuning | No | Backend selection, interval, sharding, async |
| Elastic training | No | Auto-scaling with rendezvous configuration |
| Data pipeline optimization | No | Bottleneck detection, format recommendations |
| Profiling injection | No | PyTorch/TF/JAX profiler code generation |
| Carbon-aware scheduling | No | 9-region emissions DB, temporal shifting |
| Historical learning | No | Recommends from best past runs |

---

## Quick Start

```bash
# Install
brew install sanjeevrg89/tap/taksha       # macOS/Linux
# or: go install github.com/lifeiscrazy/quantumhpc/cmd/hpcparser@latest

# Translate -- Slurm to Kubernetes
taksha k8s train.sh > job.yaml

# Analyze -- full intelligence report before you run
taksha intelligence train.sh

# Apply -- deploy directly
taksha apply train.sh
```

---

## Intelligence Engine

One command runs your script through 10 optimization modules:

```bash
$ taksha intelligence train.sh
```

```
  ============================================================
               TAKSHA INTELLIGENCE REPORT
  ============================================================
  Source:        train.sh
  Workload:      PyTorch (detected: torchrun in script)
  GPUs:          32
  Nodes:         4

  --- 1. FRAMEWORK OPTIMIZATION ---
  Strategy:        FSDP
  Mixed Precision: bf16
  Batch Size:      64
  Est. Speedup:    2.8x
  Recommendations:
    [high] Use FSDP with activation checkpointing for 70B+ models
    [high] Enable bf16 mixed precision -- H100 native support

  --- 2. GPU MEMORY PREDICTION ---
  Estimated VRAM:  62.4 GB
  Available VRAM:  80.0 GB
  Utilization:     78%
  Risk:            MODERATE
  Warnings:
    - Large model detected (70B params) -- monitor peak memory

  --- 3. SECURITY SCAN ---
  Score:           85/100
  Findings:        2
    [MEDIUM] dependency: Unpinned pip install detected (line 12)
    [LOW] dependency: pip install without --require-hashes (line 12)

  --- 4. MULTI-CLOUD COST ESTIMATE ---
  Cheapest:        Lambda
  Hourly:          $79.68/hr
  Total:           $1,912.32
  Providers:
    Lambda       $79.68/hr   gpu_1x_h100_sxm5
    CoreWeave    $95.52/hr   h100_80gb_sxm (spot: $62.09)
    AWS          $104.67/hr  p5.48xlarge
    GCP          $108.40/hr  a3-highgpu-8g
    Azure        $110.82/hr  ND96isr_H100_v5

  --- 5. CHECKPOINT STRATEGY ---
  Backend:         fsdp
  Interval:        60m
  Sharded:         true
  Async:           true

  --- 6. ELASTIC TRAINING ---
  Workers:         2 -- 8
  Rendezvous:      c10d

  --- 7. DATA PIPELINE ---
  Bottleneck:      dataloader
  Est. Speedup:    1.3x
    [high] Increase num_workers to saturate I/O pipeline

  --- 8. PROFILING CONFIG ---
  Framework:       pytorch
  Profile Steps:   20 (warmup: 5)
  Stack Traces:    true

  --- 9. CARBON FOOTPRINT ---
  Best Region:     swedencentral (Azure)
  Emissions:       12.480 kg CO2
  Carbon Savings:  95.6% vs worst region
  Schedule:        delay_4h

  ============================================================
            ANALYSIS COMPLETE -- 9 modules
  ============================================================
```

Run specific modules:

```bash
taksha intelligence train.sh --modules security,cost,memory
```

See the [Intelligence Guide](docs/guides/intelligence.md) for detailed documentation of each module.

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

### Before / After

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

### One-Command Deploy

```bash
$ taksha apply train.sh --namespace ml --wait
```

Parses, translates, applies via `kubectl`, and waits for completion. Supports `--dry-run`, `--context`, and `--kubeconfig`.

---

## Cross-Scheduler Conversion

Translate between any of the 6 supported schedulers:

```bash
$ taksha convert --from slurm --to pbs train.sh
$ taksha convert --from pbs --to lsf sim.pbs
$ taksha convert --from lsf --to slurm job.bsub
```

---

## Cloud Deployment

Deploy to any cloud via [SkyPilot](https://skypilot.readthedocs.io/):

```bash
$ taksha deploy train.sh          # Launch on cheapest cloud
$ taksha deploy train.sh --spot   # Use spot instances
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
```

---

## Python SDK

```bash
pip install hpcparser
```

```python
from hpcparser import parse, detect, validate

result = detect(open("train.sh").read())
print(result.scheduler)       # "slurm"
print(result.confidence)      # 0.98

spec = parse(open("train.sh").read(), scheduler="slurm")
print(spec.job_name)          # "ml-training"
print(spec.gpu_count)         # 4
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
git clone https://github.com/sanjeevrg89/taksha.git
cd quantumhpc && make build
```

**Docker**:

```bash
docker run --rm -v $(pwd):/scripts ghcr.io/sanjeevrg89/taksha intelligence /scripts/train.sh
```

---

## Architecture

Interactive diagrams: [High-Level](https://excalidraw.com/#json=dHm7BJ8lvHBkuL5QS-M7D,jykAbW9Xaon1Rodhj_RL8w) | [Intelligence Engine](https://excalidraw.com/#json=4lnzAsLp28Tqmprhsbd65,-TBdU8W2FyudWq_1dyBr4g) | [End-to-End Flow](https://excalidraw.com/#json=3twX0WbtvMHHdUofcKMOx,cz5A9dxxIuWmIus6XuGH3w)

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
                        │   JobSpec    │  representation
                        └──────┬───────┘
                               │
          ┌────────────────────┼────────────────────┐
          │                    │                    │
   ┌──────▼──────┐      ┌─────▼──────┐     ┌──────▼──────┐
   │ Intelligence │      │  K8s YAML  │     │  Cloud/HPC  │
   │  10 modules  │      │ 12 workload│     │  SkyPilot   │
   │  optimize    │      │   types    │     │  PBS/LSF/.. │
   │  predict     │      └────────────┘     └─────────────┘
   │  secure      │
   │  cost        │
   │  checkpoint  │
   │  elastic     │
   │  data        │
   │  profile     │
   │  carbon      │
   │  learn       │
   └──────────────┘
```

The intelligence engine operates on the same IR as the translators. Every module
is stateless, independently testable, and follows the same contract: accept a
`JobSpec` + `WorkloadType`, return a typed decision with recommendations.

**700+ tests. 10 intelligence modules. 6 schedulers. 12 K8s targets. Zero external dependencies at runtime.**

---

## Documentation

| Guide | Description |
|---|---|
| [Getting Started](docs/getting-started.md) | Install, parse, translate in 5 minutes |
| [How Taksha Works](docs/guides/how-taksha-works.md) | End-to-end walkthrough with architecture diagrams |
| [Intelligence Guide](docs/guides/intelligence.md) | Deep dive into all 10 modules |
| [Slurm to Kubernetes](docs/guides/slurm-to-kubernetes.md) | The most common migration path |
| [CLI Reference](docs/reference/cli.md) | Every command and flag |
| [Architecture](docs/concepts/architecture.md) | Pipeline design and IR format |
| [Workload Types](docs/concepts/workload-types.md) | All 12 K8s output types |
| [Cloud Deployment](docs/guides/cloud-deployment.md) | Deploy via SkyPilot |

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines. Run the test suite:

```bash
make test
```

---

## License

Apache 2.0 -- See [LICENSE](LICENSE) for details.
