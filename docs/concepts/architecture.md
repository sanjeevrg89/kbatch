# Architecture

Taksha is a compiler pipeline for HPC job scripts. It reads scheduler-specific input and produces scheduler-agnostic intermediate representation (IR), which downstream translators consume to generate Kubernetes manifests, SkyPilot YAML, or other scheduler scripts.

**Visual Diagrams** (interactive, editable):

- [High-Level Architecture](https://excalidraw.com/#json=dHm7BJ8lvHBkuL5QS-M7D,jykAbW9Xaon1Rodhj_RL8w) -- Full platform overview
- [Intelligence Engine Detail](https://excalidraw.com/#json=4lnzAsLp28Tqmprhsbd65,-TBdU8W2FyudWq_1dyBr4g) -- 10 modules across 3 tiers
- [End-to-End Flow](https://excalidraw.com/#json=3twX0WbtvMHHdUofcKMOx,cz5A9dxxIuWmIus6XuGH3w) -- Script to deployed workload

See also: [How Taksha Works](../guides/how-taksha-works.md) for a detailed walkthrough.

## Pipeline Overview

```
                         +-----------+
  Slurm job.sh -------->|           |
  PBS   job.sh -------->|  Auto-    |     +----------+     +-------------+
  LSF   job.sh -------->|  Detect   |---->|  Parser   |---->|   JobSpec   |
  Grid Engine  -------->|           |     |  (per     |     |   (IR)      |
  HTCondor     -------->|  Scheduler|     |  sched.)  |     +------+------+
  LoadLeveler  -------->|           |     +----------+            |
                         +-----------+                            |
                                                                  v
                    +--------------------+--------------------+--------+
                    |                    |                    |        |
               +----v-----+      +------v------+      +-----v----+   |   +------v-------+
               | K8s       |      | Generator   |      | SkyPilot |   |   | Intelligence |
               | Translator|      | (cross-     |      | Convert  |   |   | Engine       |
               |           |      |  scheduler) |      |          |   |   | (10 modules) |
               +----+------+      +------+------+      +-----+----+   |   +------+-------+
                    |                    |                    |        |          |
                    v                    v                    v        v          v
              PyTorchJob           PBS script            sky.yaml   JSON/YAML  Optimization
              MPIJob               LSF script                      JobSpec    Decisions
              RayJob               Slurm script
              TFJob, ...           ...
```

## The IR: JobSpec

The `JobSpec` is the universal exchange format. Every parser produces one. Every translator consumes one. It contains:

| Section | Fields | Purpose |
|---------|--------|---------|
| Identity | `JobName`, `Queue`, `Account`, `QoS` | Job metadata |
| Resources | `NodeCount`, `CpuCount`, `GpuCount`, `GpuType`, `Memory`, `Walltime`, `TasksPerNode` | Compute requirements |
| I/O | `OutputFile`, `ErrorFile`, `WorkingDirectory` | File paths |
| Scheduling | `Dependencies`, `DependencyExpr`, `Constraints`, `ConstraintExpr`, `ArraySpec` | Job relationships and placement |
| Notifications | `MailUser`, `MailType` | Email alerts |
| Script | `ScriptBody` | Shell commands after directives |
| Environment | `Environment`, `DetectedVars` | Variables and cross-references |
| Provenance | `Directives`, `SourceScheduler` | Original directive tracking |
| Extensions | `Extensions` | Scheduler-specific fields |

Scheduler-specific types (`Chunks` for PBS, `ResourceReq` for LSF) are preserved in the IR for lossless round-trip conversion.

## Auto-Detection

When you run `taksha parse job.sh` without `--scheduler`, every registered parser runs its `Detect()` method against the script. Each parser scores the input on a 0.0-1.0 confidence scale based on directive patterns:

| Scheduler | Detected By |
|-----------|-------------|
| Slurm | `#SBATCH` directives |
| PBS | `#PBS` directives |
| LSF | `#BSUB` directives |
| Grid Engine | `#$` directives |
| HTCondor | `key=value` pairs (`executable`, `universe`, `queue`) |
| LoadLeveler | `# @` or `#@` directives |

The parser with the highest confidence (above the 0.3 threshold) wins. You can bypass detection with `--scheduler slurm`.

## Workload Type Detection

When generating Kubernetes manifests with `taksha k8s`, the translator examines the script body and IR to determine the appropriate K8s resource type:

1. **User override**: `--type pytorchjob` always wins
2. **Extensions**: If the parser tagged a workload type (e.g., HTCondor universe=mpi)
3. **Script body analysis**: Imports like `torch.distributed`, `horovod`, `ray`, `tensorflow`, `dask`, `vllm` trigger the matching type
4. **Fallback**: Plain Kubernetes `Job`

See [Workload Types](workload-types.md) for the full detection table.

## Intelligence Engine

The `taksha intelligence` command runs the parsed IR through 10 analysis modules organized in three tiers:

**Pre-Flight Intelligence (v1.1-v1.2)**
| Module | Entry Point | Purpose |
|---|---|---|
| Framework Optimizer | `Optimize()` | Distributed training strategy selection |
| Memory Predictor | `PredictMemory()` | GPU VRAM estimation and OOM risk |
| Security Scanner | `ScanScript()` | Static vulnerability analysis |
| Cost Estimator | `EstimateCost()` | Multi-cloud cost comparison |

**Runtime Intelligence (v1.3)**
| Module | Entry Point | Purpose |
|---|---|---|
| Checkpoint | `RecommendCheckpoint()` | Fault tolerance configuration |
| Elastic Training | `RecommendElastic()` | Auto-scaling worker management |
| Data Pipeline | `OptimizeDataPipeline()` | Data loading optimization |

**Operational Intelligence (v2.0)**
| Module | Entry Point | Purpose |
|---|---|---|
| Profiler | `GenerateProfilingConfig()` / `AnalyzeProfile()` | Bottleneck detection |
| Cluster Router | `RouteWorkload()` | Multi-cluster placement |
| Carbon-Aware | `RecommendCarbonAware()` | Emissions-optimized scheduling |
| Learning | `LearningOptimizer.Recommend()` | Historical optimization |

Every module follows the same contract: accept a `slurm.JobSpec` and `slurm.WorkloadType`, return a typed decision struct. Modules are stateless and safe for concurrent use.

## Cross-Scheduler Translation

The `taksha convert` command chains the parser and generator:

```
Source script -> Parser -> JobSpec (IR) -> Generator -> Target script
```

This is inherently lossy. Features unique to one scheduler (PBS chunks, Slurm constraints, LSF resource requirement expressions) may not have equivalents in the target. Taksha emits diagnostic warnings for every lossy translation. Use `--strict` to fail on any information loss.

## Parser Registry

Parsers are registered at startup via `schedulers.RegisterAll()`. Each parser implements:

- `Parse(r io.Reader) (*ir.JobSpec, error)` -- basic parsing
- `Detect(r io.Reader) (scheduler string, confidence float64, reasons []string, err error)` -- auto-detection
- `Validate(r io.Reader) ([]ValidationError, error)` -- syntax checking

Generators implement a symmetric `Generate(spec *ir.JobSpec, opts ...GenerateOption) (string, error)` interface.

Both registries support concurrent access and are safe for use in server contexts.

## Project Layout

```
cmd/hpcparser/          CLI entry point (Cobra commands)
pkg/hpcparser/
  ir/                   Intermediate representation types
  parser/               Parser interface, registry, detection
  generator/            Generator interface, registry
  schedulers/           Per-scheduler parser + generator implementations
    slurm/              Slurm parser + generator
    pbs/                PBS parser + generator
    lsf/                LSF parser + generator
    gridengine/         Grid Engine parser + generator
    htcondor/           HTCondor parser + generator
    loadleveler/        LoadLeveler parser + generator
  skypilot/             SkyPilot YAML generation
  envvar/               Cross-scheduler environment variable tables
  coverage/             Directive coverage reporting
  errors/               Compiler-style diagnostic formatting
pkg/intelligence/        Intelligence engine (10 modules)
  framework_optimizer.go   FSDP/DDP/ZeRO strategy selection
  memory_predictor.go      GPU VRAM prediction
  security_scanner.go      Script vulnerability analysis
  cost_estimator.go        Multi-cloud cost estimation
  checkpoint.go            Fault tolerance configuration
  elastic.go               Elastic training auto-scaling
  data_optimizer.go        Data pipeline optimization
  profiler.go              Framework-native profiling
  cluster_router.go        Multi-cluster workload routing
  carbon.go                Carbon-aware scheduling
  learning.go              Historical job learning
  doc.go                   Package documentation
pkg/translate/          K8s manifest translators (PyTorchJob, MPIJob, etc.)
pkg/slurm/              Slurm-specific types bridged to K8s translators
testdata/               Golden test fixtures per scheduler
```
