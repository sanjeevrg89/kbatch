# JobSpec IR Specification

The `JobSpec` is kbatch's intermediate representation (IR). Every parser produces one. Every translator and generator consumes one. It is the universal exchange format between HPC schedulers and Kubernetes.

## Top-Level Fields

| Field | Type | JSON Key | Description |
|-------|------|----------|-------------|
| `SourceScheduler` | `string` | `source_scheduler` | Origin scheduler: `slurm`, `pbs`, `lsf`, `gridengine`, `htcondor`, `loadleveler` |
| `JobName` | `string` | `job_name` | User-assigned job name |
| `Queue` | `string` | `queue` | Target queue or partition |
| `Account` | `string` | `account` | Billing or accounting group |
| `QoS` | `string` | `qos` | Quality-of-service level (Slurm-specific) |
| `Resources` | `Resources` | `resources` | Compute resource requirements (see below) |
| `OutputFile` | `string` | `output_file` | Path for stdout redirection |
| `ErrorFile` | `string` | `error_file` | Path for stderr redirection |
| `WorkingDirectory` | `string` | `working_directory` | Job working directory |
| `MailUser` | `string` | `mail_user` | Email address for notifications |
| `MailType` | `string` | `mail_type` | When to send email: `BEGIN`, `END`, `FAIL`, `ALL` |
| `Dependencies` | `[]string` | `dependencies` | Raw dependency strings |
| `DependencyExpr` | `*DependencyExpr` | `dependency_expr` | Parsed dependency AST (see below) |
| `Constraints` | `string` | `constraints` | Raw Slurm constraint string |
| `ConstraintExpr` | `*ConstraintExpr` | `constraint_expr` | Parsed constraint AST (see below) |
| `Chunks` | `[]Chunk` | `chunks` | PBS heterogeneous resource chunks |
| `Placement` | `*Placement` | `placement` | PBS placement directive |
| `ResourceReq` | `*ResourceRequirement` | `resource_req` | Parsed LSF `-R` string |
| `ArrayIndex` | `string` | `array_index` | Raw array spec string |
| `ArraySpec` | `*ArraySpec` | `array_spec` | Parsed array specification (see below) |
| `ScriptBody` | `string` | `script_body` | Shell commands after all directives |
| `Environment` | `map[string]string` | `environment` | Environment variables to set |
| `DetectedVars` | `[]DetectedVar` | `detected_vars` | Scheduler variables found in script body |
| `Extensions` | `map[string]interface{}` | `extensions` | Scheduler-specific fields |
| `Directives` | `[]Directive` | `directives` | All parsed directives with source locations |

## Resources

| Field | Type | JSON Key | Description |
|-------|------|----------|-------------|
| `NodeCount` | `int` | `node_count` | Number of compute nodes |
| `CpuCount` | `int` | `cpu_count` | CPUs per task or per node |
| `Memory` | `string` | `memory` | Memory requirement (e.g., `"4G"`, `"2048MB"`) |
| `GpuCount` | `int` | `gpu_count` | Number of GPUs |
| `GpuType` | `string` | `gpu_type` | GPU model (e.g., `"V100"`, `"A100"`) |
| `Walltime` | `Duration` | `walltime` | Maximum wall-clock time |
| `TasksPerNode` | `int` | `tasks_per_node` | Tasks per node (MPI jobs) |

## ArraySpec

Represents array job specifications like `1-100:2%10`.

| Field | Type | JSON Key | Description |
|-------|------|----------|-------------|
| `Ranges` | `[]ArrayRange` | `ranges` | List of index ranges |
| `Throttle` | `int` | `throttle` | Max concurrent tasks (0 = unlimited) |
| `Name` | `string` | `name` | Job name from LSF-style `name[spec]` syntax |
| `Raw` | `string` | `raw` | Original string for round-trip |

### ArrayRange

| Field | Type | Description |
|-------|------|-------------|
| `Start` | `int` | First index (inclusive) |
| `End` | `int` | Last index (inclusive) |
| `Step` | `int` | Stride (0 means 1) |

## DependencyExpr

AST for job dependency expressions. Leaf nodes have `Type` and `Targets`. Interior nodes have `Op` and `Children`.

| Field | Type | JSON Key | Description |
|-------|------|----------|-------------|
| `Op` | `DependencyOp` | `op` | Boolean operator: `and`, `or`, `not` |
| `Type` | `DependencyType` | `type` | Leaf: `afterok`, `afterfail`, `afterany`, `afterstart`, `aftercorr`, `singleton`, `before`, `beforeok`, `beforefail` |
| `Targets` | `[]string` | `targets` | Job IDs this dependency references |
| `Negate` | `bool` | `negate` | Inverts the condition |
| `ExitCode` | `int` | `exit_code` | Specific exit code (LSF/LoadLeveler) |
| `Children` | `[]*DependencyExpr` | `children` | Sub-expressions for interior nodes |
| `Raw` | `string` | `raw` | Original string (root node only) |

## ConstraintExpr

AST for Slurm `--constraint` expressions. Leaf nodes have `Feature`. Interior nodes have `Op` and `Children`.

| Field | Type | JSON Key | Description |
|-------|------|----------|-------------|
| `Op` | `ConstraintOp` | `op` | Operator: `&` (AND), `\|` (OR), `match_or` (bracket) |
| `Feature` | `string` | `feature` | Feature name (e.g., `"gpu"`, `"haswell"`) |
| `Count` | `int` | `count` | Multiplier from `feature*N` syntax |
| `Children` | `[]*ConstraintExpr` | `children` | Sub-expressions |
| `Raw` | `string` | `raw` | Original string (root node only) |

## DetectedVar

Scheduler-specific environment variables found in the script body.

| Field | Type | Description |
|-------|------|-------------|
| `Name` | `string` | Variable name (e.g., `SLURM_JOB_ID`) |
| `Scheduler` | `string` | Source scheduler |
| `Canonical` | `string` | Scheduler-neutral name (e.g., `job_id`) |
| `Class` | `string` | `derivable` or `runtime` |
| `Line` | `int` | 1-based line number |
| `Column` | `int` | 1-based column number |

## Directive

Preserves parsed directives for provenance and round-trip.

| Field | Type | Description |
|-------|------|-------------|
| `Line` | `int` | 1-based line number |
| `Column` | `int` | 1-based column |
| `EndColumn` | `int` | 1-based end column |
| `Key` | `string` | Normalized directive key |
| `Value` | `string` | Parsed value |
| `Raw` | `string` | Original line text |
| `Explicit` | `bool` | `true` if from script, `false` if default |

## PBS-Specific: Chunk

| Field | Type | Description |
|-------|------|-------------|
| `Count` | `int` | Number of this chunk type |
| `NCpus` | `int` | CPUs per chunk |
| `Mem` | `string` | Memory per chunk |
| `NGpus` | `int` | GPUs per chunk |
| `MpiProcs` | `int` | MPI processes per chunk |
| `Custom` | `map[string]string` | Additional resource key-value pairs |

## PBS-Specific: Placement

| Field | Type | Description |
|-------|------|-------------|
| `Arrangement` | `PlacementType` | `pack`, `scatter`, `free`, `excl` |
| `Sharing` | `string` | `excl`, `shared`, `exclhost` |
| `GroupBy` | `string` | Placement group constraint |

## LSF-Specific: ResourceRequirement

| Field | Type | Description |
|-------|------|-------------|
| `Select` | `string` | Host selection expression |
| `Order` | `string` | Host sort order |
| `Rusage` | `[]RusageEntry` | Resource reservations |
| `Span` | `string` | Task distribution |
| `Same` | `string` | Homogeneity constraint |
| `Raw` | `string` | Original `-R` string |

### RusageEntry

| Field | Type | Description |
|-------|------|-------------|
| `Resource` | `string` | Resource name (e.g., `mem`, `ngpus`) |
| `Value` | `string` | Amount to reserve |
| `Duration` | `int` | Reservation duration (minutes, 0 = unlimited) |
| `Decay` | `int` | Decay rate (0 = none) |

## JSON Example

```bash
kbatch parse job.sh --format json
```

```json
{
  "source_scheduler": "slurm",
  "job_name": "gpu-train",
  "queue": "gpu",
  "account": "ml-team",
  "resources": {
    "node_count": 4,
    "cpu_count": 8,
    "memory": "256G",
    "gpu_count": 8,
    "gpu_type": "A100",
    "walltime": 43200000000000,
    "tasks_per_node": 0
  },
  "output_file": "train-%j.out",
  "array_spec": {
    "ranges": [{"start": 1, "end": 100, "step": 2}],
    "throttle": 10,
    "raw": "1-100:2%10"
  },
  "dependency_expr": {
    "op": "and",
    "children": [
      {"type": "afterok", "targets": ["12345"]},
      {"type": "afterok", "targets": ["12346"]}
    ],
    "raw": "afterok:12345,afterok:12346"
  },
  "script_body": "torchrun --nproc_per_node=8 train.py\n",
  "directives": [
    {"Line": 2, "Column": 1, "Key": "--job-name", "Value": "gpu-train", "Raw": "#SBATCH --job-name=gpu-train", "Explicit": true}
  ]
}
```
