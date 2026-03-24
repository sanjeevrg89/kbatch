#!/bin/bash
#$ -N array-test
#$ -t 1-100
#$ -l h_vmem=4G
#$ -l h_rt=00:30:00
#$ -q standard.q
#$ -cwd
#$ -j y
#$ -o array-test.$JOB_ID.$TASK_ID.out

# Grid Engine array job (task array)
# Runs 100 independent tasks

echo "Starting Grid Engine array job"
echo "Job ID: $JOB_ID"
echo "Task ID: $SGE_TASK_ID"

# Calculate input file based on task ID
INPUT_FILE="input_${SGE_TASK_ID}.txt"
OUTPUT_FILE="output_${SGE_TASK_ID}.txt"

# Process each file independently
./process_data.py --input $INPUT_FILE --output $OUTPUT_FILE

echo "Array task $SGE_TASK_ID completed"
