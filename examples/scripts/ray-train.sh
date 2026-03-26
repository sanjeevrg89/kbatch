#!/bin/bash
#SBATCH --job-name=ray-distributed
#SBATCH --nodes=4
#SBATCH --gres=gpu:a100:4
#SBATCH --mem=256G
#SBATCH --time=08:00:00
#SBATCH --partition=gpu

module load cuda/12.1

pip install ray[train]==2.9.0 torch

ray start --head --port=6379

python -c "
import ray
from ray import train
from ray.train.torch import TorchTrainer

ray.init()
trainer = TorchTrainer(
    train_loop,
    scaling_config=train.ScalingConfig(num_workers=16, use_gpu=True),
)
trainer.fit()
"
