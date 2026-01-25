#!/bin/bash
#SBATCH --job-name=deepspeed-gpt
#SBATCH --nodes=16
#SBATCH --gres=gpu:8
#SBATCH --cpus-per-task=32
#SBATCH --mem=1024G
#SBATCH --time=48:00:00
#SBATCH --partition=gpu-queue
#SBATCH --account=LLM_TEAM
#SBATCH --output=logs/deepspeed-gpt-%j.out
#SBATCH --error=logs/deepspeed-gpt-%j.err

# DeepSpeed Distributed Training Example
# This example demonstrates training large language models with DeepSpeed
# Features: ZeRO optimization, pipeline parallelism, mixed precision training

set -e

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "⚛️  DeepSpeed Training - GPT-3 13B Model"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Job Configuration:"
echo "  Nodes:        ${SLURM_NNODES}"
echo "  GPUs/Node:    8"
echo "  Total GPUs:   $((SLURM_NNODES * 8))"
echo "  CPUs/Task:    ${SLURM_CPUS_PER_TASK}"
echo "  Memory:       1024G"
echo ""

# Environment setup
export NCCL_DEBUG=INFO
export NCCL_IB_HCA=efa0,efa1,efa2,efa3
export NCCL_SOCKET_IFNAME=eth0
export NCCL_ALGO=Ring

# DeepSpeed configuration
export MASTER_ADDR="${MASTER_ADDR:-localhost}"
export MASTER_PORT="${MASTER_PORT:-29500}"

echo "DeepSpeed Environment:"
echo "  Master:       ${MASTER_ADDR}:${MASTER_PORT}"
echo "  World Size:   $((SLURM_NNODES * 8))"
echo "  Rank:         ${SLURM_PROCID:-0}"
echo ""

# Dataset preparation
echo "📦 Preparing training data..."
DATA_DIR="/scratch/datasets/pile"
if [ ! -d "$DATA_DIR" ]; then
    echo "Downloading The Pile dataset..."
    mkdir -p "$DATA_DIR"
    # In production, use S3/FSx
    # aws s3 sync s3://my-bucket/pile "$DATA_DIR"
fi

# Model checkpoint directory
CHECKPOINT_DIR="/scratch/checkpoints/deepspeed-gpt-${SLURM_JOB_ID}"
mkdir -p "$CHECKPOINT_DIR"

echo "📁 Directories:"
echo "  Data:        $DATA_DIR"
echo "  Checkpoints: $CHECKPOINT_DIR"
echo ""

# Create DeepSpeed configuration
echo "📝 Creating DeepSpeed configuration..."
cat > ds_config.json << 'DS_CONFIG'
{
  "train_batch_size": 512,
  "train_micro_batch_size_per_gpu": 4,
  "gradient_accumulation_steps": 1,
  "steps_per_print": 100,

  "optimizer": {
    "type": "AdamW",
    "params": {
      "lr": 1e-4,
      "betas": [0.9, 0.95],
      "eps": 1e-8,
      "weight_decay": 0.1
    }
  },

  "scheduler": {
    "type": "WarmupDecayLR",
    "params": {
      "warmup_min_lr": 0,
      "warmup_max_lr": 1e-4,
      "warmup_num_steps": 2000,
      "total_num_steps": 100000
    }
  },

  "fp16": {
    "enabled": true,
    "loss_scale": 0,
    "loss_scale_window": 1000,
    "initial_scale_power": 16,
    "hysteresis": 2,
    "min_loss_scale": 1
  },

  "zero_optimization": {
    "stage": 3,
    "offload_optimizer": {
      "device": "cpu",
      "pin_memory": true
    },
    "offload_param": {
      "device": "cpu",
      "pin_memory": true
    },
    "overlap_comm": true,
    "contiguous_gradients": true,
    "sub_group_size": 1e9,
    "reduce_bucket_size": 5e8,
    "stage3_prefetch_bucket_size": 5e7,
    "stage3_param_persistence_threshold": 1e6,
    "stage3_max_live_parameters": 1e9,
    "stage3_max_reuse_distance": 1e9,
    "stage3_gather_16bit_weights_on_model_save": true
  },

  "gradient_clipping": 1.0,
  "prescale_gradients": false,
  "wall_clock_breakdown": false,

  "activation_checkpointing": {
    "partition_activations": true,
    "cpu_checkpointing": true,
    "contiguous_memory_optimization": true,
    "number_checkpoints": null,
    "synchronize_checkpoint_boundary": false,
    "profile": false
  },

  "tensorboard": {
    "enabled": true,
    "output_path": "./tensorboard/",
    "job_name": "deepspeed_gpt"
  }
}
DS_CONFIG

echo "✓ DeepSpeed config created"
echo ""

# Training script
echo "🚀 Starting DeepSpeed training..."
echo ""

cat > train_deepspeed.py << 'PYTHON_EOF'
#!/usr/bin/env python3
"""
DeepSpeed GPT-3 Training Example
Demonstrates training large language models with ZeRO-3 optimization
"""

import torch
import deepspeed
import transformers
from transformers import (
    GPT2Config,
    GPT2LMHeadModel,
    GPT2Tokenizer,
    get_linear_schedule_with_warmup
)
from datasets import load_dataset
from torch.utils.data import DataLoader, Dataset
import os
import time
import argparse

class TextDataset(Dataset):
    """Simple text dataset for language modeling"""

    def __init__(self, texts, tokenizer, max_length=1024):
        self.tokenizer = tokenizer
        self.max_length = max_length
        self.texts = texts

    def __len__(self):
        return len(self.texts)

    def __getitem__(self, idx):
        text = self.texts[idx]
        encodings = self.tokenizer(
            text,
            truncation=True,
            max_length=self.max_length,
            padding='max_length',
            return_tensors='pt'
        )

        input_ids = encodings['input_ids'].squeeze()
        attention_mask = encodings['attention_mask'].squeeze()

        return {
            'input_ids': input_ids,
            'attention_mask': attention_mask,
            'labels': input_ids.clone()
        }

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--local_rank', type=int, default=-1)
    parser = deepspeed.add_config_arguments(parser)
    args = parser.parse_args()

    # Initialize DeepSpeed
    deepspeed.init_distributed()

    local_rank = args.local_rank
    world_size = torch.distributed.get_world_size()
    rank = torch.distributed.get_rank()

    if rank == 0:
        print("=" * 70)
        print("DeepSpeed GPT-3 Training")
        print("=" * 70)
        print(f"\nWorld size:    {world_size}")
        print(f"Local rank:    {local_rank}")
        print(f"Global rank:   {rank}")

    # Model configuration (GPT-3 13B)
    config = GPT2Config(
        vocab_size=50257,
        n_positions=2048,
        n_embd=5120,
        n_layer=40,
        n_head=40,
        n_inner=20480,
        activation_function='gelu_new',
        resid_pdrop=0.1,
        embd_pdrop=0.1,
        attn_pdrop=0.1,
        layer_norm_epsilon=1e-5,
        initializer_range=0.02,
    )

    if rank == 0:
        print("\nModel Configuration:")
        print(f"  Parameters:   ~13B")
        print(f"  Layers:       {config.n_layer}")
        print(f"  Hidden size:  {config.n_embd}")
        print(f"  Attention heads: {config.n_head}")
        print(f"  Context length:  {config.n_positions}")

    # Create model
    if rank == 0:
        print("\nInitializing model...")

    model = GPT2LMHeadModel(config)

    # Count parameters
    param_count = sum(p.numel() for p in model.parameters())
    if rank == 0:
        print(f"  Total parameters: {param_count / 1e9:.2f}B")

    # Load tokenizer
    tokenizer = GPT2Tokenizer.from_pretrained('gpt2')
    tokenizer.pad_token = tokenizer.eos_token

    # Load dataset
    if rank == 0:
        print("\nLoading dataset...")

    dataset = load_dataset('openwebtext', split='train', streaming=True)
    dataset = dataset.take(100000)  # For demonstration

    texts = [item['text'] for item in dataset]
    train_dataset = TextDataset(texts, tokenizer)

    # Initialize DeepSpeed engine
    if rank == 0:
        print("\nInitializing DeepSpeed engine...")

    model_engine, optimizer, train_dataloader, _ = deepspeed.initialize(
        model=model,
        model_parameters=model.parameters(),
        training_data=train_dataset,
        config='ds_config.json'
    )

    # Get actual batch size from config
    train_batch_size = model_engine.train_batch_size()

    if rank == 0:
        print(f"\nTraining Configuration:")
        print(f"  Train batch size:  {train_batch_size}")
        print(f"  Micro batch size:  {model_engine.train_micro_batch_size_per_gpu()}")
        print(f"  Gradient accum:    {model_engine.gradient_accumulation_steps()}")
        print(f"  ZeRO stage:        3")
        print(f"  FP16:              Enabled")

    # Training loop
    if rank == 0:
        print("\n" + "=" * 70)
        print("Starting Training")
        print("=" * 70)

    global_step = 0
    training_start = time.time()

    checkpoint_dir = os.environ.get('CHECKPOINT_DIR', '/tmp/checkpoints')

    for epoch in range(3):  # 3 epochs for demonstration
        epoch_start = time.time()

        if rank == 0:
            print(f"\nEpoch {epoch + 1}/3")
            print("-" * 70)

        model_engine.train()
        total_loss = 0

        for step, batch in enumerate(train_dataloader):
            # Move batch to device
            batch = {k: v.to(model_engine.local_rank) for k, v in batch.items()}

            # Forward pass
            outputs = model_engine(
                input_ids=batch['input_ids'],
                attention_mask=batch['attention_mask'],
                labels=batch['labels']
            )

            loss = outputs.loss

            # Backward pass
            model_engine.backward(loss)
            model_engine.step()

            total_loss += loss.item()
            global_step += 1

            # Log progress
            if step % 100 == 0 and rank == 0:
                elapsed = time.time() - epoch_start
                samples_per_sec = (step + 1) * train_batch_size / elapsed

                avg_loss = total_loss / (step + 1)

                print(f"  Step {step:6d} | "
                      f"Loss: {avg_loss:.4f} | "
                      f"Samples/sec: {samples_per_sec:.1f} | "
                      f"LR: {optimizer.param_groups[0]['lr']:.2e}")

            # Save checkpoint
            if global_step % 1000 == 0:
                checkpoint_path = os.path.join(
                    checkpoint_dir,
                    f'checkpoint_{global_step}'
                )
                model_engine.save_checkpoint(checkpoint_path)

                if rank == 0:
                    print(f"\n💾 Checkpoint saved: {checkpoint_path}")

        epoch_time = time.time() - epoch_start

        if rank == 0:
            avg_epoch_loss = total_loss / len(train_dataloader)
            print(f"\nEpoch {epoch + 1} complete in {epoch_time:.1f}s")
            print(f"  Average Loss: {avg_epoch_loss:.4f}")

    # Save final checkpoint
    final_path = os.path.join(checkpoint_dir, 'final_model')
    model_engine.save_checkpoint(final_path)

    if rank == 0:
        total_time = time.time() - training_start
        print("\n" + "=" * 70)
        print("✅ Training Complete!")
        print("=" * 70)
        print(f"\nTotal training time: {total_time / 3600:.2f} hours")
        print(f"Final checkpoint: {final_path}")

if __name__ == '__main__':
    main()
PYTHON_EOF

chmod +x train_deepspeed.py

# Run with deepspeed launcher
deepspeed \
    --num_nodes=${SLURM_NNODES} \
    --num_gpus=8 \
    --master_addr=${MASTER_ADDR} \
    --master_port=${MASTER_PORT} \
    --hostfile=/tmp/hostfile \
    train_deepspeed.py \
    --deepspeed_config=ds_config.json

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "✅ DeepSpeed training completed successfully!"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Key Features Used:"
echo "  • ZeRO Stage 3:        Partitioned optimizer + parameters"
echo "  • CPU Offloading:      Reduced GPU memory usage"
echo "  • FP16 Training:       2x training speed"
echo "  • Activation Ckpt:     Further memory savings"
echo "  • Gradient Clipping:   Training stability"
echo ""
echo "Checkpoints saved to: $CHECKPOINT_DIR"
echo "TensorBoard logs:     ./tensorboard/"
echo ""
echo "View logs with: tensorboard --logdir=./tensorboard/"
echo ""
