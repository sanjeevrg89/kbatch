#!/bin/bash
#SBATCH --job-name=env-test
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=2
#SBATCH --mem=8G
#SBATCH --time=01:00:00
#SBATCH --partition=standard
#SBATCH --output=env-test-%j.out
#SBATCH --error=env-test-%j.err

# Job with custom environment variables
#SBATCH --export=ALL,MY_VAR=custom_value,DEBUG=true

echo "Starting environment test job"

# Display custom environment variables
echo "MY_VAR: $MY_VAR"
echo "DEBUG: $DEBUG"
echo "SLURM_JOB_ID: $SLURM_JOB_ID"

# Use environment variables in workload
./run_with_env.py \
    --mode ${DEBUG:-false} \
    --custom ${MY_VAR}

echo "Environment test completed"
