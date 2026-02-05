#!/bin/bash
#SBATCH --job-name=gpu-test
#SBATCH --nodes=1
#SBATCH --gres=gpu:2
#SBATCH --cpus-per-gpu=4
#SBATCH --mem-per-gpu=16G
#SBATCH --time=00:15:00
#SBATCH --partition=gpu

echo "Starting GPU job"
echo "GPUs: $SLURM_JOB_GPUS"
echo "GPU count: $SLURM_JOB_NUM_GPUS"

# Check GPU availability
nvidia-smi

# Simple GPU test
echo "Testing GPU access"
python3 -c "import torch; print(f'CUDA available: {torch.cuda.is_available()}'); print(f'GPU count: {torch.cuda.device_count()}')" 2>/dev/null || echo "PyTorch not available, skipping GPU test"

echo "GPU job completed"
exit 0
