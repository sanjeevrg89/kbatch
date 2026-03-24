#!/bin/bash
#PBS -N mail-test
#PBS -l nodes=1:ppn=2
#PBS -l mem=4gb
#PBS -l walltime=01:00:00
#PBS -q standard
#PBS -m abe
#PBS -M researcher@university.edu
#PBS -o mail-test.out
#PBS -e mail-test.err

# PBS job with email notifications
# -m abe means: (a)bort, (b)egin, (e)nd

echo "Starting PBS mail notification test job"

# This job will send email notifications:
# - When the job begins (b)
# - When the job ends (e)
# - If the job aborts (a)

echo "Email will be sent to researcher@university.edu"

# Simulate some work
./process_data.py --input dataset.txt

echo "PBS mail test completed"
