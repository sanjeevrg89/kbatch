#!/bin/bash
#SBATCH --job-name=cavity-sim
#SBATCH --nodes=8
#SBATCH --ntasks=256
#SBATCH --ntasks-per-node=32
#SBATCH --cpus-per-task=2
#SBATCH --mem=128G
#SBATCH --time=12:00:00
#SBATCH --partition=compute

module load openfoam/2312
module load openmpi/4.1.6

cd $SLURM_SUBMIT_DIR

# Decompose mesh for parallel run
decomposePar -force

# Run OpenFOAM solver
mpirun -np 256 simpleFoam -parallel

# Reconstruct results
reconstructPar
