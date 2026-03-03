#!/bin/bash
#BSUB -J basic-test
#BSUB -n 4
#BSUB -R "rusage[mem=8192]"
#BSUB -W 01:00
#BSUB -q standard
#BSUB -o basic-test.%J.out
#BSUB -e basic-test.%J.err

# Basic LSF job script
# Runs a simple single-node job with 4 CPUs

echo "Starting basic LSF test job"
echo "Job ID: $LSB_JOBID"
echo "Job name: $LSB_JOBNAME"
echo "Queue: $LSB_QUEUE"

# Run the workload
./my_program --input data.txt --output results.txt

echo "Job completed successfully"
