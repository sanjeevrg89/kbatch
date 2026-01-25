# Oracle OKE Examples

This directory contains examples for deploying ML/HPC workloads to Oracle Cloud Infrastructure (OCI) Kubernetes Engine (OKE) using QuantumHPC.

## Prerequisites

1. **Oracle OKE Cluster**: Deploy using Terraform in `infrastructure/oracle/`
2. **Kubeconfig**: Download from OCI Console or generate with OCI CLI
3. **GPU Nodes**: Cluster must have GPU node pools (VM.GPU.A100.1 or VM.GPU.H100-1-80GB)
4. **Operators**: Kueue and Training Operator installed (handled by Terraform)

## Setup

### 1. Set Environment Variables

```bash
export ORACLE_KUBECONFIG=~/.kube/oracle-config
export ORACLE_NAMESPACE=default
```

### 2. Verify Cluster Access

```bash
kubectl --kubeconfig=$ORACLE_KUBECONFIG get nodes
```

## Examples

### deploy-pytorch.go

Deploys a distributed PyTorch training job with:
- 1 master node
- 1 worker node
- 8 A100/H100 GPUs per node (16 total)
- NCCL for distributed communication

**Run:**
```bash
go run deploy-pytorch.go
```

**Expected Output:**
```
Creating Oracle OKE client (kubeconfig: ~/.kube/oracle-config, namespace: default)...
Creating PyTorchJob: pytorch-training-1234567890
Successfully deployed PyTorchJob: pytorch-training-1234567890
Job deployed to Oracle OKE with:
  - 1 master replica
  - 1 worker replica
  - 8 A100 GPUs per replica (16 total)

Monitoring job status...
Job status: Pending
Job status: Running
Job status: Succeeded

Listing all PyTorchJobs in namespace...
Found 1 PyTorchJobs
  - pytorch-training-1234567890

Example completed successfully!
```

## Oracle-Specific Notes

### GPU Shapes
Oracle OKE supports these GPU shapes:
- `VM.GPU.A10.1`: 1x NVIDIA A10 (24GB)
- `VM.GPU.A100.1`: 1x NVIDIA A100 (40GB)
- `VM.GPU.H100-1-80GB`: 1x NVIDIA H100 (80GB)

For multi-GPU nodes, use instance types like:
- `BM.GPU4.8`: 8x A100 (40GB each) - 320GB total
- `BM.GPU.H100.8`: 8x H100 (80GB each) - 640GB total

### Node Selectors
If using specific node pools, add selectors:
```go
NodeSelector: map[string]string{
    "oci.oraclecloud.com/node-pool": "gpu-pool",
    "node.kubernetes.io/instance-type": "VM.GPU.A100.1",
}
```

### Tolerations
GPU nodes may have taints:
```go
Tolerations: []corev1.Toleration{
    {
        Key:      "nvidia.com/gpu",
        Operator: "Exists",
        Effect:   "NoSchedule",
    },
}
```

## Troubleshooting

### Issue: "No GPU nodes available"
**Solution:** Check node pool status:
```bash
kubectl get nodes -o wide
kubectl describe node <node-name>
```

### Issue: "Failed to pull image"
**Solution:** Verify image registry access:
```bash
kubectl create secret docker-registry oci-registry \
  --docker-server=<region>.ocir.io \
  --docker-username='<tenancy>/<username>' \
  --docker-password='<auth-token>'
```

### Issue: "Job stuck in Pending"
**Solution:** Check resource availability:
```bash
kubectl describe pytorchjob <job-name>
kubectl get events --sort-by='.lastTimestamp'
```

## Next Steps

1. Modify `createPodTemplate()` for your training code
2. Add persistent storage (OCI Block Volumes or File Storage)
3. Configure networking (VCN, security lists)
4. Set up monitoring (OCI Monitoring + Grafana)
5. Scale to multi-region deployments

## Documentation

- [Oracle OKE Documentation](https://docs.oracle.com/en-us/iaas/Content/ContEng/home.htm)
- [OCI GPU Instances](https://docs.oracle.com/en-us/iaas/Content/Compute/References/computeshapes.htm#gpu)
- [QuantumHPC Architecture](/ARCHITECTURE.md)
