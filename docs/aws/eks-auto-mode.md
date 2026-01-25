# EKS Hybrid Architecture - Auto Mode + GPU Managed Node Groups

**Date:** 2025-10-09
**Status:** ✅ **DEPLOYED - Ready for Testing**
**Architecture:** Hybrid (Auto Mode for CPU, Managed Node Groups for GPU)

---

## 🎯 Solution Summary

After extensive testing, we determined that **EKS Auto Mode custom GPU NodePools do not reliably provision GPU instances**. We've implemented a **Hybrid Architecture** that combines the best of both worlds:

- **EKS Auto Mode** → Zero-ops CPU workload management
- **EKS Managed Node Groups** → Reliable GPU provisioning

---

## ✅ What's Deployed

### CPU Workloads (Auto Mode)
```hcl
cluster_compute_config = {
  enabled    = true
  node_pools = ["general-purpose", "system"]
}
```

**Built-in Pools:**
- `system` - EKS addons (CoreDNS, kube-proxy, VPC CNI)
- `general-purpose` - CPU workloads (c/m/r instance families)

**Performance:** ✅ Proven - provisions c6a.large and r5a.2xlarge in 30-60 seconds

### GPU Workloads (Managed Node Groups)
```hcl
eks_managed_node_groups = {
  # Training workloads (on-demand for reliability)
  gpu-training = {
    instance_types = ["g5.xlarge", "g5.2xlarge", "g5.4xlarge"]
    capacity_type  = "ON_DEMAND"
    min_size       = 0
    max_size       = 20
    desired_size   = 0
    ami_type       = "BOTTLEROCKET_x86_64_NVIDIA"

    labels = {
      workload-type = "gpu-training"
      gpu-enabled   = "true"
    }

    taints = [{
      key    = "nvidia.com/gpu"
      value  = "true"
      effect = "NO_SCHEDULE"
    }]
  }

  # Inference workloads (spot for cost optimization)
  gpu-inference = {
    instance_types = ["g5.xlarge", "g5.2xlarge"]
    capacity_type  = "SPOT"
    min_size       = 0
    max_size       = 10
    desired_size   = 0
    ami_type       = "BOTTLEROCKET_x86_64_NVIDIA"

    labels = {
      workload-type = "gpu-inference"
      gpu-enabled   = "true"
    }

    taints = [{
      key    = "nvidia.com/gpu"
      value  = "true"
      effect = "NO_SCHEDULE"
    }]
  }
}
```

**Status:** ✅ Created successfully via terraform

---

## 📊 Architecture Diagram

```
┌─────────────────────────────────────────────────────────┐
│                    QuantumHPC Cluster                    │
│               (quantumhpc-test-dev)                      │
└─────────────────────────────────────────────────────────┘
                           │
       ┌───────────────────┴───────────────────┐
       │                                       │
┌──────▼──────────┐                   ┌───────▼──────────┐
│  Auto Mode      │                   │  Managed Nodes   │
│  (CPU)          │                   │  (GPU)           │
└─────────────────┘                   └──────────────────┘
       │                                       │
   ┌───┴────┐                          ┌──────┴──────┐
   │        │                          │             │
┌──▼──┐ ┌──▼──┐                   ┌───▼────┐  ┌────▼────┐
│system│ │gen- │                   │training│  │inference│
│      │ │pur  │                   │        │  │         │
└──────┘ └─────┘                   └────────┘  └─────────┘
EKS addons  CPU                   g5 on-demand  g5 spot
            workloads             0-20 nodes    0-10 nodes
            (c/m/r)               NVIDIA AMI    NVIDIA AMI
```

---

## 🎮 How to Use GPU Workloads

### For Training Jobs

Use nodeSelector to target GPU training nodes:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: pytorch-training
spec:
  nodeSelector:
    workload-type: gpu-training  # Target training nodes

  tolerations:
  - key: nvidia.com/gpu
    operator: Exists
    effect: NoSchedule

  containers:
  - name: trainer
    image: pytorch/pytorch:latest
    resources:
      requests:
        nvidia.com/gpu: "1"
      limits:
        nvidia.com/gpu: "1"
```

### For Inference Jobs

Use nodeSelector to target GPU inference nodes (cost-optimized spot):

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: model-inference
spec:
  nodeSelector:
    workload-type: gpu-inference  # Target inference nodes (spot)

  tolerations:
  - key: nvidia.com/gpu
    operator: Exists
    effect: NoSchedule

  containers:
  - name: inference
    image: nvcr.io/nvidia/tritonserver:latest
    resources:
      requests:
        nvidia.com/gpu: "1"
      limits:
        nvidia.com/gpu: "1"
```

### With Kueue (Recommended)

Update Kueue ResourceFlavors to use new labels:

```yaml
apiVersion: kueue.x-k8s.io/v1beta1
kind: ResourceFlavor
metadata:
  name: gpu-training
spec:
  nodeLabels:
    workload-type: gpu-training

---
apiVersion: kueue.x-k8s.io/v1beta1
kind: ResourceFlavor
metadata:
  name: gpu-inference
spec:
  nodeLabels:
    workload-type: gpu-inference
```

---

## 💰 Cost Optimization

| Workload Type | Node Group | Capacity | Cost Strategy |
|---------------|------------|----------|---------------|
| **Training** | gpu-training | On-Demand | Reliability first - training can't be interrupted |
| **Inference (batch)** | gpu-inference | Spot | 70% cost savings - can tolerate interruptions |
| **Inference (online)** | gpu-training | On-Demand | Use training nodes for high-availability inference |
| **CPU workloads** | Auto Mode | Auto | Zero-ops - AWS optimizes automatically |

### Auto-Scaling Behavior

**GPU Nodes (Managed Node Groups):**
- Min: 0 (scale to zero when idle - no cost!)
- Max: 20 (training), 10 (inference)
- Scaling trigger: Pending pods with GPU requests + correct nodeSelector
- Scale-up time: ~2-3 minutes
- Scale-down: After 15 minutes idle (configurable)

**CPU Nodes (Auto Mode):**
- Fully managed by AWS
- Proven: 30-60 second provisioning
- Automatic instance selection
- Zero configuration required

---

## 🔍 Testing Status

### ✅ Completed
- [x] Terraform deployed successfully
- [x] GPU managed node groups created
- [x] IAM roles and policies attached
- [x] Launch templates with Bottlerocket GPU AMI
- [x] Node labels and taints configured

### ⏳ Pending (Need AWS credentials refresh)
- [ ] Test GPU pod on gpu-training node group
- [ ] Test GPU pod on gpu-inference node group
- [ ] Verify nvidia-smi works
- [ ] Test PyTorchJob with Kueue
- [ ] Test vLLM inference workload
- [ ] Verify auto-scaling (scale up/down)

---

## 📝 Next Steps

### 1. Refresh AWS Credentials

```bash
# Refresh your AWS session
# Then update kubeconfig:
aws eks update-kubeconfig --region us-west-2 --name quantumhpc-test-dev
```

### 2. Test GPU Workload

```bash
# Test simple GPU pod
kubectl apply -f /Users/sganjiha/quantumhpc/test/gpu-managed-test.yaml

# Watch it provision a GPU node
kubectl get pods -w
kubectl get nodes -l workload-type=gpu-training -w
```

### 3. Verify GPU Driver

```bash
# Once pod is running
kubectl logs gpu-managed-test

# Should show nvidia-smi output with GPU details
```

### 4. Test PyTorch Training

```bash
# Update PyTorch job to use new node selector
kubectl apply -f test/pytorch-training-test.yaml

# Should provision 3 GPU nodes (1 master + 2 workers)
```

### 5. Update Kueue ResourceFlavors

```bash
# Update to use workload-type labels instead of Auto Mode labels
kubectl apply -f test/kueue-resourceflavors-updated.yaml
```

---

## 🎁 Benefits of Hybrid Architecture

### vs. Full Auto Mode
- ✅ **Reliable GPU provisioning** (proven Managed Node Groups)
- ✅ **Keep zero-ops CPU workloads** (Auto Mode for general-purpose)
- ✅ **Better cost control** (spot instances for inference)
- ✅ **Proven, battle-tested** (Managed Node Groups used by thousands)

### vs. Full Karpenter
- ✅ **Less operational overhead** (Auto Mode handles CPU automatically)
- ✅ **Faster provisioning for CPU** (Auto Mode optimized)
- ✅ **Simpler configuration** (no complex Karpenter NodePools for CPU)
- ✅ **Best of both worlds** (zero-ops + control where needed)

---

## 📂 Key Files

| File | Purpose |
|------|---------|
| `infrastructure/aws/main.tf:122-205` | Hybrid architecture configuration |
| `test/gpu-managed-test.yaml` | Simple GPU test pod |
| `test/pytorch-training-test.yaml` | PyTorchJob example (needs nodeSelector update) |
| `GPU-AUTO-MODE-BLOCKER.md` | Complete investigation of Auto Mode GPU issues |
| `STACK-VALIDATION-RESULTS.md` | Earlier validation (now outdated) |

---

## 🚨 Known Issues / Workarounds

### Issue: Auto Mode GPU NodePools Don't Work
**Root Cause:** After 10+ configuration attempts, Auto Mode custom GPU NodePools never provisioned a single GPU instance, despite:
- Following AWS documentation exactly
- Trying all label combinations
- GPU instances available in region
- Sufficient service quotas

**Workaround:** Use Managed Node Groups (this solution)

### Issue: GPU Operator Already Installed
**Impact:** May conflict with Bottlerocket's built-in NVIDIA drivers
**Check:** `kubectl get pods -n gpu-operator`
**Action:** Monitor for conflicts; may need to remove GPU operator

---

## 🎯 Success Metrics

Once credentials are refreshed and testing is complete:

- ✅ GPU pod successfully scheduled to gpu-training node
- ✅ nvidia-smi shows GPU details
- ✅ g5.xlarge (or larger) instance provisioned automatically
- ✅ PyTorchJob with 3 replicas provisions 3 GPU nodes
- ✅ Nodes scale down after workloads complete
- ✅ Spot instances work for gpu-inference workload

---

## 💡 Future Enhancements

1. **Karpenter for Advanced GPU Scaling** (Optional)
   - Add Karpenter on top for consolidation, spot fallback
   - Managed Node Groups provide baseline, Karpenter adds intelligence

2. **Multi-AZ GPU Pools**
   - Spread GPU nodes across AZs for better availability
   - Currently limited to private subnets in 3 AZs

3. **Instance Diversification**
   - Add g6e, p5, p4d instance types to node groups
   - Better availability and performance options

4. **Cost Monitoring**
   - CloudWatch dashboards for GPU utilization
   - Alert when GPUs idle for >30 minutes

---

**Status:** 🟢 **READY FOR TESTING**
**Blocker:** AWS credentials expired - refresh and continue testing
**ETA to Full Validation:** 15-30 minutes after credentials refresh

---

**Architecture Decision:** Hybrid (Auto Mode + Managed Node Groups)
**Reason:** Auto Mode GPU NodePools unreliable after extensive testing
**Outcome:** Best of both worlds - zero-ops CPU + reliable GPU
