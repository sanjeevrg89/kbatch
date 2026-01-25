#!/bin/bash
#SBATCH --job-name=pytorch-training
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
#SBATCH --partition=gpu-queue
#SBATCH --account=QUANT_DESK
#SBATCH --time=02:30:00
#SBATCH --output=logs/train_%j.out
#SBATCH --error=logs/train_%j.err
#SBATCH --cpus-per-task=16
#SBATCH --mem=256G

# Setup environment
export NCCL_DEBUG=INFO
export PYTHONUNBUFFERED=1

# Run distributed PyTorch training
python -m torch.distributed.run \
    --nproc_per_node=8 \
    --nnodes=4 \
    --node_rank=$SLURM_NODEID \
    --master_addr=$SLURM_SUBMIT_HOST \
    --master_port=29500 \
    train.py \
        --model llama-70b \
        --batch-size 32 \
        --epochs 10 \
        --learning-rate 3e-4
