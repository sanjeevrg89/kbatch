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
[![Schedulers](https://img.shields.io/badge/Schedulers-6_supported-blue)]()
[![K8s Targets](https://img.shields.io/badge/K8s_Targets-12_types-green)]()

[Quick Start](#quick-start) · [Intelligence](#intelligence-engine) · [K8s Translation](#kubernetes-translation) · [CLI Commands](#all-commands) · [Architecture](#architecture)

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
| Cross-scheduler env vars | No | Full variable equivalence mapping across 6 schedulers |
| Directive coverage CI gate | No | `--verify` exits non-zero if untested directives exist |

---

## Quick Start

```bash
# Install
brew install sanjeevrg89/tap/taksha       # macOS/Linux
# or: go install github.com/lifeiscrazy/quantumhpc/cmd/hpcparser@latest

# Validate -- check your script for errors
taksha validate train.sh

# Translate -- Slurm to Kubernetes
taksha k8s train.sh > job.yaml

# Analyze -- full intelligence report before you run
taksha intelligence train.sh

# Apply -- deploy directly to your cluster
taksha apply train.sh --namespace ml --wait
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

Auto-detection runs all 6 parsers and picks the highest confidence match:

```bash
$ taksha detect train.sh
Scheduler: slurm (confidence: 98%)
```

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

```bash
taksha k8s train.sh                      # Auto-detect framework, generate YAML
taksha k8s train.sh --type mpijob        # Override workload type
taksha k8s train.sh -o manifest.yaml     # Write to file
taksha k8s train.sh --namespace ml       # Set namespace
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
$ taksha convert --to gridengine job.sh         # Auto-detect source
```

### Environment Variable Cross-Reference

Map environment variables across schedulers:

```bash
$ taksha envvar lookup SLURM_JOB_ID
SLURM_JOB_ID (Slurm) equivalents:
  PBS:          PBS_JOBID
  LSF:          LSB_JOBID
  Grid Engine:  JOB_ID
  HTCondor:     ClusterId
  LoadLeveler:  LOADL_STEP_ID

$ taksha envvar lookup SLURM_JOB_ID --target pbs --json
$ taksha envvar list --scheduler slurm --class runtime
```

---

## Cloud Deployment

Deploy to any cloud via [SkyPilot](https://skypilot.readthedocs.io/):

```bash
$ taksha deploy train.sh                 # Launch on cheapest cloud
$ taksha deploy train.sh --spot          # Use spot/preemptible instances
$ taksha deploy train.sh --max-cost 2.50 # Cap hourly cost
$ taksha deploy train.sh --infra aws     # Target specific cloud

$ taksha status                          # Check cluster status
$ taksha logs mycluster -f               # Stream logs
$ taksha cancel mycluster                # Tear down
$ taksha jobs                            # Managed spot job queue
```

Generate SkyPilot YAML without launching:

```bash
$ taksha sky-config train.sh > task.yaml
```

---

## Script Validation

Check scripts for syntax errors without generating output:

```bash
$ taksha validate train.sh
OK: valid (slurm, 0 warnings)

$ taksha validate train.sh --strict      # Fail on any warning
$ taksha validate train.sh -s slurm      # Explicit scheduler
```

---

## Directive Coverage

Report which directives each parser supports -- useful for CI gates:

```bash
$ taksha coverage --scheduler slurm
$ taksha coverage --status partial,unsupported   # Filter by status
$ taksha coverage --verify                       # CI gate: exit non-zero if untested
$ taksha coverage matrix                         # Cross-scheduler equivalence grid
$ taksha coverage matrix --concept memory        # Filter by concept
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

Async support:

```python
import asyncio
from hpcparser import parse_async

spec = asyncio.run(parse_async(script))
```

---

## All Commands

| Command | Description |
|---|---|
| `taksha parse` | Parse any HPC script to structured JSON/YAML |
| `taksha k8s` | Generate Kubernetes manifest (12 workload types) |
| `taksha apply` | Translate and deploy directly to Kubernetes |
| `taksha intelligence` | Run 10-module intelligence analysis |
| `taksha convert` | Cross-scheduler translation (6 schedulers) |
| `taksha deploy` | Deploy to cloud via SkyPilot |
| `taksha detect` | Identify scheduler type with confidence score |
| `taksha validate` | Check script syntax without translation |
| `taksha envvar lookup` | Cross-reference environment variables |
| `taksha envvar list` | List known scheduler variables |
| `taksha coverage` | Directive coverage reporting |
| `taksha coverage matrix` | Cross-scheduler equivalence grid |
| `taksha sky-config` | Generate SkyPilot YAML |
| `taksha status` | Check SkyPilot cluster status |
| `taksha logs` | Stream SkyPilot cluster logs |
| `taksha cancel` | Cancel jobs / tear down clusters |
| `taksha jobs` | Manage spot job queue |
| `taksha completion` | Shell completion (bash/zsh/fish) |

Every command supports stdin piping and follows stdout/stderr conventions
(data to stdout, diagnostics to stderr).

See the full [CLI Reference](docs/reference/cli.md) for all flags and options.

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

**Python SDK**:

```bash
pip install hpcparser
```

**Docker**:

```bash
docker run --rm -v $(pwd):/scripts ghcr.io/sanjeevrg89/taksha intelligence /scripts/train.sh
```

**Shell completion**:

```bash
source <(taksha completion bash)
source <(taksha completion zsh)
taksha completion fish | source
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

**700+ tests. 10 intelligence modules. 6 schedulers. 12 K8s targets. 18 CLI commands. Zero external dependencies at runtime.**

---

## Documentation

| Guide | Description |
|---|---|
| [Getting Started](docs/getting-started.md) | Install, parse, translate in 5 minutes |
| [How Taksha Works](docs/guides/how-taksha-works.md) | End-to-end walkthrough with architecture diagrams |
| [Intelligence Guide](docs/guides/intelligence.md) | Deep dive into all 10 modules |
| [Slurm to Kubernetes](docs/guides/slurm-to-kubernetes.md) | The most common migration path |
| [Cross-Scheduler Conversion](docs/guides/cross-scheduler-conversion.md) | Convert between any 6 schedulers |
| [Cloud Deployment](docs/guides/cloud-deployment.md) | Deploy via SkyPilot |
| [CLI Reference](docs/reference/cli.md) | Every command and flag |
| [Architecture](docs/concepts/architecture.md) | Pipeline design, IR format, intelligence engine |
| [Workload Types](docs/concepts/workload-types.md) | All 12 K8s output types |
| [Supported Schedulers](docs/concepts/supported-schedulers.md) | All 6 input formats |
| [Supported Directives](docs/reference/supported-directives.md) | Directive coverage per scheduler |
| [IR Spec](docs/reference/ir-spec.md) | JobSpec intermediate representation |
| [FAQ](docs/faq.md) | Common questions |

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines. Run the test suite:

```bash
make test
```

---

## License

Apache 2.0 -- See [LICENSE](LICENSE) for details.
