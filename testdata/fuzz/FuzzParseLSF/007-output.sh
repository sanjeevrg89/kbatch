#!/bin/bash
#BSUB -J output-test
#BSUB -n 2
#BSUB -R "rusage[mem=4096]"
#BSUB -W 00:30
#BSUB -q standard
#BSUB -o /scratch/user/results/job-%J.out
#BSUB -e /scratch/user/results/job-%J.err

# LSF job with custom output file locations
# Demonstrates output redirection to specific paths

echo "Starting LSF output test job"

# Write to specific output location
echo "Processing data..." > /scratch/user/results/processing.log

# Generate multiple output files
./generate_data.py --output /scratch/user/results/data.csv
./create_plots.py --input /scratch/user/results/data.csv --output /scratch/user/results/plots/

echo "Output files created in /scratch/user/results/"

# List generated files
ls -la /scratch/user/results/

echo "Output test completed"
