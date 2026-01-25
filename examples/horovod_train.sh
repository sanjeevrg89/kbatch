#!/bin/bash
#SBATCH --job-name=horovod-bert
#SBATCH --nodes=8
#SBATCH --gres=gpu:8
#SBATCH --cpus-per-task=32
#SBATCH --mem=512G
#SBATCH --time=24:00:00
#SBATCH --partition=gpu-queue
#SBATCH --account=NLP_TEAM
#SBATCH --output=logs/horovod-bert-%j.out
#SBATCH --error=logs/horovod-bert-%j.err

# Horovod Distributed Training Example
# This example demonstrates multi-node Horovod training with TensorFlow
# Horovod provides efficient ring-allreduce for gradient synchronization

set -e

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "⚛️  Horovod Distributed Training - BERT Fine-tuning"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Job Configuration:"
echo "  Nodes:        ${SLURM_NNODES}"
echo "  GPUs/Node:    8"
echo "  Total GPUs:   $((SLURM_NNODES * 8))"
echo "  CPUs/Task:    ${SLURM_CPUS_PER_TASK}"
echo "  Memory:       512G"
echo ""

# Environment setup for Horovod + NCCL
export HOROVOD_WITH_TENSORFLOW=1
export HOROVOD_GPU_OPERATIONS=NCCL
export NCCL_DEBUG=INFO
export NCCL_IB_HCA=efa0,efa1,efa2,efa3
export NCCL_SOCKET_IFNAME=eth0

# OpenMPI configuration
export OMPI_MCA_pml=ob1
export OMPI_MCA_btl=^openib
export OMPI_MCA_btl_tcp_if_include=eth0

# TensorFlow configuration
export TF_GPU_THREAD_MODE=gpu_private
export TF_GPU_THREAD_COUNT=2
export TF_USE_CUDNN_BATCHNORM_SPATIAL_PERSISTENT=1

echo "Horovod Environment:"
echo "  Backend:      NCCL"
echo "  Operations:   GPU"
echo "  MPI:          OpenMPI"
echo ""

# Dataset preparation
echo "📦 Preparing dataset..."
DATA_DIR="/scratch/datasets/squad"
if [ ! -d "$DATA_DIR" ]; then
    echo "Downloading SQuAD dataset..."
    mkdir -p "$DATA_DIR"
    wget -P "$DATA_DIR" https://rajpurkar.github.io/SQuAD-explorer/dataset/train-v2.0.json
    wget -P "$DATA_DIR" https://rajpurkar.github.io/SQuAD-explorer/dataset/dev-v2.0.json
fi

# Model checkpoint directory
CHECKPOINT_DIR="/scratch/checkpoints/horovod-bert-${SLURM_JOB_ID}"
mkdir -p "$CHECKPOINT_DIR"

echo "📁 Directories:"
echo "  Data:        $DATA_DIR"
echo "  Checkpoints: $CHECKPOINT_DIR"
echo ""

# Training script
echo "🚀 Starting Horovod training..."
echo ""

cat > train_horovod.py << 'PYTHON_EOF'
#!/usr/bin/env python3
"""
Horovod BERT Fine-tuning Example
Demonstrates distributed training with Horovod on multiple nodes/GPUs
"""

import tensorflow as tf
import horovod.tensorflow as hvd
import numpy as np
import os
import time
from transformers import BertTokenizer, TFBertForQuestionAnswering
from transformers import DefaultDataCollator
from datasets import load_dataset

# Initialize Horovod
hvd.init()

print("=" * 70)
print("Horovod Distributed Training")
print("=" * 70)
print(f"\nRank:           {hvd.rank()}/{hvd.size()}")
print(f"Local rank:     {hvd.local_rank()}/{hvd.local_size()}")
print(f"Cross rank:     {hvd.cross_rank()}/{hvd.cross_size()}")

# Pin GPU to be used to process local rank
gpus = tf.config.experimental.list_physical_devices('GPU')
if gpus:
    for gpu in gpus:
        tf.config.experimental.set_memory_growth(gpu, True)
    if gpus:
        tf.config.experimental.set_visible_devices(
            gpus[hvd.local_rank()], 'GPU'
        )

print(f"Using GPU:      {gpus[hvd.local_rank()] if gpus else 'None'}")

# Hyperparameters
BATCH_SIZE = 8
GLOBAL_BATCH_SIZE = BATCH_SIZE * hvd.size()
EPOCHS = 3
LEARNING_RATE = 3e-5 * hvd.size()  # Scale LR with number of workers
MAX_SEQ_LENGTH = 384

if hvd.rank() == 0:
    print(f"\nHyperparameters:")
    print(f"  Batch size/GPU:    {BATCH_SIZE}")
    print(f"  Global batch size: {GLOBAL_BATCH_SIZE}")
    print(f"  Epochs:            {EPOCHS}")
    print(f"  Learning rate:     {LEARNING_RATE}")
    print(f"  Max seq length:    {MAX_SEQ_LENGTH}")

# Load dataset
if hvd.rank() == 0:
    print("\nLoading SQuAD dataset...")

dataset = load_dataset('squad_v2')
tokenizer = BertTokenizer.from_pretrained('bert-base-uncased')

def prepare_train_features(examples):
    """Tokenize and prepare training features"""
    tokenized_examples = tokenizer(
        examples['question'],
        examples['context'],
        truncation=True,
        max_length=MAX_SEQ_LENGTH,
        stride=128,
        padding='max_length',
        return_overflowing_tokens=True,
    )
    return tokenized_examples

# Tokenize dataset
tokenized_datasets = dataset.map(
    prepare_train_features,
    batched=True,
    remove_columns=dataset['train'].column_names,
)

train_dataset = tokenized_datasets['train'].shuffle(seed=42)
eval_dataset = tokenized_datasets['validation']

# Shard dataset across workers
train_dataset = train_dataset.shard(
    num_shards=hvd.size(),
    index=hvd.rank()
)

# Convert to TF dataset
data_collator = DefaultDataCollator(return_tensors='tf')

def create_tf_dataset(dataset, batch_size):
    """Create TensorFlow dataset"""
    return dataset.to_tf_dataset(
        collate_fn=data_collator,
        batch_size=batch_size,
        shuffle=True,
    )

train_tf_dataset = create_tf_dataset(train_dataset, BATCH_SIZE)
eval_tf_dataset = create_tf_dataset(eval_dataset, BATCH_SIZE)

# Load model
if hvd.rank() == 0:
    print("\nLoading BERT model...")

model = TFBertForQuestionAnswering.from_pretrained('bert-base-uncased')

# Optimizer with Horovod distributed optimizer
optimizer = tf.keras.optimizers.Adam(learning_rate=LEARNING_RATE)
optimizer = hvd.DistributedOptimizer(
    optimizer,
    compression=hvd.Compression.fp16  # Use FP16 compression
)

# Loss and metrics
loss_fn = tf.keras.losses.SparseCategoricalCrossentropy(from_logits=True)
train_loss = tf.keras.metrics.Mean(name='train_loss')
train_accuracy = tf.keras.metrics.SparseCategoricalAccuracy(name='train_accuracy')

# Checkpoint (only on rank 0)
checkpoint_dir = os.environ.get('CHECKPOINT_DIR', '/tmp/checkpoints')
checkpoint = tf.train.Checkpoint(model=model, optimizer=optimizer)

@tf.function
def train_step(inputs, labels):
    """Single training step"""
    with tf.GradientTape() as tape:
        predictions = model(inputs, training=True)
        loss = loss_fn(labels, predictions.start_logits)
        loss += loss_fn(labels, predictions.end_logits)

    # Horovod: broadcast initial variable states
    tape = hvd.DistributedGradientTape(tape)

    gradients = tape.gradient(loss, model.trainable_variables)
    optimizer.apply_gradients(zip(gradients, model.trainable_variables))

    train_loss(loss)
    train_accuracy(labels, predictions.start_logits)

    return loss

# Training loop
if hvd.rank() == 0:
    print("\n" + "=" * 70)
    print("Starting Training")
    print("=" * 70)

# Broadcast initial variables from rank 0 to all other processes
hvd.broadcast_variables(model.variables, root_rank=0)
hvd.broadcast_variables(optimizer.variables(), root_rank=0)

total_steps = 0
for epoch in range(EPOCHS):
    epoch_start = time.time()

    if hvd.rank() == 0:
        print(f"\nEpoch {epoch + 1}/{EPOCHS}")
        print("-" * 70)

    train_loss.reset_states()
    train_accuracy.reset_states()

    for step, batch in enumerate(train_tf_dataset):
        inputs = {
            'input_ids': batch['input_ids'],
            'attention_mask': batch['attention_mask'],
            'token_type_ids': batch['token_type_ids'],
        }
        labels = batch['start_positions']  # Simplified

        loss = train_step(inputs, labels)
        total_steps += 1

        # Log progress (rank 0 only)
        if step % 100 == 0 and hvd.rank() == 0:
            elapsed = time.time() - epoch_start
            steps_per_sec = (step + 1) / elapsed
            examples_per_sec = steps_per_sec * GLOBAL_BATCH_SIZE

            print(f"  Step {step:5d} | "
                  f"Loss: {train_loss.result():.4f} | "
                  f"Acc: {train_accuracy.result():.4f} | "
                  f"Examples/sec: {examples_per_sec:.1f}")

        # Save checkpoint (rank 0 only)
        if total_steps % 1000 == 0 and hvd.rank() == 0:
            checkpoint_path = os.path.join(
                checkpoint_dir,
                f'checkpoint_step_{total_steps}'
            )
            checkpoint.save(checkpoint_path)
            print(f"\n💾 Checkpoint saved: {checkpoint_path}")

    epoch_time = time.time() - epoch_start

    if hvd.rank() == 0:
        print(f"\nEpoch {epoch + 1} complete in {epoch_time:.1f}s")
        print(f"  Train Loss:     {train_loss.result():.4f}")
        print(f"  Train Accuracy: {train_accuracy.result():.4f}")

# Final checkpoint
if hvd.rank() == 0:
    final_path = os.path.join(checkpoint_dir, 'final_model')
    model.save_pretrained(final_path)
    print(f"\n💾 Final model saved: {final_path}")

if hvd.rank() == 0:
    print("\n" + "=" * 70)
    print("✅ Training Complete!")
    print("=" * 70)
PYTHON_EOF

chmod +x train_horovod.py

# Run with horovodrun (handles MPI setup)
horovodrun \
    -np $((SLURM_NNODES * 8)) \
    -H localhost:8 \
    --start-timeout 300 \
    --network-interface eth0 \
    python3 train_horovod.py

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "✅ Horovod training completed successfully!"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Checkpoints saved to: $CHECKPOINT_DIR"
echo ""
