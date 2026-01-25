# QuantumHPC - GCP GKE Deployment

This directory contains Terraform configurations for deploying QuantumHPC on Google Cloud Platform (GCP) using Google Kubernetes Engine (GKE).

## Deployment Options

We provide two deployment options:

### 1. GKE Autopilot (Recommended) - `main-autopilot.tf`
Fully managed Kubernetes with zero node management:
- Google automatically provisions nodes based on workload requirements
- Automatic GPU node provisioning
- Built-in security and compliance best practices
- Pay only for pods (not nodes)
- No node pool management needed
- Automatic scaling (horizontal and vertical)

**Best for:** Production deployments, teams that want zero infrastructure management

### 2. GKE Standard - `main.tf`
Traditional Kubernetes cluster with manual node pool management:
- Full control over node pools (system, CPU, GPU)
- Manual autoscaling configuration
- More customization options
- Compact placement for low-latency GPU jobs

**Best for:** Advanced users who need fine-grained control

---

## Prerequisites

- Google Cloud SDK (gcloud) installed and configured
- Terraform >= 1.5.0
- kubectl installed
- GCP project with billing enabled
- Quotas for:
  - Compute Engine API
  - Kubernetes Engine API
  - A100 GPUs (if using GPU nodes)
  - Filestore API

## Features

### GKE Autopilot Mode
- ✅ Fully managed Kubernetes (zero node management)
- ✅ Automatic GPU node provisioning
- ✅ Built-in security best practices
- ✅ Pay-per-pod pricing
- ✅ Kueue job scheduling
- ✅ 12+ Kubernetes operators (Training, Ray, Spark, MPI, etc.)
- ✅ Google Cloud Monitoring + Managed Prometheus
- ✅ Google Cloud Filestore (optional NFS)
- ✅ GVNic networking (enabled by default)

### GKE Standard Mode
Everything in Autopilot mode, plus:
- ✅ Manual node pool control
- ✅ Compact placement for low-latency GPU workloads
- ✅ Custom autoscaling policies
- ✅ Spot instance support

## Quick Start (GKE Autopilot - Recommended)

### 1. Authenticate with GCP
```bash
gcloud auth login
gcloud config set project YOUR_PROJECT_ID
gcloud auth application-default login
```

### 2. Configure Variables
Create `terraform.tfvars`:
```hcl
project_id   = "your-gcp-project-id"
region       = "us-central1"
zone         = "us-central1-a"
environment  = "dev"
cluster_name = "quantumhpc"
cost_center  = "ml-research"
```

### 3. Deploy Autopilot Cluster
```bash
cd infrastructure/gcp

# Use Autopilot configuration
ln -sf main-autopilot.tf main.tf.active

# Initialize Terraform
terraform init

# Review plan
terraform plan

# Deploy (takes ~10-15 minutes)
terraform apply
```

### 4. Configure kubectl
```bash
gcloud container clusters get-credentials quantumhpc-autopilot-dev \
  --region us-central1 \
  --project your-gcp-project-id
```

### 5. Verify Deployment
```bash
kubectl get nodes
kubectl get pods -A
```

---

## Quick Start (GKE Standard)

Same as Autopilot, but use the default `main.tf`:
```bash
cd infrastructure/gcp
terraform init
terraform plan
terraform apply
```

---

## What Gets Deployed

### GKE Autopilot Mode
- **Cluster:** GKE Autopilot cluster (fully managed)
- **Operators:** Kueue, Training Operator, KubeRay, MPI Operator, Spark Operator
- **Monitoring:** Google Cloud Monitoring + Managed Prometheus
- **Storage:** Google Cloud Filestore (optional NFS)
- **Networking:** VPC, subnet, Cloud NAT

**Note:** Autopilot automatically provisions nodes (including GPU nodes) based on workload resource requests!

### GKE Standard Mode
Everything in Autopilot mode, plus:
- **Node Pools:** System (3 nodes), CPU (auto-scaling), GPU (auto-scaling)
- **GPU Support:** Automatic GPU driver installation
- **Networking:** GVNic for high-performance networking
- **Placement:** Compact placement for low-latency GPU jobs

---

## Supported GPU Types (GKE Autopilot)

GKE Autopilot automatically provisions the right GPU type based on your resource requests:

| GPU Type | Resource Request | Use Case |
|----------|-----------------|----------|
| NVIDIA T4 | `nvidia.com/gpu: "1"` | Inference, small training |
| NVIDIA L4 | `nvidia.com/gpu: "1"` | Inference, video processing |
| NVIDIA A100 40GB | `nvidia.com/gpu: "1"` | Large-scale training |
| NVIDIA A100 80GB | `nvidia.com/gpu: "1"` | Large model training |
| NVIDIA H100 80GB | `nvidia.com/gpu: "1"` | Cutting-edge AI workloads |

**Autopilot automatically selects the GPU type based on availability and your resource requests!**

---

## Multi-Node GPU Training

### GKE Autopilot
GKE Autopilot supports multi-node GPU training with automatic node provisioning:

```yaml
apiVersion: kubeflow.org/v1
kind: PyTorchJob
metadata:
  name: multi-node-training
spec:
  pytorchReplicaSpecs:
    Master:
      replicas: 1
      template:
        spec:
          containers:
          - name: pytorch
            image: pytorch/pytorch:2.0.0-cuda11.7-cudnn8-runtime
            resources:
              requests:
                nvidia.com/gpu: "4"
                cpu: "16"
                memory: "64Gi"
              limits:
                nvidia.com/gpu: "4"
    Worker:
      replicas: 3
      template:
        spec:
          containers:
          - name: pytorch
            image: pytorch/pytorch:2.0.0-cuda11.7-cudnn8-runtime
            resources:
              requests:
                nvidia.com/gpu: "4"
                cpu: "16"
                memory: "64Gi"
              limits:
                nvidia.com/gpu: "4"
```

**How it works:**
1. Autopilot reads resource requests
2. Automatically provisions 4 GPU nodes (1 master + 3 workers)
3. Places pods on separate nodes for distributed training
4. Automatically deallocates nodes when job completes

**Note:** Pod-to-pod communication works seamlessly across nodes with GVNic networking!

---

## Verify Operators

```bash
# Check Kueue
kubectl get pods -n kueue-system

# Check Training Operator
kubectl get pods -n kubeflow

# Check nodes (Autopilot provisions on-demand)
kubectl get nodes
```

## Configuration

### Variables

Edit `terraform.tfvars`:

```hcl
# Basic configuration
project_id      = "your-project-id"
region          = "us-central1"
zone            = "us-central1-a"
environment     = "dev"
cluster_name    = "quantum"

# Node pools
cpu_machine_type    = "n2-standard-16"
cpu_min_nodes       = 1
cpu_max_nodes       = 10

gpu_machine_type    = "a2-highgpu-1g"
gpu_accelerator_type = "nvidia-tesla-a100"
gpu_min_nodes       = 0
gpu_max_nodes       = 20

# Storage
enable_filestore       = true
filestore_tier         = "BASIC_SSD"
filestore_capacity_gb  = 1024

# Features
enable_spot                     = false
enable_gvnic                    = true
enable_compact_placement        = true
enable_workload_identity        = true
```

### Machine Types

**CPU Options:**
- `n2-standard-16`: 16 vCPU, 64 GB RAM
- `n2-standard-32`: 32 vCPU, 128 GB RAM
- `n2-highmem-32`: 32 vCPU, 256 GB RAM
- `c2-standard-60`: 60 vCPU, 240 GB RAM (compute-optimized)

**GPU Options:**
- `a2-highgpu-1g`: 12 vCPU, 85 GB, 1x A100 40GB
- `a2-highgpu-2g`: 24 vCPU, 170 GB, 2x A100 40GB
- `a2-highgpu-4g`: 48 vCPU, 340 GB, 4x A100 40GB
- `a2-highgpu-8g`: 96 vCPU, 680 GB, 8x A100 40GB
- `a2-ultragpu-1g`: 12 vCPU, 170 GB, 1x A100 80GB
- `a2-ultragpu-8g`: 96 vCPU, 1360 GB, 8x A100 80GB

## Storage

### Google Cloud Filestore

High-performance NFS storage with tiers:
- **BASIC_HDD**: 100 MB/s per TB (min 1TB)
- **BASIC_SSD**: 360 MB/s per TB (min 2.5TB, default 1TB)
- **HIGH_SCALE_SSD**: 1200 MB/s per TB (min 10TB)
- **ENTERPRISE**: Up to 1200 MB/s per TB with HA

### Usage in Jobs

```yaml
volumes:
- name: shared-data
  persistentVolumeClaim:
    claimName: quantum-shared-storage
```

## Networking

### GVNic (Google Virtual NIC)

- 200 Gbps bandwidth per VM
- Lower latency than virtio-net
- Better packet processing performance
- **Enabled by default** in this configuration

### Compact Placement

For multi-node GPU jobs requiring low latency:
- Nodes placed in same physical rack
- <2μs latency between nodes
- **Enabled by default** for GPU nodes

## Cost Optimization

### Development Environment

```hcl
environment        = "dev"
cpu_min_nodes      = 1
gpu_min_nodes      = 0
enable_spot        = true
filestore_tier     = "BASIC_HDD"
```

**Estimated Cost:** ~$300-500/month (without GPU usage)

### Production Environment

```hcl
environment        = "prod"
cpu_min_nodes      = 3
gpu_min_nodes      = 0
enable_spot        = false
filestore_tier     = "BASIC_SSD"
```

**Estimated Cost:** ~$1,500-3,000/month (base) + GPU usage

### GPU Costs (us-central1)

- **a2-highgpu-1g (1x A100 40GB)**: ~$3.67/hour
- **a2-highgpu-8g (8x A100 40GB)**: ~$29.39/hour
- **a2-ultragpu-8g (8x A100 80GB)**: ~$49.39/hour
- **Preemptible**: 60-91% savings (not for production)

### Cost Monitoring

```bash
# View costs by label
gcloud billing accounts list
gcloud billing accounts get-iam-policy BILLING_ACCOUNT_ID

# Export to BigQuery for analysis
# https://console.cloud.google.com/billing/export
```

## Monitoring

### Cloud Console

```bash
# Open GKE dashboard
gcloud console clusters describe gke-quantum-dev --region us-central1

# Open Cloud Monitoring
open "https://console.cloud.google.com/monitoring"
```

### Grafana

```bash
# Get Grafana password
kubectl get secret -n monitoring prometheus-grafana \
  -o jsonpath="{.data.admin-password}" | base64 -d

# Port forward
kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80

# Open http://localhost:3000 (admin / password from above)
```

### GPU Metrics

```bash
# View GPU utilization
kubectl get pods -n gpu-operator -l app=nvidia-dcgm-exporter

# Query Prometheus for GPU metrics
kubectl port-forward -n monitoring svc/prometheus-kube-prometheus-prometheus 9090:9090

# Open http://localhost:9090 and query:
# DCGM_FI_DEV_GPU_UTIL
# DCGM_FI_DEV_MEM_COPY_UTIL
```

## Cleanup

```bash
# Destroy all resources
terraform destroy

# Manually delete any remaining resources
gcloud container clusters list
gcloud compute disks list
gcloud filestore instances list
```

## Troubleshooting

### Issue: GKE cluster creation fails

**Solution:** Check quotas
```bash
gcloud compute project-info describe --project=PROJECT_ID
```

### Issue: GPU nodes not provisioning

**Solution:** Check GPU quota and availability
```bash
gcloud compute accelerator-types list --filter="zone:us-central1-a"
gcloud compute regions describe us-central1
```

### Issue: Filestore mount fails

**Solution:** Verify Filestore CSI driver
```bash
kubectl get pods -n kube-system -l app=gcp-filestore-csi-driver
kubectl logs -n kube-system -l app=gcp-filestore-csi-driver
```

### Issue: Workload Identity errors

**Solution:** Bind service accounts
```bash
# Example for pod to access GCS
gcloud iam service-accounts add-iam-policy-binding \
  my-gsa@PROJECT_ID.iam.gserviceaccount.com \
  --role roles/iam.workloadIdentityUser \
  --member "serviceAccount:PROJECT_ID.svc.id.goog[NAMESPACE/KSA_NAME]"
```

## Next Steps

1. Submit test job: `quantum submit test/fixtures/pytorch_train.sh`
2. View queue: `quantum queue`
3. Check logs: `quantum logs <job-id>`

## Support

- **Docs:** https://github.com/quantumhpc/quantum
- **Issues:** https://github.com/quantumhpc/quantum/issues
- **GKE Docs:** https://cloud.google.com/kubernetes-engine/docs
