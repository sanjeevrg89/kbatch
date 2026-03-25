# Intelligence Engine

Taksha's intelligence engine analyzes HPC job scripts and generates actionable optimization recommendations for distributed training, cost, security, resilience, and sustainability. It consists of 10 modules organized into three tiers that mirror the workload lifecycle: **Pre-Flight** (before launch), **Runtime** (during execution), and **Operational** (fleet-scale scheduling).

## How It Works

Every module follows the same contract: accept a parsed `JobSpec` and `WorkloadType`, return a typed decision struct with concrete recommendations, environment variables, impact ratings, and human-readable explanations. All modules are stateless, independently testable, and safe for concurrent use.

The engine reads your HPC script, detects the ML framework and resource requirements, and runs the selected modules against the parsed specification. You get back a structured report you can act on immediately.

## Usage

Run the full intelligence suite against a script:

```bash
taksha intelligence train.sh
```

Run specific modules only:

```bash
taksha intelligence train.sh --modules security,cost
```

Override the auto-detected workload type:

```bash
taksha intelligence train.sh --type pytorchjob
```

Read from stdin:

```bash
cat job.sh | taksha intelligence
```

## Module Tiers

| Tier | Version | Modules | Purpose |
|------|---------|---------|---------|
| Pre-Flight | v1.1--v1.2 | Framework Optimizer, Memory Predictor, Security Scanner, Cost Estimator | Catch issues before the job launches |
| Runtime | v1.3 | Checkpoint Strategy, Elastic Training, Data Pipeline Optimizer | Optimize resilience and throughput during execution |
| Operational | v2.0 | Profiler, Multi-Cluster Router, Carbon-Aware Scheduler, Historical Learning | Fleet-scale scheduling and continuous improvement |

---

## Pre-Flight Intelligence

### 1. Framework Optimizer (v1.1)

**Function**: `Optimize(spec, workloadType) -> OptimizationPlan`

Recommends the optimal distributed training strategy based on GPU count, node count, framework type, and interconnect topology.

**Strategy selection logic**:

| Total GPUs | PyTorch / JAX | Other Frameworks |
|------------|---------------|------------------|
| 1 | None | None |
| 2--8 | DDP | DDP |
| 9--32 | FSDP | ZeRO-2 |
| 33--128 | FSDP | ZeRO-3 |
| 128+ | FSDP + Tensor Parallel | FSDP |

Special cases:
- **Ray workloads** return `none` (Ray manages its own parallelism).
- **MPI workloads** cap at DDP; FSDP is not applicable.
- **HPC simulation workloads** (OpenFOAM, GROMACS, LAMMPS) skip ML parallelism entirely.

The plan includes three configuration areas:

- **Memory config**: gradient checkpointing, activation recomputation, CPU offload, optimal batch size, mixed precision mode (`fp16`, `bf16`, `fp32`).
- **Network config**: RDMA, NVLink, gradient compression, NCCL algorithm (`Ring` or `Tree`).
- **Data config**: number of workers, prefetch factor, pin memory.

Each recommendation carries an impact rating (`high`, `medium`, `low`) and whether it can be auto-applied.

---

### 2. GPU Memory Predictor (v1.2)

**Function**: `PredictMemory(spec, workloadType) -> MemoryPrediction`

Estimates VRAM consumption from model parameters, optimizer state, gradients, and activations -- then flags OOM risk before the job launches.

**Model detection**: The predictor recognizes common architectures by scanning the script content:

| Pattern | Parameters |
|---------|-----------|
| `llama-70b` | 70B |
| `llama-13b` | 13B |
| `llama-7b` | 7B |
| `gpt-2` | 500M |
| `bert-large` | 340M |
| `bert-base` | 110M |
| `vit-large` | 300M |
| `resnet50` | 25M |

**GPU VRAM table**: Maps GPU model strings (from GRES or constraint fields) to available VRAM. Supports variants like `a100-80g` (80 GB), `v100-32g` (32 GB), and standard models.

**Optimization detection**: The predictor also scans for memory-saving techniques already present in the script -- gradient checkpointing, mixed precision, quantization, LoRA, and CPU offload -- and factors them into the estimate.

**Risk levels**:

| Risk | Utilization | Meaning |
|------|-------------|---------|
| Safe | < 70% | Comfortable headroom |
| Moderate | 70--85% | Workable but watch for spikes |
| High | 85--95% | Likely to OOM under load |
| Critical | > 95% | Will almost certainly OOM |

---

### 3. Security Scanner (v1.2)

**Function**: `ScanScript(script) -> SecurityScan`

Performs static security analysis of HPC scripts line-by-line, detecting six categories of vulnerabilities.

**Finding categories and severity**:

| Category | Severity | Score Penalty | Examples |
|----------|----------|---------------|----------|
| Hardcoded credentials | Critical | -25 | AWS keys (`AKIA...`), passwords, API keys, private keys |
| Unsafe pip installs | High | -15 | `--trusted-host`, installing from HTTP URLs |
| Privilege escalation | High | -15 | Running as root, `chmod 777`, `sudo` |
| Code injection | Medium | -10 | `eval`, `exec`, unquoted variables |
| Data exposure | Medium | -10 | World-readable sensitive files |
| Dependency risk | Low | -5 | Unpinned versions, deprecated packages |

**Scoring**: Starts at 100 (clean). Each finding deducts points based on severity. The final score gives you a quick read on script safety.

Each finding includes:
- The offending line number and evidence
- A remediation suggestion

---

### 4. Cost Estimator (v1.2)

**Function**: `EstimateCost(spec, workloadType) -> CostEstimate`

Computes multi-cloud cost breakdowns across five providers with spot pricing estimates.

**Supported providers and GPU pricing** (on-demand $/hr per GPU):

| GPU | AWS | GCP | Azure | CoreWeave | Lambda Labs |
|-----|-----|-----|-------|-----------|-------------|
| A100 (40 GB) | $3.06 | $2.95 | $3.40 | $2.06 | $1.10 |
| A100 (80 GB) | $4.10 | $3.92 | $4.50 | $2.21 | $1.29 |
| H100 | $4.76 | $4.54 | $5.10 | $2.49 | -- |
| V100 | $0.74 | $0.74 | $0.90 | -- | $0.50 |

**Spot pricing**: Estimated at a 65% discount from on-demand (`spotDiscount = 0.35`). The estimator reports per-provider spot costs and savings percentages.

Each `ProviderEstimate` includes:
- Instance type mapping for the provider
- Hourly cost (all GPUs, all nodes)
- Total cost (hourly cost multiplied by walltime)
- Spot price and savings percentage
- Region recommendation

The output identifies the cheapest provider and includes cost-saving recommendations.

---

## Runtime Intelligence

### 5. Checkpoint Strategy (v1.3)

**Function**: `RecommendCheckpoint(spec, workloadType, memPrediction) -> CheckpointStrategy`

Selects the checkpoint backend, interval, and sharding strategy based on walltime, model size, spot instance risk, and framework.

**Backend selection**:

| Framework Detected | Backend |
|--------------------|---------|
| FSDP workloads | `fsdp` |
| DeepSpeed workloads | `deepspeed` |
| PyTorch Lightning | `pytorch_lightning` |
| HuggingFace Trainer | `huggingface` |
| Generic PyTorch | `pytorch` |

**Interval tuning** (based on walltime):

| Walltime | Interval |
|----------|----------|
| < 1 hour | Checkpointing disabled |
| 1--4 hours | 30 minutes |
| 4--24 hours | 60 minutes |
| > 24 hours | 120 minutes |

**Adjustments**:
- **Spot instances**: Interval is halved (more frequent saves to reduce lost work).
- **Sharded checkpoints**: Enabled when estimated model size exceeds 10 GB or node count exceeds 4.
- **Async checkpoints**: Enabled for jobs exceeding 8 hours (non-blocking saves).
- **Storage path**: Defaults to `/checkpoints` with injected environment variables for the chosen backend.

---

### 6. Elastic Training (v1.3)

**Function**: `RecommendElastic(spec, workloadType) -> ElasticConfig`

Configures elastic training with auto-scaling worker bounds, rendezvous backends, and framework-specific environment variables.

**Supported frameworks**:

| Workload Type | Framework | Rendezvous |
|---------------|-----------|------------|
| PyTorch | `torchrun` | `c10d` (small) or `etcd` (large) |
| MPI | `horovod` | -- |
| Ray / RayTrain | `ray` | -- |

**Scaling bounds**:
- `MinWorkers = max(1, nodes / 2)`
- `MaxWorkers = nodes * 2`
- Spot instances override `MinWorkers` to 1 (allows degraded single-worker operation).

**Rendezvous backend**: Uses `c10d` for clusters with 8 or fewer nodes, `etcd` for larger clusters where `c10d` may not scale.

Elastic training is only enabled for multi-node jobs (`nodes > 1`) using a supported framework.

---

### 7. Data Pipeline Optimizer (v1.3)

**Function**: `OptimizeDataPipeline(spec, workloadType, script) -> DataPipelineRecommendation`

Scans the training script for data loading patterns and identifies bottlenecks.

**Bottleneck classification**:

| Bottleneck | Trigger |
|------------|---------|
| `dataloader` | `num_workers=0`, missing `pin_memory` |
| `io` | S3/GCS access, CSV/JSON raw formats |
| `preprocessing` | Raw image loading without FFCV or WebDataset |
| `none` | No issues detected |

**Format recommendations**:

| Current State | Recommended Format | Expected Speedup |
|---------------|-------------------|------------------|
| Raw images (ImageFolder, PIL) | FFCV | 3x |
| Large-scale raw data | WebDataset | 2x |
| CSV/JSON tabular | Parquet | 1.5x |

**Tuning recommendations**:
- **Workers**: Sets `num_workers` to `min(cpus_per_task, gpus * 4)` if unset or set to 0.
- **Pin memory**: Recommends `pin_memory=True` for GPU workloads.
- **Prefetch factor**: Recommends `prefetch_factor=2` or higher for multi-worker loaders.
- **Caching**: Recommends local SSD caching for remote data (S3/GCS).

---

## Operational Intelligence

### 8. Profiler (v2.0)

**Functions**: `GenerateProfilingConfig(spec, workloadType) -> ProfilingConfig` and `AnalyzeProfile(metrics) -> ProfilingAnalysis`

Injects framework-native profiler code and classifies performance bottlenecks.

**Framework-specific profiling**:

| Framework | Profiler | Activities | Stack Traces |
|-----------|----------|------------|--------------|
| PyTorch | `torch.profiler` | CPU, CUDA | Yes |
| TensorFlow | `tf.profiler` | CPU, CUDA | No |
| JAX | `jax.profiler` | CPU, TPU | No |

Default configuration: 20 profile steps with 5 warmup steps. Output is written to `/profiling`.

**Bottleneck classification**:

| Category | Symptoms |
|----------|----------|
| `compute` | High GPU utilization, GPU-bound kernels |
| `communication` | High % of time in AllReduce, NCCL ops |
| `dataloader` | GPU idle waiting for data batches |
| `memory` | Frequent allocation/deallocation, swapping |
| `balanced` | No single dominant bottleneck |

Each bottleneck type produces actionable recommendations with specific environment variables to apply.

**Injected environment variables**:

```
TAKSHA_PROFILE_ENABLED=1
TAKSHA_PROFILE_STEPS=20
TAKSHA_PROFILE_OUTPUT=/profiling
```

---

### 9. Multi-Cluster Router (v2.0)

**Function**: `RouteWorkload(spec, workloadType, clusters) -> RoutingDecision`

Scores available Kubernetes clusters and recommends optimal workload placement.

**Scoring weights** (default for training workloads):

| Factor | Weight |
|--------|--------|
| Cost | 40% |
| GPU Availability | 25% |
| Network Features | 20% |
| Latency | 15% |

**Inference rebalancing**: When the workload category is `Inference/Serving`, the weights shift to prioritize latency (40%), with cost, availability, and network adjusted accordingly.

**Hard filters** (clusters that fail these are excluded):

| Requirement | Condition |
|-------------|-----------|
| MPI workloads | Cluster must have InfiniBand or RDMA |
| Large training (> 32 GPUs) | Cluster must have NVLink |

**Additional scoring adjustments**:
- **Cross-region MPI**: Penalized with a 0.5x multiplier (MPI is latency-sensitive).
- **Spot pricing**: Spot-eligible workloads (checkpointable, > 4 hours) prefer clusters with spot availability.
- **Split-cluster recommendations**: When no single cluster has enough GPUs, the router suggests splitting across clusters.

The output includes the recommended cluster, estimated cost, alternatives with reasons, and wait time estimates.

---

### 10. Carbon-Aware Scheduler (v2.0)

**Function**: `RecommendCarbonAware(spec, workloadType) -> CarbonAwareDecision`

Estimates job emissions across cloud regions and recommends the lowest-carbon option.

**Region carbon intensity database** (2026 averages):

| Region | Provider | gCO2/kWh | Renewable % |
|--------|----------|----------|-------------|
| swedencentral | Azure | 20 | 98% |
| europe-north1 | GCP | 30 | 95% |
| us-west-2 | AWS | 85 | 90% |
| europe-west1 | GCP | 120 | 75% |
| northeurope | Azure | 280 | 55% |
| us-east | CoreWeave | 300 | 40% |
| us-east-1 | AWS | 350 | 45% |
| us-central | Lambda | 400 | 35% |
| ap-northeast-1 | AWS | 450 | 25% |

**GPU power models** (TDP in watts):

| GPU | TDP |
|-----|-----|
| V100 | 300W |
| A100 | 400W |
| H100 | 700W |
| B200 | 1000W |

Unknown GPU types default to 400W. CPU overhead is estimated at 10W per core.

**Emissions calculation**: `total_kWh = (gpu_watts * gpu_count + cpu_watts * cpu_count) * hours / 1000`, then `kg_CO2 = total_kWh * intensity / 1000`.

**Additional outputs**:
- **Water usage**: Estimated at 0.5 litres per GPU-hour.
- **Temporal shifting**: Recommends delaying jobs to off-peak hours for an estimated 15% carbon reduction.
- **Driving equivalence**: Converts total emissions to equivalent driving kilometres (at 0.21 kg CO2/km) to make the number tangible.
- **Carbon savings**: Reports the percentage savings between the recommended (lowest-carbon) and worst-case region.

---

## Historical Learning (v2.0)

**Struct**: `LearningOptimizer` with `RecordJob(record)` and `Recommend(spec, workloadType) -> HistoricalRecommendation`

Records job outcomes and recommends settings from the best-performing historical runs.

**What gets recorded** (per job):

| Field | Description |
|-------|-------------|
| `GPUType` | GPU model used |
| `GPUCount` | Total GPU count |
| `WorkloadType` | Detected workload type |
| `Strategy` | Parallel strategy used |
| `BatchSize` | Training batch size |
| `MixedPrecision` | Precision mode |
| `ThroughputGPU` | Samples/sec/GPU or tokens/sec/GPU |
| `GPUUtilization` | 0--100% |
| `PeakMemoryGB` | Peak VRAM usage |
| `Settings` | All environment variables and settings |

**Matching criteria**: A historical job matches when all three conditions hold:
1. Same GPU type (case-insensitive).
2. Same workload type.
3. Similar GPU count (within +/- 50% of the target).

**Confidence scoring** (based on number of matching records):

| Matching Records | Confidence |
|------------------|------------|
| 0 | 0.0 |
| 1--2 | 0.3 |
| 3--5 | 0.6 |
| 6--10 | 0.8 |
| 11+ | 0.95 |

**Recommendation logic**: Successful matches are sorted by throughput (descending). The settings from the best-performing job -- strategy, batch size, precision, and all environment variables -- are returned as the recommendation. When the best and worst performers diverge significantly, the optimizer highlights the throughput gap.

With zero matching records, the optimizer returns a fallback message advising you to run more jobs to build history.

---

## Architecture Notes

All 10 modules share these design properties:

- **Stateless**: No module holds state between calls (except `LearningOptimizer`, which accumulates records).
- **Independently testable**: Each module has a corresponding `_test.go` file with full coverage.
- **Common helpers**: GPU type inference, GRES parsing, spot detection, and workload type categorization are shared across modules.
- **Typed outputs**: Every module returns a distinct struct -- not generic maps or strings -- making it straightforward to consume results programmatically.

Source: `pkg/intelligence/`
