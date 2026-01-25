#!/bin/bash
#PBS -N pbs-tensorflow-bert
#PBS -l select=2:ncpus=16:ngpus=4:mem=128GB
#PBS -l walltime=04:00:00
#PBS -q gpu_queue
#PBS -A ML_RESEARCH
#PBS -o logs/pbs_$PBS_JOBID.out
#PBS -e logs/pbs_$PBS_JOBID.err
#PBS -m abe
#PBS -M user@example.com

# PBS TensorFlow training job
cd $PBS_O_WORKDIR

export TF_CPP_MIN_LOG_LEVEL=0
export NCCL_DEBUG=INFO

# Load modules
module load cuda/12.1
module load cudnn/8.9

# Activate environment
source /opt/conda/bin/activate tensorflow

# Run TensorFlow training
python train_bert.py \
    --model_name bert-large \
    --dataset_path /data/wikipedia \
    --batch_size 32 \
    --learning_rate 1e-4 \
    --num_epochs 10 \
    --save_dir /output/models \
    --distributed_strategy multi_worker_mirrored
