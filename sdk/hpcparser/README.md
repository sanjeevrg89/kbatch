# hpcparser

Python SDK for parsing HPC job scripts from any scheduler.

A native-feeling Python wrapper around the [hpcparser](https://github.com/lifeiscrazy/quantumhpc) Go binary, providing a clean API for parsing, detecting, and validating HPC job scripts.

## Features

- **Universal parsing**: Parse job scripts from Slurm, PBS, LSF, Grid Engine, HTCondor, and LoadLeveler
- **Auto-detection**: Automatically detect the scheduler type with confidence scoring
- **Validation**: Validate job scripts for syntax correctness
- **Async support**: Full async API for non-blocking operations
- **Type-safe**: Pydantic V2 models with IDE autocomplete support
- **Zero configuration**: Bundled binaries work out of the box

## Installation

```bash
pip install hpcparser
```

## Quick Start

```python
from hpcparser import parse, detect, validate

# Parse a Slurm script
slurm_script = '''#!/bin/bash
#SBATCH --job-name=my-job
#SBATCH --output=output.out
#SBATCH --nodes=2
#SBATCH --time=01:00:00
srun hostname
'''

# Parse and get structured data
spec = parse(slurm_script)
print(f"Job: {spec.job_name}")
print(f"Nodes: {spec.node_count}")
print(f"Walltime: {spec.walltime_timedelta}")

# Detect scheduler type
result = detect(slurm_script)
print(f"Scheduler: {result.scheduler}")
print(f"Confidence: {result.confidence:.0%}")

# Validate a script
validation = validate(slurm_script)
if validation.valid:
    print("Script is valid!")
```

## API Reference

### `parse(script, *, scheduler=None, strict=False, timeout=30)`

Parse an HPC job script and return a `JobSpec`.

**Parameters:**
- `script` (str): The job script content
- `scheduler` (str, optional): Scheduler hint (slurm, pbs, lsf, gridengine, htcondor, loadleveler)
- `strict` (bool): Enable strict validation mode (default: False)
- `timeout` (int): Timeout in seconds (default: 30)

**Returns:** `JobSpec` - Parsed job specification

**Raises:**
- `ParseError`: If parsing fails
- `SubprocessError`: If binary execution fails
- `TimeoutError`: If execution times out

### `detect(script, *, timeout=30)`

Detect the scheduler type of a job script.

**Parameters:**
- `script` (str): The job script content
- `timeout` (int): Timeout in seconds (default: 30)

**Returns:** `DetectionResult` with `scheduler`, `confidence`, and `reasons`

### `validate(script, *, scheduler=None, strict=False, timeout=30)`

Validate a job script for syntax correctness.

**Returns:** `ValidationResult` with `valid` flag and `errors` list

### Async API

All functions have async variants:

```python
import asyncio
from hpcparser import parse_async, detect_async, validate_async

async def main():
    spec = await parse_async(script)
    result = await detect_async(script)
    validation = await validate_async(script)

asyncio.run(main())
```

## Models

### JobSpec

The main parsed output containing all job information:

```python
class JobSpec:
    # Resources
    node_count: int
    cpu_count: int
    gpu_count: int
    memory: str
    walltime: int  # nanoseconds

    # Job identity
    job_name: str
    output_file: str
    error_file: str

    # Scheduling
    queue: str
    account: str
    qos: str

    # Convenience property
    @property
    def walltime_timedelta(self) -> timedelta: ...
```

### DetectionResult

```python
class DetectionResult:
    scheduler: str      # e.g., "slurm", "pbs", "unknown"
    confidence: float   # 0.0 to 1.0
    reasons: List[str]  # Detection reasoning
```

### ValidationResult

```python
class ValidationResult:
    valid: bool
    errors: List[ValidationErrorDetail]
```

## Exceptions

- `HPCParserError`: Base exception
- `ParseError`: Parsing failures
- `DetectionError`: Low confidence detection
- `ValidationError`: Validation failures
- `BinaryNotFoundError`: Platform binary missing
- `TimeoutError`: Execution timeout
- `SubprocessError`: Binary execution failure

## Supported Schedulers

| Scheduler | Directive | Example |
|-----------|-----------|---------|
| Slurm | `#SBATCH` | `#SBATCH --nodes=2` |
| PBS | `#PBS` | `#PBS -l nodes=2` |
| LSF | `#BSUB` | `#BSUB -n 4` |
| Grid Engine | `#$` | `#$ -pe mpi 4` |
| HTCondor | Submit file syntax | `request_cpus = 4` |
| LoadLeveler | `#@` | `#@ node = 2` |

## Requirements

- Python 3.9+
- Platform: Linux (x86_64, ARM64), macOS (x86_64, ARM64), or Windows (x86_64)

## License

MIT
