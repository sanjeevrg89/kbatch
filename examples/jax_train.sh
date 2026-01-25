#!/bin/bash
#SBATCH --job-name=jax-imagenet
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
#SBATCH --cpus-per-task=32
#SBATCH --mem=512G
#SBATCH --time=12:00:00
#SBATCH --partition=gpu-queue
#SBATCH --account=ML_TEAM
#SBATCH --output=logs/jax-imagenet-%j.out
#SBATCH --error=logs/jax-imagenet-%j.err

# JAX Distributed Training Example
# This example demonstrates multi-node JAX training using data parallelism
# JAX uses TPU/GPU clusters efficiently with jax.pmap for parallelization

set -e

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "⚛️  JAX Distributed Training - ImageNet ResNet50"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Job Configuration:"
echo "  Nodes:        ${SLURM_NNODES}"
echo "  GPUs/Node:    8"
echo "  Total GPUs:   $((SLURM_NNODES * 8))"
echo "  CPUs/Task:    ${SLURM_CPUS_PER_TASK}"
echo "  Memory:       512G"
echo ""

# Environment setup
export JAX_PLATFORMS=cuda
export XLA_PYTHON_CLIENT_PREALLOCATE=false
export XLA_PYTHON_CLIENT_ALLOCATOR=platform
export NCCL_DEBUG=INFO

# JAX distributed configuration
export JAX_COORDINATOR_ADDRESS="${MASTER_ADDR}:${MASTER_PORT}"
export JAX_PROCESS_COUNT="${SLURM_NNODES}"
export JAX_LOCAL_PROCESS_COUNT=8  # GPUs per node

echo "JAX Environment:"
echo "  Coordinator:  ${JAX_COORDINATOR_ADDRESS}"
echo "  Process Count: ${JAX_PROCESS_COUNT}"
echo "  GPUs/Process: ${JAX_LOCAL_PROCESS_COUNT}"
echo ""

# Dataset preparation
echo "📦 Preparing ImageNet dataset..."
DATA_DIR="/scratch/datasets/imagenet"
if [ ! -d "$DATA_DIR" ]; then
    echo "Downloading ImageNet (this may take a while)..."
    mkdir -p "$DATA_DIR"
    # In production, use S3/FSx
    # aws s3 sync s3://my-bucket/imagenet "$DATA_DIR"
fi

# Model checkpoint directory
CHECKPOINT_DIR="/scratch/checkpoints/jax-resnet50-${SLURM_JOB_ID}"
mkdir -p "$CHECKPOINT_DIR"

echo "📁 Directories:"
echo "  Data:        $DATA_DIR"
echo "  Checkpoints: $CHECKPOINT_DIR"
echo ""

# Training script
echo "🚀 Starting JAX training..."
echo ""

python3 << 'EOF'
import jax
import jax.numpy as jnp
from jax import random, grad, jit, vmap, pmap
import optax
from flax import linen as nn
from flax.training import train_state
import tensorflow_datasets as tfds
import os
import time
from typing import Any

# ResNet50 Model (simplified)
class ResNetBlock(nn.Module):
    filters: int
    strides: tuple = (1, 1)

    @nn.compact
    def __call__(self, x):
        residual = x

        y = nn.Conv(self.filters, (3, 3), self.strides)(x)
        y = nn.BatchNorm(use_running_average=False)(y)
        y = nn.relu(y)

        y = nn.Conv(self.filters, (3, 3))(y)
        y = nn.BatchNorm(use_running_average=False)(y)

        if residual.shape != y.shape:
            residual = nn.Conv(self.filters, (1, 1), self.strides)(residual)
            residual = nn.BatchNorm(use_running_average=False)(residual)

        return nn.relu(residual + y)

class ResNet50(nn.Module):
    num_classes: int = 1000

    @nn.compact
    def __call__(self, x):
        x = nn.Conv(64, (7, 7), (2, 2))(x)
        x = nn.BatchNorm(use_running_average=False)(x)
        x = nn.relu(x)
        x = nn.max_pool(x, (3, 3), strides=(2, 2))

        # Simplified ResNet blocks
        for filters in [64, 128, 256, 512]:
            for _ in range(3):
                x = ResNetBlock(filters)(x)

        x = jnp.mean(x, axis=(1, 2))
        x = nn.Dense(self.num_classes)(x)
        return x

# Training state
class TrainState(train_state.TrainState):
    batch_stats: Any = None

def create_train_state(rng, learning_rate):
    """Create initial training state"""
    model = ResNet50()
    params = model.init(rng, jnp.ones([1, 224, 224, 3]))
    tx = optax.sgd(learning_rate, momentum=0.9)
    return TrainState.create(
        apply_fn=model.apply,
        params=params,
        tx=tx
    )

@pmap
def train_step(state, batch):
    """Training step (pmapped across devices)"""
    def loss_fn(params):
        logits = state.apply_fn(params, batch['image'])
        loss = optax.softmax_cross_entropy_with_integer_labels(
            logits, batch['label']
        ).mean()
        return loss, logits

    grad_fn = jax.value_and_grad(loss_fn, has_aux=True)
    (loss, logits), grads = grad_fn(state.params)

    # Average gradients across devices
    grads = jax.lax.pmean(grads, axis_name='batch')

    state = state.apply_gradients(grads=grads)

    accuracy = jnp.mean(jnp.argmax(logits, -1) == batch['label'])

    return state, loss, accuracy

def main():
    print("=" * 60)
    print("JAX Distributed Training")
    print("=" * 60)

    # JAX distributed setup
    jax.distributed.initialize()

    process_id = jax.process_index()
    process_count = jax.process_count()
    local_device_count = jax.local_device_count()

    print(f"\nProcess {process_id}/{process_count}")
    print(f"Local devices: {local_device_count}")
    print(f"Global devices: {jax.device_count()}")

    if process_id == 0:
        print(f"\nDevices: {jax.devices()}")

    # Hyperparameters
    batch_size_per_device = 32
    global_batch_size = batch_size_per_device * jax.device_count()
    num_epochs = 90
    learning_rate = 0.1

    print(f"\nHyperparameters:")
    print(f"  Batch size/device: {batch_size_per_device}")
    print(f"  Global batch size: {global_batch_size}")
    print(f"  Epochs:           {num_epochs}")
    print(f"  Learning rate:    {learning_rate}")

    # Load dataset
    print("\nLoading ImageNet dataset...")
    ds = tfds.load('imagenet2012', split='train', shuffle_files=True)
    ds = ds.repeat(num_epochs)
    ds = ds.batch(global_batch_size)
    ds = ds.prefetch(10)

    # Initialize model
    print("Initializing model...")
    rng = random.PRNGKey(42 + process_id)
    state = create_train_state(rng, learning_rate)

    # Replicate state across devices
    state = jax.device_put_replicated(state, jax.local_devices())

    print("\n" + "=" * 60)
    print("Starting Training")
    print("=" * 60)

    step = 0
    epoch_start_time = time.time()

    for batch in tfds.as_numpy(ds):
        # Reshape batch for pmap (add device dimension)
        batch = {
            'image': batch['image'].reshape(
                local_device_count, -1, 224, 224, 3
            ),
            'label': batch['label'].reshape(
                local_device_count, -1
            )
        }

        # Training step
        state, loss, accuracy = train_step(state, batch)

        step += 1

        # Log progress (process 0 only)
        if step % 100 == 0 and process_id == 0:
            elapsed = time.time() - epoch_start_time
            images_per_sec = (step * global_batch_size) / elapsed

            # Get first device values
            loss_val = float(loss[0])
            acc_val = float(accuracy[0])

            print(f"Step {step:6d} | "
                  f"Loss: {loss_val:.4f} | "
                  f"Acc: {acc_val:.4f} | "
                  f"Images/sec: {images_per_sec:.1f}")

        # Save checkpoint
        if step % 5000 == 0 and process_id == 0:
            checkpoint_path = os.path.join(
                os.environ.get('CHECKPOINT_DIR', '/tmp'),
                f'checkpoint_{step}'
            )
            print(f"\n💾 Saving checkpoint: {checkpoint_path}")
            # In production, use orbax for checkpointing
            # checkpointer.save(checkpoint_path, state)

    print("\n" + "=" * 60)
    print("✅ Training Complete!")
    print("=" * 60)

if __name__ == '__main__':
    main()
EOF

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "✅ JAX training completed successfully!"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Checkpoints saved to: $CHECKPOINT_DIR"
echo ""
