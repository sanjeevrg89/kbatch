# How kbatch Works

kbatch is a four-stage pipeline that takes any HPC job script and produces an
optimized, secured, cost-analyzed Kubernetes workload.

## Architecture Diagrams

- [High-Level Architecture](https://excalidraw.com/#json=dHm7BJ8lvHBkuL5QS-M7D,jykAbW9Xaon1Rodhj_RL8w) -- Full platform overview: 6 schedulers, IR, intelligence engine, K8s translation, cloud deployment
- [Intelligence Engine Detail](https://excalidraw.com/#json=4lnzAsLp28Tqmprhsbd65,-TBdU8W2FyudWq_1dyBr4g) -- 10 modules across 3 tiers: pre-flight, runtime, operational
- [End-to-End Flow](https://excalidraw.com/#json=3twX0WbtvMHHdUofcKMOx,cz5A9dxxIuWmIus6XuGH3w) -- Step-by-step walkthrough from script to deployed workload

## The Four Stages

### Stage 1: Parse

kbatch reads your HPC script and automatically detects which scheduler wrote it.
Six parsers run their `Detect()` method against the input, each scoring on a
0.0-1.0 confidence scale. The highest-confidence parser wins.

```
train.sh  -->  Auto-Detect (Slurm 98%)  -->  Slurm Parser  -->  IR JobSpec
```

The parser extracts every directive into a unified **Intermediate Representation
(IR)** called `JobSpec` -- a scheduler-agnostic struct containing:

| Section | What It Captures |
|---|---|
| Resources | GPUs, nodes, CPUs, memory, walltime |
| Identity | Job name, queue, account, QoS |
| I/O | Output/error files, working directory |
| Scheduling | Dependencies, constraints, array specs |
| Script | Shell commands after directives |
| Extensions | Scheduler-specific fields (PBS chunks, LSF resource reqs) |

**Supported schedulers**: Slurm (`#SBATCH`), PBS (`#PBS`), LSF (`#BSUB`),
Grid Engine (`#$`), HTCondor (`key=value`), LoadLeveler (`#@`).

**Workload type detection** then examines the script body for framework
imports (`torch.distributed`, `mpirun`, `ray.init`, etc.) and maps to one
of 12 Kubernetes resource types.

### Stage 2: Analyze

The parsed IR feeds into kbatch's intelligence engine -- 10 stateless modules
that each accept a `JobSpec` + `WorkloadType` and return a typed decision
struct with actionable recommendations.

```bash
kbatch intelligence train.sh
```

The modules run in three tiers:

**Pre-Flight (catch issues before launch)**

| Module | What It Does | Example Output |
|---|---|---|
| Framework Optimizer | Selects parallel strategy | "Use FSDP with bf16 for 2.8x speedup" |
| Memory Predictor | Estimates VRAM usage | "62.4 GB / 80 GB -- MODERATE risk" |
| Security Scanner | Detects vulnerabilities | "Unpinned pip install on line 12" |
| Cost Estimator | Compares 5 cloud providers | "Lambda $79/hr, CoreWeave spot $62/hr" |

**Runtime (optimize resilience during execution)**

| Module | What It Does | Example Output |
|---|---|---|
| Checkpoint Strategy | Configures fault tolerance | "FSDP sharded, 60min interval, async" |
| Elastic Training | Sets up auto-scaling | "2-8 workers, c10d rendezvous" |
| Data Pipeline | Fixes data bottlenecks | "Increase num_workers, use FFCV for 3x" |

**Operational (govern where and how workloads run)**

| Module | What It Does | Example Output |
|---|---|---|
| Profiler | Injects framework profiling | "PyTorch profiler, 20 steps, stack traces" |
| Cluster Router | Picks optimal cluster | "us-west-2: score 87/100, NVLink, $2.49/hr" |
| Carbon-Aware | Minimizes emissions | "Sweden: 20 gCO2/kWh, 96% savings vs Tokyo" |
| Learning | Recommends from history | "Based on 8 similar jobs: FSDP, batch=64" |

Every module produces environment variables that can be injected into the
container. The intelligence report consolidates all findings into a single
structured output.

### Stage 3: Translate

The IR -- now enriched with intelligence recommendations -- flows into one of
12 Kubernetes translators:

| Detected Framework | Generated Resource |
|---|---|
| PyTorch (`torchrun`, `torch.distributed`) | `PyTorchJob` |
| TensorFlow (`tf.distribute`) | `TFJob` |
| JAX (`jax.pmap`, `jax.distributed`) | `JAXJob` |
| MPI (`mpirun`, `mpiexec`) | `MPIJob` |
| Ray (`ray.init`) | `RayJob` |
| vLLM (`vllm serve`) | `Deployment` |
| Spark (`spark-submit`) | `SparkApplication` |
| Dask (`dask.distributed`) | `DaskJob` |
| XGBoost (`xgboost`) | `XGBoostJob` |
| Ray Serve (`ray.serve`) | `RayService` |
| KServe (model serving) | `InferenceService` |
| Everything else | `Job` |

Each translator maps HPC concepts to Kubernetes-native equivalents:

```
--nodes=4           -->  replicas: 4
--gres=gpu:a100:8   -->  nvidia.com/gpu: "8" + node selector
--time=24:00:00     -->  activeDeadlineSeconds: 86400
--mem=64G           -->  memory: 64Gi (requests + limits)
--partition=gpu     -->  nodeAffinity rules
```

The output is production-ready YAML with proper `apiVersion`, `kind`,
resource requests/limits, and Kueue queue labels.

### Stage 4: Deploy

Three deployment paths:

**Direct apply** -- translates and deploys in one command:

```bash
kbatch apply train.sh --namespace ml --wait
```

This runs `kubectl apply -f -` with the generated manifest, optionally
waiting for the workload to reach its completion condition.

**Cloud deploy** -- launches on the cheapest cloud via SkyPilot:

```bash
kbatch deploy train.sh --spot --max-cost 2.50
```

**Cross-scheduler** -- converts between HPC schedulers:

```bash
kbatch convert --from slurm --to pbs train.sh
```

## Design Principles

**Compiler architecture.** kbatch is a compiler, not a template engine. The
IR decouples parsing from translation, allowing any-to-any conversion.
Adding a new scheduler requires only a parser and generator -- all existing
translators work automatically.

**Stateless modules.** Every intelligence module is a pure function:
`(JobSpec, WorkloadType) -> Decision`. No database, no side effects, no
external API calls. This makes them independently testable and safe for
concurrent use.

**Recommendations, not mandates.** Intelligence modules produce suggestions
with impact ratings (`high`, `medium`, `low`) and environment variables.
Users choose what to apply. The `intelligence` command is read-only -- it
never modifies your script or cluster.

**700+ tests.** Every module, every translator, every parser has test
coverage. The intelligence engine alone has 131 tests. CLI integration
tests verify end-to-end behavior.
