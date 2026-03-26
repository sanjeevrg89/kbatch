#!/bin/bash
#PBS -N protein-fold
#PBS -l select=16:ncpus=32:mpiprocs=32:mem=64gb
#PBS -l walltime=48:00:00
#PBS -q long
#PBS -o protein-fold.out
#PBS -e protein-fold.err

module load gromacs/2024.1
module load openmpi/4.1.6

cd $PBS_O_WORKDIR

mpirun -np 512 gmx_mpi mdrun \
    -s topol.tpr \
    -deffnm production \
    -ntomp 1 \
    -npme 64 \
    -maxh 47.5
