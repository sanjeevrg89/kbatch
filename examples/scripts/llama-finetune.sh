#!/bin/bash
#SBATCH --job-name=llama-70b-finetune
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=8
#SBATCH --gres=gpu:a100:8
#SBATCH --mem=512G
#SBATCH --time=24:00:00
#SBATCH --partition=gpu
#SBATCH --output=logs/llama-%j.out
#SBATCH --error=logs/llama-%j.err

module load cuda/12.1
source /opt/conda/etc/profile.d/conda.sh
conda activate llama

pip install transformers accelerate datasets

export NCCL_DEBUG=INFO
export MASTER_PORT=29500

torchrun --nproc_per_node=8 --nnodes=4 \
    --master_addr=$SLURM_SUBMIT_HOST \
    --master_port=$MASTER_PORT \
    train.py \
    --model_name_or_path meta-llama/Llama-2-70b-hf \
    --dataset_name tatsu-lab/alpaca \
    --per_device_train_batch_size 2 \
    --gradient_accumulation_steps 8 \
    --gradient_checkpointing \
    --bf16 \
    --num_train_epochs 3 \
    --learning_rate 2e-5 \
    --output_dir ./checkpoints
