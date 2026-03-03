#!/bin/bash
#SBATCH --job-name=mpi-simulation
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=32
#SBATCH --cpus-per-task=1
#SBATCH --mem=64G
#SBATCH --time=24:00:00
#SBATCH --partition=compute
#SBATCH --output=mpi-simulation-%j.out
#SBATCH --error=mpi-simulation-%j.err

# MPI parallel job across multiple nodes
# Runs a distributed simulation

echo "Starting MPI simulation"
echo "Job ID: $SLURM_JOB_ID"
echo "Nodes allocated: $SLURM_JOB_NODELIST"
echo "Total tasks: $SLURM_NTASKS"

# Load MPI module
module load openmpi/4.1

# Run MPI application with 128 total processes
srun --mpi=pmi2 ./simulation \
    --config simulation.conf \
    --nodes 4 \
    --ppn 32

echo "MPI simulation completed"
