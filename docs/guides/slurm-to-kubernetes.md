# Slurm to Kubernetes Migration Guide

You have Slurm scripts. You need them running on Kubernetes. This guide walks through the most common migration paths.

## The One-Liner

```bash
taksha k8s job.sh | kubectl apply -f -
```

That is the entire workflow. Taksha parses your Slurm script, detects the framework, and generates the correct K8s manifest.

## Before/After: PyTorch Training

**Slurm (before)**:

```bash
#!/bin/bash
#SBATCH --job-name=bert-finetune
#SBATCH --nodes=4
#SBATCH --gres=gpu:A100:8
#SBATCH --cpus-per-task=8
#SBATCH --mem=256G
#SBATCH --time=12:00:00
#SBATCH --partition=gpu
#SBATCH --output=train-%j.out

module load cuda/12.0
torchrun --nproc_per_node=8 train.py --model bert-large --lr 1e-5
```

**Kubernetes (after)**:

```bash
taksha k8s train.sh -o pytorchjob.yaml
```

Generates a `PyTorchJob` with 4 worker replicas, 8 GPUs per worker, resource limits matching the `#SBATCH` directives, and the `torchrun` command.

```bash
kubectl apply -f pytorchjob.yaml
kubectl get pytorchjobs
```

## Before/After: MPI Simulation

**Slurm (before)**:

```bash
#!/bin/bash
#SBATCH --job-name=cfd-sim
#SBATCH --nodes=16
#SBATCH --ntasks-per-node=32
#SBATCH --mem=128G
#SBATCH --time=48:00:00

srun ./openfoam -parallel -np 512
```

**Kubernetes (after)**:

```bash
taksha k8s cfd.sh --type mpijob -o mpijob.yaml
kubectl apply -f mpijob.yaml
```

The `--type mpijob` override is useful here because `srun` alone could be ambiguous. With explicit MPI patterns like `mpirun`, the type is auto-detected.

## Before/After: Batch Job

**Slurm (before)**:

```bash
#!/bin/bash
#SBATCH --job-name=data-prep
#SBATCH --cpus-per-task=16
#SBATCH --mem=32G
#SBATCH --time=02:00:00

python preprocess.py --input raw/ --output processed/
```

**Kubernetes (after)**:

```bash
taksha k8s preprocess.sh -o job.yaml
kubectl apply -f job.yaml
```

No framework detected, so Taksha generates a plain Kubernetes `Job`.

## Resource Mapping

| Slurm Directive | K8s Equivalent |
|----------------|----------------|
| `--nodes=N` | `replicas: N` (for distributed workloads) |
| `--gres=gpu:TYPE:N` | `nvidia.com/gpu: N` + `nodeSelector` for TYPE |
| `--cpus-per-task=N` | `resources.requests.cpu: N` |
| `--mem=XG` | `resources.requests.memory: XG` |
| `--time=HH:MM:SS` | `activeDeadlineSeconds` |
| `--job-name=X` | `metadata.name: X` |
| `--partition=X` | (mapped to namespace or nodeSelector) |
| `--output=X` | (not applicable; use `kubectl logs`) |

## Environment Variable Mapping

Slurm injects runtime variables that do not exist in Kubernetes. Taksha detects these in your script body and warns you.

```bash
taksha envvar lookup SLURM_JOB_ID --target pbs
```

Common mappings:

| Slurm Variable | K8s Alternative |
|---------------|-----------------|
| `$SLURM_JOB_ID` | Downward API: `metadata.name` |
| `$SLURM_NODELIST` | Pod hostname / headless service DNS |
| `$SLURM_NTASKS` | Replica count from spec |
| `$SLURM_GPUS_ON_NODE` | `nvidia.com/gpu` resource limit |
| `$SLURM_CPUS_ON_NODE` | CPU resource limit |

To see all detected variables in your script:

```bash
taksha parse job.sh --format json | jq '.detected_vars'
```

## Common Gotchas

**1. `module load` does not exist on K8s.**
Replace `module load cuda/12.0` with the correct container image. Taksha preserves the command in the script body but cannot resolve modules.

**2. `srun` is Slurm-specific.**
For K8s, the entrypoint command runs directly. Distributed frameworks handle process launching (e.g., `torchrun` for PyTorch, `mpirun` for MPI).

**3. Shared filesystems are not automatic.**
Slurm clusters typically share `/home` and `/scratch` via NFS or Lustre. On K8s, you need PersistentVolumeClaims or mount a shared filesystem.

**4. Array jobs become indexed Jobs.**
`#SBATCH --array=1-100` does not have a direct K8s equivalent across all workload types. Use the plain `Job` type with `completions` and `parallelism` for array-like behavior.

**5. Job dependencies need a workflow engine.**
`#SBATCH --dependency=afterok:12345` has no K8s equivalent. Use Argo Workflows, Tekton, or another DAG executor for job chaining.

## Namespace Control

```bash
taksha k8s job.sh --namespace ml-training
```

## Dry-Run

See the detection summary without generating YAML:

```bash
taksha k8s job.sh --dry-run
```

## Next Steps

- [Workload Types](../concepts/workload-types.md) -- all 12 K8s output types and their operators
- [CLI Reference](../reference/cli.md) -- full `taksha k8s` flag reference
- [Cloud Deployment](cloud-deployment.md) -- deploy to AWS/GCP/Azure via SkyPilot
