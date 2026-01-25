#!/bin/bash
#SBATCH --job-name=spark-etl
#SBATCH --nodes=10
#SBATCH --cpus-per-task=32
#SBATCH --mem=512G
#SBATCH --time=6:00:00
#SBATCH --partition=data-queue
#SBATCH --account=DATA_ENG
#SBATCH --output=logs/spark-%j.out

# Spark ETL job
export SPARK_HOME=/opt/spark
export JAVA_HOME=/usr/lib/jvm/java-11

# Spark configuration
spark-submit \
    --master yarn \
    --deploy-mode cluster \
    --num-executors 80 \
    --executor-cores 4 \
    --executor-memory 24G \
    --driver-memory 16G \
    --conf spark.dynamicAllocation.enabled=false \
    --conf spark.sql.shuffle.partitions=1000 \
    --class com.company.ETLPipeline \
    /app/etl-pipeline.jar \
    --input s3://data-lake/raw/ \
    --output s3://data-lake/processed/ \
    --date 2025-10-07
