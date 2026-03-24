#!/bin/bash
#$ -N walltime-test
#$ -l h_vmem=8G
#$ -l h_rt=72:00:00
#$ -q long.q
#$ -cwd
#$ -j y
#$ -o walltime-test.$JOB_ID.out

# Grid Engine job with extended walltime
# Tests various walltime formats (72 hours = 3 days)

echo "Starting long-running Grid Engine job"
echo "Walltime: 72 hours (3 days)"
echo "Job ID: $JOB_ID"

# Run long simulation with checkpointing
./long_simulation \
    --iterations 1000000 \
    --checkpoint every_hour \
    --output /results/

echo "Long job completed"
