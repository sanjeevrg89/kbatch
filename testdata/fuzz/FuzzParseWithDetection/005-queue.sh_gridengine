#!/bin/bash
#$ -N queue-test
#$ -l h_vmem=8G
#$ -l h_rt=02:00:00
#$ -q high.q
#$ -p 50
#$ -cwd
#$ -j y
#$ -o queue-test.$JOB_ID.out

# Grid Engine job with queue and priority selection
# Uses high-priority queue with elevated priority

echo "Starting Grid Engine queue test job"
echo "Job ID: $JOB_ID"
echo "Queue: $QUEUE"
echo "Priority: 50"

# Run urgent workload
./urgent_analysis.py \
    --input /data/urgent_dataset.tar.gz \
    --output /results/

echo "Queue test job completed"
