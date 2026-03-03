#!/bin/bash
#PBS -N select-test
#PBS -l select=2:ncpus=16:mem=32gb:mpiprocs=16
#PBS -l walltime=04:00:00
#PBS -q compute
#PBS -o select-test.out
#PBS -e select-test.err

# PBS Pro select syntax
# Uses modern PBS Professional resource specification

echo "Starting PBS Pro select job"
echo "Job ID: $PBS_JOBID"

# This job uses PBS Pro select syntax:
# - 2 chunks (nodes)
# - 16 CPUs per chunk
# - 32GB memory per chunk
# - 16 MPI processes per chunk

# Load required modules
module load openmpi

# Run MPI job
mpiexec -np 32 ./parallel_compute --config job.conf

echo "PBS Pro select job completed"
