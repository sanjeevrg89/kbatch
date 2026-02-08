# QuantumHPC API Documentation

## Overview

QuantumHPC provides a comprehensive REST API for managing HPC workloads across multiple orchestrators (Kubernetes, Slurm, Volcano, Kueue). The API supports job submission, monitoring, topology-aware scheduling, and multi-cloud operations.

## Base URL

```
https://api.quantum.example.com/v1
```

## Authentication

All API requests require authentication via JWT bearer tokens or API keys.

### JWT Authentication

```bash
curl -X POST https://api.quantum.example.com/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "username": "user@example.com",
    "password": "your-password"
  }'
```

Response:
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "expires_at": "2024-01-01T00:00:00Z"
}
```

### Using the Token

```bash
curl https://api.quantum.example.com/v1/jobs \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
```

### API Key Authentication

```bash
curl https://api.quantum.example.com/v1/jobs \
  -H "X-API-Key: qhk_abc123def456"
```

## API Endpoints

### Jobs

#### List Jobs

```http
GET /v1/jobs
```

Query Parameters:
- `status` (optional): Filter by status (`pending`, `running`, `completed`, `failed`)
- `limit` (optional): Maximum number of results (default: 100)
- `offset` (optional): Offset for pagination

Response:
```json
{
  "jobs": [
    {
      "id": "job-123",
      "name": "training-job-1",
      "status": "running",
      "created_at": "2024-01-01T00:00:00Z",
      "started_at": "2024-01-01T00:01:00Z",
      "gpu_count": 8,
      "cpu_count": 32,
      "memory_mb": 128000,
      "nodes": ["node-1", "node-2"]
    }
  ],
  "total": 150,
  "limit": 100,
  "offset": 0
}
```

#### Create Job

```http
POST /v1/jobs
```

Request Body:
```json
{
  "name": "pytorch-training",
  "description": "Image classification training",
  "framework": "pytorch",
  "image": "pytorch/pytorch:2.0-cuda12.0",
  "command": ["python", "train.py"],
  "args": ["--epochs", "100"],
  "working_dir": "/workspace/training",
  "gpu_count": 8,
  "gpu_type": "A100-SXM4-80GB",
  "cpu_count": 32,
  "memory_mb": 128000,
  "node_count": 1,
  "environment": {
    "NCCL_DEBUG": "INFO",
    "PYTHONUNBUFFERED": "1"
  },
  "volumes": [
    {
      "name": "dataset",
      "persistent_volume_claim": {
        "claim_name": "dataset-pvc"
      },
      "mount_path": "/data"
    }
  ],
  "priority": 1000,
  "scheduler": "volcano",
  "annotations": {
    "topology.quantum.io/require-nvlink": "true",
    "topology.quantum.io/prefer-same-rack": "true"
  }
}
```

Response:
```json
{
  "job_id": "job-abc123",
  "status": "pending",
  "created_at": "2024-01-01T00:00:00Z",
  "message": "Job submitted successfully"
}
```

#### Get Job

```http
GET /v1/jobs/{job_id}
```

Response:
```json
{
  "id": "job-abc123",
  "name": "pytorch-training",
  "status": "running",
  "framework": "pytorch",
  "created_at": "2024-01-01T00:00:00Z",
  "started_at": "2024-01-01T00:01:00Z",
  "completed_at": null,
  "gpu_count": 8,
  "cpu_count": 32,
  "memory_mb": 128000,
  "nodes": ["node-1", "node-2"],
  "pod_names": ["pytorch-training-master", "pytorch-training-worker-0", ...],
  "scheduler": "volcano",
  "resources": {
    "allocated": {
      "gpu": 8,
      "cpu": 32000,
      "memory_mb": 128000
    },
    "requested": {
      "gpu": 8,
      "cpu": 32000,
      "memory_mb": 128000
    }
  },
  "conditions": [
    {
      "type": "Scheduled",
      "status": "True",
      "message": "Job scheduled to node-1"
    },
    {
      "type": "Gangscheduled",
      "status": "True",
      "message": "All tasks ready"
    }
  ]
}
```

#### Cancel Job

```http
DELETE /v1/jobs/{job_id}
```

Response:
```json
{
  "job_id": "job-abc123",
  "status": "cancelled",
  "cancelled_at": "2024-01-01T01:00:00Z",
  "message": "Job cancelled successfully"
}
```

#### Get Job Logs

```http
GET /v1/jobs/{job_id}/logs
```

Query Parameters:
- `pod` (optional): Specific pod name
- `container` (optional): Container name
- `follow` (optional): Stream logs (true/false)
- `tail_lines` (optional): Number of lines from the end

Response (streaming):
```
2024-01-01T00:00:00Z I0115 00:00:00.000000       1 training.py:42] INFO: Starting training...
2024-01-01T00:00:01Z I0115 00:00:01.000000       1 training.py:43] INFO: Epoch 1/100
...
```

#### Get Job Metrics

```http
GET /v1/jobs/{job_id}/metrics
```

Response:
```json
{
  "job_id": "job-abc123",
  "metrics": {
    "gpu_utilization": 0.92,
    "gpu_memory_used_mb": 76800,
    "cpu_usage_percent": 65.5,
    "memory_used_mb": 98304,
    "network_bandwidth_mbps": 25000,
    "io_read_mb_s": 150,
    "io_write_mb_s": 25,
    "nvlink_bandwidth_gb_s": 450
  },
  "timestamps": {
    "collected_at": "2024-01-01T00:05:00Z"
  }
}
```

### Clusters

#### Get Cluster Status

```http
GET /v1/cluster/status
```

Response:
```json
{
  "cluster_name": "production-hpc",
  "version": "v1.0.0",
  "total_nodes": 64,
  "total_gpus": 512,
  "available_gpus": 256,
  "schedulers": {
    "volcano": {"status": "healthy", "jobs_pending": 12},
    "slurm": {"status": "healthy", "jobs_running": 45},
    "kueue": {"status": "healthy", "queue_depth": 8}
  },
  "health": {
    "overall": "healthy",
    "components": [
      {"name": "api-server", "status": "healthy"},
      {"name": "controller", "status": "healthy"},
      {"name": "webhook", "status": "healthy"}
    ]
  }
}
```

#### Get Cluster Nodes

```http
GET /v1/cluster/nodes
```

Query Parameters:
- `gpu_type` (optional): Filter by GPU type
- `available` (optional): Show only available nodes

Response:
```json
{
  "nodes": [
    {
      "name": "node-1",
      "status": "ready",
      "gpus": {
        "total": 8,
        "available": 4,
        "allocated": 4
      },
      "gpu_type": "A100-SXM4-80GB",
      "nvlink": true,
      "nvswitch": "nvswitch-0",
      "topology": {
        "nvlink_domain": "nvswitch-0",
        "rack_id": "rack-1",
        "switch_id": "switch-1"
      },
      "resources": {
        "cpu_capacity": 128,
        "cpu_allocated": 64,
        "memory_capacity_gb": 1024,
        "memory_allocated_gb": 512
      }
    }
  ]
}
```

### Scheduling

#### Submit to Queue

```http
POST /v1/queues/{queue_name}/jobs
```

Request Body:
```json
{
  "name": "batch-training",
  "queue": "high-priority",
  "priority": 1000,
  "job_spec": {
    "image": "pytorch/pytorch:2.0",
    "gpu_count": 16,
    "cpu_count": 64,
    "memory_mb": 256000
  }
}
```

#### Get Queue Status

```http
GET /v1/queues/{queue_name}
```

Response:
```json
{
  "name": "high-priority",
  "capacity": {
    "gpu_min": 32,
    "gpu_max": 128,
    "cpu_min": 128,
    "cpu_max": 512
  },
  "usage": {
    "gpu_used": 64,
    "cpu_used": 256
  },
  "pending_jobs": 8,
  "fairshare": {
    "user_usage": {}
  }
}
```

### Topology

#### Get Topology Map

```http
GET /v1/topology
```

Response:
```json
{
  "nvswitch_domains": [
    {
      "domain_id": "nvswitch-0",
      "nodes": ["node-1", "node-2", "node-3", "node-4"],
      "total_gpus": 32,
      "available_gpus": 16
    }
  ],
  "racks": [
    {
      "rack_id": "rack-1",
      "nodes": ["node-1", "node-2", "node-3", "node-4", "node-5", "node-6", "node-7", "node-8"],
      "total_gpus": 64,
      "available_gpus": 32
    }
  ],
  "interconnects": [
    {
      "type": "nvlink",
      "bandwidth_gb_s": 600,
      "topology": "mesh"
    },
    {
      "type": "nvswitch",
      "bandwidth_gb_s": 900,
      "topology": "full_mesh"
    },
    {
      "type": "infiniband",
      "bandwidth_gbps": 200,
      "topology": "fat_tree"
    }
  ]
}
```

#### Optimize Placement

```http
POST /v1/topology/optimize
```

Request Body:
```json
{
  "gpu_count": 16,
  "gpu_type": "A100-SXM4-80GB",
  "prefer_nvlink": true,
  "prefer_same_rack": false,
  "require_rdma": true
}
```

Response:
```json
{
  "recommended_placement": {
    "nodes": ["node-1", "node-2"],
    "gpus": ["node-1-gpu-0", "node-1-gpu-1", ..., "node-2-gpu-0", ...],
    "topology_score": 0.95,
    "estimated_bandwidth_gb_s": 850,
    "nvlink_pairs": 112,
    "nvswitch_pairs": 256,
    "reason": "Excellent: All GPUs connected via NVSwitch"
  }
}
```

### Advanced Features

#### Create Checkpoint

```http
POST /v1/jobs/{job_id}/checkpoints
```

Request Body:
```json
{
  "path": "/checkpoints/job-abc123/ckpt-001",
  "metadata": {
    "epoch": 50,
    "loss": 0.123
  }
}
```

#### Restore from Checkpoint

```http
POST /v1/jobs/restore
```

Request Body:
```json
{
  "checkpoint_id": "ckpt-001",
  "new_job_name": "training-resume"
}
```

#### Reserve Resources

```http
POST /v1/reservations
```

Request Body:
```json
{
  "duration": "2h",
  "resources": {
    "gpu_count": 32,
    "cpu_count": 128,
    "memory_mb": 512000
  }
}
```

## Custom Resource Definitions (CRDs)

### QuantumJob

```yaml
apiVersion: quantum.io/v1
kind: QuantumJob
metadata:
  name: pytorch-training
spec:
  framework: pytorch
  image: pytorch/pytorch:2.0
  command: ["python", "train.py"]

  # Resources
  gpuCount: 8
  cpuCount: 32
  memoryMB: 128000

  # Scheduler selection
  scheduler: volcano

  # Topology requirements
  topology:
    requireNVLink: true
    preferSameRack: true

  # Advanced features
  checkpoint:
    enabled: true
    interval: 5m

  # Priority
  priority: 1000

  # Volumes
  volumes:
  - name: dataset
    persistentVolumeClaim:
      claimName: dataset-pvc
    mountPath: /data

  # Environment
  env:
  - name: NCCL_DEBUG
    value: "INFO"
```

### CostOptimizer

```yaml
apiVersion: quantum.io/v1
kind: CostOptimizer
metadata:
  name: gpu-optimization
spec:
  # Spot instance configuration
  spot:
    enabled: true
    maxInterruptionRate: 0.1

  # Multi-cloud strategy
  multiCloud:
    providers:
    - name: aws
      quota: 0.5
      priority: 1
    - name: gcp
      quota: 0.3
      priority: 2

  # Cost targets
  targets:
    maxCostPerHour: 10.0
    preferredRegion: "us-east-1"
```

## Error Codes

| Code | Description |
|------|-------------|
| 400 | Bad Request - Invalid input parameters |
| 401 | Unauthorized - Missing or invalid authentication |
| 403 | Forbidden - Insufficient permissions |
| 404 | Not Found - Resource does not exist |
| 409 | Conflict - Resource state conflicts with request |
| 422 | Unprocessable Entity - Validation failed |
| 429 | Too Many Requests - Rate limit exceeded |
| 500 | Internal Server Error - Server error |
| 503 | Service Unavailable - Temporary outage |

## Rate Limiting

- **Authenticated requests**: 1000 requests per hour
- **Unauthenticated requests**: 100 requests per hour

Rate limit headers are included in all responses:
```
X-RateLimit-Limit: 1000
X-RateLimit-Remaining: 999
X-RateLimit-Reset: 1638360000
```

## Webhooks

### Job Status Webhook

Configure a webhook URL to receive job status updates:

```http
POST /v1/webhooks
```

Request Body:
```json
{
  "url": "https://your-server.com/webhooks/jobs",
  "events": ["job.created", "job.started", "job.completed", "job.failed"],
  "secret": "webhook-secret-key"
}
```

Webhook payload:
```json
{
  "event": "job.completed",
  "timestamp": "2024-01-01T00:00:00Z",
  "job": {
    "id": "job-abc123",
    "name": "pytorch-training",
    "status": "completed",
    "exit_code": 0
  }
}
```

## SDK Examples

### Python SDK

```python
from quantumhpc import Client

client = Client(api_key="qhk_abc123", base_url="https://api.quantum.example.com")

# Submit a job
job = client.jobs.create(
    name="pytorch-training",
    image="pytorch/pytorch:2.0",
    command=["python", "train.py"],
    gpu_count=8,
    cpu_count=32
)

# Wait for completion
job.wait()

# Get logs
logs = job.logs()
print(logs)
```

### Go SDK

```go
package main

import (
    "context"
    "fmt"
    "github.com/quantumhpc/sdk-go"
)

func main() {
    client := quantumhpc.NewClient("https://api.quantum.example.com", "qhk_abc123")

    job := &quantumhpc.JobSpec{
        Name:      "pytorch-training",
        Image:     "pytorch/pytorch:2.0",
        Command:   []string{"python", "train.py"},
        GPUCount:  8,
        CPUCount:  32,
    }

    jobID, err := client.Jobs().Create(context.Background(), job)
    if err != nil {
        panic(err)
    }

    // Wait for job to complete
    status, err := client.Jobs().Wait(context.Background(), jobID)
    fmt.Printf("Job completed with status: %s\n", status)
}
```

## Support

For API support, contact:
- Email: support@quantum.example.com
- Slack: #quantumhpc-support
- Documentation: https://docs.quantum.example.com
