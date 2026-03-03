#!/bin/bash
#SBATCH --job-name=basic-test
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=4
#SBATCH --mem=8G
#SBATCH --time=01:00:00
#SBATCH --partition=standard
#SBATCH --output=basic-test-%j.out
#SBATCH --error=basic-test-%j.err

# Basic Slurm job script
# This is a simple job that runs a single task

echo "Starting basic test job"
echo "Job ID: $SLURM_JOB_ID"
echo "Running on node: $SLURMD_NODENAME"
echo "Number of CPUs: $SLURM_CPUS_ON_NODE"

# Run the actual workload
./my_program --input data.txt --output results.txt

echo "Job completed successfully"
