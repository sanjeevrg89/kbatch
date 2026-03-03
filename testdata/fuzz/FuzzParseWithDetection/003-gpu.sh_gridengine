#!/bin/bash
#$ -N gpu-training
#$ -l h_vmem=32G
#$ -l h_rt=24:00:00
#$ -l gpu=2
#$ -q gpu.q
#$ -cwd
#$ -j y
#$ -o gpu-training.$JOB_ID.out

# Grid Engine GPU job
# Requests GPU resources

echo "Starting Grid Engine GPU training job"
echo "Job ID: $JOB_ID"
echo "GPUs requested: 2"

# Load GPU modules
module load cuda/12.0
module load python/3.10

# Set CUDA device visibility
export CUDA_VISIBLE_DEVICES=0,1

# Run GPU training
python train_model.py \
    --config config.yaml \
    --data /data/training \
    --output /results/model \
    --gpus 2

echo "GPU training completed"
