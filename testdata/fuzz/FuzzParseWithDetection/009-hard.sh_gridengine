#!/bin/bash
#$ -N hard-resource-test
#$ -l h_vmem=32G
#$ -l h_rt=08:00:00
#$ -l h_cpu=08:00:00
#$ -l h_data=16G
#$ -l arch=x86_64
#$ -l node_type=compute
#$ -q compute.q
#$ -hard
#$ -cwd
#$ -j y
#$ -o hard-resource-test.$JOB_ID.out

# Grid Engine job with hard resource requests
# Uses multiple hard resource requirements

echo "Starting Grid Engine hard resource test job"
echo "Job ID: $JOB_ID"

# Display requested resources
echo "Memory: 32G"
echo "Runtime: 8 hours"
echo "CPU time: 8 hours"
echo "Data: 16G"
echo "Architecture: x86_64"
echo "Node type: compute"

# Run resource-intensive workload
./intensive_compute \
    --memory 32G \
    --threads 8 \
    --input large_dataset.bin

echo "Hard resource test completed"
