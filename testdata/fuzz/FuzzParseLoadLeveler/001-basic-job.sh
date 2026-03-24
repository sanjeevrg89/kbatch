#!/bin/bash
# @ job_name = basic-test
# @ job_type = serial
# @ class = standard
# @ wall_clock_limit = 01:00:00
# @ resources = ConsumableMemory(8gb)
# @ output = basic-test.$(jobid).out
# @ error = basic-test.$(jobid).err
# @ queue

# Basic LoadLeveler job script
# Runs a simple serial job

echo "Starting basic LoadLeveler test job"
echo "Job ID: $LOADL_JOB_ID"
echo "Job name: $LOADL_JOB_NAME"
echo "Class: $LOADL_CLASS"

# Run the workload
./my_program --input data.txt --output results.txt

echo "Job completed successfully"
