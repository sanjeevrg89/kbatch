# QuantumHPC Control Plane Infrastructure

This directory contains Terraform configuration for deploying the QuantumHPC control plane on Google Cloud Platform (GKE).

## Architecture

The control plane consists of:

1. **GKE Cluster** - Kubernetes cluster for running control plane services
2. **Cloud SQL (PostgreSQL)** - Database for job metadata and state
3. **Memorystore (Redis)** - Cache for fast lookups and session data
4. **Secret Manager** - Secure storage for kubeconfigs and credentials
5. **VPC Network** - Private network with Cloud NAT

## Components

```
┌─────────────────────────────────────────┐
│         GKE Control Plane               │
│  ┌──────────┐ ┌──────────┐ ┌─────────┐ │
│  │   API    │ │Controller│ │ Status  │ │
│  │  Server  │ │          │ │  Sync   │ │
│  └──────────┘ └──────────┘ └─────────┘ │
└─────────────────────────────────────────┘
         │              │              │
         ├──────────────┴──────────────┤
         ▼                             ▼
┌──────────────┐              ┌──────────────┐
│  Cloud SQL   │              │ Memorystore  │
│ (PostgreSQL) │              │   (Redis)    │
└──────────────┘              └──────────────┘
```

## Prerequisites

1. **GCP Project** - Active GCP project with billing enabled
2. **gcloud CLI** - Install from https://cloud.google.com/sdk/docs/install
3. **Terraform** - Version 1.6.0 or later
4. **kubectl** - For managing Kubernetes resources

## Quick Start

### 1. Set up credentials

```bash
# Authenticate with GCP
gcloud auth login
gcloud auth application-default login

# Set project
export GCP_PROJECT_ID="your-project-id"
gcloud config set project $GCP_PROJECT_ID
```

### 2. Configure variables

```bash
# Copy example config
cp terraform.tfvars.example terraform.tfvars

# Edit with your values
vim terraform.tfvars
```

### 3. Deploy infrastructure

```bash
# Initialize Terraform
terraform init

# Review plan
terraform plan

# Apply configuration
terraform apply
```

### 4. Configure kubectl

```bash
# Get cluster credentials
gcloud container clusters get-credentials quantumhpc-control \
    --region us-central1 \
    --project $GCP_PROJECT_ID

# Verify connection
kubectl cluster-info
```

## Configuration

### Required Variables

- `project_id` - GCP project ID
- `region` - GCP region (default: us-central1)

### Optional Variables

See `variables.tf` for all configurable options:

- `machine_type` - GKE node machine type (default: n2-standard-4)
- `node_count` - Initial node count (default: 3)
- `db_tier` - Cloud SQL tier (default: db-custom-4-16384)
- `redis_memory_gb` - Redis memory in GB (default: 5)

## Outputs

After deployment, Terraform provides:

- `cluster_name` - GKE cluster name
- `cluster_endpoint` - Kubernetes API endpoint
- `database_connection_name` - Cloud SQL connection string
- `redis_host` - Redis instance host
- `get_credentials_command` - kubectl configuration command

View outputs:

```bash
terraform output
terraform output -json > outputs.json
```

## Costs

Estimated monthly costs (us-central1):

| Resource | Configuration | Monthly Cost |
|----------|--------------|--------------|
| GKE Cluster | 3x n2-standard-4 | ~$250 |
| Cloud SQL | db-custom-4-16384 | ~$400 |
| Memorystore Redis | 5 GB HA | ~$150 |
| Network egress | ~100 GB | ~$10 |
| **Total** | | **~$810/month** |

Scale down for development:
- Use `n2-standard-2` nodes
- Use `db-custom-2-8192` database
- Use `BASIC` Redis tier
- Estimated dev cost: ~$300/month

## Security

### Network Security

- Private GKE cluster with authorized networks
- Cloud SQL accessible only via private IP
- Redis in private VPC
- Cloud NAT for outbound internet access

### Identity and Access

- Workload Identity for secure GCP access
- Service accounts with minimal permissions
- Secrets stored in Secret Manager
- Binary Authorization for container security

### Best Practices

1. **Restrict master authorized networks** - Limit `master_authorized_networks` to your office/VPN IPs
2. **Rotate credentials** - Regularly rotate database passwords and API keys
3. **Enable audit logs** - Monitor all access and changes
4. **Use private endpoints** - Keep all services on private network
5. **Enable encryption** - All data encrypted at rest and in transit

## Maintenance

### Backups

- Cloud SQL: Automated daily backups, 35-day retention, PITR enabled
- Redis: Automated snapshots (HA tier)
- Terraform state: Stored in GCS bucket

### Monitoring

- Cloud Monitoring enabled for all resources
- Cloud Logging for application logs
- Custom dashboards in Grafana (deployed separately)

### Upgrades

```bash
# Update Terraform
terraform plan
terraform apply

# Upgrade GKE
gcloud container clusters upgrade quantumhpc-control \
    --region us-central1

# Upgrade Cloud SQL
gcloud sql instances patch quantumhpc-db-prod \
    --database-version POSTGRES_16
```

## Disaster Recovery

### Backup and Restore

Cloud SQL backups are automatic. To restore:

```bash
# List backups
gcloud sql backups list --instance=quantumhpc-db-prod

# Restore from backup
gcloud sql backups restore BACKUP_ID \
    --backup-instance=quantumhpc-db-prod \
    --backup-project=$GCP_PROJECT_ID
```

### Cross-Region Failover

For production, consider:

1. Cloud SQL replica in different region
2. Multi-region GCS bucket for Terraform state
3. Load balancer with multi-region backends

## Troubleshooting

### Terraform fails to create resources

```bash
# Check API enablement
gcloud services list --enabled

# Enable required APIs
gcloud services enable container.googleapis.com
gcloud services enable sqladmin.googleapis.com
gcloud services enable redis.googleapis.com
```

### Cannot connect to GKE cluster

```bash
# Update kubeconfig
gcloud container clusters get-credentials quantumhpc-control \
    --region us-central1

# Check firewall rules
gcloud compute firewall-rules list

# Verify authorized networks
gcloud container clusters describe quantumhpc-control \
    --region us-central1 \
    --format="value(masterAuthorizedNetworksConfig)"
```

### Cloud SQL connection issues

```bash
# Verify private IP
gcloud sql instances describe quantumhpc-db-prod \
    --format="value(ipAddresses[0].ipAddress)"

# Check VPC peering
gcloud services vpc-peerings list \
    --network=quantumhpc-control-vpc
```

## Cleanup

To destroy all infrastructure:

```bash
# Using Terraform
terraform destroy

# Or use the script
../scripts/teardown-control-plane.sh
```

**Warning:** This will delete all data including:
- Database (unless deletion_protection is enabled)
- Redis cache
- GKE cluster and all workloads

Secrets in Secret Manager are retained for safety.

## Support

For issues or questions:

1. Check [Troubleshooting Guide](../../TROUBLESHOOTING.md)
2. Review [Architecture Docs](../../ARCHITECTURE.md)
3. Open an issue on GitHub

## References

- [GKE Documentation](https://cloud.google.com/kubernetes-engine/docs)
- [Cloud SQL for PostgreSQL](https://cloud.google.com/sql/docs/postgres)
- [Memorystore for Redis](https://cloud.google.com/memorystore/docs/redis)
- [Terraform GCP Provider](https://registry.terraform.io/providers/hashicorp/google/latest/docs)
