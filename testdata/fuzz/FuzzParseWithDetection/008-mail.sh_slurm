#!/bin/bash
#SBATCH --job-name=mail-test
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=2
#SBATCH --mem=4G
#SBATCH --time=01:00:00
#SBATCH --partition=standard
#SBATCH --output=mail-test-%j.out
#SBATCH --error=mail-test-%j.err

# Job with email notifications
#SBATCH --mail-type=BEGIN,END,FAIL
#SBATCH --mail-user=researcher@university.edu

echo "Starting mail notification test job"

# This job will send email notifications:
# - When the job begins (BEGIN)
# - When the job ends (END)
# - If the job fails (FAIL)

echo "Email will be sent to researcher@university.edu"
echo "Notifications for: BEGIN, END, FAIL"

# Simulate some work
./process_data.py --input large_dataset.txt

echo "Mail test completed"
