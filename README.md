<div align="center">

# kbatch

**The Kubernetes Batch & HPC Compiler.**

*Compile any HPC batch script (Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler, Symphony, Flux) into a unified JobSpec IR, run 10 pre-flight intelligence passes, and emit portable Kubernetes CRDs, cloud configs, or cross-scheduler scripts.*

kbatch doesn't just translate your Slurm scripts. It understands them --
predicting memory failures, optimizing parallel strategies, scanning for
vulnerabilities, estimating costs across clouds, and scheduling for minimal
carbon footprint. All before your workload touches a GPU.

[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![Tests](https://img.shields.io/badge/Tests-750%2B_passing-brightgreen)]()
[![Intelligence](https://img.shields.io/badge/Intelligence-10_modules-blueviolet)]()
[![Schedulers](https://img.shields.io/badge/Schedulers-8_supported-blue)]()
[![K8s Targets](https://img.shields.io/badge/K8s_Targets-15_types-green)]()

[Quick Start](#quick-start) · [Intelligence](#intelligence-engine) · [K8s Translation](#kubernetes-translation) · [CLI Commands](#all-commands) · [Architecture](#architecture)

</div>

---

## Why kbatch

Other tools translate HPC scripts. kbatch is the only platform that **thinks about your workload** -- analyzing it through 10 intelligence modules before generating a single line of YAML.

| Capability | Others | kbatch |
|---|---|---|
| Parse HPC directives | Yes | Yes -- 8 schedulers, 15 K8s targets (incl. JobSet, LWS, TrainJob) |
| Detect framework | Basic | Deep -- inspects imports, model size, data patterns |
| Optimize parallel strategy | No | FSDP/DDP/ZeRO/Pipeline/Tensor selection |
| Predict GPU memory | No | Sharding-aware VRAM estimation (FSDP/ZeRO/TP/LoRA) with OOM risk |
| Security scanning | No | Bash AST (`mvdan.cc/sh`) + credentials + `curl\|sh` + SARIF 2.1.0 |
| CI/CD pre-flight gates | No | `--format json\|sarif`, `--fail-on critical\|high`, `k8s --explain --strict` |
| Cost estimation | No | 5-cloud comparison (A100/H100/H200/B200/L40S) with spot pricing |
| Checkpoint tuning | No | Backend selection, interval, sharding, async |
| Elastic training | No | Auto-scaling with rendezvous configuration |
| Data pipeline optimization | No | Bottleneck detection, format recommendations |
| Profiling injection | No | PyTorch/TF/JAX profiler code generation |
| Carbon-aware scheduling | No | PUE-adjusted 9-region emissions DB, temporal shifting |
| Historical learning | No | Persistent JSON run history (`~/.kbatch/history.json`) |
| Cross-scheduler env vars | No | Full variable equivalence mapping across schedulers |
| Directive coverage CI gate | No | `--verify` exits non-zero if untested directives exist |

---

## Quick Start

```bash
# Install
brew install sanjeevrg89/tap/kbatch       # macOS/Linux
# or: go install github.com/sanjeevrg89/kbatch/cmd/kbatch@latest

# Validate -- check your script for errors
kbatch validate examples/scripts/llama-finetune.sh

# Translate -- Slurm to portable Kubernetes YAML (or --cloud aws|gcp|azure|coreweave)
kbatch k8s examples/scripts/llama-finetune.sh --namespace ml > job.yaml

# Analyze -- full 10-module intelligence report before you run
kbatch intelligence examples/scripts/llama-finetune.sh

# Apply -- deploy directly to your cluster
kbatch apply examples/scripts/llama-finetune.sh --namespace ml --wait
```

---

## Intelligence Engine

One command runs your script through all 10 optimization modules:

```bash
$ kbatch intelligence examples/scripts/llama-finetune.sh
```

```
  ============================================================
                   KBATCH INTELLIGENCE REPORT
  ============================================================
  Source:        examples/scripts/llama-finetune.sh
  Workload:      PyTorch (extension hint: PyTorch)
  GPUs:          32
  Nodes:         4
  Walltime:      24h0m0s

  --- 1. FRAMEWORK OPTIMIZATION ---
  Strategy:        fsdp
  Mixed Precision: bf16
  Batch Size:      1024
  Est. Speedup:    24.0x

  --- 2. GPU MEMORY PREDICTION ---
  Model:           Llama-2-70b (~70.00B params)
  Sharding:        fsdp/zero-3 (32 GPUs)
  Estimated VRAM:  62.0 GB / GPU
  Available VRAM:  40.0 GB / GPU
  Utilization:     155%
  Risk:            CRITICAL
  Warnings:
    - large model (70B params) across 32 GPUs assumes FSDP/ZeRO-3 sharding
    - predicted OOM: estimated per-GPU VRAM exceeds available GPU memory

  --- 3. SECURITY SCAN ---
  Score:           85/100
  Findings:        1
    [HIGH] unsafe-pip-install (line 16): pip install without version pinning: transformers

  --- 4. MULTI-CLOUD COST ESTIMATE ---
  Cheapest:        Lambda
  Hourly:          $35.20/hr
  Total:           $844.80
  Providers:
    Lambda       $35.20/hr  gpu_8x_a100
    CoreWeave    $65.92/hr  A100_NVLINK_80GB
    GCP          $94.40/hr  a2-highgpu-8g (spot: $33.04)
    AWS          $97.92/hr  p4d.24xlarge (spot: $34.27)
    Azure        $108.80/hr  Standard_NC96ads_A100_v4 (spot: $38.08)

  --- 5. CHECKPOINT STRATEGY ---
  Backend:         huggingface   Interval: 60m   Sharded: true   Async: true

  --- 6. ELASTIC TRAINING ---
  Framework:       torchrun      Workers: 2 -- 8   Rendezvous: c10d

  --- 7. DATA PIPELINE ---
  Est. Speedup:    2.1x          Recommendations: pin_memory, prefetch_factor, /dev/shm

  --- 8. PROFILING CONFIG ---
  Framework:       pytorch       Profile Steps: 20 (warmup: 5)   Stack Traces: true

  --- 9. CARBON FOOTPRINT ---
  Best Region:     swedencentral (Azure, 20 gCO2/kWh)
  Emissions:       7.273 kg CO2  (95.4% savings vs worst region, schedule: delay_4h)

  --- 10. HISTORICAL LEARNING ---
  Matching Runs:   0             Confidence: 0%

  ============================================================
                ANALYSIS COMPLETE — 10 modules
  ============================================================
```

Run specific modules, emit JSON/SARIF, or enforce CI policy gates:

```bash
kbatch intelligence train.sh --modules security,cost,memory
kbatch intelligence train.sh --format json
kbatch intelligence train.sh --format sarif > kbatch.sarif
kbatch intelligence train.sh --fail-on high        # Non-zero exit on HIGH/CRITICAL findings or OOM
```

See the [Intelligence Guide](docs/guides/intelligence.md) for detailed documentation of each module.

---

## What kbatch Understands

### Input: 8 HPC Schedulers

| Scheduler | Directive | Example |
|-----------|-----------|---------|
| **Slurm** | `#SBATCH` | `#SBATCH --gres=gpu:a100:4` |
| **PBS/Torque** | `#PBS` | `#PBS -l nodes=4:ppn=8` |
| **LSF** | `#BSUB` | `#BSUB -n 32 -R "span[ptile=8]"` |
| **Grid Engine** | `#$` | `#$ -pe mpi 16` |
| **HTCondor** | `key = value` | `request_gpus = 4` |
| **LoadLeveler** | `#@` | `#@ node = 4` |
| **IBM Symphony** | `#SYM` | `#SYM slots = 16` |
| **Flux Framework** | `#flux:` | `#flux: --nodes=4 --ntasks=32` |

Auto-detection runs all 8 parsers and picks the highest confidence match:

```bash
$ kbatch detect examples/scripts/llama-finetune.sh
{
  "scheduler": "slurm",
  "confidence": 0.9
}
```

### Output: 15 Kubernetes Workload Types

| Framework / Target | K8s Resource Generated | API / Trigger |
|--------------------|----------------------|---------------|
| PyTorch DDP | `PyTorchJob` | `torch.distributed`, `torchrun` |
| Kubeflow Trainer v2 | `TrainJob` | `--type trainjob` (`trainer.kubeflow.org/v1alpha1`) |
| Multi-node SPMD / AI | `JobSet` | `--type jobset` (`jobset.x-k8s.io/v1alpha2`) |
| Multi-host LLM Serving | `LeaderWorkerSet` | `--type lws` (`leaderworkerset.x-k8s.io/v1`) |
| TensorFlow | `TFJob` | `tf.distribute`, `tensorflow` |
| JAX | `JAXJob` | `jax.pmap`, `jax.distributed` |
| XGBoost | `XGBoostJob` | `xgboost.dask`, `xgb.train` |
| MPI | `MPIJob` | `mpirun`, `mpiexec` |
| Ray | `RayJob` | `ray.init`, `ray start` |
| Ray Serve | `RayService` | `ray.serve` |
| Spark | `SparkApplication` | `spark-submit`, `pyspark` |
| Dask | `DaskCluster` | `dask.distributed` |
| vLLM | `Deployment` | `vllm serve`, `vllm.entrypoints` |
| KServe | `InferenceService` | `kserve`, model serving patterns |
| Generic / `--array` | `Job` (Indexed Job) | Everything else (`completionMode: Indexed` for arrays) |

---

## Kubernetes Translation

### Before / After

```bash
# train.sh                              # kbatch k8s train.sh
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
kbatch k8s train.sh --explain                          # Emit portable YAML + migration diagnostics
kbatch k8s train.sh --type jobset --namespace ml       # Kubernetes JobSet (jobset.x-k8s.io/v1alpha2)
kbatch k8s serve.sh --type lws                         # LeaderWorkerSet for multi-host LLM serving
kbatch k8s train.sh --type trainjob                    # Kubeflow Trainer v2 TrainJob
kbatch k8s train.sh --cloud aws --namespace ml         # AWS profile (EFA, FSx Lustre, Karpenter)
kbatch k8s train.sh --cloud gcp --pvc training-data    # GKE profile with custom PVC
kbatch k8s train.sh --strict -o manifest.yaml          # Fail on lossy migration warnings
```

### One-Command Deploy

```bash
$ kbatch apply train.sh --namespace ml --wait
```

Parses, translates, applies via `kubectl`, and waits for completion. Supports `--dry-run`, `--context`, and `--kubeconfig`.

---

## Cross-Scheduler Conversion

Translate between any of the 8 supported schedulers:

```bash
$ kbatch convert --from slurm --to pbs train.sh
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
$ kbatch convert --from slurm --to lsf train.sh
$ kbatch convert --from pbs --to slurm sim.pbs
$ kbatch convert --to gridengine job.sh         # Auto-detect source
```

### Environment Variable Cross-Reference

Map environment variables across schedulers:

```bash
$ kbatch envvar lookup SLURM_JOB_ID
SLURM_JOB_ID (Slurm) equivalents:
  PBS:          PBS_JOBID
  LSF:          LSB_JOBID
  Grid Engine:  JOB_ID
  HTCondor:     ClusterId
  LoadLeveler:  LOADL_STEP_ID

$ kbatch envvar lookup SLURM_JOB_ID --target pbs --json
$ kbatch envvar list --scheduler slurm --class runtime
```

---

## Cloud Deployment

Deploy to any cloud via [SkyPilot](https://skypilot.readthedocs.io/):

```bash
$ kbatch deploy train.sh                 # Launch on cheapest cloud
$ kbatch deploy train.sh --spot          # Use spot/preemptible instances
$ kbatch deploy train.sh --max-cost 2.50 # Cap hourly cost
$ kbatch deploy train.sh --infra aws     # Target specific cloud

$ kbatch status                          # Check cluster status
$ kbatch logs mycluster -f               # Stream logs
$ kbatch cancel mycluster                # Tear down
$ kbatch jobs                            # Managed spot job queue
```

Generate SkyPilot YAML without launching:

```bash
$ kbatch sky-config train.sh > task.yaml
```

---

## Script Validation

Check scripts for syntax errors without generating output:

```bash
$ kbatch validate train.sh
OK: valid (slurm, 0 warnings)

$ kbatch validate train.sh --strict      # Fail on any warning
$ kbatch validate train.sh -s slurm      # Explicit scheduler
```

---

## Directive Coverage

Report which directives each parser supports -- useful for CI gates:

```bash
$ kbatch coverage --scheduler slurm
$ kbatch coverage --status partial,unsupported   # Filter by status
$ kbatch coverage --verify                       # CI gate: exit non-zero if untested
$ kbatch coverage matrix                         # Cross-scheduler equivalence grid
$ kbatch coverage matrix --concept memory        # Filter by concept
```

---

## Python SDK

```bash
pip install kbatch
```

```python
from kbatch import parse, detect, validate, k8s, intelligence, convert

script = open("examples/scripts/llama-finetune.sh").read()

# Detect scheduler & parse to unified JobSpec IR
result = detect(script)
spec = parse(script)

# Compile to Kubernetes JobSet YAML or another HPC scheduler
manifest = k8s(script, workload_type="jobset", namespace="ml")
pbs_script = convert(script, to_scheduler="pbs")

# Run all 10 pre-flight intelligence modules as structured JSON
report = intelligence(script)
print(report["memory"]["EstimatedVRAMGB"], report["security"]["score"])
```

Async support:

```python
import asyncio
from kbatch import parse_async

spec = asyncio.run(parse_async(script))
```

---

## All Commands

| Command | Description |
|---|---|
| `kbatch parse` | Parse any HPC script to structured JSON/YAML |
| `kbatch k8s` | Generate Kubernetes manifest (12 workload types) |
| `kbatch apply` | Translate and deploy directly to Kubernetes |
| `kbatch intelligence` | Run 10-module intelligence analysis |
| `kbatch convert` | Cross-scheduler translation (8 schedulers) |
| `kbatch demo` | 30-second live demo of the full kbatch pipeline |
| `kbatch deploy` | Deploy to cloud via SkyPilot |
| `kbatch detect` | Identify scheduler type with confidence score |
| `kbatch validate` | Check script syntax without translation |
| `kbatch envvar lookup` | Cross-reference environment variables |
| `kbatch envvar list` | List known scheduler variables |
| `kbatch coverage` | Directive coverage reporting |
| `kbatch coverage matrix` | Cross-scheduler equivalence grid |
| `kbatch sky-config` | Generate SkyPilot YAML |
| `kbatch status` | Check SkyPilot cluster status |
| `kbatch logs` | Stream SkyPilot cluster logs |
| `kbatch cancel` | Cancel jobs / tear down clusters |
| `kbatch jobs` | Manage spot job queue |
| `kbatch completion` | Shell completion (bash/zsh/fish) |

Every command supports stdin piping and follows stdout/stderr conventions
(data to stdout, diagnostics to stderr).

See the full [CLI Reference](docs/reference/cli.md) for all flags and options.

---

## Install

**Homebrew** (macOS / Linux):

```bash
brew install sanjeevrg89/tap/kbatch
```

**Go install**:

```bash
go install github.com/sanjeevrg89/kbatch/cmd/kbatch@latest
```

**From source**:

```bash
git clone https://github.com/sanjeevrg89/kbatch.git
cd kbatch && make build
```

**Python SDK**:

```bash
pip install kbatch
```

**Docker**:

```bash
docker run --rm -v $(pwd):/scripts ghcr.io/sanjeevrg89/kbatch intelligence /scripts/train.sh
```

**Shell completion**:

```bash
source <(kbatch completion bash)
source <(kbatch completion zsh)
kbatch completion fish | source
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
                        │   8 parsers  │  extract directives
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

**750+ tests. 10 intelligence modules. 8 schedulers. 15 K8s targets. 19 CLI commands. Single static binary.**

---

## Documentation

| Guide | Description |
|---|---|
| [Getting Started](docs/getting-started.md) | Install, parse, translate in 5 minutes |
| [How kbatch Works](docs/guides/how-kbatch-works.md) | End-to-end walkthrough with architecture diagrams |
| [Intelligence Guide](docs/guides/intelligence.md) | Deep dive into all 10 modules |
| [Slurm to Kubernetes](docs/guides/slurm-to-kubernetes.md) | The most common migration path |
| [Cross-Scheduler Conversion](docs/guides/cross-scheduler-conversion.md) | Convert between any 8 schedulers |
| [Cloud Deployment](docs/guides/cloud-deployment.md) | Deploy via SkyPilot |
| [CLI Reference](docs/reference/cli.md) | Every command and flag |
| [Architecture](docs/concepts/architecture.md) | Pipeline design, IR format, intelligence engine |
| [Workload Types](docs/concepts/workload-types.md) | All 12 K8s output types |
| [Supported Schedulers](docs/concepts/supported-schedulers.md) | All 8 input formats |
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
