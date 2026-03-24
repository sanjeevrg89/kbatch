# Lambda Labs Setup

Deploy HPC jobs to Lambda Labs using hpcparser and SkyPilot.

## Prerequisites

- A [Lambda Labs account](https://lambdalabs.com/)
- An API key from the Lambda dashboard

## Credential Configuration

### Step 1: Get your API key

1. Log in to the [Lambda Cloud dashboard](https://cloud.lambdalabs.com/).
2. Navigate to **API Keys** in the left sidebar.
3. Click **Generate API Key** and copy the key.

### Step 2: Set the environment variable

```bash
export LAMBDA_API_KEY=your_api_key_here
```

To persist across sessions, add this to your shell profile (`~/.bashrc`, `~/.zshrc`, etc.):

```bash
echo 'export LAMBDA_API_KEY=your_api_key_here' >> ~/.bashrc
```

## Verify Setup

```bash
sky check
```

Expected output includes:

```
Lambda: enabled
```

## Example Deployment

Deploy a Slurm job script to Lambda Labs:

```bash
hpcparser deploy job.sh --infra lambda
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra lambda -o sky.yaml
```

## GPU Support

Lambda Labs specializes in GPU cloud computing. All instances include GPUs:

| GPU | VRAM | Notes |
|-----|------|-------|
| H100 (80GB) | 80GB | Flagship training GPU |
| A100 (40GB) | 40GB | Standard training GPU |
| A100 (80GB) | 80GB | High-memory training |
| A10 (24GB) | 24GB | Inference and fine-tuning |

Lambda typically offers competitive GPU pricing compared to hyperscalers. Availability varies by GPU type and demand.

## Troubleshooting

### "No enabled clouds" after `sky check`

- Verify `LAMBDA_API_KEY` is set: `echo $LAMBDA_API_KEY`.
- Ensure the key is valid and not expired in the Lambda dashboard.

### "No available instances" on deploy

- Lambda has limited capacity and popular GPU types sell out frequently. Retry later or try a different GPU type.

### API key not persisting

- Environment variables set with `export` only last for the current shell session. Add the export to your shell profile file.
