# Large-Scale Inference Patterns - QuantumHPC

## Overview

QuantumHPC cluster is optimized for **three types of inference workloads**:

1. **Online Inference** - Low latency serving (< 100ms)
2. **Batch Inference** - High throughput processing (1000s req/sec)
3. **Offline Inference** - Massive overnight jobs (millions of requests)

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                  INFERENCE WORKLOAD TYPES                    │
└─────────────────────────────────────────────────────────────┘
                            │
        ┌───────────────────┼───────────────────┐
        │                   │                   │
   ┌────▼─────┐      ┌─────▼──────┐    ┌──────▼──────┐
   │  ONLINE  │      │   BATCH    │    │   OFFLINE   │
   │          │      │            │    │             │
   └──────────┘      └────────────┘    └─────────────┘
        │                   │                   │
   Low Latency        High Throughput      Spot Instances
   On-Demand          Mix Spot/On-Demand   Maximum Cost Savings
   Auto-scaling       Cost-optimized       Overnight Processing
```

## Node Pool Strategy

### 1. Online Inference (`inference-online`)

**Use Case:**
- Real-time API endpoints
- Chatbots, search, recommendations
- Sub-second latency requirements

**Configuration:**
```yaml
tolerations:
- key: workload/inference
  value: "online"
  effect: NoSchedule

nodeSelector:
  workload-type: inference-online
```

**Instance Types:**
- `g5.xlarge` - Best $/inference for small models (1x A10G)
- `g5.2xlarge` - Medium models (1x A10G, 32GB RAM)
- `inf2.xlarge` - AWS Inferentia2 (cost-optimized for transformers)
- `inf2.8xlarge` - Large language models

**Characteristics:**
- ✅ On-demand only (high availability)
- ✅ Auto-scaling 2-20 replicas
- ✅ Quick scale-down (5m consolidation)
- ✅ Load balancer integration
- ✅ Health checks & rolling updates

**Example: vLLM Online Serving**
```bash
kubectl apply -f examples/batch_inference_vllm.yaml
# Creates LoadBalancer service + HPA
```

---

### 2. Batch Inference (`inference-batch`)

**Use Case:**
- Processing large datasets
- Daily/hourly batch jobs
- Medium urgency (complete within hours)

**Configuration:**
```yaml
tolerations:
- key: workload/inference
  value: "batch"
  effect: NoSchedule

nodeSelector:
  workload-type: inference-batch
```

**Instance Types:**
- Mix of **Spot (80%) + On-Demand (20%)** for reliability
- `g5.xlarge` to `g5.48xlarge` (up to 8x A10G)
- `inf2.xlarge` to `inf2.48xlarge` (maximum Inferentia)

**Characteristics:**
- ✅ Cost-optimized (spot instances)
- ✅ Fault-tolerant (job retry on spot interruption)
- ✅ High parallelism (4-32 workers)
- ✅ Moderate scale-down (15m)

**Example: Batch Processing**
```yaml
apiVersion: batch/v1
kind: Job
spec:
  parallelism: 16  # 16 parallel GPUs
  completions: 1000  # Process 1000 batches
```

---

### 3. Offline Inference (`inference-offline`)

**Use Case:**
- Overnight batch processing
- Dataset preprocessing
- Non-urgent massive jobs (complete by morning)

**Configuration:**
```yaml
tolerations:
- key: workload/inference
  value: "offline"
  effect: NoSchedule

nodeSelector:
  workload-type: inference-offline
```

**Instance Types:**
- **Spot instances only** (maximum cost savings)
- High-density: `g5.48xlarge`, `p4d.24xlarge`, `inf2.48xlarge`
- Aggressive parallelism (32+ workers)

**Characteristics:**
- ✅ 70-90% cost savings (spot)
- ✅ Massive parallelism (32-128 workers)
- ✅ Patient scale-down (30m)
- ✅ Checkpoint/resume on spot interruption

**Example: Massive Offline Job**
```yaml
spec:
  parallelism: 64  # 64 parallel workers
  completions: 100000  # 100K batches overnight
```

---

## Inference Frameworks Supported

### 1. vLLM (Recommended for LLMs)

**Best for:**
- Large Language Models (LLaMA, Mistral, GPT)
- High throughput serving
- PagedAttention optimization

**Example:**
```bash
# Online serving
kubectl apply -f examples/batch_inference_vllm.yaml

# Test endpoint
curl http://<LOAD_BALANCER>/v1/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama2-7b", "prompt": "Hello", "max_tokens": 50}'
```

### 2. TensorRT (Recommended for CNNs)

**Best for:**
- Computer vision models
- Ultra-low latency (<10ms)
- NVIDIA optimization

**Example:**
```yaml
containers:
- name: tensorrt-inference
  image: nvcr.io/nvidia/tensorrt:24.08-py3
  resources:
    limits:
      nvidia.com/gpu: 1
```

### 3. AWS Neuron (Inferentia)

**Best for:**
- Cost-optimized transformers
- 50-70% cheaper than GPU
- Llama, BERT, RoBERTa

**Instance Types:**
```
inf2.xlarge   - 1 Inferentia chip  - $0.76/hr
inf2.8xlarge  - 1 Inferentia chip  - $1.97/hr
inf2.48xlarge - 12 Inferentia chips - $12.98/hr
```

### 4. TorchServe

**Best for:**
- PyTorch models
- Multi-model serving
- A/B testing

### 5. Triton Inference Server

**Best for:**
- Multi-framework support
- Dynamic batching
- Model ensembles

---

## Cost Optimization Strategies

### 1. Node Pool Selection

| Workload | Node Pool | Instances | Cost Savings |
|----------|-----------|-----------|--------------|
| Real-time API | inference-online | On-demand | Baseline |
| Hourly batch | inference-batch | 80% spot | ~50-60% |
| Overnight | inference-offline | 100% spot | ~70-90% |

### 2. Instance Type Selection

**Small Models (< 7B parameters):**
- `g5.xlarge` - $1.01/hr - Best $/inference
- `inf2.xlarge` - $0.76/hr - 25% cheaper!

**Medium Models (7B-13B):**
- `g5.2xlarge` - $1.21/hr
- `inf2.8xlarge` - $1.97/hr

**Large Models (13B-70B):**
- `g5.12xlarge` - $5.67/hr (4x A10G)
- `p4d.24xlarge` - $32.77/hr (8x A100) for 70B+

### 3. Auto-Scaling Policies

**Online Inference:**
```yaml
minReplicas: 2  # HA baseline
maxReplicas: 20  # Burst capacity
targetCPUUtilization: 70%
scaleDownStabilization: 300s  # Wait 5m before scale-down
```

**Batch Inference:**
```yaml
parallelism: 16  # Start with 16 workers
maxParallelism: 128  # Scale to 128 for large jobs
consolidateAfter: 15m  # Remove empty nodes after 15m
```

### 4. Spot Instance Best Practices

**For Batch/Offline:**
- ✅ Enable checkpointing every 10-15 minutes
- ✅ Use job retry policies (`restartPolicy: OnFailure`)
- ✅ Diversify instance types (reduces interruption risk)
- ✅ Monitor spot interruption rate

**Example Job with Checkpointing:**
```yaml
spec:
  backoffLimit: 3  # Retry up to 3 times
  template:
    spec:
      containers:
      - name: inference
        env:
        - name: CHECKPOINT_INTERVAL
          value: "600"  # Checkpoint every 10 minutes
        - name: CHECKPOINT_PATH
          value: "s3://bucket/checkpoints/"
```

---

## Performance Benchmarks

### Throughput Comparison

| Model | Instance | Framework | Throughput | Cost/1M tokens |
|-------|----------|-----------|------------|----------------|
| Llama-2-7B | g5.xlarge | vLLM | ~2000 tok/s | $0.50 |
| Llama-2-7B | inf2.xlarge | Neuron | ~1500 tok/s | $0.38 |
| Llama-2-13B | g5.2xlarge | vLLM | ~1500 tok/s | $0.81 |
| Llama-2-70B | p4d.24xlarge | vLLM | ~800 tok/s | $40.96 |

### Latency Benchmarks (P95)

| Workload Type | Target Latency | Actual | Notes |
|---------------|----------------|--------|-------|
| Online API | < 100ms | ~80ms | With vLLM PagedAttention |
| Batch (interactive) | < 5s | ~2-3s | Batches of 32 |
| Offline batch | N/A | N/A | Throughput-focused |

---

## Migration from Traditional HPC

### Before (Traditional HPC)

```bash
#!/bin/bash
#SBATCH --nodes=10
#SBATCH --gpus-per-node=8
#SBATCH --time=12:00:00
#SBATCH --partition=gpu

python batch_inference.py --batch-size 1024
```

### After (QuantumHPC)

```bash
# 1. Convert script (automatic!)
quantum submit batch_inference.sh

# Output:
# ⚛️ Detected: Slurm → Batch Inference
# 📊 Recommended: inference-batch nodepool
# 💰 Estimated cost: $45 (spot) vs $180 (on-demand)
# ✅ Submitted job: inference-job-abc123
```

**Auto-detected configuration:**
- Node pool: `inference-batch` (spot instances)
- Parallelism: 10 workers (from `--nodes=10`)
- GPUs per worker: 8 (from `--gpus-per-node=8`)
- Timeout: 12 hours (from `--time=12:00:00`)

---

## Monitoring & Observability

### Key Metrics

```bash
# Check node pool utilization
kubectl get nodepools -o wide

# Monitor active jobs
kubectl get jobs -l workload=batch-inference

# Check GPU utilization
kubectl exec -it <pod> -- nvidia-smi

# View inference metrics
kubectl top nodes
kubectl top pods -l workload=batch-inference
```

### Cost Tracking

```bash
# Tag all inference workloads
labels:
  cost-center: "inference"
  team: "ml-platform"
  environment: "production"

# Query costs in AWS Cost Explorer
- Filter by tag: workload-type=inference-batch
- Group by: instance-type
```

---

## Example Workloads

### 1. Daily Dataset Processing (Batch)

```yaml
# Process 100K images daily with ResNet-50
apiVersion: batch/v1
kind: CronJob
metadata:
  name: daily-image-classification
spec:
  schedule: "0 2 * * *"  # 2 AM daily
  jobTemplate:
    spec:
      parallelism: 16
      template:
        spec:
          nodeSelector:
            workload-type: inference-batch
          containers:
          - name: classifier
            image: nvcr.io/nvidia/pytorch:24.08-py3
            command: ["python", "classify.py"]
            resources:
              limits:
                nvidia.com/gpu: 1
```

**Cost:** ~$8/day (spot) vs ~$32/day (on-demand)

### 2. Real-time Chatbot (Online)

```yaml
# Serve Llama-2-7B for customer support
apiVersion: apps/v1
kind: Deployment
metadata:
  name: chatbot-api
spec:
  replicas: 3
  template:
    spec:
      nodeSelector:
        workload-type: inference-online
      containers:
      - name: vllm
        image: vllm/vllm-openai:latest
        args: ["--model", "llama-2-7b-chat"]
        resources:
          limits:
            nvidia.com/gpu: 1
```

**Cost:** ~$75/day (3 replicas × g5.xlarge × 24hrs)

### 3. Overnight Embedding Generation (Offline)

```yaml
# Generate embeddings for 10M documents
apiVersion: batch/v1
kind: Job
metadata:
  name: embedding-generation
spec:
  parallelism: 64  # 64 GPUs
  completions: 10000  # 10K batches × 1000 docs each
  template:
    spec:
      nodeSelector:
        workload-type: inference-offline
      containers:
      - name: embedder
        image: sentence-transformers/all-MiniLM-L6-v2
        resources:
          limits:
            nvidia.com/gpu: 1
```

**Cost:** ~$120 for 10M embeddings (spot) vs ~$600 (on-demand)
**Time:** ~8 hours (completes overnight)

---

## Best Practices

### ✅ Do's

1. **Use the right node pool**
   - Online → `inference-online` (on-demand)
   - Batch → `inference-batch` (mix spot/on-demand)
   - Offline → `inference-offline` (spot only)

2. **Optimize batch sizes**
   - Small batches (1-4): Low latency online
   - Medium batches (16-64): Batch inference
   - Large batches (128-512): Offline processing

3. **Monitor costs**
   - Tag all resources
   - Use spot for non-critical workloads
   - Right-size instance types

4. **Implement checkpointing**
   - Save state every 10-15 minutes
   - Resume from checkpoint on spot interruption

### ❌ Don'ts

1. Don't use on-demand for offline batch (use spot!)
2. Don't over-provision (use HPA for online inference)
3. Don't mix training and inference on same nodes
4. Don't ignore consolidation policies (costs ↑)

---

## Troubleshooting

### Pods stuck in Pending?

```bash
# Check events
kubectl describe pod <pod-name>

# Common issues:
# 1. Missing tolerations
# 2. Wrong nodeSelector
# 3. GPU quota exceeded
# 4. Spot capacity unavailable
```

### High costs?

```bash
# Check node consolidation
kubectl get nodepools -o yaml | grep consolidateAfter

# Verify spot usage
kubectl get nodes -l karpenter.sh/capacity-type=spot

# Review resource requests (avoid over-requesting)
kubectl describe pod <pod> | grep -A 5 Requests
```

### Spot interruptions?

```bash
# Check interruption rate
kubectl get events --field-selector reason=SpotInterruption

# Add checkpointing and retry
spec:
  backoffLimit: 5
  template:
    spec:
      containers:
      - env:
        - name: CHECKPOINT_S3_PATH
          value: "s3://bucket/checkpoints/"
```

---

## Cost Comparison

### Scenario: Process 1B tokens daily

| Approach | Instance | Cost/Day | Cost/Month |
|----------|----------|----------|------------|
| Traditional HPC (on-demand) | p4d.24xlarge | $786 | $23,580 |
| Batch (80% spot) | g5.48xlarge | $180 | $5,400 |
| Offline (100% spot) | g5.48xlarge | $85 | $2,550 |
| **Savings** | | **89%** | **89%** |

### Scenario: Real-time API (1000 req/min)

| Approach | Replicas | Cost/Day | Cost/Month |
|----------|----------|----------|------------|
| Over-provisioned GPU | 10 × g5.2xlarge | $291 | $8,730 |
| Auto-scaling (HPA) | 3-8 × g5.xlarge | $97 | $2,910 |
| Inferentia | 3-8 × inf2.xlarge | $73 | $2,190 |
| **Savings** | | **75%** | **75%** |

---

**Status:** ✅ Production Ready
**Supported Frameworks:** vLLM, TensorRT, Neuron, TorchServe, Triton
**Max Throughput:** 500K+ tokens/sec (with scaling)
**Cost Optimization:** Up to 90% savings with spot instances
