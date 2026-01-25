# QuantumHPC Deployment Guide

Complete guide to deploying QuantumHPC on AWS, Azure, or GCP.

## Table of Contents

1. [Prerequisites](#prerequisites)
2. [Cloud Selection](#cloud-selection)
3. [AWS Deployment](#aws-deployment)
4. [Azure Deployment](#azure-deployment)
5. [GCP Deployment](#gcp-deployment)
6. [Post-Deployment](#post-deployment)
7. [Troubleshooting](#troubleshooting)

---

## Prerequisites

### Required Tools

- **Terraform** >= 1.5.0
  ```bash
  # Install via Homebrew (Mac)
  brew install terraform

  # Or download from https://www.terraform.io/downloads
  ```

- **kubectl** >= 1.28
  ```bash
  # Install via Homebrew (Mac)
  brew install kubectl

  # Or download from https://kubernetes.io/docs/tasks/tools/
  ```

- **Cloud CLI** (choose one or more)
  - **AWS CLI**: `brew install awscli`
  - **Azure CLI**: `brew install azure-cli`
  - **gcloud CLI**: Download from https://cloud.google.com/sdk/docs/install

### Cloud Accounts

- Active cloud account with billing enabled
- Appropriate IAM permissions to create resources
- Quotas for compute instances (especially GPUs)

### Resource Quotas

Request quota increases **before** deployment:

#### AWS
```bash
# Check current quotas
aws service-quotas list-service-quotas \
  --service-code ec2 \
  --query 'Quotas[?QuotaName==`Running On-Demand P instances`]'

# Request increase
aws service-quotas request-service-quota-increase \
  --service-code ec2 \
  --quota-code L-417A185B \
  --desired-value 32
```

#### Azure
```bash
# Check quotas
az vm list-usage --location eastus -o table

# Request increase via portal
open "https://portal.azure.com/#view/Microsoft_Azure_Support/QuotasBlade"
```

#### GCP
```bash
# Check quotas
gcloud compute project-info describe --project=PROJECT_ID

# Request increase via console
open "https://console.cloud.google.com/iam-admin/quotas"
```

---

## Cloud Selection

### Decision Matrix

| Feature | AWS | Azure | GCP |
|---------|-----|-------|-----|
| **GPU Options** | p4d (A100), p5 (H100) | NC-series (A100) | a2 (A100) |
| **Networking** | EFA (best) | InfiniBand | GVNic + Compact Placement |
| **Storage** | FSx Lustre | NetApp Files | Filestore |
| **Cost (A100)** | $32.77/hr | $30-35/hr | $29.39/hr |
| **HPC Maturity** | ★★★★★ | ★★★★☆ | ★★★★☆ |
| **Setup Time** | 20-25 min | 15-20 min | 15-20 min |

### Recommendations

- **Best for HPC:** AWS (EFA networking, FSx Lustre)
- **Best for cost:** GCP (cheaper A100s, committed use discounts)
- **Best for Azure users:** Azure (if already on Azure ecosystem)

---

## AWS Deployment

### 1. Configure AWS CLI

```bash
# Configure credentials
aws configure
# Enter: Access Key ID, Secret Access Key, Region (us-east-1), Output format (json)

# Verify
aws sts get-caller-identity
```

### 2. Navigate to Infrastructure

```bash
cd infrastructure/aws
```

### 3. Create Configuration

```bash
cat > terraform.tfvars <<EOF
region              = "us-east-1"
environment         = "dev"
cluster_name        = "quantum"
kubernetes_version  = "1.28"

# CPU nodes
cpu_instance_types  = ["m5.2xlarge"]
cpu_min_nodes       = 1
cpu_max_nodes       = 10
cpu_desired_nodes   = 2

# GPU nodes
gpu_instance_types  = ["p4d.24xlarge"]
gpu_min_nodes       = 0
gpu_max_nodes       = 20
gpu_desired_nodes   = 0

# Storage
enable_fsx_lustre   = true
fsx_storage_capacity = 1200
fsx_deployment_type = "SCRATCH_2"

# Features
enable_efa          = true
enable_spot         = false
EOF
```

### 4. Deploy

```bash
# Initialize Terraform
terraform init

# Review plan
terraform plan

# Deploy (20-25 minutes)
terraform apply
```

### 5. Configure kubectl

```bash
# Get cluster credentials
aws eks update-kubeconfig \
  --name quantum-dev \
  --region us-east-1

# Verify
kubectl get nodes
```

### 6. Verify Installation

```bash
# Check operators
kubectl get pods -n kueue-system
kubectl get pods -n kubeflow
kubectl get pods -n kube-system -l app.kubernetes.io/name=nvidia-device-plugin

# Check Kueue resources
kubectl get clusterqueues
kubectl get localqueues -A
```

---

## Azure Deployment

### 1. Configure Azure CLI

```bash
# Login
az login

# Set subscription
az account set --subscription "YOUR_SUBSCRIPTION_ID"

# Verify
az account show
```

### 2. Navigate to Infrastructure

```bash
cd infrastructure/azure
```

### 3. Create Configuration

```bash
cat > terraform.tfvars <<EOF
location            = "eastus"
environment         = "dev"
cluster_name        = "quantum"
kubernetes_version  = "1.28"

# CPU nodes
cpu_vm_size         = "Standard_D8s_v3"
cpu_min_nodes       = 1
cpu_max_nodes       = 10
cpu_node_count      = 2

# GPU nodes
gpu_vm_size         = "Standard_NC24ads_A100_v4"
gpu_min_nodes       = 0
gpu_max_nodes       = 20
gpu_node_count      = 0

# Storage
enable_netapp_files = true
netapp_service_level = "Premium"
netapp_size_tb      = 4

# Features
enable_infiniband   = true
enable_spot         = false
enable_container_insights = true
EOF
```

### 4. Deploy

```bash
# Initialize
terraform init

# Plan
terraform plan

# Deploy (15-20 minutes)
terraform apply
```

### 5. Configure kubectl

```bash
# Get credentials
az aks get-credentials \
  --resource-group rg-quantum-dev \
  --name aks-quantum-dev

# Verify
kubectl get nodes
```

### 6. Verify Installation

```bash
# Check operators
kubectl get pods -n kueue-system
kubectl get pods -n kubeflow
kubectl get pods -n kube-system -l app.kubernetes.io/name=nvidia-device-plugin

# Check storage
kubectl get sc
kubectl get pvc
```

---

## GCP Deployment

### 1. Configure gcloud

```bash
# Login
gcloud auth login
gcloud auth application-default login

# Set project
export PROJECT_ID="your-project-id"
gcloud config set project $PROJECT_ID

# Enable APIs
gcloud services enable container.googleapis.com
gcloud services enable compute.googleapis.com
gcloud services enable file.googleapis.com
```

### 2. Navigate to Infrastructure

```bash
cd infrastructure/gcp
```

### 3. Create Configuration

```bash
cat > terraform.tfvars <<EOF
project_id          = "your-project-id"
region              = "us-central1"
zone                = "us-central1-a"
environment         = "dev"
cluster_name        = "quantum"
kubernetes_version  = "1.28"

# CPU nodes
cpu_machine_type    = "n2-standard-16"
cpu_min_nodes       = 1
cpu_max_nodes       = 10

# GPU nodes
gpu_machine_type    = "a2-highgpu-1g"
gpu_accelerator_type = "nvidia-tesla-a100"
gpu_min_nodes       = 0
gpu_max_nodes       = 20

# Storage
enable_filestore    = true
filestore_tier      = "BASIC_SSD"
filestore_capacity_gb = 1024

# Features
enable_gvnic        = true
enable_compact_placement = true
enable_workload_identity = true
enable_spot         = false
EOF
```

### 4. Deploy

```bash
# Initialize
terraform init

# Plan
terraform plan

# Deploy (15-20 minutes)
terraform apply
```

### 5. Configure kubectl

```bash
# Get credentials
gcloud container clusters get-credentials gke-quantum-dev \
  --region us-central1 \
  --project your-project-id

# Verify
kubectl get nodes
```

### 6. Verify Installation

```bash
# Check operators
kubectl get pods -n kueue-system
kubectl get pods -n kubeflow
kubectl get pods -n gpu-operator

# Check GPU nodes
kubectl get nodes -l quantum.io/node-type=gpu
```

---

## Post-Deployment

### 1. Install Quantum CLI

```bash
# Download and install
curl -L https://github.com/quantumhpc/quantum/releases/latest/download/quantum-$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m) -o quantum
chmod +x quantum
sudo mv quantum /usr/local/bin/

# Verify
quantum --version
```

### 2. Create Slurm Compatibility Symlinks

```bash
# Create symlinks for Slurm commands
sudo ln -s /usr/local/bin/quantum /usr/local/bin/sbatch
sudo ln -s /usr/local/bin/quantum /usr/local/bin/squeue
sudo ln -s /usr/local/bin/quantum /usr/local/bin/scancel
sudo ln -s /usr/local/bin/quantum /usr/local/bin/sacct
sudo ln -s /usr/local/bin/quantum /usr/local/bin/sinfo

# Verify
which sbatch
sbatch --version
```

### 3. Test Job Submission

```bash
# Create test script
cat > test_job.sh <<'EOF'
#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=1
#SBATCH --gres=gpu:1
#SBATCH --time=00:10:00
#SBATCH --partition=default-queue

echo "Hello from QuantumHPC!"
nvidia-smi
EOF

# Submit job
quantum submit test_job.sh

# Check queue
quantum queue

# View logs (when running)
quantum logs <job-id>
```

### 4. Monitor Cluster

```bash
# View all nodes
kubectl get nodes -o wide

# View resource usage
kubectl top nodes

# View Kueue status
kubectl get clusterqueues
kubectl get localqueues -A
kubectl get workloads -A
```

### 5. Access Grafana

```bash
# Get Grafana password
kubectl get secret -n monitoring prometheus-grafana \
  -o jsonpath="{.data.admin-password}" | base64 -d

# Port forward
kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80

# Open browser to http://localhost:3000
# Login: admin / <password from above>
```

---

## Troubleshooting

### Cluster Creation Fails

**Issue:** Terraform apply fails during cluster creation

**Solutions:**
1. Check quotas (see [Prerequisites](#prerequisites))
2. Verify IAM permissions
3. Check cloud provider service status
4. Review Terraform error messages

```bash
# Debug Terraform
terraform plan -out=tfplan
terraform show tfplan

# Enable debug logging
export TF_LOG=DEBUG
terraform apply
```

### GPU Nodes Not Available

**Issue:** GPU nodes not showing up or not scheduling pods

**Solutions:**

```bash
# Check node pool
kubectl get nodes -l quantum.io/node-type=gpu

# Check GPU device plugin
kubectl get pods -n kube-system -l app.kubernetes.io/name=nvidia-device-plugin
kubectl logs -n kube-system -l app.kubernetes.io/name=nvidia-device-plugin

# Verify GPU resources
kubectl describe node <gpu-node-name> | grep nvidia.com/gpu
```

### Job Stuck in Pending

**Issue:** Jobs submitted but not running

**Solutions:**

```bash
# Check Kueue workload status
kubectl get workloads -A
kubectl describe workload <workload-name> -n <namespace>

# Check pod events
kubectl get events --sort-by='.lastTimestamp' -A

# Check ClusterQueue admission
kubectl get clusterqueue cluster-queue -o yaml

# Check resource availability
kubectl describe clusterqueue cluster-queue
```

### Storage Mount Fails

**Issue:** Jobs fail with storage mount errors

**Solutions:**

**AWS (FSx):**
```bash
# Check FSx CSI driver
kubectl get pods -n kube-system -l app=fsx-csi-controller
kubectl logs -n kube-system -l app=fsx-csi-controller

# Verify PV/PVC
kubectl get pv
kubectl get pvc -A
```

**Azure (NetApp):**
```bash
# Check NetApp Files
az netapp files volume list --resource-group rg-quantum-dev --account-name netapp-quantum-dev --pool-name pool-quantum-dev

# Check storage class
kubectl get sc netapp-files
```

**GCP (Filestore):**
```bash
# Check Filestore instance
gcloud filestore instances list

# Check CSI driver
kubectl get pods -n kube-system -l app=gcp-filestore-csi-driver
```

### Cleanup Issues

**Issue:** `terraform destroy` fails or leaves resources

**Solutions:**

```bash
# Force destroy (use with caution)
terraform destroy -auto-approve

# Manually delete resources
# AWS
aws eks delete-cluster --name quantum-dev
aws fsx delete-file-system --file-system-id fs-xxxxx

# Azure
az aks delete --resource-group rg-quantum-dev --name aks-quantum-dev --yes
az group delete --name rg-quantum-dev --yes

# GCP
gcloud container clusters delete gke-quantum-dev --region us-central1 --quiet
gcloud filestore instances delete filestore-quantum-dev --zone us-central1-a --quiet
```

---

## Next Steps

1. **Read Migration Guides:** Learn how to migrate from your current scheduler
   - [Migrate from Slurm](migrate-from-slurm.md)
   - [Migrate from LSF](migrate-from-lsf.md)
   - [Migrate from PBS](migrate-from-pbs.md)
   - [Migrate from Grid Engine](migrate-from-gridengine.md)

2. **Submit Production Workloads:** Start running real jobs

3. **Configure Monitoring:** Set up alerts and dashboards

4. **Optimize Costs:** Review autoscaling and spot instance settings

---

## Support

- **Documentation:** https://github.com/quantumhpc/quantum/tree/main/docs
- **Issues:** https://github.com/quantumhpc/quantum/issues
- **Community:** Join our Slack workspace

---

*Last Updated: 2025-10-07*
