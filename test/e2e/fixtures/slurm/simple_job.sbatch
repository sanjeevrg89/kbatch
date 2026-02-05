#!/bin/bash
#SBATCH --job-name=simple-test
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=2
#SBATCH --mem=4G
#SBATCH --time=00:10:00
#SBATCH --output=simple_job.out
#SBATCH --error=simple_job.err

echo "Starting simple Slurm job"
echo "Job ID: $SLURM_JOB_ID"
echo "Node: $HOSTNAME"
echo "CPUs: $SLURM_CPUS_PER_TASK"
echo "Memory: $SLURM_MEM_PER_NODE"

# Run some computation
for i in {1..10}; do
    echo "Iteration $i"
    sleep 1
done

echo "Slurm job completed"
exit 0
