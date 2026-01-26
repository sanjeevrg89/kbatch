# QuantumHPC Python SDK

[![PyPI version](https://badge.fury.io/py/quantumhpc.svg)](https://badge.fury.io/py/quantumhpc)
[![Python 3.8+](https://img.shields.io/badge/python-3.8+-blue.svg)](https://www.python.org/downloads/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

**Production-grade Python SDK for QuantumHPC** - Submit training jobs AND deploy inference services on Kubernetes without writing YAML.

Built for data scientists and ML engineers who want to focus on their code, not infrastructure.

---

## Workload Types

| Type | Resource | Lifecycle | Use Case |
|------|----------|-----------|----------|
| **Training Job** | Job/PyTorchJob | Start → Complete | Model training, fine-tuning |
| **Batch Job** | Job | Start → Complete | Batch inference, data processing |
| **Inference Service** | Deployment + Service | Continuous | Real-time model serving |

---

## Features

- **Zero YAML Required** - Submit jobs AND deploy services with pure Python
- **Multi-Cloud Support** - AWS, GCP, Azure, Oracle, Lambda with automatic routing
- **Cost Optimization** - Find cheapest GPU clusters automatically
- **Training + Inference** - Unified API for jobs and services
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

### Training Job (Start → Complete)

```python
from quantumhpc import QuantumClient

client = QuantumClient(api_key="qhpc_...")

# Submit training job
job = client.submit(script="train.sh", gpus=8)

# Wait for completion
job.wait()

# Get results
print(f"Cost: ${job.cost}")
print(f"Cloud: {job.cloud}")
```

### Inference Service (Continuous)

```python
from quantumhpc import QuantumClient

client = QuantumClient(api_key="qhpc_...")

# Deploy inference service (NOT a job - runs continuously)
service = client.deploy(
    name="llama-serve",
    model="meta-llama/Llama-2-70b",
    framework="vllm",
    gpus=4,
    replicas=2,
    autoscale=True,
)

# Get endpoint URL
print(f"Endpoint: {service.url}")

# Scale up/down
service.scale(replicas=4)

# Check health
print(f"Replicas: {service.ready_replicas}/{service.desired_replicas}")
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

**Job Methods (Training/Batch - Start → Complete):**
- `submit(script, **kwargs) -> Job`
- `get(job_id) -> Job`
- `list(**filters) -> JobList`
- `cancel(job_id) -> None`
- `logs(job_id, **kwargs) -> List[str]`

**Inference Methods (Services - Continuous):**
- `deploy(name, model, **kwargs) -> InferenceService`
- `get_service(name) -> InferenceService`
- `list_services(**filters) -> ServiceList`
- `delete_service(name) -> None`

**Cluster Methods:**
- `clusters() -> ClusterList`

### Job (Training/Batch)

**Properties:**
- `id`, `name`, `status`, `cloud`, `region`
- `cost`, `duration`, `metrics`

**Methods:**
- `wait(timeout=None) -> Job`
- `cancel() -> None`
- `logs(follow=False) -> List[str]`
- `refresh() -> Job`

### InferenceService (Continuous)

**Properties:**
- `name`, `model`, `framework`
- `url`, `status`, `cloud`, `region`
- `ready_replicas`, `desired_replicas`
- `gpu_utilization`, `requests_per_second`
- `p99_latency`, `tokens_per_second`

**Methods:**
- `scale(replicas: int) -> InferenceService`
- `update(model=None, gpus=None, **kwargs) -> InferenceService`
- `delete() -> None`
- `logs(follow=False) -> List[str]`
- `metrics() -> InferenceMetrics`
- `refresh() -> InferenceService`

---

## Configuration

```python
from quantumhpc import QuantumClient

# Via constructor
client = QuantumClient(
    api_key="qhpc_...",
    endpoint="https://api.quantumhpc.com",
    timeout=30,
    max_retries=3,
)

# Via environment variables
# QUANTUM_API_KEY=qhpc_...
# QUANTUM_ENDPOINT=https://api.quantumhpc.com
client = QuantumClient()
```

---

## Error Handling

```python
from quantumhpc import QuantumClient
from quantumhpc.exceptions import (
    AuthenticationError,
    RateLimitError,
    JobNotFoundError,
    ValidationError,
    ServerError,
)

client = QuantumClient()

try:
    job = client.submit(script="train.sh", gpus=8)
except AuthenticationError:
    print("Invalid API key")
except RateLimitError as e:
    print(f"Rate limited. Retry after {e.retry_after}s")
except ValidationError as e:
    print(f"Invalid request: {e.message}")
except ServerError:
    print("Server error, try again later")
```

---

## Advanced Usage

### Custom Resource Requests

```python
job = client.submit(
    script="train.sh",
    gpus=8,
    gpu_type="A100",
    cpus=32,
    memory="256Gi",
    nodes=4,
    nvlink_required=True,
)
```

### Cost Optimization

```python
from quantumhpc import OptimizeFor, CloudProvider

# Find cheapest option
job = client.submit(
    script="train.sh",
    gpus=8,
    optimize_for=OptimizeFor.COST,
    max_cost=100.0,
)

# Prefer specific clouds
job = client.submit(
    script="train.sh",
    gpus=8,
    preferred_clouds=[CloudProvider.AWS, CloudProvider.GCP],
)
```

### Batch Submission (Jobs)

```python
# Submit multiple training jobs efficiently
jobs = client.submit_batch([
    {"script": "train1.sh", "gpus": 8},
    {"script": "train2.sh", "gpus": 16},
    {"script": "train3.sh", "gpus": 32},
])

# Wait for all
results = [j.wait() for j in jobs]
```

### Inference Deployment (Services)

```python
from quantumhpc import QuantumClient, InferenceFramework

client = QuantumClient()

# Deploy vLLM inference service
service = client.deploy(
    name="llama-70b-serve",
    model="meta-llama/Llama-2-70b-chat-hf",
    framework=InferenceFramework.VLLM,
    gpus=4,
    gpu_type="A100",
    replicas=2,
    autoscale=True,
    min_replicas=1,
    max_replicas=8,
    target_utilization=0.7,
)

# Monitor service metrics
metrics = service.metrics()
print(f"Requests/s: {metrics.requests_per_second}")
print(f"Tokens/s: {metrics.tokens_per_second}")
print(f"p99 Latency: {metrics.p99_latency}ms")
print(f"GPU Util: {metrics.gpu_utilization}%")

# Scale based on demand
if metrics.requests_per_second > 100:
    service.scale(replicas=4)
```

### Batch Inference (Job, not Service)

```python
# Batch inference is a JOB, not a service
# Use for processing large datasets offline

job = client.submit(
    script="batch_inference.sh",
    framework="vllm",
    gpus=8,
    env={
        "INPUT_PATH": "s3://bucket/prompts.jsonl",
        "OUTPUT_PATH": "s3://bucket/completions.jsonl",
    },
)

# Wait for completion
job.wait()
print(f"Processed in {job.duration}")
```

### Notifications

```python
from quantumhpc import NotificationConfig

job = client.submit(
    script="train.sh",
    gpus=8,
    notification=NotificationConfig(
        on_complete="https://webhook.example.com/complete",
        on_failure="https://webhook.example.com/failure",
        slack_channel="#ml-jobs",
    ),
)
```

---

## Documentation

Full documentation: https://docs.quantumhpc.com

Examples: [examples/](examples/)

---

## License

MIT License

