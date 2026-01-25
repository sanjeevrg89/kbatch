#!/bin/bash
#SBATCH --job-name=vllm-llama-serve
#SBATCH --nodes=1
#SBATCH --gres=gpu:8
#SBATCH --cpus-per-task=32
#SBATCH --mem=512G
#SBATCH --time=24:00:00
#SBATCH --partition=inference-queue
#SBATCH --account=AI_SERVE
#SBATCH --output=logs/vllm-%j.out

# vLLM inference server for Llama-70B
export CUDA_VISIBLE_DEVICES=0,1,2,3,4,5,6,7
export VLLM_USE_MODELSCOPE=false

# Start vLLM server
python -m vllm.entrypoints.api_server \
    --model meta-llama/Llama-2-70b-chat-hf \
    --tensor-parallel-size 8 \
    --max-num-batched-tokens 8192 \
    --max-num-seqs 256 \
    --gpu-memory-utilization 0.95 \
    --port 8000 \
    --host 0.0.0.0
