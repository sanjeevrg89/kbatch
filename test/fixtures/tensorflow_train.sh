#!/bin/bash
#SBATCH --job-name=tf-bert-training
#SBATCH --nodes=2
#SBATCH --gres=gpu:4
#SBATCH --cpus-per-task=8
#SBATCH --mem=128G
#SBATCH --time=4:00:00
#SBATCH --partition=gpu-queue
#SBATCH --account=ML_RESEARCH
#SBATCH --output=logs/tf-%j.out
#SBATCH --error=logs/tf-%j.err

# TensorFlow distributed training example
export TF_CPP_MIN_LOG_LEVEL=0
export NCCL_DEBUG=INFO

# Load modules
module load cuda/12.1
module load nccl/2.18

# Activate environment
source /opt/conda/bin/activate tensorflow

# Run TensorFlow training with MultiWorkerMirroredStrategy
python train_bert.py \
    --model_name bert-large \
    --dataset_path /data/wikipedia \
    --batch_size 32 \
    --learning_rate 1e-4 \
    --num_epochs 10 \
    --save_dir /output/models \
    --distributed_strategy multi_worker_mirrored
