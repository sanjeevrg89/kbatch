#!/bin/bash
#SBATCH --job-name=dask-analytics
#SBATCH --nodes=5
#SBATCH --cpus-per-task=64
#SBATCH --mem=1024G
#SBATCH --time=3:00:00
#SBATCH --partition=data-queue
#SBATCH --account=ANALYTICS
#SBATCH --output=logs/dask-%j.out

# Dask distributed analytics
export DASK_DISTRIBUTED__SCHEDULER__WORK_STEALING=True
export DASK_DISTRIBUTED__WORKER__MEMORY__TARGET=0.8

# Start Dask scheduler and workers
python analytics_pipeline.py \
    --scheduler-address tcp://dask-scheduler:8786 \
    --n-workers 320 \
    --threads-per-worker 1 \
    --memory-limit 3GB \
    --input-path /data/timeseries/ \
    --output-path /results/aggregations/
