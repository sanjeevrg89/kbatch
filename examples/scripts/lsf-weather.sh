#!/bin/bash
#BSUB -J weather-forecast
#BSUB -n 128
#BSUB -R "span[ptile=32]"
#BSUB -R "rusage[mem=4096]"
#BSUB -W 12:00
#BSUB -q hpc
#BSUB -o weather-%J.out
#BSUB -e weather-%J.err

module load wrf/4.5
module load openmpi/4.1.6

cd $LS_SUBCWD

mpirun -np 128 wrf.exe
