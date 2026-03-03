#!/bin/bash
#BSUB -J gpu-training
#BSUB -n 8
#BSUB -R "rusage[mem=32768, ngpus_excl_p=2]"
#BSUB -W 24:00
#BSUB -q gpu
#BSUB -o gpu-training.%J.out
#BSUB -e gpu-training.%J.err

# LSF GPU job
# Requests GPUs via ngpus_excl_p resource

echo "Starting LSF GPU training job"
echo "Job ID: $LSB_JOBID"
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
