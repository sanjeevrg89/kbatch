#!/bin/bash
#$ -N basic-test
#$ -l h_vmem=8G
#$ -l h_rt=01:00:00
#$ -q standard.q
#$ -cwd
#$ -j y
#$ -o basic-test.$JOB_ID.out

# Basic Grid Engine job script
# Runs a simple single-node job

echo "Starting basic Grid Engine test job"
echo "Job ID: $JOB_ID"
echo "Job name: $JOB_NAME"
echo "Queue: $QUEUE"

# Run the workload
./my_program --input data.txt --output results.txt

echo "Job completed successfully"
