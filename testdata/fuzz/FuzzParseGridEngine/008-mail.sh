#!/bin/bash
#$ -N mail-test
#$ -l h_vmem=4G
#$ -l h_rt=01:00:00
#$ -q standard.q
#$ -m bea
#$ -M researcher@university.edu
#$ -cwd
#$ -j y
#$ -o mail-test.$JOB_ID.out

# Grid Engine job with email notifications
# -m bea means: (b)egin, (e)nd, (a)bort

echo "Starting Grid Engine mail notification test job"

# This job will send email notifications:
# - When the job begins (b)
# - When the job ends (e)
# - If the job aborts (a)

echo "Email will be sent to researcher@university.edu"

# Simulate some work
./process_data.py --input dataset.txt

echo "Grid Engine mail test completed"
