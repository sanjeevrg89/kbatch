# PBS / PBS Pro Parser

Package `pbs` parses `#PBS` directives from PBS and PBS Pro job scripts, producing a scheduler-agnostic `ir.JobSpec`.

## Overview

PBS (Portable Batch System) and PBS Pro are widely used HPC schedulers. This parser supports both classic PBS `nodes=` syntax and PBS Pro `select=` syntax for resource specification.

**Directive prefix:** `#PBS`

## Installation

This package is part of the `hpcparser` module:

```
github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/pbs
```

No separate installation is required.

## Usage

```go
import (
    "strings"

    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/pbs"
)

// Basic usage
parser := pbs.NewParser()
spec, err := parser.Parse(strings.NewReader(script))

// With options
parser := pbs.NewParser(
    pbs.WithStrict(),
    pbs.WithLogger(myLogger),
)
spec, err := parser.Parse(strings.NewReader(script))
```

### Parsing a file

```go
f, err := os.Open("job.pbs")
if err != nil {
    return err
}
defer f.Close()

parser := pbs.NewParser()
spec, err := parser.Parse(f)
```

### Detecting PBS format

```go
parser := pbs.NewParser()
scheduler, confidence, reasons, err := parser.Detect(strings.NewReader(script))
// scheduler = "pbs", confidence = 0.0-0.95
```

### Validating without parsing

```go
parser := pbs.NewParser()
issues, err := parser.Validate(strings.NewReader(script))
for _, issue := range issues {
    fmt.Printf("Line %d: %s\n", issue.Line, issue.Message)
}
```

## Supported Directives

All supported directives are parsed from `#PBS` comment lines. Lines with unknown directives are warned about in permissive mode and cause errors in strict mode.

| Directive | Example | JobSpec Field | Notes |
|-----------|---------|---------------|-------|
| `-N` | `#PBS -N myjob` | `JobName` | Job name |
| `-q` | `#PBS -q normal` | `Queue` | Queue name; also sets `QoS` via heuristic |
| `-l walltime=` | `#PBS -l walltime=02:00:00` | `Resources.Walltime` | HH:MM:SS, DD:HH:MM:SS, MM:SS, or plain seconds |
| `-l select=` | `#PBS -l select=2:ncpus=8:mem=16gb:ngpus=1` | `Resources.NodeCount`, `Resources.CpuCount`, `Resources.Memory`, `Resources.GpuCount` | PBS Pro syntax |
| `-l nodes=` | `#PBS -l nodes=2:ppn=8:gpus=1` | `Resources.NodeCount`, `Resources.CpuCount`, `Resources.GpuCount` | Classic PBS syntax |
| `-l mem=` | `#PBS -l mem=32gb` | `Resources.Memory` | Per-job memory; raw string preserved |
| `-o` | `#PBS -o output.log` | `OutputFile` | PBS variables expanded (see Variable Expansion) |
| `-e` | `#PBS -e error.log` | `ErrorFile` | PBS variables expanded |
| `-A` | `#PBS -A myproject` | `Account` | Billing account |
| `-P` | `#PBS -P myproject` | `Account` | Project (overwrites `-A` if both specified; last one wins) |
| `-M` | `#PBS -M user@example.com` | `MailUser` | Notification email |
| `-m` | `#PBS -m abe` | `MailType` | Mail events: `a`=abort, `b`=begin, `e`=end, `n`=none |
| `-p` | `#PBS -p -100` | `Extensions["priority"]` | Integer, range -1024 to +1023 |
| `-W depend=` | `#PBS -W depend=afterok:12345:67890` | `Dependencies` | Job IDs extracted from dependency string |
| `-J` | `#PBS -J 1-100` | `ArrayIndex` | Array range (e.g., `1-100`, `0-99:2`) |

### Resource Syntax

**PBS Pro `select=` syntax (preferred):**

```bash
#PBS -l select=2:ncpus=8:mem=16gb:ngpus=1
```

This specifies 2 chunks, each with 8 CPUs, 16GB memory, and 1 GPU.

- `select=N` sets `NodeCount`
- `ncpus=X` sets `CpuCount`
- `mem=Y` sets `Memory` (raw string)
- `ngpus=Z` sets `GpuCount`

**Classic PBS `nodes=` syntax:**

```bash
#PBS -l nodes=2:ppn=8:gpus=1
```

- `nodes=N` sets `NodeCount`
- `ppn=X` sets `CpuCount` (processors per node)
- `gpus=Z` sets `GpuCount`

### Variable Expansion

PBS variables in file paths are normalized:

| PBS Variable | Normalized Form |
|---|---|
| `$PBS_JOBID` | `${PBS_JOBID}` |
| `$PBS_JOBNAME` | `${PBS_JOBNAME}` |
| `$PBS_O_WORKDIR` | `${PBS_O_WORKDIR}` |
| `$PBS_ARRAYID` | `${PBS_ARRAYID}` |

Variables are preserved in PBS-native form (not converted to Slurm equivalents).

### Dependency Syntax

PBS dependency format is `depend=<type>:<jobid>:<jobid>`:

```bash
#PBS -W depend=afterok:12345:67890
```

Job IDs are extracted and stored as `[]string{"12345", "67890"}`. Dependency types (afterok, afterany, etc.) are not preserved in the JobSpec.

### Queue-to-QOS Heuristic

The `Queue` field is set from `-q`. A `QoS` value is derived heuristically from the queue name:

| Queue name contains | Mapped QoS |
|---|---|
| `urgent`, `express` | `urgent` |
| `high`, `priority`, `gpu` | `high` |
| `low`, `background` | `low` |
| anything else | `normal` |

## Detection

The parser detects PBS scripts by counting `#PBS` directive lines:

- **0 directives:** confidence = 0.0
- **1+ directives:** confidence = max(0.5, ratio of `#PBS` lines to total lines), capped at 0.95

The confidence score can be used to choose between multiple parsers for ambiguous scripts.

## Permissive Defaults

When strict mode is off (default), missing fields receive these defaults:

| Field | Default | Notes |
|---|---|---|
| `Resources.NodeCount` | 1 | Set with `Explicit: false` |
| `Resources.CpuCount` | 1 | Set with `Explicit: false` |
| `Queue` | `"default"` | Set with `Explicit: false` |

Defaults are tracked in `spec.Directives` with `Explicit: false` so callers can distinguish user-specified values from defaults.

## Strict Mode

When `WithStrict()` is used, the parser validates required fields:

- **Job name** (`-N`) must be present
- **Output file** (`-o`) must be present
- **Walltime** (`-l walltime=`) must be present
- **Resources** - at least one of: nodes, ncpus, or mem

Unknown directives return errors (not warnings) in strict mode.

```go
parser := pbs.NewParser(pbs.WithStrict())
spec, err := parser.Parse(r)
if err != nil {
    // err implements hpcerrors.ErrorList
    // Contains KindValidationError entries
}
```

## Example Scripts

### Basic serial job

```bash
#!/bin/bash
#PBS -N serial_job
#PBS -q normal
#PBS -l walltime=01:00:00
#PBS -l select=1:ncpus=1:mem=4gb
#PBS -o output.log
#PBS -e error.log

echo "Running job"
```

### MPI parallel job (PBS Pro)

```bash
#!/bin/bash
#PBS -N mpi_job
#PBS -q compute
#PBS -l walltime=04:00:00
#PBS -l select=4:ncpus=32:mem=128gb
#PBS -o mpi_out.log
#PBS -e mpi_err.log
#PBS -A myproject

mpirun -np 128 ./my_mpi_app
```

### GPU job

```bash
#!/bin/bash
#PBS -N gpu_training
#PBS -q gpu
#PBS -l walltime=08:00:00
#PBS -l select=2:ncpus=16:mem=64gb:ngpus=4
#PBS -o training_${PBS_JOBID}.log
#PBS -e training_${PBS_JOBID}.err
#PBS -M user@example.com
#PBS -m ae

python train.py --gpus 4
```

### Array job

```bash
#!/bin/bash
#PBS -N array_job
#PBS -q normal
#PBS -l walltime=02:00:00
#PBS -l select=1:ncpus=4:mem=8gb
#PBS -J 1-100
#PBS -o output_${PBS_ARRAYID}.log

python process.py --index ${PBS_ARRAY_INDEX}
```

## Known Limitations

1. **Dual resource syntax:** Both `-l select=` and `-l nodes=` are parsed. If both appear in the same script, the second one overwrites the first for overlapping fields (NodeCount, CpuCount, GpuCount).

2. **`-P` overwrites `-A`:** When both project (`-P`) and account (`-A`) are specified, the last directive encountered wins. In practice, `-P` typically takes precedence.

3. **PBS variable expansion:** Variables are normalized to `${PBS_VARNAME}` form but not resolved to values. The expanded form is stored as-is in `OutputFile` and `ErrorFile`.

4. **Dependency types not preserved:** `afterok`, `afterany`, and other dependency types are discarded; only job IDs are stored in `Dependencies`.

5. **Walltime formats:** Formats like `MM:SS` (two components) are parsed as minutes:seconds, not hours:minutes. Use `HH:MM:SS` for clarity.

6. **Queue-to-QOS heuristic:** The QoS mapping is name-based and may not match your site's actual configuration.

7. **Memory per-chunk vs per-job:** `-l select=N:mem=X` specifies memory per chunk; `-l mem=X` specifies total job memory. Both are stored in `Resources.Memory` without distinction.

## Extension Fields

The following fields are stored in `spec.Extensions` (not in the main JobSpec struct):

| Key | Type | Source Directive | Description |
|---|---|---|---|
| `priority` | `int` | `-p` | Job scheduling priority (-1024 to +1023) |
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
