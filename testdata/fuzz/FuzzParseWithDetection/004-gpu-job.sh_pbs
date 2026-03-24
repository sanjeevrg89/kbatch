#!/bin/bash
#PBS -N gpu-training
#PBS -l nodes=1:ppn=8:gpus=2
#PBS -l mem=32gb
#PBS -l walltime=24:00:00
#PBS -q gpu
#PBS -o gpu-training.out
#PBS -e gpu-training.err

# PBS GPU job
# Requests nodes with GPU resources

echo "Starting PBS GPU training job"
echo "Job ID: $PBS_JOBID"
echo "GPUs requested: 2"

# Load GPU modules
module load cuda/12.0
module load python/3.10

# Run GPU training
python train_model.py \
    --config config.yaml \
    --data /data/training \
    --output /results/model \
    --gpus 2

echo "GPU training completed"
