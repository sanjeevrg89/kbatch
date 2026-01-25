# QuantumHPC Control Plane Deployment Guide

Complete guide for deploying the QuantumHPC control plane to production on Google Cloud.

## Overview

The QuantumHPC control plane is a centralized orchestration system that:
- Routes jobs to CoreWeave, Oracle Cloud, or GCP based on cost/availability
- Manages job lifecycle across multiple Kubernetes clusters
- Provides a unified API for job submission and monitoring
- Syncs job status in real-time from remote clusters

## Architecture

```
                    ┌─────────────────────┐
                    │  Control Plane GKE  │
                    │   (us-central1)     │
                    │                     │
                    │  ┌─────┐ ┌────────┐ │
                    │  │ API │ │Control │ │
                    │  │     │ │  ler   │ │
                    │  └─────┘ └────────┘ │
                    │  ┌────────────────┐ │
                    │  │  Status Sync   │ │
                    │  └────────────────┘ │
                    └─────────────────────┘
                            │
            ┌───────────────┼───────────────┐
            ▼               ▼               ▼
    ┌──────────────┐ ┌──────────────┐ ┌──────────────┐
    │  CoreWeave   │ │ Oracle Cloud │ │     GCP      │
    │  Kubernetes  │ │  Kubernetes  │ │   Autopilot  │
    └──────────────┘ └──────────────┘ └──────────────┘
```

## Prerequisites

### 1. GCP Account Setup

```bash
# Install gcloud CLI
curl https://sdk.cloud.google.com | bash
exec -l $SHELL

# Login and set project
gcloud auth login
gcloud auth application-default login
export GCP_PROJECT_ID="your-project-id"
gcloud config set project $GCP_PROJECT_ID
```

### 2. Required Tools

```bash
# Terraform
brew install terraform  # macOS
# or
wget https://releases.hashicorp.com/terraform/1.6.0/terraform_1.6.0_linux_amd64.zip

# kubectl
gcloud components install kubectl

# Docker
# Install from https://docs.docker.com/get-docker/
```

### 3. Enable GCP APIs

```bash
gcloud services enable container.googleapis.com
gcloud services enable sqladmin.googleapis.com
gcloud services enable redis.googleapis.com
gcloud services enable secretmanager.googleapis.com
gcloud services enable compute.googleapis.com
gcloud services enable servicenetworking.googleapis.com
```

### 4. Set up Terraform State Storage

```bash
# Create GCS bucket for Terraform state
gsutil mb -p $GCP_PROJECT_ID gs://$GCP_PROJECT_ID-terraform-state

# Enable versioning
gsutil versioning set on gs://$GCP_PROJECT_ID-terraform-state
```

## Deployment Methods

### Method 1: Automated Script (Recommended)

The easiest way to deploy:

```bash
# Set environment variables
export GCP_PROJECT_ID="your-project-id"
export GCP_REGION="us-central1"

# Run deployment script
./scripts/deploy-control-plane.sh
```

This script will:
1. ✅ Validate prerequisites
2. ✅ Deploy infrastructure with Terraform
3. ✅ Configure kubectl
4. ✅ Build and push Docker images
5. ✅ Deploy Kubernetes manifests
6. ✅ Set up monitoring stack
7. ✅ Verify deployment

### Method 2: Manual Step-by-Step

For more control, follow these steps:

#### Step 1: Deploy Infrastructure

```bash
cd infrastructure/control-plane-gke

# Create configuration
cp terraform.tfvars.example terraform.tfvars
vim terraform.tfvars  # Edit with your values

# Initialize and apply
terraform init
terraform plan
terraform apply

# Save outputs
terraform output -json > outputs.json
cd ../..
```

#### Step 2: Configure kubectl

```bash
gcloud container clusters get-credentials quantumhpc-control \
    --region us-central1 \
    --project $GCP_PROJECT_ID

kubectl cluster-info
```

#### Step 3: Create Secrets

```bash
# Get database password from Secret Manager
DB_PASSWORD=$(gcloud secrets versions access latest \
    --secret="quantum-db-password")

# Create Kubernetes secret
kubectl create secret generic quantum-db-credentials \
    --from-literal=password="$DB_PASSWORD"
```

#### Step 4: Upload Kubeconfigs

You need kubeconfig files for all three clouds:

```bash
# Upload kubeconfigs to Secret Manager
./scripts/upload-kubeconfigs.sh

# Or manually:
gcloud secrets versions add coreweave-kubeconfig \
    --data-file="$HOME/.kube/coreweave-config"

gcloud secrets versions add oracle-kubeconfig \
    --data-file="$HOME/.kube/oracle-config"

gcloud secrets versions add gke-autopilot-kubeconfig \
    --data-file="$HOME/.kube/gcp-autopilot-config"
```

#### Step 5: Update Kubernetes Manifests

```bash
# Get infrastructure outputs
cd infrastructure/control-plane-gke
REDIS_HOST=$(terraform output -raw redis_host)
DB_INSTANCE=$(terraform output -raw database_connection_name)
cd ../..

# Update manifests (or use sed)
# Replace PROJECT_ID, REDIS_HOST, DB_INSTANCE in k8s/*.yaml
```

#### Step 6: Build and Push Images

```bash
# Configure Docker for GCR
gcloud auth configure-docker gcr.io

# Build images
docker build -t gcr.io/$GCP_PROJECT_ID/quantum-api:latest -f Dockerfile.api .
docker build -t gcr.io/$GCP_PROJECT_ID/quantum-controller:latest -f Dockerfile.controller .
docker build -t gcr.io/$GCP_PROJECT_ID/quantum-status-sync:latest -f Dockerfile.status-sync .

# Push images
docker push gcr.io/$GCP_PROJECT_ID/quantum-api:latest
docker push gcr.io/$GCP_PROJECT_ID/quantum-controller:latest
docker push gcr.io/$GCP_PROJECT_ID/quantum-status-sync:latest
```

#### Step 7: Deploy to Kubernetes

```bash
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/configmap.yaml
kubectl apply -f k8s/serviceaccounts.yaml
kubectl apply -f k8s/api-server.yaml
kubectl apply -f k8s/orchestration-controller.yaml
kubectl apply -f k8s/status-sync.yaml

# Wait for rollout
kubectl rollout status deployment/quantum-api
kubectl rollout status deployment/quantum-controller
kubectl rollout status deployment/quantum-status-sync
```

#### Step 8: Deploy Monitoring

```bash
kubectl apply -f k8s/monitoring/prometheus.yaml
kubectl apply -f k8s/monitoring/grafana.yaml
```

## Verification

### 1. Check Pod Status

```bash
kubectl get pods
```

Expected output:
```
NAME                                   READY   STATUS    RESTARTS   AGE
quantum-api-xxxxxxxxxx-xxxxx           2/2     Running   0          2m
quantum-api-xxxxxxxxxx-xxxxx           2/2     Running   0          2m
quantum-api-xxxxxxxxxx-xxxxx           2/2     Running   0          2m
quantum-controller-xxxxxxxxxx-xxxxx    2/2     Running   0          2m
quantum-controller-xxxxxxxxxx-xxxxx    2/2     Running   0          2m
quantum-status-sync-xxxxxxxxxx-xxxxx   2/2     Running   0          2m
quantum-status-sync-xxxxxxxxxx-xxxxx   2/2     Running   0          2m
```

### 2. Get Service Endpoints

```bash
# API Server
API_IP=$(kubectl get svc quantum-api -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
echo "API Server: http://$API_IP"

# Grafana
GRAFANA_IP=$(kubectl get svc grafana -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
echo "Grafana: http://$GRAFANA_IP"
```

### 3. Test Health Endpoints

```bash
# Health check
curl http://$API_IP/health

# Expected: {"status":"ok"}

# Ready check
curl http://$API_IP/ready

# Expected: {"status":"ready"}
```

### 4. Check Logs

```bash
# API Server logs
kubectl logs -f deployment/quantum-api -c api

# Controller logs
kubectl logs -f deployment/quantum-controller -c controller

# Status Sync logs
kubectl logs -f deployment/quantum-status-sync -c status-sync
```

## Post-Deployment Configuration

### 1. Configure Grafana

```bash
# Get Grafana credentials
GRAFANA_PASSWORD=$(kubectl get secret grafana-credentials \
    -o jsonpath='{.data.admin-password}' | base64 -d)

echo "Grafana URL: http://$GRAFANA_IP"
echo "Username: admin"
echo "Password: $GRAFANA_PASSWORD"
```

Login and import dashboards from `k8s/monitoring/dashboards/`.

### 2. Set Up DNS (Optional)

```bash
# Create DNS records for your domain
# A record: api.quantumhpc.io -> $API_IP
# A record: grafana.quantumhpc.io -> $GRAFANA_IP
```

### 3. Enable TLS (Production)

Install cert-manager for automatic TLS:

```bash
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.13.0/cert-manager.yaml

# Create ClusterIssuer and Certificate resources
```

### 4. Configure Alerts

Set up Prometheus alerting rules in `k8s/monitoring/prometheus.yaml`:

```yaml
# Example alert rules
- alert: HighAPIErrorRate
  expr: rate(http_requests_total{status=~"5.."}[5m]) > 0.05
  for: 5m

- alert: LowJobSuccessRate
  expr: rate(quantum_jobs_completed_total{status="succeeded"}[5m]) /
        rate(quantum_jobs_completed_total[5m]) < 0.95
  for: 10m
```

## CI/CD Setup

### GitHub Actions

The control plane includes GitHub Actions workflows:

1. **deploy-control-plane.yml** - Builds and deploys on every push to main
2. **terraform-control-plane.yml** - Manages infrastructure with Terraform

#### Required Secrets

Set these in GitHub Settings > Secrets:

- `GCP_PROJECT_ID` - Your GCP project ID
- `GCP_SA_KEY` - Service account JSON key with permissions:
  - Kubernetes Engine Admin
  - Cloud SQL Admin
  - Secret Manager Admin
  - Storage Admin

Create service account:

```bash
gcloud iam service-accounts create quantumhpc-ci \
    --display-name="QuantumHPC CI/CD"

gcloud projects add-iam-policy-binding $GCP_PROJECT_ID \
    --member="serviceAccount:quantumhpc-ci@$GCP_PROJECT_ID.iam.gserviceaccount.com" \
    --role="roles/container.admin"

gcloud iam service-accounts keys create key.json \
    --iam-account=quantumhpc-ci@$GCP_PROJECT_ID.iam.gserviceaccount.com

# Upload key.json to GitHub Secrets as GCP_SA_KEY
```

## Scaling

### Horizontal Scaling

HPA is configured for all services:

```bash
# API Server: 3-10 replicas
# Controller: 2 replicas (leader election)
# Status Sync: 2-5 replicas

# View HPA status
kubectl get hpa
```

### Vertical Scaling

Update resource requests/limits in Kubernetes manifests:

```yaml
resources:
  requests:
    cpu: "2"      # Increase for more CPU
    memory: "4Gi" # Increase for more memory
```

### Database Scaling

```bash
# Scale Cloud SQL
gcloud sql instances patch quantumhpc-db-prod \
    --tier=db-custom-8-32768  # 8 vCPU, 32 GB

# Add read replicas
gcloud sql instances create quantumhpc-db-replica \
    --master-instance-name=quantumhpc-db-prod \
    --region=us-west1
```

## Troubleshooting

### Pods stuck in Pending

```bash
# Check node capacity
kubectl describe nodes

# Check PVC status
kubectl get pvc

# Scale up nodes
gcloud container clusters resize quantumhpc-control \
    --num-nodes=5 \
    --region=us-central1
```

### Database connection errors

```bash
# Check Cloud SQL Proxy logs
kubectl logs deployment/quantum-api -c cloud-sql-proxy

# Verify database credentials
kubectl get secret quantum-db-credentials -o yaml

# Test database connectivity
kubectl run -it --rm psql --image=postgres:15 --restart=Never -- \
    psql -h <PRIVATE_IP> -U quantum -d quantum
```

### Image pull errors

```bash
# Configure Docker auth for nodes
gcloud iam service-accounts add-iam-policy-binding \
    quantumhpc-gke-nodes@$GCP_PROJECT_ID.iam.gserviceaccount.com \
    --role roles/storage.objectViewer \
    --member serviceAccount:quantumhpc-gke-nodes@$GCP_PROJECT_ID.iam.gserviceaccount.com
```

## Backup and Recovery

### Database Backups

Automatic daily backups with 35-day retention. To restore:

```bash
# List backups
gcloud sql backups list --instance=quantumhpc-db-prod

# Restore
gcloud sql backups restore <BACKUP_ID> \
    --backup-instance=quantumhpc-db-prod
```

### Configuration Backups

```bash
# Export all Kubernetes resources
kubectl get all -o yaml > backup-$(date +%Y%m%d).yaml

# Backup Terraform state
gsutil cp gs://$GCP_PROJECT_ID-terraform-state/control-plane/default.tfstate \
    backup-terraform-$(date +%Y%m%d).tfstate
```

## Cleanup

To tear down the entire control plane:

```bash
./scripts/teardown-control-plane.sh
```

Or manually:

```bash
# Delete Kubernetes resources
kubectl delete -f k8s/

# Destroy Terraform infrastructure
cd infrastructure/control-plane-gke
terraform destroy
```

## Cost Optimization

### Development Environment

For dev/test, reduce costs by 60%:

```hcl
# terraform.tfvars
machine_type = "n2-standard-2"     # $70/month (was $250)
node_count = 1
db_tier = "db-custom-2-8192"       # $200/month (was $400)
redis_memory_gb = 1                # $30/month (was $150)
```

### Production Optimization

1. **Use Committed Use Discounts** - Save 57% on compute
2. **Use Preemptible nodes** - For non-critical workloads
3. **Right-size resources** - Monitor and adjust based on usage
4. **Delete unused resources** - Clean up old snapshots, images

## Support

For issues:

1. Check logs: `kubectl logs -f deployment/<name>`
2. Review [TROUBLESHOOTING.md](./TROUBLESHOOTING.md)
3. Open GitHub issue with logs and configuration

## Next Steps

After deployment:

1. ✅ Upload kubeconfigs for all three clouds
2. ✅ Configure monitoring dashboards
3. ✅ Set up alerts and notifications
4. ✅ Test job submission end-to-end
5. ✅ Configure backup retention
6. ✅ Set up cost monitoring
7. ✅ Document runbooks for operations

---

**Deployed successfully?** Submit your first job:

```bash
quantum submit --cloud=auto my-job.sbatch
```

The control plane will automatically route it to the best cloud provider!
