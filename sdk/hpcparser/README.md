# hpcparser Python SDK

Python wrapper for the hpcparser Go binary. Parse, detect, and validate HPC job scripts from any scheduler (Slurm, PBS/Torque, LSF, Grid Engine, HTCondor, LoadLeveler) into a unified format.

## Installation

```bash
pip install hpcparser
```

**Requirements:** Python 3.9+ and `pydantic>=2.0`.

The hpcparser Go binary must be available. It is bundled inside the wheel for supported platforms (Linux/macOS, amd64/arm64).

## Quickstart

### Parse a job script

```python
from hpcparser import parse

script = """#!/bin/bash
#SBATCH --job-name=my-simulation
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=32
#SBATCH --time=02:00:00
#SBATCH --partition=gpu
#SBATCH --gres=gpu:a100:2

srun ./run_simulation --input data.h5
"""

spec = parse(script, scheduler="slurm")

print(f"Job: {spec.job_name}")        # my-simulation
print(f"Nodes: {spec.node_count}")     # 4
print(f"CPUs: {spec.cpu_count}")       # 32
print(f"GPUs: {spec.gpu_count}")       # 2
print(f"GPU type: {spec.gpu_type}")    # a100
print(f"Queue: {spec.queue}")          # gpu
print(f"Walltime: {spec.walltime_timedelta}")  # 2:00:00
```

### Detect scheduler type

```python
from hpcparser import detect

script = """#!/bin/bash
#PBS -N my-job
#PBS -l nodes=2:ppn=16
#PBS -l walltime=01:00:00
"""

result = detect(script)

print(f"Scheduler: {result.scheduler}")     # pbs
print(f"Confidence: {result.confidence:.0%}")  # 95%
print(f"Reasons: {result.reasons}")
```

### Validate a script

```python
from hpcparser import validate

script = """#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
"""

result = validate(script)

if result.valid:
    print("Script is valid")
else:
    for err in result.errors:
        print(f"Error at line {err.line}: {err.field} - {err.message}")
```

## Async API

All functions have async counterparts for use in async web frameworks (FastAPI, aiohttp, etc.):

```python
import asyncio
from hpcparser import parse_async, detect_async, validate_async

async def process_scripts(scripts: list[str]):
    # Parse multiple scripts concurrently
    tasks = [parse_async(s, scheduler="slurm") for s in scripts]
    specs = await asyncio.gather(*tasks)

    for spec in specs:
        print(f"{spec.job_name}: {spec.node_count} nodes")

asyncio.run(process_scripts(["#!/bin/bash\n#SBATCH -N 2"]))
```

### Async detect and validate

```python
import asyncio
from hpcparser import detect_async, validate_async

async def check_script(script: str):
    result = await detect_async(script)
    print(f"Detected: {result.scheduler} ({result.confidence:.0%})")

    validation = await validate_async(script)
    print(f"Valid: {validation.valid}")

asyncio.run(check_script("#!/bin/bash\n#SBATCH -N 1"))
```

## Models

### JobSpec

The primary output model. Contains all parsed fields in a scheduler-agnostic format.

| Field | Type | Description |
|-------|------|-------------|
| `job_name` | `str` | Job name |
| `node_count` | `int` | Number of nodes |
| `cpu_count` | `int` | Number of CPUs |
| `gpu_count` | `int` | Number of GPUs |
| `gpu_type` | `str` | GPU type (e.g., "a100") |
| `memory` | `str` | Memory request (e.g., "4G") |
| `walltime` | `int` | Walltime in nanoseconds |
| `queue` | `str` | Queue/partition name |
| `account` | `str` | Account to charge |
| `output_file` | `str` | Stdout file path |
| `error_file` | `str` | Stderr file path |
| `source_scheduler` | `str` | Original scheduler type |
| `directives` | `list[Directive]` | Source provenance |

Use `spec.walltime_timedelta` for a human-readable `timedelta`.

### DetectionResult

| Field | Type | Description |
|-------|------|-------------|
| `scheduler` | `str` | Detected scheduler name |
| `confidence` | `float` | Confidence score (0.0-1.0) |
| `reasons` | `list[str]` | Detection reasons |

### ValidationResult

| Field | Type | Description |
|-------|------|-------------|
| `valid` | `bool` | Whether the script is valid |
| `errors` | `list[ValidationErrorDetail]` | Validation errors |

### ValidationErrorDetail

| Field | Type | Description |
|-------|------|-------------|
| `line` | `int` | Line number (0 if unknown) |
| `field` | `str` | Field that failed |
| `message` | `str` | Error description |
| `value` | `str` | Invalid value |

## Error Handling

All errors inherit from `HPCParserError`:

```python
from hpcparser import parse, HPCParserError, ParseError, TimeoutError

try:
    spec = parse(script, timeout=10)
except ParseError as e:
    print(f"Parse failed at line {e.line}: {e}")
except TimeoutError as e:
    print(f"Timed out after {e.timeout_seconds}s")
except HPCParserError as e:
    print(f"General error: {e}")
```

**Exception hierarchy:**

- `HPCParserError` -- base exception
  - `ParseError` -- parsing failed (has `line`, `field`, `raw` attributes)
  - `DetectionError` -- detection confidence too low (has `confidence`)
  - `ValidationError` -- validation failed (has `errors` list)
  - `BinaryNotFoundError` -- Go binary not found (has `platform`, `searched_paths`)
  - `TimeoutError` -- execution timed out (has `timeout_seconds`)
  - `SubprocessError` -- binary exited with error (has `return_code`, `stderr`)

## Supported Schedulers

| Scheduler | Directive Prefix | Example |
|-----------|-----------------|---------|
| Slurm | `#SBATCH` | `#SBATCH --nodes=2` |
| PBS/Torque | `#PBS` | `#PBS -l nodes=2` |
| LSF | `#BSUB` | `#BSUB -n 16` |
| Grid Engine | `#$` | `#$ -pe mpi 16` |
| HTCondor | `request_` | `request_cpus = 4` |
| LoadLeveler | `#@` | `#@ node = 2` |

## Development

```bash
# Install dev dependencies
pip install -e ".[dev]"

# Run tests
pytest

# Type checking
mypy src/hpcparser
```

## License

MIT License. See [LICENSE](../../LICENSE) for details.
