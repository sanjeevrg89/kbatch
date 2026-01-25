#!/bin/bash
#SBATCH --job-name=local-test
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=4
#SBATCH --cpus-per-task=8
#SBATCH --gres=gpu:4
#SBATCH --mem=64G
#SBATCH --time=02:00:00
#SBATCH --partition=gpu
#SBATCH --account=research

echo "Starting local test job"
echo "This is a test to validate QuantumHPC parsing"

# Simulate PyTorch training
python train.py --epochs 100 --batch-size 64

echo "Job complete"
