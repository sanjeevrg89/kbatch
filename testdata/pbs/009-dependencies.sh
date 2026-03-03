#!/bin/bash
#PBS -N postprocess
#PBS -l nodes=1:ppn=4
#PBS -l mem=16gb
#PBS -l walltime=02:00:00
#PBS -q standard
#PBS -W depend=afterok:12345.server:12346.server
#PBS -o postprocess.out
#PBS -e postprocess.err

# PBS job with dependencies
# Runs only after jobs 12345 and 12346 complete successfully

echo "Starting PBS postprocessing job"
echo "Depends on completed jobs: 12345, 12346"

# Aggregate results from dependent jobs
cat /results/job_12345/output.txt > combined_results.txt
cat /results/job_12346/output.txt >> combined_results.txt

# Process combined results
./analyze_results.py --input combined_results.txt --report final_report.html

echo "PBS postprocessing completed"
