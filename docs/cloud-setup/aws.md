# AWS Setup

Deploy HPC jobs to Amazon Web Services using hpcparser and SkyPilot.

## Prerequisites

- An [AWS account](https://aws.amazon.com/)
- [AWS CLI v2](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html) installed

## Credential Configuration

### Option A: AWS CLI (recommended)

```bash
aws configure
```

You will be prompted for:

- **AWS Access Key ID** -- from IAM console -> Users -> Security credentials
- **AWS Secret Access Key** -- shown once when creating the access key
- **Default region** -- e.g., `us-east-1`
- **Default output format** -- `json`

### Option B: Credentials file

Create or edit `~/.aws/credentials`:

```ini
[default]
aws_access_key_id = AKIAIOSFODNN7EXAMPLE
aws_secret_access_key = wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY
```

And `~/.aws/config`:

```ini
[default]
region = us-east-1
output = json
```

### Option C: Environment variables

```bash
export AWS_ACCESS_KEY_ID=AKIAIOSFODNN7EXAMPLE
export AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY
export AWS_DEFAULT_REGION=us-east-1
```

### IAM Permissions

The IAM user or role needs permissions for EC2, S3, and IAM. SkyPilot provides a minimal IAM policy in their documentation. At minimum you need:

- `ec2:*` (instance management)
- `s3:*` (file transfer)
- `iam:PassRole`, `iam:GetRole`, `iam:CreateRole` (instance profiles)

## Verify Setup

```bash
sky check
```

Expected output includes:

```
AWS: enabled
```

You can also verify AWS credentials directly:

```bash
aws sts get-caller-identity
```

## Example Deployment

Deploy a Slurm job script to AWS:

```bash
hpcparser deploy job.sh --infra aws
```

Target a specific region:

```bash
hpcparser deploy job.sh --infra aws/us-east-1
```

Target a specific region and availability zone:

```bash
hpcparser deploy job.sh --infra aws/us-east-1/us-east-1a
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra aws -o sky.yaml
```

## GPU Support

AWS offers several GPU instance families:

| Instance Family | GPU | Use Case |
|----------------|-----|----------|
| `p4d` / `p4de` | A100 (40GB / 80GB) | Large-scale training |
| `p3` | V100 (16GB) | Training and inference |
| `g4dn` | T4 (16GB) | Inference, light training |
| `g6` | L4 (24GB) | Inference, fine-tuning |
| `p5` | H100 (80GB) | Large-scale training |

When your HPC script requests GPUs (e.g., `#SBATCH --gres=gpu:1`), SkyPilot automatically selects a GPU instance type. You can specify a GPU type in your script or let SkyPilot choose the cheapest option.

## Troubleshooting

### "No enabled clouds" after `sky check`

- Verify `~/.aws/credentials` exists and contains valid keys.
- Run `aws sts get-caller-identity` to confirm credentials work.

### "InsufficientInstanceCapacity" on deploy

- AWS may not have capacity in the requested region. Try a different region:
  ```bash
  hpcparser deploy job.sh --infra aws/us-west-2
  ```

### "UnauthorizedOperation" errors

- Your IAM user lacks required permissions. Attach the `AmazonEC2FullAccess` and `AmazonS3FullAccess` policies, or use SkyPilot's minimal IAM policy.

### Quota limits

- New AWS accounts have low GPU instance quotas. Request quota increases in the AWS Service Quotas console for the instance types you need.
