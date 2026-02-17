# QuantumHPC - Azure AKS Deployment

Deploy QuantumHPC on Azure Kubernetes Service (AKS) with full HPC capabilities.

## Prerequisites

- Azure CLI installed and configured
- Terraform >= 1.5.0
- kubectl installed
- Azure subscription with quota for:
  - Virtual Machines (CPU and GPU)
  - Azure NetApp Files (if enabled)
  - Public IPs

## Features

- ✅ AKS cluster with autoscaling
- ✅ CPU node pool (Standard_D8s_v3)
- ✅ GPU node pool (Standard_NC24ads_A100_v4)
- ✅ Azure NetApp Files (NFS high-performance storage)
- ✅ InfiniBand support for HPC workloads
- ✅ Kueue job scheduling
- ✅ 12+ Kubernetes operators (Training, Ray, Spark, MPI, etc.)
- ✅ Prometheus + Grafana monitoring
- ✅ Container Insights integration

## Quick Start

### 1. Set Azure Subscription

```bash
# Login
az login

# Set subscription
az account set --subscription "YOUR_SUBSCRIPTION_ID"

# Verify
az account show
```

### 2. Initialize Terraform

```bash
cd infrastructure/azure
terraform init
```

### 3. Review Configuration

```bash
# See what will be created
terraform plan
```

### 4. Deploy Cluster

```bash
# Deploy (takes ~15-20 minutes)
terraform apply
```

### 5. Configure kubectl

```bash
# Get credentials
az aks get-credentials --resource-group rg-quantum-dev --name aks-quantum-dev

# Verify connection
kubectl get nodes
```

### 6. Verify Operators

```bash
# Check Kueue
kubectl get pods -n kueue-system

# Check Training Operator
kubectl get pods -n kubeflow

# Check GPU nodes
kubectl get nodes -l quantum.io/node-type=gpu
```

## Configuration

### Variables

Edit `terraform.tfvars`:

```hcl
# Basic configuration
location        = "eastus"
environment     = "dev"
cluster_name    = "quantum"

# Node pools
cpu_vm_size     = "Standard_D8s_v3"
cpu_min_nodes   = 1
cpu_max_nodes   = 10

gpu_vm_size     = "Standard_NC24ads_A100_v4"
gpu_min_nodes   = 0
gpu_max_nodes   = 20

# Storage
enable_netapp_files = true
netapp_service_level = "Premium"
netapp_size_tb      = 4

# Features
enable_spot             = false
enable_container_insights = true
```

### VM Sizes

**CPU Options:**
- `Standard_D8s_v3`: 8 vCPU, 32 GB RAM
- `Standard_D16s_v3`: 16 vCPU, 64 GB RAM
- `Standard_E16s_v3`: 16 vCPU, 128 GB RAM

**GPU Options:**
- `Standard_NC24ads_A100_v4`: 24 vCPU, 220 GB, 1x A100 80GB
- `Standard_ND96asr_v4`: 96 vCPU, 900 GB, 8x A100 40GB (InfiniBand)
- `Standard_NC96ads_A100_v4`: 96 vCPU, 880 GB, 4x A100 80GB

## Storage

### Azure NetApp Files

High-performance NFS storage with service levels:
- **Standard**: 16 MB/s per TB
- **Premium**: 64 MB/s per TB (default)
- **Ultra**: 128 MB/s per TB

### Usage in Jobs

```yaml
volumes:
- name: shared-data
  persistentVolumeClaim:
    claimName: quantum-shared-storage
```

## Cost Optimization

### Development Environment

```hcl
environment      = "dev"
cpu_min_nodes    = 1
cpu_desired_nodes = 2
gpu_min_nodes    = 0
enable_spot      = true
```

**Estimated Cost:** ~$300-500/month (without GPU usage)

### Production Environment

```hcl
environment      = "prod"
cpu_min_nodes    = 3
cpu_desired_nodes = 5
gpu_min_nodes    = 0
enable_spot      = false
```

**Estimated Cost:** ~$1,000-2,000/month (base) + GPU usage

### GPU Costs

- **A100 80GB (1x)**: ~$3.67/hour (~$2,640/month if running 24/7)
- **A100 80GB (4x)**: ~$14.68/hour (~$10,570/month)
- **Use autoscaling** to scale GPU nodes to 0 when idle

## Monitoring

### Azure Monitor

```bash
# View cluster metrics
az monitor metrics list \
  --resource $(terraform output -raw cluster_id) \
  --metric-names "node_cpu_usage_percentage"
```

### Grafana

```bash
# Get Grafana password
kubectl get secret -n monitoring prometheus-grafana -o jsonpath="{.data.admin-password}" | base64 -d

# Port forward
kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80

# Open http://localhost:3000 (admin / password from above)
```

## Cleanup

```bash
# Destroy all resources
terraform destroy

# Manually delete any remaining resources
az group delete --name rg-quantum-dev --yes
```

## Troubleshooting

### Issue: AKS cluster creation fails

**Solution:** Check Azure quotas
```bash
az vm list-usage --location eastus -o table
```

### Issue: GPU nodes not showing

**Solution:** Check NVIDIA device plugin
```bash
kubectl get pods -n kube-system -l app.kubernetes.io/name=nvidia-device-plugin
kubectl logs -n kube-system -l app.kubernetes.io/name=nvidia-device-plugin
```

### Issue: NetApp Files mount fails

**Solution:** Verify subnet delegation
```bash
az network vnet subnet show \
  --resource-group rg-quantum-dev \
  --vnet-name vnet-quantum-dev \
  --name snet-netapp-quantum-dev
```

## Next Steps

1. Submit test job: `quantum submit test/fixtures/pytorch_train.sh`
2. View queue: `quantum queue`
3. Check logs: `quantum logs <job-id>`

## Support

- **Docs:** https://github.com/quantumhpc/quantum
- **Issues:** https://github.com/quantumhpc/quantum/issues
