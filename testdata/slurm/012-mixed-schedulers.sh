#!/bin/bash
#SBATCH --job-name=mixed-test
#SBATCH --nodes=2
#PBS -l nodes=4
#SBATCH --time=1:00:00
#BSUB -q batch

srun hostname
