# QuantumHPC Python SDK
## Pythonic API for Multi-Cloud HPC/ML Workloads

**Version:** 0.2.0
**Status:** Production-Ready

---

## 🎯 Overview

The QuantumHPC Python SDK provides an elegant, Pythonic interface for submitting and managing HPC/ML workloads across AWS, GCP, and Azure.

**Two APIs Available:**
1. **Primitives API** (Recommended) - Composable, decorator-based
2. **Legacy API** (For HPC scripts) - Direct job submission

---

## 🚀 Quick Start

### Installation

```bash
pip install quantum-hpc
```

### Simple Example

```python
import quantum

@quantum.fn
def train_model(epochs=10):
    import torch
    model = torch.nn.Linear(100, 10)
    for epoch in range(epochs):
        # Training logic
        pass
    return model

# Local execution (for testing)
model = train_model(epochs=3)

# Remote execution on 8x H100 GPUs
compute = quantum.h100(8).distribute("pytorch", workers=4)
remote_train = train_model.to(compute)
model = remote_train(epochs=100)
```

---

## 🎨 Primitives API

### Compute Specification

Define compute resources with composable primitives:

```python
compute = quantum.Compute(
    gpus=8,
    gpu_type="h100",
    cpus=96,
    memory="512Gi",
    cloud="auto"  # Intelligent routing
).image("nvcr.io/nvidia/pytorch:23.10-py3")
 .pip_install(["transformers", "datasets", "accelerate"])
 .set_env_vars({"NCCL_DEBUG": "INFO"})
 .distribute("pytorch", workers=4)
```

### Function Decorators

Make any Python function remotely executable:

```python
@quantum.fn
def preprocess_data(data_path):
    # Your preprocessing code
    return processed_data

@quantum.fn
def train_model(data):
    # Your training code
    return model

# Execute locally
data = preprocess_data("local/path")
model = train_model(data)

# Execute remotely
preprocess_compute = quantum.Compute(cpus=32, memory="128Gi")
train_compute = quantum.h100(8).distribute("pytorch", workers=4)

remote_preprocess = preprocess_data.to(preprocess_compute)
remote_train = train_model.to(train_compute)

data = remote_preprocess("quantum://datasets/raw")
model = remote_train(data)
```

### Class Decorators

Create stateful remote objects:

```python
@quantum.cls
class ModelTrainer:
    def __init__(self, model_name):
        self.model = load_model(model_name)
        self.optimizer = create_optimizer()
        self.epoch = 0

    def train_epoch(self, data):
        self.epoch += 1
        # Training logic
        return loss

    def evaluate(self):
        return accuracy

# Local instantiation
trainer = ModelTrainer("resnet50")
trainer.train_epoch(data)

# Remote instantiation
compute = quantum.a100(8).distribute("pytorch", workers=4)
remote_trainer = ModelTrainer("resnet50").to(compute)

for epoch in range(100):
    loss = remote_trainer.train_epoch(data)
    if epoch % 10 == 0:
        acc = remote_trainer.evaluate()
```

### Convenience Functions

Quick resource configuration:

```python
# NVIDIA GPUs
quantum.h100(count=8)          # H100 80GB
quantum.a100(count=8)          # A100 40GB
quantum.a10g(count=4)          # A10G
quantum.t4(count=1)            # T4

# Google TPUs
quantum.tpu(count=256, version="v5p")

# AWS Custom Silicon
quantum.inferentia(count=12, generation="inf2")
quantum.trainium(count=16)

# All support chaining
compute = quantum.h100(8).distribute("pytorch", workers=4)
```

### Distributed Training

Enable distributed training in one line:

```python
# PyTorch DDP (4 nodes x 8 GPUs = 32 GPUs)
compute = quantum.h100(8).distribute("pytorch", workers=4)

# Ray cluster
compute = quantum.a100(8).distribute("ray", workers=8)

# JAX on TPUs
compute = quantum.tpu(256, "v5p").distribute("jax", workers=32)
```

---

## 📊 Monitoring and Cost Tracking

### Real-time Logs

```python
job = remote_train()

# Stream logs
for line in job.logs(follow=True):
    print(line, end='')

# Get last 100 lines
for line in job.logs(tail=100):
    print(line, end='')
```

### Metrics

```python
# Get current metrics
metrics = job.metrics()

print(f"GPU Utilization: {metrics.gpu_util}%")
print(f"Memory: {metrics.memory_used}/{metrics.memory_total}GB")
print(f"Throughput: {metrics.samples_per_sec} samples/sec")

# Per-GPU metrics
for i, gpu in enumerate(metrics.gpus):
    print(f"GPU {i}: {gpu.utilization}%, {gpu.temperature}°C")
```

### Cost Tracking

```python
# Get current cost
cost = job.cost()

print(f"Actual Cloud Cost: ${cost.actual:.2f}")
print(f"Billed to You: ${cost.billed:.2f}")
print(f"Margin: ${cost.margin:.2f}")

# Cost breakdown
print(f"Compute: ${cost.breakdown_actual.compute:.2f}")
print(f"Storage: ${cost.breakdown_actual.storage:.2f}")
print(f"Network: ${cost.breakdown_actual.network:.2f}")

# Rate information
print(f"Duration: {cost.duration}")
print(f"Rate: ${cost.rate_per_hour:.2f}/hr")
```

### Alerts

```python
# Alert on low GPU utilization
job.alert_on(
    condition="gpu_util < 50%",
    action="notify_slack"
)

# Alert on high cost
job.alert_on(
    condition="cost_billed > 1000",
    action="notify_email"
)
```

---

## 🌍 Multi-Cloud Features

### Intelligent Routing

```python
# Automatic cloud selection
compute = quantum.Compute(
    gpus=8,
    gpu_type="h100",
    cloud="auto"  # Evaluates AWS, GCP, Azure
)

job = train_model.to(compute)()

# Check routing decision
print(f"Routed to: {job.cloud}")  # e.g., "gcp"
print(f"Instance: {job.instance_type}")  # e.g., "a3-highgpu-8g"
print(f"Routing Score: {job.routing_score}")  # e.g., 92.1
print(f"Reason: {job.routing_reason}")
```

### Cloud-Specific Workloads

```python
# AWS Inferentia (70% cheaper than GPU)
compute = quantum.inferentia(12, generation="inf2")
inference_job = serve_model.to(compute)()

# Google TPUs (best for JAX)
compute = quantum.tpu(256, version="v5p").distribute("jax", workers=32)
tpu_job = train_with_jax.to(compute)()

# Azure for specific compliance needs
compute = quantum.Compute(gpus=8, cloud="azure")
azure_job = train_model.to(compute)()
```

### Storage Abstraction

```python
# quantum:// URIs work across all clouds
@quantum.fn
def train(data_path):
    # data_path = "quantum://datasets/imagenet"
    # Automatically resolves to:
    # - s3://quantum-prod-data/imagenet (AWS)
    # - gs://quantum-prod-gcp-data/imagenet (GCP)
    # - azure://quantum-prod-azure-data/imagenet (Azure)
    pass

# Data automatically synced to target cloud
compute = quantum.h100(8, cloud="auto")
job = train.to(compute)("quantum://datasets/imagenet")
```

---

## 🔧 Legacy API (HPC Scripts)

For existing HPC scripts (Slurm, LSF, PBS, Grid Engine):

```python
import quantum

# Submit Slurm script (zero changes required)
job = quantum.submit(
    script="train.sbatch",
    cloud="auto"
)

# Or specify resources directly
job = quantum.submit(
    script="train.sh",
    accelerator="h100",
    count=8,
    dataset="quantum://datasets/imagenet",
    cost_optimization=True
)

# Monitor
job.wait()
print(f"Cost: ${job.cost().billed:.2f}")
```

---

## 📚 Complete Examples

### Example 1: Distributed Training

```python
import quantum

@quantum.fn
def train_distributed():
    import torch
    import torch.distributed as dist

    # Process group initialized automatically!
    rank = dist.get_rank()
    world_size = dist.get_world_size()

    model = MyModel().to(rank)
    model = DDP(model, device_ids=[rank])

    for epoch in range(100):
        train_epoch(model)

    return model

# 4 nodes x 8 GPUs = 32 GPUs total
compute = quantum.h100(8).distribute("pytorch", workers=4)
model = train_distributed.to(compute)()
```

### Example 2: Heterogeneous Pipeline

```python
import quantum

@quantum.fn
def preprocess(raw_data):
    # CPU-intensive
    return clean_data(raw_data)

@quantum.fn
def train(data):
    # GPU training
    return train_model(data)

@quantum.fn
def deploy(model):
    # Inference serving
    return deploy_endpoint(model)

# Different compute for each stage
cpu_compute = quantum.Compute(cpus=32, memory="128Gi")
train_compute = quantum.h100(8).distribute("pytorch", workers=4)
inference_compute = quantum.t4(1)

# Execute pipeline
data = preprocess.to(cpu_compute)("quantum://raw/data")
model = train.to(train_compute)(data)
endpoint = deploy.to(inference_compute)(model)
```

### Example 3: Iterative Training with State

```python
import quantum

@quantum.cls
class Trainer:
    def __init__(self, config):
        self.model = create_model(config)
        self.best_loss = float('inf')

    def train_epoch(self, epoch, data):
        loss = train_step(self.model, data)
        if loss < self.best_loss:
            self.best_loss = loss
            self.save_checkpoint(epoch)
        return loss

    def save_checkpoint(self, epoch):
        save_model(self.model, f"checkpoint_{epoch}.pt")

# Remote training maintains state
compute = quantum.a100(8).distribute("pytorch", workers=4)
trainer = Trainer(config).to(compute)

for epoch in range(100):
    loss = trainer.train_epoch(epoch, data)
    print(f"Epoch {epoch}: loss={loss:.4f}")
```

---

## ⚙️ Configuration

### Environment Variables

```bash
export QUANTUM_API_URL="https://api.quantum.io"
export QUANTUM_API_KEY="your-api-key"
export QUANTUM_NAMESPACE="my-namespace"
```

### Config File

```python
from quantum import Config

# Create config
config = Config(
    api_url="https://api.quantum.io",
    api_key="your-api-key",
    namespace="my-namespace"
)

# Save to file
config.save("quantum.yaml")

# Load from file
config = Config.from_file("quantum.yaml")
```

### Global Configuration

```python
import quantum

# Configure once, use everywhere
quantum.configure(
    api_url="https://api.quantum.io",
    api_key="your-api-key",
    namespace="my-namespace"
)

# All subsequent calls use this config
job = quantum.submit(...)
```

---

## 🎯 Best Practices

### 1. Test Locally First

```python
@quantum.fn
def train():
    # Your code
    pass

# Test locally (fast iteration)
train()

# Deploy to cluster when ready
compute = quantum.h100(8)
train.to(compute)()
```

### 2. Use Appropriate Resources

```python
# CPU-only tasks
preprocess_compute = quantum.Compute(cpus=32, memory="128Gi")

# Single GPU for development
dev_compute = quantum.t4(1)

# Multi-GPU for production training
prod_compute = quantum.h100(8).distribute("pytorch", workers=4)

# TPUs for JAX workloads
tpu_compute = quantum.tpu(256, "v5p").distribute("jax", workers=32)
```

### 3. Enable Cost Optimization

```python
# Prefer spot instances, auto-migrate on preemption
compute = quantum.Compute(
    gpus=8,
    spot=True,
    cost_optimization=True
)
```

### 4. Use quantum:// URIs

```python
# Cloud-agnostic storage
@quantum.fn
def train(data_path):
    # Works on any cloud
    load_data(data_path)

job = train.to(compute)("quantum://datasets/imagenet")
```

---

## 📖 API Reference

### quantum.Compute

```python
Compute(
    gpus: Optional[int] = None,
    gpu_type: str = "a100",
    tpus: Optional[int] = None,
    tpu_version: str = "v4",
    cpus: Optional[int] = None,
    memory: Optional[str] = None,
    cloud: str = "auto",
    spot: bool = True
)

# Chainable methods
.image(image_id: str)
.pip_install(packages: List[str])
.set_env_vars(env_vars: Dict[str, str])
.run_bash(command: str)
.distribute(framework: str, workers: int)
```

### quantum.fn

```python
@quantum.fn
def my_function(*args, **kwargs):
    pass

# Returns RemoteFunction with:
my_function(*args, **kwargs)  # Local execution
my_function.to(compute)       # Bind to compute
```

### quantum.cls

```python
@quantum.cls
class MyClass:
    pass

# Returns RemoteClass with:
MyClass(*args, **kwargs)      # Local instantiation
MyClass.to(compute)           # Bind to compute
```

### Job Object

```python
job.id                  # Job ID
job.status              # JobStatus enum
job.cloud               # Cloud provider
job.instance_type       # Instance type
job.wait()              # Wait for completion
job.cancel()            # Cancel job
job.logs(follow=True)   # Stream logs
job.cost()              # Get cost
job.metrics()           # Get metrics
job.dashboard_url()     # OpenObserve URL
```

---

## 🚀 Next Steps

1. **Install**: `pip install quantum-hpc`
2. **Configure**: Set `QUANTUM_API_URL` and `QUANTUM_API_KEY`
3. **Try Examples**: See `examples/` directory
4. **Read Docs**: Full documentation at https://docs.quantum.io
5. **Join Community**: https://github.com/quantumhpc/quantum

---

## 📄 License

Apache 2.0
