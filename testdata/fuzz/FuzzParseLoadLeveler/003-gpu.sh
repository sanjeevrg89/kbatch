#!/bin/bash
# @ job_name = gpu-training
# @ job_type = serial
# @ class = gpu
# @ wall_clock_limit = 24:00:00
# @ resources = ConsumableMemory(32gb) ConsumableCpus(8)
# @ requirements = (Feature == "gpu")
# @ output = gpu-training.$(jobid).out
# @ error = gpu-training.$(jobid).err
# @ queue

# LoadLeveler GPU job
# Requests GPU resources

echo "Starting LoadLeveler GPU training job"
echo "Job ID: $LOADL_JOB_ID"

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
