#!/bin/bash
#PBS -N basic-test
#PBS -l nodes=1:ppn=4
#PBS -l mem=8gb
#PBS -l walltime=01:00:00
#PBS -q standard
#PBS -o basic-test.out
#PBS -e basic-test.err

# Basic PBS job script
# Runs a simple single-node job

echo "Starting basic PBS test job"
echo "Job ID: $PBS_JOBID"
echo "Running on: $PBS_O_HOST"
echo "Node list: $PBS_NODEFILE"

# Run the workload
./my_program --input data.txt --output results.txt

echo "Job completed successfully"
