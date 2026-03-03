#!/bin/bash
# @ job_name = walltime-test
# @ job_type = serial
# @ class = long
# @ wall_clock_limit = 72:00:00
# @ resources = ConsumableMemory(8gb)
# @ output = walltime-test.$(jobid).out
# @ error = walltime-test.$(jobid).err
# @ queue

# LoadLeveler job with extended walltime
# Tests various walltime formats (72 hours = 3 days)

echo "Starting long-running LoadLeveler job"
echo "Walltime: 72 hours (3 days)"
echo "Job ID: $LOADL_JOB_ID"

# Run long simulation with checkpointing
./long_simulation \
    --iterations 1000000 \
    --checkpoint every_hour \
    --output /results/

echo "Long job completed"
