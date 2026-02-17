# Oracle OKE Infrastructure for QuantumHPC

This directory contains Terraform configuration for deploying a production-ready Oracle Cloud Infrastructure (OCI) Kubernetes Engine (OKE) cluster optimized for ML/HPC workloads.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     Oracle OKE Cluster                      │
├─────────────────────────────────────────────────────────────┤
│  Control Plane (Oracle-managed, FREE)                       │
│  - Kubernetes 1.28+                                         │
│  - HA across 3 Availability Domains                         │
│  - Automatic upgrades                                       │
└─────────────────────────────────────────────────────────────┘
                            │
        ┌───────────────────┴───────────────────┐
        │                                       │
┌───────▼────────┐                  ┌──────────▼─────────┐
│ System Nodes   │                  │   GPU Nodes        │
│ (CPU-only)     │                  │   (Autoscaling)    │
├────────────────┤                  ├────────────────────┤
│ 2-4 nodes      │                  │ 0-10 nodes         │
│ E4.Flex        │                  │ VM.GPU.A100.1      │
│ For system     │                  │ OR                 │
│ workloads      │                  │ VM.GPU.H100-1-80GB │
└────────────────┘                  │ OR                 │
                                    │ BM.GPU4.8          │
                                    └────────────────────┘
```

## Features

- **Managed Control Plane**: OKE control plane is fully managed and FREE
- **GPU Node Pools**: A100, H100, or multi-GPU bare metal instances
- **Autoscaling**: Scale GPU nodes from 0 to 10 based on demand
- **High Performance**: RDMA networking, NVMe local storage
- **Storage**: Block Volumes and File Storage integration
- **Operators**: Pre-installed Kueue, Training Operator, KubeRay, MPI, Spark

## Prerequisites

1. **Oracle Cloud Account**: Free tier or paid account
2. **OCI CLI**: Install from https://docs.oracle.com/en-us/iaas/Content/API/SDKDocs/cliinstall.htm
3. **Terraform**: Version 1.5.0+
4. **kubectl**: For cluster management

## Setup

### 1. Configure OCI CLI

```bash
oci setup config
```

This creates `~/.oci/config` with your credentials.

### 2. Create terraform.tfvars

```hcl
# OCI Authentication (if not using CLI config)
tenancy_ocid     = "ocid1.tenancy.oc1..aaaaaa..."
user_ocid        = "ocid1.user.oc1..aaaaaa..."
fingerprint      = "aa:bb:cc:dd:ee:ff:..."
private_key_path = "~/.oci/oci_api_key.pem"
region           = "us-ashburn-1"

# Cluster Configuration
cluster_name = "quantum-oke"
environment  = "prod"

# GPU Configuration
gpu_node_shape      = "VM.GPU.A100.1"  # or VM.GPU.H100-1-80GB
gpu_node_count_min  = 0
gpu_node_count_max  = 10

# Networking
vcn_cidr = "10.0.0.0/16"
```

### 3. Deploy Infrastructure

```bash
# Initialize Terraform
terraform init

# Review plan
terraform plan

# Deploy (takes ~15-20 minutes)
terraform apply
```

### 4. Configure kubectl

```bash
# Get kubeconfig
oci ce cluster create-kubeconfig \
  --cluster-id $(terraform output -raw cluster_id) \
  --region us-ashburn-1 \
  --file ~/.kube/oracle-config

# Use the cluster
export KUBECONFIG=~/.kube/oracle-config
kubectl get nodes
```

## GPU Node Shapes

Oracle offers these GPU shapes for OKE:

| Shape | GPUs | GPU Memory | CPU | RAM | Network | Use Case |
|-------|------|------------|-----|-----|---------|----------|
| VM.GPU.A10.1 | 1x A10 | 24GB | 15 | 240GB | 24.6 Gbps | Inference |
| VM.GPU.A100.1 | 1x A100 | 40GB | 15 | 240GB | 24.6 Gbps | Training |
| VM.GPU.H100-1-80GB | 1x H100 | 80GB | 48 | 768GB | 200 Gbps | Large models |
| BM.GPU4.8 | 8x A100 | 320GB | 128 | 2TB | 2x 100 Gbps | Multi-GPU |
| BM.GPU.H100.8 | 8x H100 | 640GB | 128 | 2TB | 8x 200 Gbps | Massive training |

**Recommendation**: Start with `VM.GPU.A100.1` for most workloads.

## Cost Optimization

### OKE Control Plane: FREE
Unlike AWS/GCP, Oracle doesn't charge for the control plane.

### Node Costs (approximate)
- **VM.GPU.A100.1**: $2.95/hour (~$2,124/month)
- **VM.GPU.H100-1-80GB**: $4.50/hour (~$3,240/month)
- **BM.GPU4.8**: $15.00/hour (~$10,800/month)
- **System nodes**: $0.10-0.20/hour (~$72-144/month)

### Cost Saving Tips
1. **Autoscaling**: Scale GPU nodes to 0 when not in use
2. **Preemptible Instances**: Use preemptible GPU nodes (not yet supported in OKE)
3. **Spot Pricing**: Monitor for spot availability
4. **Right-sizing**: Use VM instances instead of bare metal for smaller jobs

## Networking

### VCN Architecture
- **VCN CIDR**: 10.0.0.0/16
- **Public Subnet**: 10.0.1.0/24 (load balancers)
- **Private Subnet**: 10.0.2.0/24 (nodes)
- **Pods CIDR**: 10.244.0.0/16
- **Services CIDR**: 10.96.0.0/16

### Security
- System nodes in private subnet
- GPU nodes in private subnet
- API endpoint can be public or private
- Security lists control ingress/egress

## Storage

### Block Volumes
- High-performance block storage
- Supports ReadWriteOnce (RWO)
- Automatically provisioned via StorageClasses
- Backup policies available

### File Storage
- Shared NFS storage
- Supports ReadWriteMany (RWX)
- Ideal for multi-node training
- Scales to petabytes

## Monitoring

### OCI Monitoring
- Cluster metrics automatically collected
- Custom metrics via API
- Alarms and notifications

### Kubernetes Dashboard
```bash
kubectl proxy
# Open: http://localhost:8001/api/v1/namespaces/kubernetes-dashboard/services/https:kubernetes-dashboard:/proxy/
```

## Troubleshooting

### Issue: "Service limits exceeded"
**Solution**: Request limit increase in OCI Console:
```
Governance → Limits, Quotas and Usage → Request a service limit increase
```

### Issue: "No GPU nodes available"
**Solution**: Check GPU availability in your region:
```bash
oci compute shape list --compartment-id <compartment-ocid> | grep GPU
```

### Issue: "Cluster creation failed"
**Solution**: Check OCI Console → Containers → Kubernetes Clusters for error details.

### Issue: "Can't access cluster"
**Solution**: Verify kubeconfig:
```bash
kubectl config view
kubectl cluster-info
```

## Upgrading

### Kubernetes Version
```bash
# List available versions
oci ce cluster-options get --cluster-option-id all

# Upgrade cluster
terraform apply -var="kubernetes_version=v1.29.1"
```

### Node Pool
```bash
# Update node pool image
terraform apply -var="node_pool_image_id=<new-image-ocid>"
```

## Cleanup

```bash
# Destroy all resources
terraform destroy

# Verify deletion in OCI Console
oci ce cluster list --compartment-id <compartment-ocid>
```

**Warning**: This will delete all resources including persistent volumes!

## Integration with QuantumHPC

After deployment, use the cluster with QuantumHPC:

```bash
# Submit job to Oracle OKE
quantum submit \
  --cluster oracle \
  --kubeconfig ~/.kube/oracle-config \
  pytorch_train.sh

# Monitor jobs
quantum queue --cluster oracle
quantum logs <job-id> --cluster oracle
```

## References

- [Oracle OKE Documentation](https://docs.oracle.com/en-us/iaas/Content/ContEng/home.htm)
- [OCI GPU Shapes](https://docs.oracle.com/en-us/iaas/Content/Compute/References/computeshapes.htm#gpu)
- [OCI Terraform Provider](https://registry.terraform.io/providers/oracle/oci/latest/docs)
- [QuantumHPC Documentation](/README.md)

## Support

For issues:
1. Check [OCI Service Status](https://ocistatus.oraclecloud.com/)
2. Review [OCI Known Issues](https://docs.oracle.com/en-us/iaas/releasenotes/)
3. Contact Oracle Support
4. Open issue on QuantumHPC GitHub
