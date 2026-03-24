#!/bin/bash
#BSUB -J array-test[1-100]
#BSUB -n 2
#BSUB -R "rusage[mem=4096]"
#BSUB -W 00:30
#BSUB -q standard
#BSUB -o array-test.%I.%J.out
#BSUB -e array-test.%I.%J.err

# LSF array job
# Runs 100 independent tasks

echo "Starting LSF array job"
echo "Job ID: $LSB_JOBID"
echo "Array Index: $LSB_JOBINDEX"

# Calculate input file based on array index
INPUT_FILE="input_${LSB_JOBINDEX}.txt"
OUTPUT_FILE="output_${LSB_JOBINDEX}.txt"

# Process each file independently
./process_data.py --input $INPUT_FILE --output $OUTPUT_FILE

echo "Array task $LSB_JOBINDEX completed"
