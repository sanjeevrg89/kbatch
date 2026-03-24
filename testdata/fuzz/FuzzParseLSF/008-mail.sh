#!/bin/bash
#BSUB -J mail-test
#BSUB -n 2
#BSUB -R "rusage[mem=4096]"
#BSUB -W 01:00
#BSUB -q standard
#BSUB -B
#BSUB -N
#BSUB -u researcher@university.edu
#BSUB -o mail-test.%J.out
#BSUB -e mail-test.%J.err

# LSF job with email notifications
# -B: send email at job beginning
# -N: send email at job end

echo "Starting LSF mail notification test job"

# This job will send email notifications:
# - When the job begins (-B)
# - When the job ends (-N)
# - If the job fails (automatic)

echo "Email will be sent to researcher@university.edu"

# Simulate some work
./process_data.py --input dataset.txt

echo "LSF mail test completed"
