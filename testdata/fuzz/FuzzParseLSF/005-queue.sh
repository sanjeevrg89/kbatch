#!/bin/bash
#BSUB -J queue-test
#BSUB -n 4
#BSUB -R "rusage[mem=8192]"
#BSUB -W 02:00
#BSUB -q high
#BSUB -sp 50
#BSUB -o queue-test.%J.out
#BSUB -e queue-test.%J.err

# LSF job with queue and priority selection
# Uses high-priority queue with elevated priority

echo "Starting LSF queue test job"
echo "Job ID: $LSB_JOBID"
echo "Queue: $LSB_QUEUE"
echo "Priority: 50"

# Run urgent workload
./urgent_analysis.py \
    --input /data/urgent_dataset.tar.gz \
    --output /results/

echo "Queue test job completed"
