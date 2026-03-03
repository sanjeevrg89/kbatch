#!/bin/bash
#PBS -N array-test
#PBS -J 1-100
#PBS -l nodes=1:ppn=2
#PBS -l mem=4gb
#PBS -l walltime=00:30:00
#PBS -q standard
#PBS -o array-test.out
#PBS -e array-test.err

# PBS array job (job array)
# Runs 100 independent tasks

echo "Starting PBS array job"
echo "Array Job ID: $PBS_ARRAY_ID"
echo "Array Index: $PBS_ARRAY_INDEX"

# Calculate input file based on array index
INPUT_FILE="input_${PBS_ARRAY_INDEX}.txt"
OUTPUT_FILE="output_${PBS_ARRAY_INDEX}.txt"

# Process each file independently
./process_data.py --input $INPUT_FILE --output $OUTPUT_FILE

echo "Array task $PBS_ARRAY_INDEX completed"
