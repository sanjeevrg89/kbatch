#!/bin/bash
#SBATCH --job-name=array-test
#SBATCH --array=1-100
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=2
#SBATCH --mem=4G
#SBATCH --time=00:30:00
#SBATCH --partition=standard
#SBATCH --output=array-test-%A-%a.out
#SBATCH --error=array-test-%A-%a.err

# Slurm array job script
# Processes 100 independent tasks in parallel

echo "Array Job ID: $SLURM_ARRAY_JOB_ID"
echo "Array Task ID: $SLURM_ARRAY_TASK_ID"
echo "Full Job ID: $SLURM_JOB_ID"

# Calculate input file based on array index
INPUT_FILE="input_${SLURM_ARRAY_TASK_ID}.txt"
OUTPUT_FILE="output_${SLURM_ARRAY_TASK_ID}.txt"

# Process each file independently
./process_data.py --input $INPUT_FILE --output $OUTPUT_FILE

echo "Task $SLURM_ARRAY_TASK_ID completed"
