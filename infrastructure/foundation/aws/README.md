# AWS Foundation Layer

This Terraform configuration creates the foundational AWS infrastructure for QuantumHPC worker clusters.

## What It Creates

### Networking
- **VPC**: Single VPC for all worker clusters
- **Subnets**: 3 public + 3 private subnets across 3 AZs (HA)
- **NAT Gateways**: One per AZ for high availability
- **Internet Gateway**: For public subnets

### IAM
- **Cluster API Controller Role**: For CAPI to manage AWS resources
- **EKS Cluster Role**: For EKS control planes
- **EKS Node Role**: For worker nodes

### Storage
- **S3 Buckets**:
  - `quantum-{env}-data`: HPC datasets
  - `quantum-{env}-models`: ML models
- **Versioning**: Enabled on all buckets
- **Encryption**: KMS encryption at rest

### Container Registry
- **ECR Repositories**: PyTorch, TensorFlow, Ray, MPI, Spark, Dask
- **Image Scanning**: Enabled
- **Lifecycle Policy**: Keep last 10 images

### Security
- **KMS Keys**:
  - Data encryption key
  - EKS secrets encryption key
- **Key Rotation**: Enabled

## Prerequisites

1. AWS CLI configured with appropriate credentials
2. Terraform 1.5+
3. S3 bucket for Terraform state (create manually first)

## Deployment

### Step 1: Create State Bucket (One-Time)

```bash
aws s3 mb s3://quantum-terraform-state --region us-east-1
aws s3api put-bucket-versioning \
  --bucket quantum-terraform-state \
  --versioning-configuration Status=Enabled
```

### Step 2: Configure Backend

Create `backend.tf`:

```hcl
terraform {
  backend "s3" {
    bucket = "quantum-terraform-state"
    key    = "foundation/aws/terraform.tfstate"
    region = "us-east-1"
  }
}
```

### Step 3: Deploy

```bash
# Copy example vars
cp terraform.tfvars.example terraform.tfvars

# Edit terraform.tfvars with your values
vim terraform.tfvars

# Initialize
terraform init

# Review plan
terraform plan

# Apply
terraform apply
```

## Outputs

After deployment, Terraform outputs these values (used by Cluster API):

- `vpc_id`: VPC ID for worker clusters
- `private_subnet_ids`: Subnets for worker nodes
- `public_subnet_ids`: Subnets for load balancers
- `eks_cluster_role_arn`: IAM role for EKS control planes
- `eks_node_role_arn`: IAM role for worker nodes
- `capi_controller_role_arn`: IAM role for Cluster API
- `kms_key_arn`: KMS key for EKS encryption
- `s3_data_bucket`: S3 bucket for datasets
- `ecr_repositories`: ECR repository URLs

## Two-Phase Deployment

**Phase 1 (First Run):**
```bash
# Deploy without OIDC references
terraform apply
```

**Phase 2 (After Management Cluster):**
```bash
# Update terraform.tfvars with OIDC values from management cluster
management_cluster_oidc_arn = "arn:aws:iam::123:oidc-provider/..."
management_cluster_oidc_url = "oidc.eks.us-east-1.amazonaws.com/id/..."

# Re-apply to create IRSA role for Cluster API
terraform apply
```

## Cost Estimate

Approximate monthly costs (us-east-1):

| Resource | Cost |
|----------|------|
| VPC (NAT Gateways x3) | ~$100 |
| S3 (first 50GB) | ~$1 |
| KMS (keys x2) | ~$2 |
| Total | **~$103/month** |

Note: This is just foundation. Worker clusters are separate.

## Cleanup

```bash
# Destroy all resources
terraform destroy

# Verify S3 buckets are empty first
aws s3 ls s3://quantum-prod-data --recursive
aws s3 ls s3://quantum-prod-models --recursive
```

## Next Steps

After foundation is deployed:
1. Deploy management cluster (`infrastructure/management/`)
2. Install Cluster API
3. Create worker clusters using Cluster API
