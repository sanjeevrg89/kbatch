#!/bin/bash
#SBATCH --job-name=mpi-cfd-sim
#SBATCH --nodes=16
#SBATCH --ntasks-per-node=48
#SBATCH --cpus-per-task=1
#SBATCH --mem=192G
#SBATCH --time=48:00:00
#SBATCH --partition=cpu-queue
#SBATCH --account=CFD_DEPT
#SBATCH --output=logs/mpi-%j.out

# MPI-based CFD simulation
module load openmpi/4.1.5
module load hdf5/1.14.0

# Set MPI environment
export OMPI_MCA_btl=^openib
export OMPI_MCA_pml=ucx
export UCX_NET_DEVICES=mlx5_0:1

# Run MPI application
mpirun -np 768 \
    --bind-to core \
    --map-by socket:PE=1 \
    ./fluent_solver \
    -input config/turbine.cfg \
    -output /results/simulation_${SLURM_JOB_ID}
