#!/bin/bash
# @ job_name = notification-test
# @ job_type = serial
# @ class = standard
# @ wall_clock_limit = 01:00:00
# @ resources = ConsumableMemory(4gb)
# @ notification = complete
# @ notify_user = researcher@university.edu
# @ output = notification-test.$(jobid).out
# @ error = notification-test.$(jobid).err
# @ queue

# LoadLeveler job with email notifications
# notification = complete sends email when job finishes

echo "Starting LoadLeveler notification test job"

# This job will send email notifications:
# - When the job completes (complete)
# - User: researcher@university.edu

echo "Email will be sent to researcher@university.edu"

# Simulate some work
./process_data.py --input dataset.txt

echo "LoadLeveler notification test completed"
