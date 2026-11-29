# Example Scripts

Real-world HPC job scripts for demonstrating kbatch's capabilities. Each script
is a valid Slurm, PBS, or LSF submission script that kbatch can parse, analyze,
translate, and deploy.

## Scripts

| Script | Scheduler | Framework | K8s Target | GPUs |
|---|---|---|---|---|
| [llama-finetune.sh](llama-finetune.sh) | Slurm | PyTorch (torchrun) | `PyTorchJob` | 32x A100 |
| [openfoam-sim.sh](openfoam-sim.sh) | Slurm | MPI (OpenFOAM) | `MPIJob` | none (CPU) |
| [vllm-serve.sh](vllm-serve.sh) | Slurm | vLLM inference | `Deployment` | 4x H100 |
| [ray-train.sh](ray-train.sh) | Slurm | Ray Train | `PyTorchJob` | 16x A100 |
| [tensorflow-multi.sh](tensorflow-multi.sh) | Slurm | TensorFlow | `TFJob` | 16x A100 |
| [spark-etl.sh](spark-etl.sh) | Slurm | Spark | `SparkApplication` | none (CPU) |
| [insecure-train.sh](insecure-train.sh) | Slurm | Generic | `Job` | 2x V100 |
| [pbs-gromacs.sh](pbs-gromacs.sh) | PBS | MPI (GROMACS) | `MPIJob` | none (CPU) |
| [lsf-weather.sh](lsf-weather.sh) | LSF | MPI (WRF) | `MPIJob` | none (CPU) |

## Try It

### Detect scheduler

```bash
kbatch detect examples/scripts/llama-finetune.sh
# {"scheduler": "slurm", "confidence": 0.95}

kbatch detect examples/scripts/pbs-gromacs.sh
# {"scheduler": "pbs", "confidence": 0.95}

kbatch detect examples/scripts/lsf-weather.sh
# {"scheduler": "lsf", "confidence": 0.95}
```

### Parse to JSON

```bash
kbatch parse examples/scripts/llama-finetune.sh --format json
```

### Generate Kubernetes manifests

```bash
# PyTorch distributed training -> PyTorchJob
kbatch k8s examples/scripts/llama-finetune.sh

# MPI simulation -> MPIJob
kbatch k8s examples/scripts/openfoam-sim.sh

# vLLM inference -> Deployment
kbatch k8s examples/scripts/vllm-serve.sh

# Spark ETL -> SparkApplication
kbatch k8s examples/scripts/spark-etl.sh

# TensorFlow multi-worker -> TFJob
kbatch k8s examples/scripts/tensorflow-multi.sh
```

### Run intelligence analysis

```bash
# Full 9-module report on LLaMA fine-tuning
kbatch intelligence examples/scripts/llama-finetune.sh

# Security scan on intentionally insecure script (score: 35/100)
kbatch intelligence examples/scripts/insecure-train.sh --modules security

# Cost comparison only
kbatch intelligence examples/scripts/llama-finetune.sh --modules cost
```

### Cross-scheduler conversion

```bash
# Slurm -> PBS
kbatch convert --to pbs examples/scripts/llama-finetune.sh

# Slurm -> LSF
kbatch convert --to lsf examples/scripts/openfoam-sim.sh

# PBS -> Slurm
kbatch convert --to slurm examples/scripts/pbs-gromacs.sh
```

### Environment variable mapping

```bash
kbatch envvar lookup SLURM_JOB_ID
kbatch envvar lookup PBS_JOBID
kbatch envvar list --scheduler slurm
```

### Cloud deployment (SkyPilot)

```bash
# Generate SkyPilot YAML
kbatch sky-config examples/scripts/llama-finetune.sh

# Deploy directly (requires SkyPilot installed)
kbatch deploy examples/scripts/llama-finetune.sh --dry-run
```

### Apply directly to Kubernetes

```bash
# Dry run (shows manifest + kubectl dry-run)
kbatch apply examples/scripts/llama-finetune.sh --dry-run

# Deploy to a specific namespace
kbatch apply examples/scripts/llama-finetune.sh --namespace ml --wait
```

## The insecure-train.sh Script

This script intentionally contains security issues for demonstrating the
security scanner:

```bash
$ kbatch intelligence examples/scripts/insecure-train.sh --modules security

  --- 3. SECURITY SCAN ---
  Score:           35/100
  Findings:        5
    [HIGH] pip install with --trusted-host disables TLS verification
    [HIGH] pip install without version pinning
    [HIGH] Use of sudo detected
    [MEDIUM] curl to HTTP (unencrypted) URL
    [MEDIUM] Use of exec() detected; potential code injection risk
```

Do not use this script in production. It exists solely as a security scanner
test fixture.
