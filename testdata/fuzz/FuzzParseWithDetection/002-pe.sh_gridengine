#!/bin/bash
#$ -N pe-test
#$ -pe mpi 32
#$ -l h_vmem=32G
#$ -l h_rt=04:00:00
#$ -q compute.q
#$ -cwd
#$ -j y
#$ -o pe-test.$JOB_ID.out

# Grid Engine parallel environment job
# Uses MPI parallel environment with 32 slots

echo "Starting Grid Engine PE job"
echo "Job ID: $JOB_ID"
echo "Parallel environment: $PE"
echo "Number of slots: $NSLOTS"

# Load MPI module
module load openmpi

# Run MPI job
mpiexec -np $NSLOTS ./parallel_compute --config job.conf

echo "PE job completed"
