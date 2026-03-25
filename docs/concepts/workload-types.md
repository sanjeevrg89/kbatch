# Kubernetes Workload Types

Taksha generates 12 Kubernetes workload types. The workload type is auto-detected from the script body, or you can override it with `--type`.

## Supported Types

| Type | K8s CRD | Operator Required | Trigger Patterns |
|------|---------|-------------------|------------------|
| `pytorchjob` | `PyTorchJob` | [Kubeflow Training Operator](https://github.com/kubeflow/training-operator) | `torch.distributed`, `torchrun`, `pytorch` |
| `tfjob` | `TFJob` | [Kubeflow Training Operator](https://github.com/kubeflow/training-operator) | `tensorflow`, `tf.distribute` |
| `jaxjob` | `JAXJob` | [Kubeflow Training Operator](https://github.com/kubeflow/training-operator) | `jax`, `flax`, `optax` |
| `xgboostjob` | `XGBoostJob` | [Kubeflow Training Operator](https://github.com/kubeflow/training-operator) | `xgboost`, `xgb.train` |
| `mpijob` | `MPIJob` | [MPI Operator](https://github.com/kubeflow/mpi-operator) | `mpirun`, `mpiexec`, `horovod`, `srun` with MPI |
| `rayjob` | `RayJob` | [KubeRay](https://github.com/ray-project/kuberay) | `ray.init`, `ray.train`, `ray submit` |
| `rayservice` | `RayService` | [KubeRay](https://github.com/ray-project/kuberay) | `ray.serve`, `serve.run` |
| `daskjob` | `DaskJob` | [Dask Operator](https://github.com/dask/dask-kubernetes) | `dask.distributed`, `dask.array` |
| `sparkjob` | `SparkApplication` | [Spark Operator](https://github.com/kubeflow/spark-operator) | `spark-submit`, `pyspark` |
| `vllm` | `Deployment` | None (standard K8s) | `vllm`, `vllm.entrypoints` |
| `kserve` | `InferenceService` | [KServe](https://github.com/kserve/kserve) | `kserve`, inference serving patterns |
| `job` | `Job` | None (standard K8s) | Fallback when no framework detected |

## Usage

Auto-detect (recommended):

```bash
taksha k8s train.sh
```

Force a specific type:

```bash
taksha k8s train.sh --type pytorchjob
taksha k8s inference.sh --type vllm
taksha k8s batch.sh --type job
```

Dry-run to see detection reasoning:

```bash
taksha k8s train.sh --dry-run
```

Output:

```
--- Detection Summary ---
Source file:      train.sh
Source scheduler: slurm
Workload type:    pytorchjob (detected: torch.distributed in script body)
K8s resource:     PyTorchJob
Namespace:        default
-------------------------
```

## Examples

### PyTorchJob

```bash
# Input: Slurm script with torch.distributed
cat > pytorch-train.sh << 'EOF'
#!/bin/bash
#SBATCH --job-name=bert-finetune
#SBATCH --nodes=4
#SBATCH --gres=gpu:A100:8
#SBATCH --mem=256G

torchrun --nproc_per_node=8 train.py --model bert-large
EOF

taksha k8s pytorch-train.sh
```

### MPIJob

```bash
# Input: PBS script with mpirun
cat > mpi-sim.sh << 'EOF'
#!/bin/bash
#PBS -N fluid-sim
#PBS -l select=16:ncpus=32:mem=128gb
#PBS -l walltime=24:00:00

mpirun -np 512 ./fluidsim --input mesh.h5
EOF

taksha k8s mpi-sim.sh
```

### RayJob

```bash
# Input: LSF script with Ray
cat > ray-tune.sh << 'EOF'
#!/bin/bash
#BSUB -J hparam-search
#BSUB -n 64
#BSUB -R "span[ptile=8]"

python -c "import ray; ray.init(); ray.train.run(config)"
EOF

taksha k8s ray-tune.sh
```

### Plain Job (fallback)

```bash
# Input: any script without framework-specific patterns
taksha k8s batch.sh --type job
```

## Operator Installation

Before applying generated manifests, install the required operator in your cluster:

```bash
# Kubeflow Training Operator (PyTorchJob, TFJob, JAXJob, XGBoostJob)
kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone"

# MPI Operator
kubectl apply -f https://raw.githubusercontent.com/kubeflow/mpi-operator/master/deploy/v2beta1/mpi-operator.yaml

# KubeRay (RayJob, RayService)
helm install kuberay-operator kuberay/kuberay-operator

# Dask Operator
helm install dask-operator dask/dask-kubernetes-operator

# Spark Operator
helm install spark-operator spark-operator/spark-operator

# KServe
kubectl apply -f https://github.com/kserve/kserve/releases/latest/download/kserve.yaml
```

## Detection Priority

Taksha resolves the workload type in this order:

1. `--type` flag (user override, always wins)
2. `Extensions["workloadType"]` in the IR (set by some parsers, e.g., HTCondor)
3. Script body pattern matching (imports, commands, framework keywords)
4. `job` (fallback to plain Kubernetes Job)
