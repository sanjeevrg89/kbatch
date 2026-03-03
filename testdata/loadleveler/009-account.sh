#!/bin/bash
# @ job_name = account-test
# @ job_type = serial
# @ class = standard
# @ wall_clock_limit = 04:00:00
# @ resources = ConsumableMemory(16gb)
# @ account_no = research_project_123
# @ output = account-test.$(jobid).out
# @ error = account-test.$(jobid).err
# @ queue

# LoadLeveler job with account specification
# Tracks resource usage by project account

echo "Starting LoadLeveler account test job"
echo "Job ID: $LOADL_JOB_ID"
echo "Account: research_project_123"

# Run workload attributed to account
./data_analysis.py \
    --project research_project_123 \
    --input /data/dataset.tar.gz \
    --output /results/

echo "Account test job completed"
