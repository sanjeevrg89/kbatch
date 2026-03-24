#!/bin/bash
#$ -N output-test
#$ -l h_vmem=4G
#$ -l h_rt=00:30:00
#$ -q standard.q
#$ -cwd
#$ -o /scratch/user/results/job-$JOB_ID.out
#$ -e /scratch/user/results/job-$JOB_ID.err

# Grid Engine job with custom output file locations
# Demonstrates output redirection to specific paths

echo "Starting Grid Engine output test job"

# Write to specific output location
echo "Processing data..." > /scratch/user/results/processing.log

# Generate multiple output files
./generate_data.py --output /scratch/user/results/data.csv
./create_plots.py --input /scratch/user/results/data.csv --output /scratch/user/results/plots/

echo "Output files created in /scratch/user/results/"

# List generated files
ls -la /scratch/user/results/

echo "Output test completed"
