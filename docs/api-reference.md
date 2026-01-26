# QuantumHPC API Reference

Complete API reference for the QuantumHPC REST API and CLI.

## Base URL

```
https://api.quantum.example.com/v1
```

## Authentication

All API requests require authentication via API key:

```bash
# Header
Authorization: Bearer qhpc_your_api_key_here

# Or environment variable
export QUANTUM_API_KEY=qhpc_your_api_key_here
```

---

## Jobs API

### Submit Job

Submit a training or batch job.

```http
POST /v1/jobs
```

**Request Body:**

```json
{
  "script": "#!/bin/bash\n#SBATCH --gpus=8\npython train.py",
  "name": "my-training-job",
  "resources": {
    "gpus": 8,
    "gpu_type": "A100",
    "cpus": 32,
    "memory": "256Gi",
    "nodes": 1
  },
  "queue": "default",
  "priority": "normal",
  "max_runtime": "24h",
  "environment": {
    "MODEL_PATH": "/data/model",
    "EPOCHS": "100"
  },
  "metadata": {
    "team": "ml-research",
    "project": "llm-training"
  }
}
```

**Response:**

```json
{
  "id": "job-abc123",
  "name": "my-training-job",
  "status": "pending",
  "created_at": "2024-01-15T10:00:00Z",
  "resources": {
    "gpus": 8,
    "gpu_type": "A100"
  },
  "queue": "default",
  "backend": "kueue"
}
```

**CLI Equivalent:**

```bash
quantum submit train.sh --gpus 8 --gpu-type A100
```

---

### Get Job

Get job details by ID.

```http
GET /v1/jobs/{job_id}
```

**Response:**

```json
{
  "id": "job-abc123",
  "name": "my-training-job",
  "status": "running",
  "created_at": "2024-01-15T10:00:00Z",
  "started_at": "2024-01-15T10:05:00Z",
  "resources": {
    "gpus": 8,
    "gpu_type": "A100",
    "cpus": 32,
    "memory": "256Gi"
  },
  "queue": "default",
  "backend": "kueue",
  "cloud": "aws",
  "region": "us-east-1",
  "cost": {
    "current": 12.50,
    "estimated_total": 75.00
  },
  "metrics": {
    "gpu_utilization": 0.92,
    "memory_used": "180Gi",
    "progress": 0.45
  }
}
```

**CLI Equivalent:**

```bash
quantum get job-abc123
```

---

### List Jobs

List all jobs with optional filters.

```http
GET /v1/jobs?status=running&user=alice&limit=50
```

**Query Parameters:**

| Parameter | Type | Description |
|-----------|------|-------------|
| status | string | Filter by status: pending, running, completed, failed, cancelled |
| user | string | Filter by user |
| queue | string | Filter by queue |
| framework | string | Filter by framework: pytorch, tensorflow, ray, etc. |
| limit | int | Max results (default: 100) |
| offset | int | Pagination offset |

**Response:**

```json
{
  "jobs": [
    {
      "id": "job-abc123",
      "name": "llama-pretrain",
      "status": "running",
      "gpus": 64,
      "runtime": "2h15m",
      "queue": "default"
    },
    {
      "id": "job-abc124",
      "name": "bert-finetune",
      "status": "pending",
      "gpus": 8,
      "runtime": "0s",
      "queue": "gpu"
    }
  ],
  "total": 156,
  "limit": 50,
  "offset": 0
}
```

**CLI Equivalent:**

```bash
quantum queue --status running --user alice
```

---

### Cancel Job

Cancel a running or pending job.

```http
DELETE /v1/jobs/{job_id}
```

**Response:**

```json
{
  "id": "job-abc123",
  "status": "cancelled",
  "cancelled_at": "2024-01-15T12:00:00Z"
}
```

**CLI Equivalent:**

```bash
quantum cancel job-abc123
```

---

### Get Job Logs

Stream logs from a job.

```http
GET /v1/jobs/{job_id}/logs?follow=true&tail=100
```

**Query Parameters:**

| Parameter | Type | Description |
|-----------|------|-------------|
| follow | bool | Stream logs continuously |
| tail | int | Number of lines from end |
| container | string | Container name for multi-container pods |
| timestamps | bool | Include timestamps |

**Response (streaming):**

```
[2024-01-15 10:00:00] Starting training...
[2024-01-15 10:00:01] Loading model...
[2024-01-15 10:00:05] Epoch 1/100 - loss: 2.345
```

**CLI Equivalent:**

```bash
quantum logs job-abc123 --follow --tail 100
```

---

## Inference API

### Deploy Inference Service

Deploy a model as an inference service.

```http
POST /v1/inference
```

**Request Body:**

```json
{
  "name": "llama-serve",
  "model": "meta-llama/Llama-2-70b-chat-hf",
  "framework": "vllm",
  "resources": {
    "gpus": 4,
    "gpu_type": "A100",
    "memory": "256Gi"
  },
  "replicas": 2,
  "autoscale": {
    "enabled": true,
    "min_replicas": 1,
    "max_replicas": 10,
    "target_utilization": 0.7
  },
  "config": {
    "max_model_len": 4096,
    "tensor_parallel_size": 4
  }
}
```

**Response:**

```json
{
  "name": "llama-serve",
  "status": "deploying",
  "url": "https://llama-serve.quantum.example.com",
  "replicas": {
    "desired": 2,
    "ready": 0
  },
  "created_at": "2024-01-15T10:00:00Z"
}
```

**CLI Equivalent:**

```bash
quantum deploy llama-serve \
  --model meta-llama/Llama-2-70b-chat-hf \
  --framework vllm \
  --gpus 4 \
  --replicas 2 \
  --autoscale
```

---

### Get Inference Service

Get inference service details.

```http
GET /v1/inference/{name}
```

**Response:**

```json
{
  "name": "llama-serve",
  "model": "meta-llama/Llama-2-70b-chat-hf",
  "framework": "vllm",
  "status": "ready",
  "url": "https://llama-serve.quantum.example.com",
  "replicas": {
    "desired": 2,
    "ready": 2
  },
  "resources": {
    "gpus": 4,
    "gpu_type": "A100"
  },
  "metrics": {
    "requests_per_second": 45.2,
    "tokens_per_second": 1250,
    "p50_latency_ms": 45,
    "p99_latency_ms": 120,
    "gpu_utilization": 0.78,
    "kv_cache_usage": 0.65
  },
  "cost": {
    "hourly": 12.50,
    "monthly_projected": 9000
  }
}
```

---

### Scale Inference Service

Scale replicas up or down.

```http
PATCH /v1/inference/{name}
```

**Request Body:**

```json
{
  "replicas": 4
}
```

**CLI Equivalent:**

```bash
quantum scale llama-serve --replicas 4
```

---

### Delete Inference Service

Delete an inference service.

```http
DELETE /v1/inference/{name}
```

**CLI Equivalent:**

```bash
quantum undeploy llama-serve
```

---

## Clusters API

### List Clusters

List available clusters.

```http
GET /v1/clusters
```

**Response:**

```json
{
  "clusters": [
    {
      "name": "aws-us-east-1",
      "cloud": "aws",
      "region": "us-east-1",
      "status": "healthy",
      "resources": {
        "total_gpus": 256,
        "available_gpus": 128,
        "gpu_types": ["A100", "H100"]
      }
    },
    {
      "name": "gcp-us-central1",
      "cloud": "gcp",
      "region": "us-central1",
      "status": "healthy",
      "resources": {
        "total_gpus": 128,
        "available_gpus": 64,
        "gpu_types": ["A100", "L4"]
      }
    }
  ]
}
```

---

## Queues API

### List Queues

List available queues.

```http
GET /v1/queues
```

**Response:**

```json
{
  "queues": [
    {
      "name": "default",
      "pending_workloads": 5,
      "admitted_workloads": 12,
      "quota": {
        "gpus": 256,
        "cpus": 1000,
        "memory": "4Ti"
      }
    },
    {
      "name": "high-priority",
      "pending_workloads": 0,
      "admitted_workloads": 3,
      "quota": {
        "gpus": 64,
        "cpus": 256,
        "memory": "1Ti"
      }
    }
  ]
}
```

---

## Cost API

### Get Cost Summary

Get cost summary for a time period.

```http
GET /v1/cost?period=7d&group_by=user
```

**Query Parameters:**

| Parameter | Type | Description |
|-----------|------|-------------|
| period | string | Time period: 1h, 24h, 7d, 30d |
| group_by | string | Group by: user, queue, cloud, framework |
| user | string | Filter by user |
| queue | string | Filter by queue |

**Response:**

```json
{
  "period": "7d",
  "total_cost": 12500.00,
  "total_savings": 4200.00,
  "savings_percentage": 25.2,
  "breakdown": [
    {
      "category": "alice",
      "cost": 5000.00,
      "savings": 1800.00,
      "gpu_hours": 1200
    },
    {
      "category": "bob",
      "cost": 4500.00,
      "savings": 1500.00,
      "gpu_hours": 1080
    }
  ]
}
```

**CLI Equivalent:**

```bash
quantum cost --period 7d --group-by user
```

---

## Error Responses

All errors follow this format:

```json
{
  "error": {
    "code": "RESOURCE_NOT_FOUND",
    "message": "Job job-abc123 not found",
    "details": {
      "job_id": "job-abc123"
    }
  }
}
```

### Error Codes

| Code | HTTP Status | Description |
|------|-------------|-------------|
| AUTHENTICATION_REQUIRED | 401 | Missing or invalid API key |
| PERMISSION_DENIED | 403 | Insufficient permissions |
| RESOURCE_NOT_FOUND | 404 | Job, service, or cluster not found |
| VALIDATION_ERROR | 400 | Invalid request parameters |
| QUOTA_EXCEEDED | 429 | Resource quota exceeded |
| RATE_LIMITED | 429 | Too many requests |
| INTERNAL_ERROR | 500 | Internal server error |

---

## Rate Limits

| Endpoint | Rate Limit |
|----------|------------|
| POST /v1/jobs | 100/minute |
| GET /v1/jobs | 1000/minute |
| POST /v1/inference | 10/minute |
| All other endpoints | 500/minute |

Rate limit headers are included in responses:

```
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 95
X-RateLimit-Reset: 1705312800
```

---

## Webhooks

Configure webhooks to receive job lifecycle events.

### Webhook Events

| Event | Description |
|-------|-------------|
| job.submitted | Job was submitted |
| job.started | Job started running |
| job.completed | Job completed successfully |
| job.failed | Job failed |
| job.cancelled | Job was cancelled |
| inference.deployed | Inference service deployed |
| inference.scaled | Inference service scaled |
| inference.deleted | Inference service deleted |

### Webhook Payload

```json
{
  "event": "job.completed",
  "timestamp": "2024-01-15T12:00:00Z",
  "data": {
    "job_id": "job-abc123",
    "name": "my-training-job",
    "status": "completed",
    "duration": "2h15m",
    "cost": 75.00
  }
}
```

---

## SDKs

### Python

```python
from quantumhpc import QuantumClient

client = QuantumClient(api_key="qhpc_...")

# Submit job
job = client.submit(script="train.sh", gpus=8)
job.wait()

# Deploy inference
service = client.deploy(
    name="llama",
    model="meta-llama/Llama-2-70b",
    gpus=4
)
```

### Go

```go
import "github.com/quantum/quantum/sdk/go"

client := quantum.NewClient("qhpc_...")

// Submit job
job, err := client.Submit(ctx, &quantum.JobRequest{
    Script: "train.sh",
    GPUs:   8,
})

// Deploy inference
service, err := client.Deploy(ctx, &quantum.InferenceRequest{
    Name:  "llama",
    Model: "meta-llama/Llama-2-70b",
    GPUs:  4,
})
```

---

## CLI Reference

### Global Flags

| Flag | Description |
|------|-------------|
| --api-key | API key (or use QUANTUM_API_KEY env var) |
| --endpoint | API endpoint URL |
| --timeout | Request timeout (default: 30s) |
| --verbose | Enable verbose output |
| --output | Output format: text, json, yaml |

### Commands

| Command | Description |
|---------|-------------|
| quantum submit | Submit a job |
| quantum queue | List jobs |
| quantum logs | View job logs |
| quantum cancel | Cancel a job |
| quantum deploy | Deploy inference service |
| quantum scale | Scale inference replicas |
| quantum undeploy | Delete inference service |
| quantum status | Show system status |
| quantum cost | Show cost summary |
| quantum completion | Generate shell completions |
