#!/bin/bash
#PBS -N pbs-ray-cluster
#PBS -l select=8:ncpus=16:ngpus=8:mem=256GB
#PBS -l walltime=12:00:00
#PBS -q gpu_queue
#PBS -A RL_TEAM
#PBS -o logs/ray_$PBS_JOBID.out
#PBS -e logs/ray_$PBS_JOBID.err

# PBS Ray cluster job
cd $PBS_O_WORKDIR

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
    --train-batch-size 4000
