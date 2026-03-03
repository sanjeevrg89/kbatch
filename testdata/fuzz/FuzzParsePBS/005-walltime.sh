#!/bin/bash
#PBS -N walltime-test
#PBS -l nodes=1:ppn=4
#PBS -l mem=8gb
#PBS -l walltime=72:00:00
#PBS -q long
#PBS -o walltime-test.out
#PBS -e walltime-test.err

# PBS job with extended walltime
# Tests various walltime formats

echo "Starting long-running PBS job"
echo "Walltime: 72 hours (3 days)"
echo "Job ID: $PBS_JOBID"

# Run long simulation
./long_simulation \
    --iterations 1000000 \
    --checkpoint every_hour \
    --output /results/

echo "Long job completed"
