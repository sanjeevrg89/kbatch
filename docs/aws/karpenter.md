# Karpenter: Correct Architecture for QuantumHPC

**Date:** October 7, 2025 - 11:45 PM PST

---

## ❌ What We Did Wrong (Current Deployment)

### Incorrect Approach:
```
EKS Cluster
├── Managed Node Group: CPU (t3.xlarge)  ✅ Correct
└── Managed Node Group: GPU (g5.xlarge)  ❌ WRONG - Should use Karpenter!
```

**Problem:** Using EKS Managed Node Groups for GPU is static and doesn't leverage Karpenter's dynamic provisioning

---

## ✅ Correct Architecture

### Proper Karpenter Implementation:

```
EKS Cluster
├── Managed Node Group: CPU baseline (2-5 nodes)  ✅ Static baseline
│   └── t3.xlarge, t3.2xlarge
│
└── Karpenter Controller  ✅ Dynamic scaling
    ├── NodePool: gpu-pool
    │   ├── EC2NodeClass: gpu-nodes
    │   ├── Instance Types: g5.xlarge, g5.2xlarge, g5.4xlarge
    │   ├── Capacity: On-Demand (or Spot)
    │   └── Taints: nvidia.com/gpu=true:NoSchedule
    │
    └── NodePool: cpu-pool (optional - for burst capacity)
        ├── EC2NodeClass: cpu-nodes
        ├── Instance Types: c5.2xlarge, c5.4xlarge, c6i.*
        └── Capacity: Spot + On-Demand mix
```

---

## Key Concepts

### 1. NodePool (Karpenter v1 API)

**What it is:** Defines the constraints and requirements for nodes that Karpenter can provision

**Example:**
```yaml
apiVersion: karpenter.sh/v1
kind: NodePool
metadata:
  name: gpu-pool
spec:
  template:
    spec:
      requirements:
        - key: node.kubernetes.io/instance-type
          operator: In
          values: ["g5.xlarge", "g5.2xlarge"]  # GPU instance types
        - key: karpenter.k8s.aws/instance-gpu-count
          operator: Gt
          values: ["0"]  # Must have GPUs
      nodeClassRef:
        kind: EC2NodeClass
        name: gpu-nodes
      taints:
        - key: nvidia.com/gpu
          value: "true"
          effect: NoSchedule  # Only GPU workloads can schedule here
  limits:
    nvidia.com/gpu: 100  # Max 100 GPUs across all nodes in this pool
```

### 2. EC2NodeClass (AWS-specific)

**What it is:** Defines AWS-specific configuration for nodes (AMI, IAM role, user data, etc.)

**Example:**
```yaml
apiVersion: karpenter.k8s.aws/v1
kind: EC2NodeClass
metadata:
  name: gpu-nodes
spec:
  amiFamily: AL2  # Amazon Linux 2
  role: KarpenterNodeRole-quantumhpc-test-dev
  subnetSelectorTerms:
    - tags:
        karpenter.sh/discovery: quantumhpc-test-dev
  securityGroupSelectorTerms:
    - tags:
        karpenter.sh/discovery: quantumhpc-test-dev
  instanceProfile: KarpenterNodeInstanceProfile
  userData: |
    #!/bin/bash
    /etc/eks/bootstrap.sh quantumhpc-test-dev
    # Install NVIDIA drivers
    sudo yum install -y nvidia-container-toolkit
```

### 3. How Karpenter Works

```
1. Pod scheduled with GPU request
   ↓
2. Karpenter watches for pending pods
   ↓
3. Checks NodePools for matching requirements
   ↓
4. Finds gpu-pool can satisfy the pod
   ↓
5. Uses EC2NodeClass (gpu-nodes) to provision
   ↓
6. Launches g5.xlarge with NVIDIA drivers
   ↓
7. Pod schedules on new node
   ↓
8. When idle, Karpenter consolidates/terminates
```

---

## Why Karpenter > Managed Node Groups for GPU

### Managed Node Groups (What we incorrectly did)

❌ **Static:** Fixed min/max/desired size
❌ **Slow:** Takes 2-3 minutes to scale up
❌ **Wasteful:** Nodes run even when idle
❌ **Limited:** Can't mix instance types easily
❌ **Manual:** Need to update scaling config

### Karpenter (Correct approach)

✅ **Dynamic:** Provisions exactly what's needed
✅ **Fast:** Nodes ready in ~1 minute
✅ **Cost-efficient:** Deletes nodes when idle (consolidation)
✅ **Flexible:** Can choose from multiple instance types
✅ **Automatic:** No manual intervention needed
✅ **Bin-packing:** Optimizes placement across nodes

---

## Architecture: Hybrid Approach

### Best Practice

**Baseline Capacity (Managed Node Group):**
- 2-5 CPU nodes (t3.xlarge)
- Always running
- Handles system pods (CoreDNS, Kueue, operators)
- Provides stable baseline

**Dynamic Scaling (Karpenter):**
- 0-100 GPU nodes (g5.*)
- Provision on-demand when jobs submit
- Terminate when idle
- Handles all ML/HPC workloads

---

## Implementation Differences

### Current (WRONG) - Using Managed Node Groups

```hcl
eks_managed_node_groups = {
  cpu = { ... }  # ✅ Good
  gpu = {        # ❌ Bad - should use Karpenter
    instance_types = ["g5.xlarge"]
    min_size = 0
    max_size = 3
    desired_size = 0
  }
}
```

### Correct - Using Karpenter

```hcl
# 1. Only CPU managed node group
eks_managed_node_groups = {
  cpu = { ... }  # ✅ Baseline
}

# 2. Karpenter module for IAM
module "karpenter" {
  source = "terraform-aws-modules/eks/aws//modules/karpenter"
  # Creates:
  # - IAM role for Karpenter controller
  # - IAM role for nodes
  # - Instance profile
  # - IRSA (IAM Roles for Service Accounts)
}

# 3. Helm install Karpenter
resource "helm_release" "karpenter" {
  repository = "oci://public.ecr.aws/karpenter"
  chart      = "karpenter"
  version    = "1.7.1"
}

# 4. Create NodePools (not node groups!)
resource "kubectl_manifest" "gpu_pool" {
  yaml_body = <<-YAML
    apiVersion: karpenter.sh/v1
    kind: NodePool
    metadata:
      name: gpu-pool
    spec:
      template:
        spec:
          requirements:
            - key: node.kubernetes.io/instance-type
              operator: In
              values: ["g5.xlarge", "g5.2xlarge"]
  YAML
}

# 5. Create EC2NodeClass (AWS config)
resource "kubectl_manifest" "gpu_ec2_class" {
  yaml_body = <<-YAML
    apiVersion: karpenter.k8s.aws/v1
    kind: EC2NodeClass
    metadata:
      name: gpu-nodes
    spec:
      amiFamily: AL2
      role: KarpenterNodeRole
  YAML
}
```

---

## Migration Plan

### Option 1: Destroy and Recreate (Clean Slate)

```bash
# 1. Backup current state
cd infrastructure/aws
terraform state pull > backup.tfstate

# 2. Destroy GPU managed node group
terraform destroy -target=module.eks.module.eks_managed_node_group[\"gpu\"]

# 3. Replace main.tf with main-karpenter.tf
mv main.tf main-old.tf
mv main-karpenter.tf main.tf

# 4. Apply new config
terraform init -upgrade
terraform apply

# 5. Verify Karpenter
kubectl get nodepools
kubectl get ec2nodeclasses
kubectl logs -n karpenter -l app.kubernetes.io/name=karpenter
```

### Option 2: In-Place Update (Safer)

```bash
# 1. Add Karpenter module to existing config
# 2. Remove GPU managed node group config
# 3. Apply incrementally
terraform apply -target=module.karpenter
terraform apply -target=helm_release.karpenter
terraform apply -target=kubectl_manifest.karpenter_node_pool_gpu

# 4. Once Karpenter working, remove GPU managed group
terraform apply -target=module.eks.module.eks_managed_node_group[\"gpu\"] -destroy
```

---

## Expected Behavior After Fix

### When PyTorch Job Submitted

```bash
$ ./quantum submit test/fixtures/pytorch_train.sh

# Job requests 32 GPUs (4 nodes × 8 GPUs)
# Current: g5.xlarge has 1 GPU, need 32 nodes (won't work!)
# Better: Use g5.12xlarge (4 GPUs) = 8 nodes
# Or: g5.48xlarge (8 GPUs) = 4 nodes
```

**Karpenter behavior:**
```
1. Pod created with:
   resources:
     requests:
       nvidia.com/gpu: 8

2. Karpenter sees pending pod

3. Checks NodePools:
   - gpu-pool allows g5.xlarge (1 GPU) ❌
   - gpu-pool allows g5.12xlarge (4 GPUs) ✅
   - gpu-pool allows g5.48xlarge (8 GPUs) ✅

4. Karpenter provisions:
   - 4x g5.48xlarge (8 GPUs each = 32 total)

5. Nodes join cluster in ~60 seconds

6. Pods schedule on new nodes

7. Training starts

8. When done, Karpenter waits 5 minutes (consolidateAfter)

9. Terminates idle GPU nodes

10. Cost savings: Only pay for GPU time used!
```

---

## Cost Impact

### Current (Managed Node Groups)

```
Scenario: Need 1 GPU for 1 hour job

Managed Node Group:
- Spin up g5.xlarge
- Wait 2-3 minutes
- Run job (1 hour)
- Node stays running until manually scaled down
- Cost: $1.006 × 24 hours = $24.14/day (if forgot to scale down!)
```

### With Karpenter

```
Scenario: Need 1 GPU for 1 hour job

Karpenter:
- Provision g5.xlarge (~60 seconds)
- Run job (1 hour)
- Idle for 5 minutes (consolidateAfter)
- Terminate node
- Cost: $1.006 × 1.1 hours = $1.11 (90% savings!)
```

---

## Summary

### What We Learned

1. **Managed Node Groups ≠ Karpenter**
   - Managed groups are static
   - Karpenter is dynamic

2. **GPU workloads need Karpenter**
   - Cost efficiency (pay per use)
   - Fast provisioning
   - Auto-cleanup

3. **Hybrid is best**
   - CPU baseline: Managed group
   - GPU dynamic: Karpenter

4. **Karpenter uses:**
   - NodePools (not node groups)
   - EC2NodeClasses (AWS config)
   - Dynamic provisioning

### Fixed Architecture

```
infrastructure/aws/main-karpenter.tf
├── EKS cluster
├── CPU managed node group (baseline)
├── Karpenter module (IAM roles)
├── Karpenter Helm chart (v1.7.1)
├── NodePool: gpu-pool
├── NodePool: cpu-pool
├── EC2NodeClass: gpu-nodes
└── EC2NodeClass: cpu-nodes
```

### Next Steps

1. **Apply corrected Terraform:**
   ```bash
   mv main.tf main-wrong.tf
   mv main-karpenter.tf main.tf
   terraform apply
   ```

2. **Verify Karpenter working:**
   ```bash
   kubectl get nodepools
   kubectl get ec2nodeclasses
   kubectl logs -n karpenter -f
   ```

3. **Test dynamic GPU provisioning:**
   ```bash
   ./quantum submit test/fixtures/pytorch_train.sh
   watch kubectl get nodes
   # Should see GPU nodes appear dynamically!
   ```

---

*Great catch on the architectural flaw! This is the correct implementation.* 🎯
