#!/bin/bash
#SBATCH --job-name=data-pipeline
#SBATCH --nodes=4
#SBATCH --ntasks=32
#SBATCH --cpus-per-task=4
#SBATCH --mem=128G
#SBATCH --time=04:00:00
#SBATCH --partition=data

module load spark/3.5.0

spark-submit \
    --master yarn \
    --deploy-mode cluster \
    --num-executors 32 \
    --executor-cores 4 \
    --executor-memory 16g \
    etl_pipeline.py \
    --input s3://data-lake/raw/ \
    --output s3://data-lake/processed/
