# IBM Cloud Setup

Deploy HPC jobs to IBM Cloud using hpcparser and SkyPilot.

## Prerequisites

- An [IBM Cloud account](https://cloud.ibm.com/)
- An IAM API key

## Credential Configuration

### Step 1: Create an IAM API key

1. Log in to the [IBM Cloud console](https://cloud.ibm.com/).
2. Navigate to **Manage** -> **Access (IAM)** -> **API keys**.
3. Click **Create an IBM Cloud API key**.
4. Name it (e.g., `skypilot-key`) and copy the key value.

### Step 2: Find your resource group ID

```bash
# If you have the IBM Cloud CLI installed:
ibmcloud resource groups
```

Or find it in the IBM Cloud console under **Manage** -> **Account** -> **Resource groups**.

### Step 3: Create credentials file

Create `~/.ibm/credentials.yaml`:

```yaml
iam_api_key: your_iam_api_key_here
resource_group_id: your_resource_group_id_here
```

Set appropriate permissions on the file:

```bash
chmod 600 ~/.ibm/credentials.yaml
```

## Verify Setup

```bash
sky check
```

Expected output includes:

```
IBM: enabled
```

## Example Deployment

Deploy a Slurm job script to IBM Cloud:

```bash
hpcparser deploy job.sh --infra ibm
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra ibm -o sky.yaml
```

## GPU Support

IBM Cloud offers GPU instances, though availability is more limited than hyperscalers:

| Profile | GPU | Notes |
|---------|-----|-------|
| `gx2` | V100 (16GB) | General GPU workloads |
| `gx3` | A100 (80GB) | Training workloads |

Check the [IBM Cloud catalog](https://cloud.ibm.com/catalog) for current GPU instance availability in your target region.

## Troubleshooting

### "No enabled clouds" after `sky check`

- Verify `~/.ibm/credentials.yaml` exists and contains valid values.
- Ensure the IAM API key has not been revoked.

### "Insufficient permissions" errors

- Your IAM API key needs permissions for VPC Infrastructure Services. Assign the **Editor** or **Administrator** role for VPC Infrastructure in IAM.

### Region availability

- Not all instance types are available in all regions. Check IBM Cloud availability by region in the catalog.

### Credential file format errors

- Ensure `~/.ibm/credentials.yaml` is valid YAML. The keys must be exactly `iam_api_key` and `resource_group_id`.
