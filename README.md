# hpcparser

[![CI](https://github.com/sanjeevrg89/quantumhpc/actions/workflows/test.yml/badge.svg)](https://github.com/sanjeevrg89/quantumhpc/actions/workflows/test.yml)
[![Coverage](https://codecov.io/gh/sanjeevrg89/quantumhpc/branch/main/graph/badge.svg)](https://codecov.io/gh/sanjeevrg89/quantumhpc)
[![Go Report Card](https://goreportcard.com/badge/github.com/sanjeevrg89/quantumhpc)](https://goreportcard.com/report/github.com/sanjeevrg89/quantumhpc)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)

**Parse any HPC job script. Deploy anywhere on any cloud.**

hpcparser is a universal HPC job script parser that understands 6 schedulers (Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler). It ships as a Go library, a standalone CLI, and a Python SDK. Parse scripts into a structured intermediate representation, then deploy to any cloud via Sky Pilot.

---

## Before / After

Take an existing Slurm script:

**Input (`train.sh`):**
```bash
#!/bin/bash
#SBATCH --job-name=ml-training
#SBATCH --nodes=2
#SBATCH --cpus-per-task=8
#SBATCH --gres=gpu:a100:4
#SBATCH --time=24:00:00
#SBATCH --mem=64G
#SBATCH --partition=gpu
#SBATCH --output=train_%j.out

srun python train.py --epochs 100 --distributed
```

**Output (`hpcparser parse train.sh`):**
```json
{
  "source_scheduler": "slurm",
  "job_name": "ml-training",
  "queue": "gpu",
  "resources": {
    "node_count": 2,
    "cpu_count": 8,
    "memory": "64G",
    "gpu_count": 4,
    "gpu_type": "a100",
    "walltime": 86400000000000
  },
  "output_file": "train_%j.out",
  "script_body": "srun python train.py --epochs 100 --distributed"
}
```

No YAML templates. No manual translation. Just structured data you can feed into any deployment target.

---

## Quick Start

### Install

```bash
# Homebrew (macOS/Linux)
brew install sanjeevrg89/tap/hpcparser

# Python SDK
pip install hpcparser

# From source
go install github.com/lifeiscrazy/quantumhpc/cmd/hpcparser@latest

# Or clone and build
git clone https://github.com/sanjeevrg89/quantumhpc.git
cd quantumhpc
go install ./cmd/hpcparser
```

### Use

```bash
# Parse a script to JSON
hpcparser parse job.sh

# Parse to YAML
hpcparser parse job.sh --format yaml

# Auto-detect the scheduler
hpcparser detect job.sh

# Validate script syntax
hpcparser validate job.sh

# Generate Sky Pilot config
hpcparser sky-config job.sh

# Deploy to cloud via Sky Pilot
hpcparser deploy job.sh
```

---

## Supported Schedulers

| Scheduler | Directive | File Pattern | Example |
|-----------|-----------|-------------|---------|
| **Slurm** | `#SBATCH` | `*.sh`, `*.slurm` | `#SBATCH --nodes=4` |
| **PBS/Torque** | `#PBS` | `*.pbs` | `#PBS -l nodes=4` |
| **LSF** | `#BSUB` | `*.lsf` | `#BSUB -n 4` |
| **Grid Engine** | `#$` | `*.sge` | `#$ -pe mpi 4` |
| **HTCondor** | `key = value` | `*.sub`, `*.condor` | `request_cpus = 4` |
| **LoadLeveler** | `#@` | `*.ll` | `#@ node = 4` |

---

## Go Library

Use hpcparser as a Go library to parse scripts programmatically:

```go
package main

import (
    "encoding/json"
    "fmt"
    "log"

    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
)

func main() {
    // Create a registry with all 6 parsers
    registry := parser.NewRegistry()
    schedulers.RegisterAll(registry)

    // Read a script
    script := `#!/bin/bash
#SBATCH --job-name=ml-training
#SBATCH --nodes=2
#SBATCH --gres=gpu:a100:4
srun python train.py`

    // Parse with automatic scheduler detection
    spec, err := registry.ParseWithDetection(script)
    if err != nil {
        log.Fatal(err)
    }

    // Use the structured result
    fmt.Printf("Job: %s, Nodes: %d, GPUs: %d\n",
        spec.JobName, spec.Resources.NodeCount, spec.Resources.GpuCount)

    // Or serialize to JSON
    out, _ := json.MarshalIndent(spec, "", "  ")
    fmt.Println(string(out))
}
```

---

## Python SDK

Install the Python SDK:

```bash
pip install hpcparser
```

Use it to parse, detect, and validate scripts:

```python
from hpcparser import parse, detect, validate

script = open("train.sh").read()

# Detect scheduler type
result = detect(script)
print(f"Scheduler: {result.scheduler} ({result.confidence:.0%})")

# Parse the script
spec = parse(script, scheduler="slurm")
print(f"Job: {spec.job_name}, Nodes: {spec.node_count}, GPUs: {spec.gpu_count}")

# Validate syntax
validation = validate(script)
if not validation.valid:
    for err in validation.errors:
        print(f"Error: {err.message}")
```

Async API is also available:

```python
import asyncio
from hpcparser import parse_async

spec = asyncio.run(parse_async(script))
```

---

## Sky Pilot Deployment

hpcparser integrates with [Sky Pilot](https://skypilot.readthedocs.io/) to deploy parsed HPC jobs to any cloud (AWS, GCP, Azure, and more) without rewriting scripts.

```bash
# Generate a Sky Pilot YAML config from your HPC script
hpcparser sky-config train.sh

# Deploy directly to the cloud
hpcparser deploy train.sh

# Monitor your deployment
hpcparser status
hpcparser logs mycluster -f

# Manage jobs
hpcparser jobs
hpcparser cancel mycluster
```

Sky Pilot handles cloud resource provisioning, spot instance management, and automatic failover so you can focus on the workload, not the infrastructure.

---

## CLI Reference

| Command | Description |
|---------|-------------|
| `hpcparser parse <script>` | Parse script to structured JSON (or `--format yaml`) |
| `hpcparser detect <script>` | Auto-detect scheduler type with confidence score |
| `hpcparser validate <script>` | Validate script syntax and directives |
| `hpcparser sky-config <script>` | Generate Sky Pilot YAML configuration |
| `hpcparser deploy <script>` | Deploy to cloud via Sky Pilot |
| `hpcparser status` | Show Sky Pilot cluster status |
| `hpcparser logs <cluster> [-f]` | View or stream cluster logs |
| `hpcparser jobs` | List managed spot jobs |
| `hpcparser cancel <cluster>` | Cancel a running cluster |

---

## Running Tests

```bash
# Run all tests
make test

# Run tests with coverage
make test-coverage

# Enforce coverage thresholds
make coverage-enforce
```

---

## License

Apache 2.0 - See [LICENSE](LICENSE) for details.
