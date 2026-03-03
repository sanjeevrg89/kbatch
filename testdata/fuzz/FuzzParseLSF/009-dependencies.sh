#!/bin/bash
#BSUB -J postprocess
#BSUB -n 4
#BSUB -R "rusage[mem=16384]"
#BSUB -W 02:00
#BSUB -q standard
#BSUB -w "done(12345) && done(12346)"
#BSUB -o postprocess.%J.out
#BSUB -e postprocess.%J.err

# LSF job with dependencies
# Runs only after jobs 12345 and 12346 complete successfully

echo "Starting LSF postprocessing job"
echo "Depends on completed jobs: 12345, 12346"

# Aggregate results from dependent jobs
cat /results/job_12345/output.txt > combined_results.txt
cat /results/job_12346/output.txt >> combined_results.txt

# Process combined results
./analyze_results.py --input combined_results.txt --report final_report.html

echo "LSF postprocessing completed"
