# Azure Setup

Deploy HPC jobs to Microsoft Azure using hpcparser and SkyPilot.

## Prerequisites

- An [Azure account](https://azure.microsoft.com/) with an active subscription
- [Azure CLI (`az`)](https://learn.microsoft.com/en-us/cli/azure/install-azure-cli) installed

## Credential Configuration

### Step 1: Log in with Azure CLI

```bash
az login
```

This opens a browser for authentication. After login, the CLI displays your subscriptions.

### Step 2: Set your default subscription (if you have multiple)

```bash
az account set --subscription YOUR_SUBSCRIPTION_ID
```

### Step 3: Verify your subscription

```bash
az account show
```

SkyPilot uses the default subscription configured in the Azure CLI.

## Verify Setup

```bash
sky check
```

Expected output includes:

```
Azure: enabled
```

You can also verify Azure credentials directly:

```bash
az account show --output table
```

## Example Deployment

Deploy a Slurm job script to Azure:

```bash
hpcparser deploy job.sh --infra azure
```

Target a specific region:

```bash
hpcparser deploy job.sh --infra azure/eastus
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra azure -o sky.yaml
```

## GPU Support

Azure offers GPU VMs through the NC and ND series:

| VM Series | GPU | Use Case |
|-----------|-----|----------|
| `ND A100 v4` | A100 (80GB) | Large-scale training |
| `NC A100 v4` | A100 (80GB) | Training |
| `NC v3` | V100 (16GB) | Training and inference |
| `NC T4 v3` | T4 (16GB) | Inference, light training |
| `ND H100 v5` | H100 (80GB) | Large-scale training |

When your HPC script requests GPUs, SkyPilot maps the request to the appropriate Azure VM series.

## Troubleshooting

### "No enabled clouds" after `sky check`

- Run `az login` and ensure a subscription is active.
- Check that `az account show` returns a valid subscription.

### "OperationNotAllowed" or quota errors

- Azure has per-region, per-VM-family quotas. Request increases in the Azure Portal under Subscriptions -> Usage + quotas.
- GPU quotas are often zero by default for new subscriptions. You must request an increase before deploying GPU workloads.

### Region availability

- Not all VM sizes are available in all regions. If deployment fails, try a different region:
  ```bash
  hpcparser deploy job.sh --infra azure/westus2
  ```

### "AuthorizationFailed" errors

- Your account needs Contributor or Owner role on the subscription. Check your role assignments in the Azure Portal under Subscriptions -> Access control (IAM).
