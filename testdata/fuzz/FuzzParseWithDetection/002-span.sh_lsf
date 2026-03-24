#!/bin/bash
#BSUB -J span-test
#BSUB -n 32
#BSUB -R "span[hosts=1]"
#BSUB -R "rusage[mem=32768]"
#BSUB -W 04:00
#BSUB -q compute
#BSUB -o span-test.%J.out
#BSUB -e span-test.%J.err

# LSF job with span directives
# span[hosts=1] ensures all cores on single host

echo "Starting LSF span job"
echo "Job ID: $LSB_JOBID"
echo "Requested cores: 32 (all on single host)"

# Run multi-threaded application
./parallel_compute \
    --threads 32 \
    --input large_data.bin \
    --output results.bin

echo "Span job completed"
