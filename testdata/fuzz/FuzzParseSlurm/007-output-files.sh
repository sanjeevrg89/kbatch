#!/bin/bash
#SBATCH --job-name=output-test
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=2
#SBATCH --mem=4G
#SBATCH --time=00:30:00
#SBATCH --partition=standard
#SBATCH --output=/scratch/user/results/job-%j.out
#SBATCH --error=/scratch/user/results/job-%j.err

# Job with custom output file locations
# Demonstrates various output redirection options

echo "Starting output test job"

# Write to specific output location
echo "Processing data..." > /scratch/user/results/processing.log

# Generate multiple output files
./generate_data.py --output /scratch/user/results/data.csv
./create_plots.py --input /scratch/user/results/data.csv --output /scratch/user/results/plots/

echo "Output files created in /scratch/user/results/"

# List generated files
ls -la /scratch/user/results/

echo "Output test completed"
