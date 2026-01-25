#!/bin/bash
#BSUB -J lsf-pytorch-train
#BSUB -n 32
#BSUB -R "span[ptile=8]"
#BSUB -gpu "num=8:mode=exclusive_process"
#BSUB -q gpu_queue
#BSUB -W 02:30
#BSUB -P ML_PROJECT
#BSUB -o logs/lsf_%J.out
#BSUB -e logs/lsf_%J.err
#BSUB -R "rusage[mem=256GB]"

# LSF PyTorch training job
export NCCL_DEBUG=INFO
export PYTHONUNBUFFERED=1

# Load modules
module load cuda/12.1
module load nccl/2.18

# Activate environment
source /opt/conda/bin/activate pytorch

# Run PyTorch distributed training
torchrun \
    --nnodes=4 \
    --nproc_per_node=8 \
    --rdzv_backend=c10d \
    train.py \
    --model gpt2-large \
    --dataset wikitext \
    --batch-size 16 \
    --lr 1e-4 \
    --epochs 10
