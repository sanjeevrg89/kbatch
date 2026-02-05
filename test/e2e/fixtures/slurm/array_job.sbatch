#!/bin/bash
#SBATCH --job-name=array-test
#SBATCH --array=1-5
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --time=00:05:00

echo "Array Job ID: $SLURM_ARRAY_JOB_ID"
echo "Array Task ID: $SLURM_ARRAY_TASK_ID"
echo "Host: $HOSTNAME"

# Do some work based on array task ID
echo "Processing task $SLURM_ARRAY_TASK_ID"
sleep $((SLURM_ARRAY_TASK_ID))

echo "Task $SLURM_ARRAY_TASK_ID completed"
exit 0
