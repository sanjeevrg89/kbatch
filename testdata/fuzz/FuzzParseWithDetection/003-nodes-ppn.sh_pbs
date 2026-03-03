#!/bin/bash
#PBS -N nodes-ppn-test
#PBS -l nodes=4:ppn=32
#PBS -l mem=64gb
#PBS -l walltime=12:00:00
#PBS -q batch
#PBS -o nodes-ppn-test.out
#PBS -e nodes-ppn-test.err

# Classic PBS nodes:ppn syntax
# Traditional Torque/PBS syntax for multi-node jobs

echo "Starting classic PBS job"
echo "Job ID: $PBS_JOBID"
echo "Nodes: $PBS_NUM_NODES"
echo "PPN: $PBS_NUM_PPN"

# Classic syntax: 4 nodes, 32 processors per node
# Total: 128 processors

module load openmpi

# Run distributed job
mpiexec -machinefile $PBS_NODEFILE -np 128 ./simulation

echo "Classic PBS job completed"
