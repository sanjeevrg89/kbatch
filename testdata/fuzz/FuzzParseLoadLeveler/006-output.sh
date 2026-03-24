#!/bin/bash
# @ job_name = output-test
# @ job_type = serial
# @ class = standard
# @ wall_clock_limit = 00:30:00
# @ resources = ConsumableMemory(4gb)
# @ output = /scratch/user/results/job-$(jobid).out
# @ error = /scratch/user/results/job-$(jobid).err
# @ queue

# LoadLeveler job with custom output file locations
# Demonstrates output redirection to specific paths

echo "Starting LoadLeveler output test job"

# Write to specific output location
echo "Processing data..." > /scratch/user/results/processing.log

# Generate multiple output files
./generate_data.py --output /scratch/user/results/data.csv
./create_plots.py --input /scratch/user/results/data.csv --output /scratch/user/results/plots/

echo "Output files created in /scratch/user/results/"

# List generated files
ls -la /scratch/user/results/

echo "Output test completed"
