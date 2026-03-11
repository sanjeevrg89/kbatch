#!/bin/bash
#SBATCH --job-name=test-broken
#SBATCH --nodes=abc
#SBATCH --cpus-per-task=xyz
#SBATCH --partition=gpu
#SBATCH --time=25:00:00
#SBATCH --mem=4G
#SBATCH --gres=gpu:badvalue:notanumber

echo "Hello from broken values test"
