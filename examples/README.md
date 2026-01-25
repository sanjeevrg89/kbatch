# QuantumHPC Examples

Real-world examples for common HPC workloads.

---

## Basic Examples

### Hello World
**File:** `hello-world.sh`

Simple job that prints system information.

```bash
sbatch examples/hello-world.sh
```

---

## Machine Learning Examples

### PyTorch Distributed Training
**File:** `test/fixtures/pytorch_train.sh`

Multi-node PyTorch training with NCCL.

```bash
sbatch test/fixtures/pytorch_train.sh
```

**Features:**
- 4 nodes × 8 GPUs = 32 GPUs
- Automatic distributed setup
- NCCL optimized for EFA/InfiniBand

### TensorFlow Training
**File:** `test/fixtures/tensorflow_train.sh`

TensorFlow with MultiWorkerMirroredStrategy.

```bash
sbatch test/fixtures/tensorflow_train.sh
```

### JAX Distributed Training
**File:** `examples/jax_train.sh`

JAX training with pmap for data parallelism on ImageNet.

```bash
sbatch examples/jax_train.sh
```

**Features:**
- 4 nodes × 8 GPUs = 32 GPUs
- jax.pmap for efficient parallelization
- XLA compilation for performance
- TPU/GPU flexible deployment

### Horovod Training
**File:** `examples/horovod_train.sh`

Horovod BERT fine-tuning with ring-allreduce.

```bash
sbatch examples/horovod_train.sh
```

**Features:**
- 8 nodes × 8 GPUs = 64 GPUs
- Ring-allreduce for gradient sync
- FP16 compression
- Efficient multi-node communication
- Works with TensorFlow/PyTorch/MXNet

### DeepSpeed Training
**File:** `examples/deepspeed_train.sh`

DeepSpeed GPT-3 13B training with ZeRO-3 optimization.

```bash
sbatch examples/deepspeed_train.sh
```

**Features:**
- 16 nodes × 8 GPUs = 128 GPUs
- ZeRO Stage 3 (optimizer + param partitioning)
- CPU offloading for large models
- FP16 mixed precision training
- Activation checkpointing
- Pipeline parallelism
- Train models up to 1 trillion parameters

### Ray Cluster
**File:** `test/fixtures/ray_cluster.sh`

Ray for distributed RL training.

```bash
sbatch test/fixtures/ray_cluster.sh
```

---

## HPC Simulations

### MPI Application
**File:** `test/fixtures/mpi_simulation.sh`

MPI-based CFD simulation.

```bash
sbatch test/fixtures/mpi_simulation.sh
```

**Features:**
- 16 nodes × 48 cores = 768 MPI ranks
- OpenMPI optimized
- Automatic hostfile generation

---

## Data Processing

### Spark ETL
**File:** `test/fixtures/spark_job.sh`

Apache Spark data processing.

```bash
sbatch test/fixtures/spark_job.sh
```

### Dask Analytics
**File:** `test/fixtures/dask_analytics.sh`

Dask distributed analytics.

```bash
sbatch test/fixtures/dask_analytics.sh
```

---

## Inference / Serving

### vLLM LLM Serving
**File:** `test/fixtures/vllm_inference.sh`

High-performance LLM inference with vLLM.

```bash
sbatch test/fixtures/vllm_inference.sh
```

**Features:**
- Llama-70B on 8× A100
- Tensor parallelism
- Continuous batching

---

## Multi-Scheduler Examples

### LSF Example
**File:** `test/fixtures/lsf_pytorch.sh`

PyTorch job using LSF directives.

```bash
quantum submit test/fixtures/lsf_pytorch.sh
```

### PBS Example
**File:** `test/fixtures/pbs_tensorflow.sh`

TensorFlow job using PBS directives.

```bash
quantum submit test/fixtures/pbs_tensorflow.sh
```

### Grid Engine Example
**File:** `test/fixtures/gridengine_mpi.sh`

MPI job using SGE directives.

```bash
quantum submit test/fixtures/gridengine_mpi.sh
```

---

## Tips

### Monitor Jobs

```bash
# List all jobs
quantum queue

# Watch in real-time
watch -n 1 quantum queue

# Stream logs
quantum logs <job-id> --follow
```

### Debug Jobs

```bash
# Check pod status
kubectl get pods -A

# Describe workload
kubectl describe workload <job-name>

# View events
kubectl get events --sort-by='.lastTimestamp' -A
```

### Optimize Resources

```bash
# Start small
#SBATCH --nodes=1
#SBATCH --gres=gpu:1

# Scale up
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
```

---

## Create Your Own

### Template

```bash
#!/bin/bash
#SBATCH --job-name=my-job
#SBATCH --nodes=1
#SBATCH --gres=gpu:1
#SBATCH --cpus-per-task=8
#SBATCH --mem=64G
#SBATCH --time=01:00:00
#SBATCH --partition=default-queue
#SBATCH --account=MY_TEAM
#SBATCH --output=logs/my-job-%j.out

# Your workload here
echo "Starting job..."
python my_script.py
echo "Job complete!"
```

### Best Practices

1. **Always specify time limit** - Prevents runaway jobs
2. **Use descriptive job names** - Easier to track
3. **Request appropriate resources** - Don't over-allocate
4. **Save outputs** - Use --output and --error
5. **Test first** - Start with small jobs

---

## Need Help?

- **Documentation:** https://github.com/quantumhpc/quantum
- **Issues:** https://github.com/quantumhpc/quantum/issues
- **Discussions:** https://github.com/quantumhpc/quantum/discussions
