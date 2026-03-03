#!/bin/bash
#SBATCH --job-name=gpu-training
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=8
#SBATCH --mem=32G
#SBATCH --time=12:00:00
#SBATCH --partition=gpu
#SBATCH --gres=gpu:a100:2
#SBATCH --output=gpu-training-%j.out
#SBATCH --error=gpu-training-%j.err

# GPU training job using A100 GPUs
# Runs a deep learning training workload

echo "Starting GPU training job"
echo "Job ID: $SLURM_JOB_ID"
echo "GPUs allocated: $SLURM_GPUS_ON_NODE"

# Load required modules
module load cuda/12.0
module load python/3.10

# Set CUDA device visibility
export CUDA_VISIBLE_DEVICES=0,1

# Run training with multi-GPU support
python train_model.py \
    --config config.yaml \
    --data /data/training \
    --output /results/model \
    --gpus 2

echo "GPU training completed"
