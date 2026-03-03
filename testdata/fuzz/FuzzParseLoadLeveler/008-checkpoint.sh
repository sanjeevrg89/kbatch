#!/bin/bash
# @ job_name = checkpoint-test
# @ job_type = serial
# @ class = standard
# @ wall_clock_limit = 12:00:00
# @ resources = ConsumableMemory(16gb)
# @ checkpoint = yes
# @ checkpoint_dir = /scratch/user/checkpoints
# @ restart = yes
# @ output = checkpoint-test.$(jobid).out
# @ error = checkpoint-test.$(jobid).err
# @ queue

# LoadLeveler job with checkpoint configuration
# Enables automatic checkpointing and restart

echo "Starting LoadLeveler checkpoint test job"
echo "Job ID: $LOADL_JOB_ID"
echo "Checkpoint: enabled"
echo "Checkpoint dir: /scratch/user/checkpoints"

# Run checkpoint-enabled simulation
./checkpoint_simulation \
    --checkpoint-interval 3600 \
    --checkpoint-dir /scratch/user/checkpoints \
    --input /data/simulation_input.tar.gz \
    --output /results/

echo "Checkpoint test completed"
