# Grid Engine / SGE Parser

Package `gridengine` parses `#$` directives from Grid Engine (SGE/UGE/OGE) job scripts, producing a scheduler-agnostic `ir.JobSpec`.

## Overview

Grid Engine (originally Sun Grid Engine, now available as Son of Grid Engine, Univa Grid Engine, and Altair Grid Engine) uses `#$` directives embedded in shell scripts. Because `#$` is also valid shell comment syntax (the `$` refers to the shell PID variable), the parser validates each `#$` line against known SGE flag patterns before treating it as a directive.

**Directive prefix:** `#$` followed by a known SGE flag

## Installation

This package is part of the `hpcparser` module:

```
github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/gridengine
```

No separate installation is required.

## Usage

```go
import (
    "strings"

    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/gridengine"
)

// Basic usage
parser := gridengine.NewParser()
spec, err := parser.Parse(strings.NewReader(script))

// With options
parser := gridengine.NewParser(
    gridengine.WithStrict(),
    gridengine.WithLogger(myLogger),
)
spec, err := parser.Parse(strings.NewReader(script))
```

### Parsing a file

```go
f, err := os.Open("job.sge")
if err != nil {
    return err
}
defer f.Close()

parser := gridengine.NewParser()
spec, err := parser.Parse(f)
```

### Detecting Grid Engine format

```go
parser := gridengine.NewParser()
scheduler, confidence, reasons, err := parser.Detect(strings.NewReader(script))
// scheduler = "gridengine", confidence = 0.0-0.95
```

### Validating without parsing

```go
parser := gridengine.NewParser()
issues, err := parser.Validate(strings.NewReader(script))
for _, issue := range issues {
    fmt.Printf("Line %d: %s\n", issue.Line, issue.Message)
}
```

## Supported Directives

All supported directives are parsed from `#$` comment lines that are followed by a recognized SGE flag. Unknown `#$` lines are treated as shell comments (ignored), not as errors, unless they would otherwise match the flag pattern.

| Directive | Example | JobSpec Field | Notes |
|-----------|---------|---------------|-------|
| `-N` | `#$ -N myjob` | `JobName` | Job name |
| `-q` | `#$ -q all.q` | `Queue` | Queue/cluster name; also sets `QoS` via heuristic |
| `-pe` | `#$ -pe smp 8` | `Resources.NodeCount`, `Resources.CpuCount` | PE-dependent mapping (see PE Handling) |
| `-l h_rt=` | `#$ -l h_rt=02:00:00` | `Resources.Walltime` | Hard runtime limit (preferred) |
| `-l s_rt=` | `#$ -l s_rt=01:30:00` | `Resources.Walltime` | Soft runtime limit (fallback if h_rt not set) |
| `-l h_vmem=` | `#$ -l h_vmem=8G` | `Resources.Memory` | Hard memory per slot (preferred) |
| `-l mem_free=` | `#$ -l mem_free=4G` | `Resources.Memory` | Free memory required (fallback if h_vmem not set) |
| `-l gpu=` | `#$ -l gpu=2` | `Resources.GpuCount` | Number of GPUs |
| `-o` | `#$ -o output.log` | `OutputFile` | SGE variables expanded (see Variable Expansion) |
| `-e` | `#$ -e error.log` | `ErrorFile` | SGE variables expanded |
| `-cwd` | `#$ -cwd` | `Extensions["cwd"]` | Use current working directory (`true`) |
| `-j y` | `#$ -j y` | `ErrorFile` (= `OutputFile`) | Merge stderr into stdout file |
| `-M` | `#$ -M user@example.com` | `MailUser` | Notification email |
| `-m` | `#$ -m bea` | `MailType` | Mail events, normalized to comma-separated labels |
| `-p` | `#$ -p -100` | `Extensions["priority"]` | Scheduling priority (-1023 to +1024) |
| `-h` | `#$ -h` | `Extensions["hold"]` | Submit job in hold state (`true`) |
| `-P` | `#$ -P myproject` | `Account` | Project (takes precedence over `-A`) |
| `-A` | `#$ -A myaccount` | `Account` | Account (last one wins if both `-P` and `-A` present) |
| `-t` | `#$ -t 1-100` | `ArrayIndex` | Array job range |

### Parallel Environment (PE) Handling

The `-pe` directive maps to node/CPU resources based on the PE name:

| PE Name | Interpretation | NodeCount | CpuCount |
|---|---|---|---|
| `smp`, `shared` | Shared memory (single node) | 1 | slots |
| `mpi`, `orte`, `openmpi`, `mpich` | MPI distributed | slots | 1 |
| any other name | Unknown, assume distributed | slots | 1 |

**Examples:**

```bash
#$ -pe smp 16        # NodeCount=1, CpuCount=16
#$ -pe mpi 32        # NodeCount=32, CpuCount=1
#$ -pe openmpi 8     # NodeCount=8, CpuCount=1
#$ -pe my_custom 4   # NodeCount=4, CpuCount=1 (unknown PE, assume distributed)
```

Note: For MPI PEs, the assumption is 1 CPU per slot (node). In practice, many sites configure MPI PEs differently. This is a known limitation.

### Runtime Limit Priority

Both hard and soft runtime limits can be specified:

```bash
#$ -l h_rt=02:00:00   # Hard limit (used if present)
#$ -l s_rt=01:30:00   # Soft limit (used only if h_rt not specified)
```

`h_rt` always takes precedence. `s_rt` is only used when `h_rt` has not been set.

### Memory Specification Priority

Two memory directives exist:

```bash
#$ -l h_vmem=8G       # Hard memory per slot (preferred)
#$ -l mem_free=4G     # Free memory required (fallback)
```

`h_vmem` takes precedence. `mem_free` is used only when `h_vmem` has not been set.

Memory is stored as a raw string (e.g., `"8G"`, `"4096M"`) to preserve scheduler-native formats.

### Stderr/Stdout Merging

```bash
#$ -j y               # Merge stderr into stdout
#$ -o output.log      # Only -o is needed; -e becomes redundant
```

When `-j y` is specified, `ErrorFile` is set to the same path as `OutputFile` after all directives are parsed. This post-parse merge ensures that `-o` has been seen before setting `ErrorFile`.

### Mail Type Normalization

SGE mail type flags are normalized to readable labels:

| SGE Flag | Meaning | Normalized |
|---|---|---|
| `b` | begin | `BEGIN` |
| `e` | end | `END` |
| `a` | abort | `FAIL` |
| `s` | suspend | `SUSPEND` |
| `n` | none | `NONE` |

Multiple flags are combined: `-m bea` becomes `"BEGIN,END,FAIL"`.

### Variable Expansion

SGE variables in file paths are expanded to portable equivalents:

| SGE Variable | Expanded Form |
|---|---|
| `$JOB_ID` | `${SLURM_JOB_ID}` |
| `${JOB_ID}` | `${SLURM_JOB_ID}` |
| `$JOB_NAME` | `${SLURM_JOB_NAME}` |
| `${JOB_NAME}` | `${SLURM_JOB_NAME}` |
| `$SGE_TASK_ID` | `${SLURM_ARRAY_TASK_ID}` |
| `${SGE_TASK_ID}` | `${SLURM_ARRAY_TASK_ID}` |

Note: SGE variables are mapped to Slurm-equivalent names for portability. This is intentional - the IR targets a Slurm-normalized representation.

### Queue-to-QOS Heuristic

The `Queue` field is set from `-q`. A `QoS` value is derived heuristically from the queue name:

| Queue name contains | Mapped QoS |
|---|---|
| `urgent`, `express` | `urgent` |
| `high`, `priority`, `gpu` | `high` |
| `low`, `idle` | `low` |
| anything else | `normal` |

### False Positive Prevention

`#$` is valid shell syntax (the `$` expands to the current process ID). To avoid treating arbitrary shell comments as SGE directives, the parser checks that `#$` is followed by a recognized flag:

Recognized flags: `-N`, `-q`, `-pe`, `-l`, `-o`, `-e`, `-cwd`, `-j`, `-M`, `-m`, `-p`, `-h`, `-P`, `-A`, `-t`, `-v`, `-V`, `-S`, `-b`, `-r`, `-hold_jid`, `-hold_jid_ad`, `-wd`, `-tc`, `-w`

Any `#$` line not followed by one of these flags is silently skipped.

## Detection

The parser detects Grid Engine scripts by counting `#$` lines that are followed by a recognized SGE flag:

- **0 valid directives:** confidence = 0.0
- **1+ valid directives:** confidence = max(0.5, ratio of valid `#$` lines to total lines), capped at 0.95

Scripts with `#$` shell comments but no SGE directives return 0.0 confidence.

## Permissive Defaults

When strict mode is off (default), missing fields receive these defaults:

| Field | Default | Notes |
|---|---|---|
| `Resources.NodeCount` | 1 | Set with `Explicit: false` |
| `Resources.CpuCount` | 1 | Set with `Explicit: false` |
| `Queue` | `"default"` | Set with `Explicit: false` |

## Strict Mode

When `WithStrict()` is used, the parser validates required fields:

- **Job name** (`-N`) must be present
- **Output file** (`-o`) must be present
- **Walltime** (`-l h_rt=` or `-l s_rt=`) must be present
- **Resources** - at least one of: `-pe`, `-l h_vmem=`, or `-l mem_free=`

Unknown directives return errors (not warnings) in strict mode.

```go
parser := gridengine.NewParser(gridengine.WithStrict())
spec, err := parser.Parse(r)
if err != nil {
    // err implements hpcerrors.ErrorList
}
```

## Example Scripts

### Basic serial job

```bash
#!/bin/bash
#$ -N serial_job
#$ -q all.q
#$ -l h_rt=01:00:00
#$ -l h_vmem=4G
#$ -o output.log
#$ -e error.log
#$ -cwd

echo "Running job"
```

### SMP shared memory job

```bash
#!/bin/bash
#$ -N smp_job
#$ -q all.q
#$ -pe smp 16
#$ -l h_rt=04:00:00
#$ -l h_vmem=8G
#$ -o smp_out.log
#$ -e smp_err.log
#$ -cwd
#$ -M user@example.com
#$ -m bea

./parallel_app
```

### MPI parallel job

```bash
#!/bin/bash
#$ -N mpi_job
#$ -q mpi.q
#$ -pe mpi 64
#$ -l h_rt=08:00:00
#$ -l h_vmem=4G
#$ -o mpi.log
#$ -e mpi.err
#$ -P myproject
#$ -cwd

mpirun -np 64 ./my_mpi_app
```

### GPU job

```bash
#!/bin/bash
#$ -N gpu_training
#$ -q gpu.q
#$ -pe smp 8
#$ -l h_rt=12:00:00
#$ -l h_vmem=32G
#$ -l gpu=4
#$ -o training_${JOB_ID}.log
#$ -j y
#$ -cwd

python train.py --gpus 4
```

### Array job

```bash
#!/bin/bash
#$ -N array_job
#$ -q all.q
#$ -l h_rt=02:00:00
#$ -l h_vmem=2G
#$ -t 1-100
#$ -o output_${SGE_TASK_ID}.log
#$ -e error_${SGE_TASK_ID}.log
#$ -cwd

python process.py --index $SGE_TASK_ID
```

### Job submitted on hold

```bash
#!/bin/bash
#$ -N held_job
#$ -q normal.q
#$ -l h_rt=01:00:00
#$ -l h_vmem=4G
#$ -h
#$ -o held.log
#$ -e held.err

echo "This job was submitted on hold"
```

## Known Limitations

1. **MPI PE slot interpretation:** For MPI PEs, the parser assumes 1 CPU per slot (node). Sites that configure MPI PEs with multiple CPUs per slot will see incorrect CpuCount values.

2. **Unknown PE names default to distributed:** Any PE name not in the known list (`smp`, `shared`, `mpi`, `orte`, `openmpi`, `mpich`) is treated as distributed (NodeCount=slots, CpuCount=1). This may be wrong for custom PE configurations.

3. **Variable expansion to Slurm names:** SGE variables (`$JOB_ID`, etc.) are mapped to Slurm equivalents, not kept native. This is intentional for IR portability but may cause confusion when comparing with the original script.

4. **`-A` and `-P` ordering:** Both map to `Account`. The last one encountered in the script wins, regardless of which is `-P` (project) or `-A` (account). In practice, `-P` takes semantic precedence, but the parser does not enforce this ordering.

5. **`-l` resource string parsing:** Only specific resource requests (`h_rt`, `s_rt`, `h_vmem`, `mem_free`, `gpu`) are parsed. Other `-l` arguments (e.g., `h_cpu=`, `mem_req=`, site-specific resources) are treated as unknown directives.

6. **Queue naming conventions:** SGE queue names often contain `@hostname` suffixes (e.g., `all.q@node01`). The full queue name including the host suffix is stored; no normalization is applied.

7. **Hold state only stored in Extensions:** The `-h` hold state is stored in `Extensions["hold"]` = `true`. There is no dedicated field in `ir.JobSpec` for this.

8. **`-cwd` only sets Extensions flag:** The working directory flag `-cwd` sets `Extensions["cwd"] = true` but does not set `WorkingDirectory`. Use the shell environment's `$PWD` to determine the actual directory.

## Extension Fields

The following fields are stored in `spec.Extensions` (not in the main JobSpec struct):

| Key | Type | Source Directive | Description |
|---|---|---|---|
| `priority` | `int` | `-p` | Scheduling priority (-1023 to +1024) |
| `hold` | `bool` | `-h` | Whether job was submitted in hold state |
| `cwd` | `bool` | `-cwd` | Whether to use current working directory |
| `workloadType` | `string` | (auto-detected) | Detected workload type from script body |

## WorkloadType Detection

The parser automatically detects the workload framework from the script body:

| Detected Framework | Detection Signals |
|---|---|
| `pytorch` | `import torch`, `torch.distributed`, `torchrun` |
| `tensorflow` | `import tensorflow`, `tf.distribute` |
| `jax` | `import jax`, `jax.distributed` |
| `mpi` | `mpirun`, `mpiexec` |
| `openfoam` | `openfoam`, `simpleFoam`, `pisoFoam` |
| `gromacs` | `gmx`, `mdrun` |
| `ray` | `ray.init`, `import ray` |
| `spark` | `spark-submit`, `pyspark` |
| `generic-batch` | (default, no framework detected) |
