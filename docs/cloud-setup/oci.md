# Oracle Cloud Infrastructure (OCI) Setup

Deploy HPC jobs to Oracle Cloud Infrastructure using hpcparser and SkyPilot.

## Prerequisites

- An [OCI account](https://www.oracle.com/cloud/)
- [OCI CLI](https://docs.oracle.com/en-us/iaas/Content/API/SDKDocs/cliinstall.htm) installed

## Credential Configuration

### Step 1: Configure OCI CLI

```bash
oci setup config
```

This interactive command creates `~/.oci/config` and prompts for:

- **User OCID** -- found in OCI Console -> Profile -> User settings
- **Tenancy OCID** -- found in OCI Console -> Profile -> Tenancy
- **Region** -- e.g., `us-ashburn-1`
- **API signing key** -- the wizard can generate one for you

### Step 2: Upload your API key

If the CLI generated a new key pair, upload the public key:

1. Go to OCI Console -> Profile -> User settings -> API Keys.
2. Click **Add API Key** and upload the public key file (default: `~/.oci/oci_api_key_public.pem`).

### Step 3: Verify CLI configuration

```bash
oci iam region list --output table
```

This should return a list of OCI regions without errors.

## Verify Setup

```bash
sky check
```

Expected output includes:

```
OCI: enabled
```

## Example Deployment

Deploy a Slurm job script to OCI:

```bash
hpcparser deploy job.sh --infra oci
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra oci -o sky.yaml
```

## GPU Support

OCI offers GPU instances through Bare Metal (BM) and Virtual Machine (VM) shapes:

| Shape | GPU | Notes |
|-------|-----|-------|
| `BM.GPU.A100-v2.8` | 8x A100 (80GB) | Bare metal, 8-GPU node |
| `BM.GPU4.8` | 8x A100 (40GB) | Bare metal, 8-GPU node |
| `VM.GPU.A10.1` | 1x A10 (24GB) | Virtual machine |
| `BM.GPU3.8` | 8x V100 (16GB) | Bare metal, 8-GPU node |

OCI is known for competitive GPU pricing and availability, particularly for A100 instances.

## Troubleshooting

### "No enabled clouds" after `sky check`

- Verify `~/.oci/config` exists and is properly formatted.
- Test OCI CLI: `oci iam region list`.

### "NotAuthenticated" errors

- Your API key may not be uploaded. Check OCI Console -> Profile -> API Keys.
- Verify the key fingerprint in `~/.oci/config` matches the uploaded key.

### "LimitExceeded" on deploy

- OCI has per-tenancy service limits. Request increases in the OCI Console under Governance -> Limits, Quotas, and Usage.

### Region availability

- GPU shapes are not available in all regions. Check the [OCI regions and availability domains](https://docs.oracle.com/en-us/iaas/Content/General/Concepts/regions.htm) documentation.

### Config file format

The `~/.oci/config` file should look like:

```ini
[DEFAULT]
user=ocid1.user.oc1..aaaaaa...
fingerprint=aa:bb:cc:dd:ee:ff:00:11:22:33:44:55:66:77:88:99
tenancy=ocid1.tenancy.oc1..aaaaaa...
region=us-ashburn-1
key_file=~/.oci/oci_api_key.pem
```
