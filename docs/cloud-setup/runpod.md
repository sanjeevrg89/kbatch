# RunPod Setup

Deploy HPC jobs to RunPod using hpcparser and SkyPilot.

## Prerequisites

- A [RunPod account](https://www.runpod.io/)
- An API key from the RunPod dashboard

## Credential Configuration

### Step 1: Get your API key

1. Log in to the [RunPod dashboard](https://www.runpod.io/console/).
2. Navigate to **Settings** -> **API Keys**.
3. Click **Create API Key** and copy the key.

### Step 2: Set the environment variable

```bash
export RUNPOD_API_KEY=your_api_key_here
```

To persist across sessions, add this to your shell profile (`~/.bashrc`, `~/.zshrc`, etc.):

```bash
echo 'export RUNPOD_API_KEY=your_api_key_here' >> ~/.bashrc
```

## Verify Setup

```bash
sky check
```

Expected output includes:

```
RunPod: enabled
```

## Example Deployment

Deploy a Slurm job script to RunPod:

```bash
hpcparser deploy job.sh --infra runpod
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra runpod -o sky.yaml
```

## GPU Support

RunPod focuses on GPU cloud computing with competitive pricing:

| GPU | VRAM | Notes |
|-----|------|-------|
| H100 (80GB) | 80GB | Flagship training |
| A100 (80GB) | 80GB | Standard training |
| RTX 4090 (24GB) | 24GB | Cost-effective training |
| RTX 3090 (24GB) | 24GB | Budget training and inference |
| RTX A6000 (48GB) | 48GB | Professional workloads |

RunPod offers both "Community Cloud" (cheaper, shared infrastructure) and "Secure Cloud" (dedicated, higher reliability) tiers.

## Troubleshooting

### "No enabled clouds" after `sky check`

- Verify `RUNPOD_API_KEY` is set: `echo $RUNPOD_API_KEY`.
- Ensure the key is valid in the RunPod dashboard.

### "No available machines" on deploy

- RunPod availability depends on demand. Popular GPU types (H100, A100) may be temporarily unavailable. Retry later or select a different GPU type.

### API key not persisting

- Environment variables set with `export` only last for the current shell session. Add the export to your shell profile file.

### Slow instance startup

- RunPod instances may take a few minutes to provision, especially for less common GPU types. This is normal behavior.
