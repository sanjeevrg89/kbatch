#!/bin/bash
#PBS -N project-test
#PBS -l nodes=1:ppn=4
#PBS -l mem=16gb
#PBS -l walltime=04:00:00
#PBS -q standard
#PBS -A research_project_123
#PBS -o project-test.out
#PBS -e project-test.err

# PBS job with project/account specification
# Tracks resource usage by project

echo "Starting project-tracked PBS job"
echo "Job ID: $PBS_JOBID"
echo "Project: research_project_123"

# Run workload attributed to project
./data_analysis.py \
    --project research_project_123 \
    --input /data/dataset.tar.gz \
    --output /results/

echo "Project job completed"
