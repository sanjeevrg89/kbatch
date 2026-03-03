#!/bin/bash
# @ job_name = multi-step-test
# @ job_type = parallel
# @ class = compute
# @ wall_clock_limit = 04:00:00
# @ node = 4
# @ tasks_per_node = 16
# @ resources = ConsumableMemory(32gb)
# @ output = multi-step-test.$(jobid).out
# @ error = multi-step-test.$(jobid).err
# @ queue

# LoadLeveler multi-step parallel job
# Runs across multiple nodes with MPI

echo "Starting LoadLeveler multi-step job"
echo "Job ID: $LOADL_JOB_ID"
echo "Nodes: 4"
echo "Tasks per node: 16"
echo "Total tasks: 64"

# Load MPI
module load openmpi

# Run parallel job
poe ./parallel_compute -config job.conf -procs 64

echo "Multi-step job completed"
