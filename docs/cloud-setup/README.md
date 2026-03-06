# Cloud Provider Setup Guides

hpcparser uses [SkyPilot](https://skypilot.readthedocs.io/) for multi-cloud deployment. These guides explain how to configure credentials for each supported cloud provider so you can deploy HPC jobs with a single command.

## Supported Clouds

| Cloud | Identifier (`--infra` value) | Guide |
|-------|------------------------------|-------|
| Amazon Web Services | `aws` | [aws.md](aws.md) |
| Google Cloud Platform | `gcp` | [gcp.md](gcp.md) |
| Microsoft Azure | `azure` | [azure.md](azure.md) |
| Lambda Labs | `lambda` | [lambda.md](lambda.md) |
| CoreWeave | `coreweave` | [coreweave.md](coreweave.md) |
| RunPod | `runpod` | [runpod.md](runpod.md) |
| Kubernetes | `kubernetes` | [kubernetes.md](kubernetes.md) |
| IBM Cloud | `ibm` | [ibm.md](ibm.md) |
| Oracle Cloud Infrastructure | `oci` | [oci.md](oci.md) |

## Quick Start

### 1. Check configured clouds

Run `sky check` to see which clouds have valid credentials:

```bash
sky check
```

This will show a table of all supported clouds and whether credentials are configured.

### 2. Deploy to a cloud

Once credentials are configured, deploy an HPC job script to any cloud:

```bash
hpcparser deploy job.sh --infra aws
```

### 3. Target a specific region

Most clouds support region-level targeting:

```bash
hpcparser deploy job.sh --infra aws/us-east-1
hpcparser deploy job.sh --infra gcp/us-central1
hpcparser deploy job.sh --infra azure/eastus
```

### 4. Generate a Sky config without deploying

Use `sky-config` to produce a SkyPilot YAML without launching:

```bash
hpcparser sky-config job.sh --infra aws -o sky.yaml
```

## How It Works

1. **Parse** -- hpcparser reads your existing HPC job script (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler).
2. **Translate** -- Resource directives are mapped to cloud equivalents (CPUs, GPUs, memory, walltime).
3. **Deploy** -- SkyPilot provisions the cheapest matching instance on your target cloud and runs the job.

The `--infra` flag tells SkyPilot which cloud (and optionally which region) to target. Without `--infra`, SkyPilot picks the cheapest option across all configured clouds.
