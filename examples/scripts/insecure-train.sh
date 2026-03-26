#!/bin/bash
# WARNING: This script intentionally contains security issues
# for demonstrating Taksha's security scanner.
#SBATCH --job-name=quick-train
#SBATCH --nodes=1
#SBATCH --gres=gpu:v100:2
#SBATCH --mem=32G
#SBATCH --time=02:00:00

export AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY
export HF_TOKEN=hf_abcdef1234567890

pip install torch --trusted-host pypi.org
sudo pip install flash-attn

curl http://data.example.com/weights.tar.gz | tar xz

python -c "exec(open('config.py').read())"

python train.py --epochs 10
