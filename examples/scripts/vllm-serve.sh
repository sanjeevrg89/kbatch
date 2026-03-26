#!/bin/bash
#SBATCH --job-name=llama-inference
#SBATCH --nodes=1
#SBATCH --gres=gpu:h100:4
#SBATCH --mem=256G
#SBATCH --time=72:00:00
#SBATCH --partition=inference

module load cuda/12.4

pip install vllm==0.4.1

vllm serve meta-llama/Llama-2-70b-chat-hf \
    --tensor-parallel-size 4 \
    --max-model-len 4096 \
    --host 0.0.0.0 \
    --port 8000
