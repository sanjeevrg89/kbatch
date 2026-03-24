# GCP Setup

Deploy HPC jobs to Google Cloud Platform using hpcparser and SkyPilot.

## Prerequisites

- A [Google Cloud account](https://cloud.google.com/)
- A GCP project with billing enabled
- [Google Cloud CLI (`gcloud`)](https://cloud.google.com/sdk/docs/install) installed

## Credential Configuration

### Step 1: Authenticate with gcloud

```bash
gcloud auth login
```

This opens a browser for OAuth authentication.

### Step 2: Set application default credentials

```bash
gcloud auth application-default login
```

SkyPilot uses application default credentials to provision resources.

### Step 3: Set your default project

```bash
gcloud config set project YOUR_PROJECT_ID
```

### Step 4: Enable required APIs

```bash
gcloud services enable compute.googleapis.com
gcloud services enable storage.googleapis.com
```

## Verify Setup

```bash
sky check
```

Expected output includes:

```
GCP: enabled
```

You can also verify GCP credentials directly:

```bash
gcloud auth list
gcloud config get-value project
```

## Example Deployment

Deploy a Slurm job script to GCP:

```bash
hpcparser deploy job.sh --infra gcp
```

Target a specific region:

```bash
hpcparser deploy job.sh --infra gcp/us-central1
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra gcp -o sky.yaml
```

## GPU Support

GCP offers these GPU accelerators:

| GPU | Zones | Use Case |
|-----|-------|----------|
| H100 (80GB) | us-central1, europe-west4 | Large-scale training |
| A100 (40GB / 80GB) | us-central1, us-east4, europe-west4 | Training |
| V100 (16GB) | us-central1, us-west1, europe-west4 | Training and inference |
| T4 (16GB) | Most zones | Inference, light training |
| L4 (24GB) | us-central1, us-east4 | Inference, fine-tuning |

GCP attaches GPUs to VMs rather than using fixed GPU instance types. SkyPilot handles this automatically when your HPC script requests GPUs.

## Troubleshooting

### "No enabled clouds" after `sky check`

- Run `gcloud auth application-default login` (not just `gcloud auth login`).
- Ensure a project is set: `gcloud config get-value project`.

### "Quota exceeded" on deploy

- GCP has per-region GPU quotas. Request increases in the GCP Console under IAM & Admin -> Quotas.
- Try a different region:
  ```bash
  hpcparser deploy job.sh --infra gcp/europe-west4
  ```

### "API not enabled" errors

- Enable the Compute Engine API:
  ```bash
  gcloud services enable compute.googleapis.com
  ```

### Billing not enabled

- Ensure billing is enabled for your project in the GCP Console under Billing.
