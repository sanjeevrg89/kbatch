# Supported Directives

This document summarizes which directives each scheduler parser handles and how they map to JobSpec IR fields.

## Quick Reference

Run the interactive coverage report:

```bash
kbatch coverage
```

Filter by scheduler:

```bash
kbatch coverage --scheduler slurm
```

Filter by status:

```bash
kbatch coverage --status partial,unsupported
```

JSON output for tooling:

```bash
kbatch coverage --format json
```

## Cross-Scheduler Equivalence Matrix

See which directives map to the same IR field:

```bash
kbatch coverage matrix
```

Filter by concept:

```bash
kbatch coverage matrix --concept memory
kbatch coverage matrix --concept gpu
```

## Directive-to-IR Mapping

| IR Field | Slurm | PBS | LSF | Grid Engine | HTCondor | LoadLeveler |
|----------|-------|-----|-----|-------------|----------|-------------|
| `JobName` | `--job-name`, `-J` | `-N` | `-J` | `-N` | `+JobName` | `job_name` |
| `Queue` | `--partition`, `-p` | `-q` | `-q` | `-q` | -- | `class` |
| `Account` | `--account`, `-A` | `-A`, `-P` | `-P`, `-G` | `-P`, `-A` | `accounting_group` | `account_no` |
| `NodeCount` | `--nodes`, `-N` | `-l nodes=`, `-l select=` | derived from `-n`+span | `-pe` | -- | `node` |
| `CpuCount` | `--cpus-per-task` | `:ncpus=`, `:ppn=` | `-R "span[ptile=]"` | `-pe smp N` | `request_cpus` | `tasks_per_node` |
| `GpuCount` | `--gres=gpu:N` | `:ngpus=`, `:gpus=` | `-gpu "num="` | `-l gpu=` | `request_gpus` | -- |
| `GpuType` | `--gres=gpu:TYPE:N` | -- | -- | -- | -- | -- |
| `Memory` | `--mem` | `-l mem=`, `:mem=` | `-M`, `-R "rusage[mem=]"` | `-l h_vmem=` | `request_memory` | `resources` |
| `Walltime` | `--time` | `-l walltime=` | `-W` | `-l h_rt=` | -- | `wall_clock_limit` |
| `TasksPerNode` | `--ntasks-per-node` | `:mpiprocs=` | derived from span | -- | -- | `tasks_per_node` |
| `OutputFile` | `--output`, `-o` | `-o` | `-o` | `-o` | `output` | `output` |
| `ErrorFile` | `--error`, `-e` | `-e` | `-e` | `-e` | `error` | `error` |
| `MailUser` | `--mail-user` | `-M` | `-u` | `-M` | `notify_user` | `notify_user` |
| `MailType` | `--mail-type` | `-m` | `-B`, `-N` | `-m` | `notification` | `notification` |
| `ArrayIndex` | `--array` | `-J` | `-J name[spec]` | `-t` | `queue N` | -- |
| `Dependencies` | `--dependency` | `-W depend=` | `-w` | -- | DAGMan | `dependency` |
| `Constraints` | `--constraint`, `-C` | -- | -- | -- | `requirements` | -- |
| `QoS` | `--qos` | -- | -- | -- | -- | -- |
| `WorkingDirectory` | `--chdir` | -- | `-cwd` | `-cwd` | `initialdir` | -- |
| `Environment` | `--export` | `-v`, `-V` | -- | `-v` | `environment` | `environment` |

`--` indicates the scheduler has no standard directive for this field.

## Coverage Status Legend

| Status | Meaning |
|--------|---------|
| `supported` | Fully parsed and mapped to IR |
| `partial` | Parsed with some limitations |
| `ignored` | Recognized but not mapped (e.g., display-only) |
| `unsupported` | Not recognized by the parser |

## CI Verification

Gate your CI pipeline on directive coverage:

```bash
kbatch coverage --verify
```

Exits non-zero if any `supported` or `partial` directive lacks a test fixture. This prevents regressions when adding new directives.

## Detailed Per-Scheduler Coverage

For the full per-scheduler directive tables (which the `kbatch coverage` command generates dynamically), see the existing [directive-coverage.md](../directive-coverage.md) reference or run the command directly.

```bash
kbatch coverage --scheduler slurm --format markdown
kbatch coverage --scheduler pbs --format markdown
kbatch coverage --scheduler lsf --format markdown
kbatch coverage --scheduler gridengine --format markdown
kbatch coverage --scheduler htcondor --format markdown
kbatch coverage --scheduler loadleveler --format markdown
```
