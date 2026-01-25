# QuantumHPC Python SDK

[![PyPI version](https://badge.fury.io/py/quantumhpc.svg)](https://badge.fury.io/py/quantumhpc)
[![Python 3.8+](https://img.shields.io/badge/python-3.8+-blue.svg)](https://www.python.org/downloads/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

**Production-grade Python SDK for QuantumHPC** - Submit and manage HPC workloads on Kubernetes without writing YAML.

Built for data scientists and ML engineers who want to focus on their code, not infrastructure.

---

## Features

- **Zero YAML Required** - Submit jobs with pure Python
- **Multi-Cloud Support** - AWS, GCP, Azure, Oracle, Lambda with automatic routing
- **Cost Optimization** - Find cheapest GPU clusters automatically
- **Async/Await Support** - Full asyncio support
- **Automatic Retries** - Built-in retry with exponential backoff
- **Type Hints** - Full type annotations
- **Connection Pooling** - High-performance HTTP
- **Real-time Logs** - Stream logs as they happen

---

## Installation

```bash
pip install quantumhpc
```

---

## Quick Start

```python
from quantumhpc import QuantumClient

client = QuantumClient(api_key="qhpc_...")

# Submit job
job = client.submit(script="train.sh", gpus=8)

# Wait for completion
job.wait()

# Get results
print(f"Cost: ${job.cost}")
print(f"Cloud: {job.cloud}")
```

---

## Usage Examples

### Basic Submission

```python
from quantumhpc import QuantumClient, OptimizeFor

client = QuantumClient()

job = client.submit(
    script="train.sh",
    gpus=8,
    nodes=1,
    optimize_for=OptimizeFor.COST,
    max_cost=100.0,
)
```

### Async Client

```python
import asyncio
from quantumhpc import AsyncQuantumClient

async def main():
    async with AsyncQuantumClient() as client:
        jobs = await asyncio.gather(*[
            client.submit(script=f"job{i}.sh", gpus=8)
            for i in range(10)
        ])
        
        total_cost = sum(j.cost for j in jobs)
        print(f"Total: ${total_cost}")

asyncio.run(main())
```

### Monitoring

```python
# Get job status
job = client.get("job-123")
print(f"Status: {job.status}")

# List jobs
jobs = client.list(status="RUNNING")

# Stream logs
for line in job.logs(follow=True):
    print(line)
```

---

## API Reference

### QuantumClient

**Methods:**
- `submit(script, **kwargs) -> Job`
- `get(job_id) -> Job`
- `list(**filters) -> JobList`
- `cancel(job_id) -> None`
- `logs(job_id, **kwargs) -> List[str]`
- `clusters() -> ClusterList`

### Job

**Properties:**
- `id`, `name`, `status`, `cloud`, `region`
- `cost`, `duration`, `metrics`

**Methods:**
- `wait(timeout=None) -> Job`
- `cancel() -> None`
- `logs(follow=False) -> List[str]`
- `refresh() -> Job`

---

## Documentation

Full documentation: https://docs.quantumhpc.com

Examples: [examples/](examples/)

---

## License

MIT License

