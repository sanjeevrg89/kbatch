#!/bin/bash
#SBATCH --job-name=constraint-test
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=16
#SBATCH --cpus-per-task=2
#SBATCH --mem=64G
#SBATCH --time=08:00:00
#SBATCH --partition=compute
#SBATCH --constraint=haswell&avx2
#SBATCH --output=constraint-test-%j.out
#SBATCH --error=constraint-test-%j.err

# Job with node constraints
# Requires nodes with specific CPU features

echo "Starting constrained job"
echo "Requires: haswell CPUs with AVX2 support"

# Display node features
echo "Running on constrained nodes"

# Run optimized code that requires AVX2
./optimized_compute \
    --vectorized \
    --input large_matrix.bin \
    --output results.bin

echo "Constraint test completed"
