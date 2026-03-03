#!/bin/bash
#SBATCH --job-name=postprocess
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=4
#SBATCH --mem=16G
#SBATCH --time=02:00:00
#SBATCH --partition=standard
#SBATCH --dependency=afterok:12345:12346
#SBATCH --output=postprocess-%j.out
#SBATCH --error=postprocess-%j.err

# Job with dependencies on previous jobs
# This job runs only after jobs 12345 and 12346 complete successfully

echo "Starting postprocessing job"
echo "Depends on completed jobs: 12345, 12346"

# Aggregate results from dependent jobs
cat /results/job_12345/output.txt > combined_results.txt
cat /results/job_12346/output.txt >> combined_results.txt

# Process combined results
./analyze_results.py --input combined_results.txt --report final_report.html

echo "Postprocessing completed"
