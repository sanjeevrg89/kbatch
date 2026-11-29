# JobSpec IR: Universal HPC Job Description Specification

**Version:** 1.0.0-draft
**Status:** Draft
**Authors:** kbatch Contributors

---

## Overview

JobSpec IR (Intermediate Representation) is an open specification for describing HPC workloads in a scheduler-agnostic format. It serves the same role for HPC jobs that OCI Image Spec serves for containers — a universal, portable description that any tool can produce or consume.

### Why This Exists

Every HPC scheduler uses a different format:
- Slurm: `#SBATCH --nodes=4`
- PBS: `#PBS -l nodes=4:ppn=16`
- LSF: `#BSUB -n 64` + `#BSUB -R "span[ptile=16]"`
- Symphony: `#SYM hosts = 4`

All express the same intent: "give me 4 nodes." JobSpec IR captures that intent once, enabling:
- **Translation** between any pair of schedulers
- **Migration** from on-prem HPC to Kubernetes
- **Optimization** by analyzing workload requirements before deployment
- **Tooling** that works across all schedulers

### Design Principles

1. **Scheduler-agnostic** — No field assumes a specific scheduler's semantics
2. **Lossless** — Scheduler-specific features preserved via `Extensions`
3. **Extensible** — New fields can be added without breaking consumers
4. **Self-describing** — `SourceScheduler` and `Directives` enable round-trip fidelity
5. **Typed** — Resources, dependencies, and arrays have structured representations, not raw strings

---

## Specification

### Top-Level Structure

A JobSpec IR document is a JSON or YAML object with the following sections:

| Section | Purpose | Required |
|---------|---------|----------|
| Identity | Job name, source scheduler, provenance | `SourceScheduler` required |
| Resources | Compute requirements (nodes, CPUs, GPUs, memory, time) | No |
| I/O | Output, error, and working directory paths | No |
| Scheduling | Queue, account, QoS, constraints | No |
| Notifications | Email alerts for job events | No |
| Dependencies | Job dependency expressions (DAG) | No |
| Arrays | Parametric sweep / array job specification | No |
| Script | Shell script body and environment variables | No |
| Provenance | Original directives for round-trip conversion | No |
| Extensions | Scheduler-specific fields not in the core spec | No |

---

### Field Reference

#### Identity

| Field | Type | Description |
|-------|------|-------------|
| `source_scheduler` | string | **Required.** Which scheduler originally defined this job. One of: `slurm`, `pbs`, `lsf`, `gridengine`, `htcondor`, `loadleveler`, `symphony`, `flux` |
| `job_name` | string | User-assigned job name |

#### Resources

| Field | Type | Description |
|-------|------|-------------|
| `resources.node_count` | integer | Number of compute nodes requested |
| `resources.cpu_count` | integer | Number of CPU cores per task or per node |
| `resources.memory` | string | Memory requirement (e.g., `"4G"`, `"2048MB"`) |
| `resources.gpu_count` | integer | Number of GPUs requested |
| `resources.gpu_type` | string | GPU model (e.g., `"V100"`, `"A100"`, `"H100"`) |
| `resources.walltime` | duration | Maximum wall-clock time (nanoseconds as integer, or ISO 8601 string) |
| `resources.tasks_per_node` | integer | Tasks per node (MPI jobs) |

#### I/O

| Field | Type | Description |
|-------|------|-------------|
| `output_file` | string | Path for stdout redirection |
| `error_file` | string | Path for stderr redirection |
| `working_directory` | string | Working directory for the job |

#### Scheduling

| Field | Type | Description |
|-------|------|-------------|
| `queue` | string | Target queue or partition |
| `account` | string | Billing/accounting group |
| `qos` | string | Quality-of-service level |
| `constraints` | string | Node feature requirements (e.g., `"gpu"`, `"haswell"`) |
| `constraint_expr` | ConstraintExpr | Parsed constraint AST (Slurm boolean expressions) |

#### Notifications

| Field | Type | Description |
|-------|------|-------------|
| `mail_user` | string | Email address for notifications |
| `mail_type` | string | When to notify: `BEGIN`, `END`, `FAIL`, `ALL` |

#### Dependencies

| Field | Type | Description |
|-------|------|-------------|
| `dependencies` | string[] | Raw dependency expressions |
| `dependency_expr` | DependencyExpr | Parsed dependency DAG (typed, recursive) |

**DependencyExpr** is a recursive tree:

```json
{
  "op": "and",
  "children": [
    { "type": "afterok", "targets": ["12345"] },
    { "type": "afterany", "targets": ["67890"] }
  ]
}
```

Supported dependency types:
- `afterok` — Run after target succeeds
- `afterfail` — Run after target fails
- `afterany` — Run after target completes (any status)
- `aftercorr` — Run after corresponding array task
- `singleton` — Only one instance at a time

Supported operators: `and`, `or`, `not`

#### Arrays

| Field | Type | Description |
|-------|------|-------------|
| `array_index` | string | Raw array expression (e.g., `"1-100"`, `"1-10:2"`) |
| `array_spec` | ArraySpec | Parsed array specification |

**ArraySpec** structure:

```json
{
  "ranges": [
    { "start": 1, "end": 100, "step": 1 }
  ],
  "throttle": 10
}
```

#### Script

| Field | Type | Description |
|-------|------|-------------|
| `script_body` | string | Shell commands after all directives |
| `environment` | map<string,string> | Environment variables to set |
| `detected_vars` | DetectedVar[] | Scheduler-specific env vars found in script body |

**DetectedVar** structure:

```json
{
  "name": "SLURM_JOB_ID",
  "scheduler": "slurm",
  "canonical": "job_id",
  "class": "runtime",
  "line": 15,
  "column": 8
}
```

Variable classes:
- `derivable` — Value can be computed from JobSpec fields
- `runtime` — Value assigned by scheduler at execution time

#### Scheduler-Specific Fields

| Field | Type | Description |
|-------|------|-------------|
| `chunks` | Chunk[] | PBS heterogeneous resource chunks (`select=` with `+`) |
| `placement` | Placement | PBS `-l place=` directive |
| `resource_req` | ResourceRequirement | LSF `-R` parsed requirement |
| `extensions` | map<string,any> | Arbitrary scheduler-specific key-value pairs |

#### Provenance

| Field | Type | Description |
|-------|------|-------------|
| `directives` | Directive[] | All parsed directives in source order |

**Directive** structure:

```json
{
  "line": 3,
  "column": 1,
  "end_column": 25,
  "key": "--nodes",
  "value": "4",
  "raw": "#SBATCH --nodes=4",
  "explicit": true
}
```

---

### Scheduler Mapping Reference

How the same concept maps across schedulers:

| Concept | Slurm | PBS | LSF | GridEngine | HTCondor | LoadLeveler | Symphony |
|---------|-------|-----|-----|------------|----------|-------------|----------|
| Job name | `--job-name` | `-N` | `-J` | `-N` | `+JobName` | `job_name` | `app_name` |
| Nodes | `--nodes` | `-l nodes=` | `-n` + `span` | `-pe` | `machine_count` | `node` | `hosts` |
| CPUs | `--cpus-per-task` | `ncpus` | `-n` | `-pe` slots | `request_cpus` | `total_tasks` | `slots` |
| GPUs | `--gres=gpu:N` | `ngpus` | `-gpu` | `-l gpu=` | `request_gpus` | N/A | `gpu` |
| Memory | `--mem` | `mem` | `-M` | `h_vmem` | `request_memory` | `resources` | `mem_limit` |
| Walltime | `--time` | `-l walltime` | `-W` | `h_rt` | N/A | `wall_clock_limit` | `wall_clock_limit` |
| Queue | `--partition` | `-q` | `-q` | `-q` | N/A | `class` | `consumer` |
| Output | `--output` | `-o` | `-o` | `-o` | `output` | `output` | `stdout` |
| Dependency | `--dependency` | `-W depend=` | `-w` | `-hold_jid` | N/A | `dependency` | `dependency` |
| Array | `--array` | `-J` / `-t` | `[N-M]` | `-t` | `queue N` | N/A | N/A |

---

### Extension Mechanism

The `extensions` field is a map of string keys to arbitrary values. It preserves scheduler-specific features that have no cross-scheduler equivalent:

```json
{
  "extensions": {
    "Exclusive": true,
    "Requeue": true,
    "BeginTime": "2026-01-15T08:00:00",
    "AppProfile": "finance-risk-engine"
  }
}
```

Consumers SHOULD preserve unrecognized extension keys during translation. Generators SHOULD emit warnings for extensions they cannot represent.

---

### Versioning

The spec follows [Semantic Versioning](https://semver.org/):

- **Major**: Breaking changes to required fields or field semantics
- **Minor**: New optional fields or new scheduler support
- **Patch**: Clarifications, typo fixes, example updates

Documents SHOULD include a `spec_version` field when persisted:

```json
{
  "spec_version": "1.0.0",
  "source_scheduler": "slurm",
  ...
}
```

---

## Examples

See the `examples/` directory:

- [`simple-batch.json`](examples/simple-batch.json) — Single-node batch job
- [`distributed-training.json`](examples/distributed-training.json) — Multi-node GPU ML training
- [`array-job.json`](examples/array-job.json) — Parametric sweep with 100 tasks

## JSON Schema

A formal JSON Schema for validation is available at [`schema/jobspec-v1.schema.json`](schema/jobspec-v1.schema.json).

Validate a document:

```bash
# Using ajv-cli
npx ajv validate -s schema/jobspec-v1.schema.json -d examples/simple-batch.json
```

---

## Contributing

To add support for a new scheduler:

1. Write a parser that produces a `JobSpec` from the scheduler's format
2. Write a generator that produces the scheduler's format from a `JobSpec`
3. Add a coverage reporter listing all directives and their mapping status
4. Add entries to the scheduler mapping reference table above
5. Submit a PR with tests

---

## License

This specification is released under the Apache License 2.0.
