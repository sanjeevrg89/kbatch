#!/bin/bash
#BSUB -J walltime-test
#BSUB -n 4
#BSUB -R "rusage[mem=8192]"
#BSUB -W 72:00
#BSUB -q long
#BSUB -o walltime-test.%J.out
#BSUB -e walltime-test.%J.err

# LSF job with extended walltime
# Tests various walltime formats (72 hours = 3 days)

echo "Starting long-running LSF job"
echo "Walltime: 72 hours (3 days)"
echo "Job ID: $LSB_JOBID"

# Run long simulation with checkpointing
./long_simulation \
    --iterations 1000000 \
    --checkpoint every_hour \
    --output /results/

echo "Long job completed"
