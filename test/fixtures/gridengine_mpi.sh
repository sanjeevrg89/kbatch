#!/bin/bash
#$ -N sge-mpi-simulation
#$ -pe mpi 768
#$ -l h_rt=48:00:00
#$ -l h_vmem=192G
#$ -q cpu.q
#$ -P CFD_PROJECT
#$ -o logs/sge_$JOB_ID.out
#$ -e logs/sge_$JOB_ID.err
#$ -cwd
#$ -V

# Grid Engine MPI simulation job
module load openmpi/4.1.5
module load hdf5/1.14.0

# Set MPI environment
export OMPI_MCA_btl=^openib
export OMPI_MCA_pml=ucx
export UCX_NET_DEVICES=mlx5_0:1

# Create hostfile from SGE
cat $PE_HOSTFILE | awk '{print $1}' > hostfile

# Run MPI application
mpirun -np 768 \
    --hostfile hostfile \
    --bind-to core \
    --map-by socket:PE=1 \
    ./fluent_solver \
    -input config/turbine.cfg \
    -output /results/simulation_${JOB_ID}
