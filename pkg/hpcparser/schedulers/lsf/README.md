# LSF (IBM Spectrum LSF) Parser

Package `lsf` parses `#BSUB` directives from IBM Spectrum LSF (Load Sharing Facility) job scripts, producing a scheduler-agnostic `ir.JobSpec`.

## Overview

LSF (Load Sharing Facility) is IBM's enterprise HPC scheduler. This parser supports the `#BSUB` directive format including resource requirements via `-R` strings, GPU resource requests, and workload-dependent node calculation via span directives.

**Directive prefix:** `#BSUB`

## Installation

This package is part of the `hpcparser` module:

```
github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/lsf
```

No separate installation is required.

## Usage

```go
import (
    "strings"

    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/lsf"
)

// Basic usage
parser := lsf.NewParser()
spec, err := parser.Parse(strings.NewReader(script))

// With options
parser := lsf.NewParser(
    lsf.WithStrict(),
    lsf.WithLogger(myLogger),
)
spec, err := parser.Parse(strings.NewReader(script))
```

### Parsing a file

```go
f, err := os.Open("job.lsf")
if err != nil {
    return err
}
defer f.Close()

parser := lsf.NewParser()
spec, err := parser.Parse(f)
```

### Detecting LSF format

```go
parser := lsf.NewParser()
scheduler, confidence, reasons, err := parser.Detect(strings.NewReader(script))
// scheduler = "lsf", confidence = 0.0-0.95
```

### Validating without parsing

```go
parser := lsf.NewParser()
issues, err := parser.Validate(strings.NewReader(script))
for _, issue := range issues {
    fmt.Printf("Line %d: %s\n", issue.Line, issue.Message)
}
```

## Supported Directives

All supported directives are parsed from `#BSUB` comment lines. Unknown directives produce warnings in permissive mode and errors in strict mode.

| Directive | Example | JobSpec Field | Notes |
|-----------|---------|---------------|-------|
| `-J` | `#BSUB -J myjob` | `JobName` | Job name |
| `-q` | `#BSUB -q normal` | `Queue` | Queue name; also sets `QoS` via heuristic |
| `-W` | `#BSUB -W 2:00` | `Resources.Walltime` | HH:MM or plain minutes |
| `-n` | `#BSUB -n 32` | `Resources.CpuCount` | Total cores; refined by span directive |
| `-R "span[ptile=N]"` | `#BSUB -R "span[ptile=8]"` | `Resources.NodeCount`, `Resources.CpuCount` | Derives NodeCount = totalCores / ptile |
| `-R "span[hosts=N]"` | `#BSUB -R "span[hosts=4]"` | `Resources.NodeCount`, `Resources.CpuCount` | Same as ptile |
| `-M` | `#BSUB -M 4096` | `Resources.Memory` | Memory in MB, stored as `"4096M"` |
| `-R "rusage[mem=N]"` | `#BSUB -R "rusage[mem=4096]"` | `Resources.Memory` | Alternative memory spec, stored as `"4096M"` |
| `-gpu` | `#BSUB -gpu "num=2:mode=exclusive"` | `Resources.GpuCount` | GPU count (mode not stored) |
| `-o` | `#BSUB -o output.%J.log` | `OutputFile` | LSF variables expanded (see Variable Expansion) |
| `-e` | `#BSUB -e error.%J.log` | `ErrorFile` | LSF variables expanded |
| `-P` | `#BSUB -P myproject` | `Account` | Project/billing account |
| `-G` | `#BSUB -G mygroup` | `Account` | Group (used as account if `-P` not set) |
| `-cwd` | `#BSUB -cwd /scratch/jobs` | `WorkingDirectory` | Working directory |
| `-x` | `#BSUB -x` | `Extensions["exclusive"]` | Exclusive node access (`true`) |
| `-w` | `#BSUB -w 'done(12345)'` | `Dependencies` | Job IDs extracted from dependency expression |

### Node Count Calculation

LSF uses a two-directive approach to specify node topology:

1. `-n <total_cores>` specifies the total number of CPU slots requested
2. `-R "span[ptile=N]"` specifies how many slots per node

The parser derives `NodeCount` and `CpuCount` as follows:

```
NodeCount = total_cores / ptile    (rounded down, minimum 1)
CpuCount  = ptile
```

**Example:**

```bash
#BSUB -n 32        # 32 total cores
#BSUB -R "span[ptile=8]"   # 8 cores per node
```

Results in: `NodeCount=4`, `CpuCount=8`.

**Order independence:** The span directive calculates NodeCount correctly regardless of whether `-n` or the span appears first in the script.

**No span directive:** If `-n` is specified without a span directive, `CpuCount = total_cores` and `NodeCount` defaults to 1 (permissive mode) or 0 (strict mode).

### Memory Specification

Two directives can set memory:

- `-M <MB>`: Sets per-job memory limit in megabytes
- `-R "rusage[mem=<MB>]"`: Alternative via resource requirement string

Both store memory as `"<N>M"` string (e.g., `"4096M"`). If both are specified, the last one encountered wins.

### GPU Specification

```bash
#BSUB -gpu "num=2:mode=exclusive_process"
```

Only the count (`num=N`) is extracted. GPU mode, model, and other attributes are not stored.

### Variable Expansion

LSF path variables are expanded in `OutputFile` and `ErrorFile`:

| LSF Variable | Expanded Form |
|---|---|
| `%J` | `${LSF_JOBID}` |
| `%I` | `${LSF_JOBINDEX}` |

### Dependency Syntax

LSF dependency format uses expressions with job names in parentheses:

```bash
#BSUB -w 'done(12345) && done(67890)'
#BSUB -w 'ended(12345)'
```

Job IDs inside parentheses are extracted. Dependency types (`done`, `ended`, `started`, etc.) are not preserved.

### Queue-to-QOS Heuristic

The `Queue` field is set from `-q`. A `QoS` value is derived heuristically from the queue name:

| Queue name contains | Mapped QoS |
|---|---|
| `urgent`, `express` | `urgent` |
| `low`, `idle` | `low` |
| `high`, `priority` | `high` |
| `gpu` | `high` |
| anything else | `normal` |

Note: `low-priority` queues map to `low` (checked before `priority`).

### Group vs Project Account

When both `-P` (project) and `-G` (group) are specified:

- `-G` only sets `Account` if `Account` is currently empty
- `-P` always sets `Account`

In practice, `-P` takes precedence over `-G`.

## Detection

The parser detects LSF scripts by counting `#BSUB` directive lines:

- **0 directives:** confidence = 0.0
- **1+ directives:** confidence = max(0.5, ratio of `#BSUB` lines to total lines), capped at 0.95

## Permissive Defaults

When strict mode is off (default), missing fields receive these defaults:

| Field | Default | Notes |
|---|---|---|
| `Resources.NodeCount` | 1 | Set with `Explicit: false` |
| `Resources.CpuCount` | 1 | Set with `Explicit: false` |
| `Queue` | `"default"` | Set with `Explicit: false` |

## Strict Mode

When `WithStrict()` is used, the parser validates required fields:

- **Job name** (`-J`) must be present
- **Output file** (`-o`) must be present
- **Walltime** (`-W`) must be present
- **Resources** - at least one of: `-n`, `-M`, or `-R "rusage[mem=]"`

Unknown directives return errors (not warnings) in strict mode.

```go
parser := lsf.NewParser(lsf.WithStrict())
spec, err := parser.Parse(r)
if err != nil {
    // err implements hpcerrors.ErrorList
}
```

## Example Scripts

### Basic serial job

```bash
#!/bin/bash
#BSUB -J serial_job
#BSUB -q normal
#BSUB -W 1:00
#BSUB -n 1
#BSUB -M 4096
#BSUB -o output.%J.log
#BSUB -e error.%J.log

echo "Running job"
```

### MPI parallel job

```bash
#!/bin/bash
#BSUB -J mpi_job
#BSUB -q compute
#BSUB -W 4:00
#BSUB -n 128
#BSUB -R "span[ptile=32]"
#BSUB -R "rusage[mem=8192]"
#BSUB -o mpi_out.%J.log
#BSUB -e mpi_err.%J.log
#BSUB -P myproject

mpirun -np 128 ./my_mpi_app
```

### GPU deep learning job

```bash
#!/bin/bash
#BSUB -J gpu_training
#BSUB -q gpu
#BSUB -W 8:00
#BSUB -n 16
#BSUB -R "span[ptile=8]"
#BSUB -R "rusage[mem=32768]"
#BSUB -gpu "num=4:mode=exclusive_process"
#BSUB -o training.%J.log
#BSUB -e training.%J.err
#BSUB -M user@example.com

python train.py
```

### Job with dependency

```bash
#!/bin/bash
#BSUB -J postprocess
#BSUB -q normal
#BSUB -W 2:00
#BSUB -n 8
#BSUB -w 'done(12345)'
#BSUB -o postprocess.%J.log

python postprocess.py
```

### Exclusive node access

```bash
#!/bin/bash
#BSUB -J exclusive_job
#BSUB -q bigmem
#BSUB -W 12:00
#BSUB -n 64
#BSUB -R "span[ptile=64]"
#BSUB -M 524288
#BSUB -x
#BSUB -o exclusive.%J.log

./memory_intensive_app
```

## Known Limitations

1. **Node count requires span directive:** Without `-R "span[ptile=N]"`, the parser cannot determine `NodeCount` from `-n` alone and defaults to 1.

2. **Span calculation assumes integer division:** `NodeCount = floor(totalCores / ptile)`. If the division is not exact, some cores are unaccounted for in the JobSpec representation.

3. **GPU mode not stored:** Only the GPU count from `-gpu "num=N"` is captured. GPU mode, exclusivity settings, and model constraints are discarded.

4. **Memory in MB only:** Both `-M` and `rusage[mem=]` are assumed to be megabytes and stored as `"<N>M"`. LSF also supports KB (`-M <N>K`) but this is not handled; the value is treated as MB.

5. **Dependency types not preserved:** `done()`, `ended()`, `started()`, etc. types are discarded; only numeric job IDs are stored.

6. **LSF variable expansion:** `%J` and `%I` are expanded but other LSF path variables (e.g., `%EJ`, `%U`) are not handled.

7. **Queue-to-QOS heuristic:** The QoS mapping is name-based and may not match your site's actual configuration.

8. **`-R` resource strings:** Only `span[ptile=]`, `span[hosts=]`, and `rusage[mem=]` are parsed from `-R` strings. Other resource requirements (network topology, feature requirements, etc.) are ignored.

## Extension Fields

The following fields are stored in `spec.Extensions` (not in the main JobSpec struct):

| Key | Type | Source Directive | Description |
|---|---|---|---|
| `exclusive` | `bool` | `-x` | Whether exclusive node access is requested |
| `workloadType` | `string` | (auto-detected) | Detected workload type from script body |

## WorkloadType Detection

The parser automatically detects the workload framework from the script body. LSF-specific detection includes `blaunch` for MPI:

| Detected Framework | Detection Signals |
|---|---|
| `pytorch` | `import torch`, `torch.distributed`, `torchrun` |
| `tensorflow` | `import tensorflow`, `tf.distribute` |
| `jax` | `import jax`, `jax.distributed` |
| `mpi` | `mpirun`, `mpiexec`, `blaunch` |
| `openfoam` | `openfoam`, `simpleFoam`, `pisoFoam` |
| `gromacs` | `gmx`, `mdrun` |
| `ray` | `ray.init`, `import ray` |
| `spark` | `spark-submit`, `pyspark` |
| `generic-batch` | (default, no framework detected) |
