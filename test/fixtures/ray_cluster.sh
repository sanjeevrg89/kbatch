#!/bin/bash
#SBATCH --job-name=ray-rl-training
#SBATCH --nodes=8
#SBATCH --gres=gpu:8
#SBATCH --cpus-per-task=16
#SBATCH --mem=256G
#SBATCH --time=12:00:00
#SBATCH --partition=gpu-queue
#SBATCH --account=RL_TEAM
#SBATCH --output=logs/ray-%j.out

# Ray cluster for distributed RL training
export RAY_BACKEND_LOG_LEVEL=debug
export PYTHONUNBUFFERED=1

# Start Ray cluster
ray start --head --port=6379 --num-gpus=8

# Run Ray RLlib training
python train_ppo.py \
    --env-name Atari-Pong \
    --num-workers 64 \
    --num-gpus-per-worker 1 \
    --framework torch \
    --train-batch-size 4000 \
    --sgd-minibatch-size 128 \
    --num-sgd-iter 30
