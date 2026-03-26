#!/bin/bash
#SBATCH --job-name=tf-resnet
#SBATCH --nodes=2
#SBATCH --gres=gpu:a100:8
#SBATCH --mem=256G
#SBATCH --time=06:00:00
#SBATCH --partition=gpu

module load cuda/12.1

pip install tensorflow==2.16.0

python -c "
import tensorflow as tf

strategy = tf.distribute.MultiWorkerMirroredStrategy()
with strategy.scope():
    model = tf.keras.applications.ResNet50()
    model.compile(optimizer='adam', loss='sparse_categorical_crossentropy')
    model.fit(dataset, epochs=100)
"
