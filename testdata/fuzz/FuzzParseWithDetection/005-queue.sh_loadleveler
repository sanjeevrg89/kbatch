#!/bin/bash
# @ job_name = queue-test
# @ job_type = serial
# @ class = high
# @ wall_clock_limit = 02:00:00
# @ resources = ConsumableMemory(16gb)
# @ priority = 50
# @ output = queue-test.$(jobid).out
# @ error = queue-test.$(jobid).err
# @ queue

# LoadLeveler job with class (queue) and priority selection
# Uses high-priority class with elevated priority

echo "Starting LoadLeveler queue test job"
echo "Job ID: $LOADL_JOB_ID"
echo "Class: $LOADL_CLASS"
echo "Priority: 50"

# Run urgent workload
./urgent_analysis.py \
    --input /data/urgent_dataset.tar.gz \
    --output /results/

echo "Queue test job completed"
