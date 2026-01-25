# QuantumHPC Hybrid Architecture
## Terraform + Cluster API + Flux GitOps

**Last Updated:** 2025-10-09
**Architecture:** Production-Grade Multi-Cloud HPC Platform

---

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────┐
│  LAYER 1: TERRAFORM (Foundation)                            │
│  • VPCs, Subnets, NAT Gateways, Internet Gateways          │
│  • IAM Roles, Policies, Service Accounts                    │
│  • S3, GCS, Azure Blob storage buckets                      │
│  • KMS keys, Secrets Manager                                │
│  • Peering, VPN (if needed)                                 │
│  Run once, rarely changes                                   │
└─────────────────────────────────────────────────────────────┘
                          ↓
┌─────────────────────────────────────────────────────────────┐
│  MANAGEMENT CLUSTER (Small EKS cluster)                     │
│  ┌────────────────────────────────────────────────────────┐ │
│  │  Cluster API Controllers                               │ │
│  │  • cluster-api-controller-manager                      │ │
│  │  • CAPA (AWS Provider)                                 │ │
│  │  • CAPG (GCP Provider)                                 │ │
│  │  • CAPZ (Azure Provider)                               │ │
│  └────────────────────────────────────────────────────────┘ │
│  ┌────────────────────────────────────────────────────────┐ │
│  │  Flux GitOps Controllers                               │ │
│  │  • source-controller                                   │ │
│  │  • kustomize-controller                                │ │
│  │  • helm-controller                                     │ │
│  │  • notification-controller                             │ │
│  └────────────────────────────────────────────────────────┘ │
│  ┌────────────────────────────────────────────────────────┐ │
│  │  Control Plane Services                                │ │
│  │  • MultiKueue Manager                                  │ │
│  │  • Cost Tracking Engine                                │ │
│  │  • Storage Gateway                                     │ │
│  │  • Unified Observability (Prometheus, Loki, Grafana)  │ │
│  └────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
                          ↓
┌─────────────────────────────────────────────────────────────┐
│  LAYER 2: CLUSTER API (Worker Clusters)                    │
│  Declarative Kubernetes-native cluster management          │
└─────────────────────────────────────────────────────────────┘
                          ↓
         ┌────────────────┼────────────────┐
         ↓                ↓                ↓
┌─────────────────┐ ┌─────────────────┐ ┌─────────────────┐
│ EKS (AWS)       │ │ GKE (GCP)       │ │ AKS (Azure)     │
│ Worker Cluster  │ │ Worker Cluster  │ │ Worker Cluster  │
└─────────────────┘ └─────────────────┘ └─────────────────┘
         ↓                ↓                ↓
┌─────────────────────────────────────────────────────────────┐
│  LAYER 3: FLUX GITOPS (Operators & Applications)           │
│  • Kueue, KAI Scheduler                                     │
│  • Training Operator (PyTorch, TensorFlow)                  │
│  • KubeRay, MPI Operator, Spark, Dask                      │
│  • NVIDIA GPU Operator                                      │
│  • Monitoring (Prometheus, DCGM)                            │
│  All clusters get same config automatically                 │
└─────────────────────────────────────────────────────────────┘
```

---

## Why This Architecture?

### Layer 1: Terraform (Foundation)
**What:** Cloud infrastructure that rarely changes
**Why Terraform:**
- ✅ Mature, stable, well-documented
- ✅ Excellent cloud provider support
- ✅ State management for infrastructure
- ✅ Great for one-time setup

**What We Create:**
- VPCs with proper CIDR planning
- IAM roles/policies for CAPI and workloads
- Storage buckets (S3, GCS, Blob)
- KMS keys for encryption
- Network peering (if multi-region)

### Layer 2: Cluster API (Clusters)
**What:** Kubernetes cluster lifecycle
**Why Cluster API:**
- ✅ Kubernetes-native (manage clusters like pods)
- ✅ Declarative (GitOps-friendly)
- ✅ Multi-cloud with consistent API
- ✅ Self-healing and auto-repair
- ✅ Easy to scale to 10, 50, 100+ clusters

**What We Create:**
- EKS, GKE, AKS clusters
- Node pools (CPU, GPU)
- Autoscaling configuration
- Cluster upgrades

### Layer 3: Flux GitOps (Applications)
**What:** Operators, applications, configuration
**Why Flux:**
- ✅ GitOps: All config in Git
- ✅ Automatic sync from Git to clusters
- ✅ Rollback easily (just git revert)
- ✅ Same operators on all clusters
- ✅ Progressive delivery (canary, blue-green)

**What We Deploy:**
- Kueue (worker mode on each cluster)
- Training Operator, KubeRay, MPI, Spark, Dask
- NVIDIA GPU Operator
- Monitoring stack

---

## Directory Structure

```
quantumhpc/
├── infrastructure/
│   ├── foundation/                    # Layer 1: Terraform
│   │   ├── aws/
│   │   │   ├── main.tf               # VPC, IAM, S3
│   │   │   ├── variables.tf
│   │   │   ├── outputs.tf            # Export VPC ID, IAM roles
│   │   │   └── terraform.tfvars
│   │   ├── gcp/
│   │   │   ├── main.tf               # VPC, IAM, GCS
│   │   │   ├── variables.tf
│   │   │   ├── outputs.tf
│   │   │   └── terraform.tfvars
│   │   └── azure/
│   │       ├── main.tf               # VNet, IAM, Blob
│   │       ├── variables.tf
│   │       ├── outputs.tf
│   │       └── terraform.tfvars
│   │
│   ├── management/                    # Management cluster
│   │   └── terraform/
│   │       ├── main.tf               # Small EKS cluster
│   │       ├── variables.tf
│   │       └── outputs.tf
│   │
│   └── clusters/                      # Layer 2: Cluster API
│       ├── aws-worker-1.yaml         # EKS cluster via CAPI
│       ├── aws-gpu-nodepool.yaml     # GPU nodes
│       ├── gcp-worker-1.yaml         # GKE cluster via CAPI
│       ├── gcp-gpu-nodepool.yaml
│       ├── azure-worker-1.yaml       # AKS cluster via CAPI
│       └── azure-gpu-nodepool.yaml
│
├── gitops/                            # Layer 3: Flux
│   ├── clusters/
│   │   ├── management/               # Flux bootstrap
│   │   ├── aws-worker-1/             # Cluster-specific config
│   │   ├── gcp-worker-1/
│   │   └── azure-worker-1/
│   │
│   ├── operators/                     # Shared operators
│   │   ├── kueue/
│   │   │   ├── kustomization.yaml
│   │   │   └── helmrelease.yaml
│   │   ├── training-operator/
│   │   ├── kuberay/
│   │   ├── mpi-operator/
│   │   ├── spark-operator/
│   │   ├── dask-operator/
│   │   └── nvidia-gpu-operator/
│   │
│   ├── multikueue/                    # MultiKueue setup
│   │   ├── manager.yaml              # Runs on management cluster
│   │   └── worker-configs.yaml       # Configure worker clusters
│   │
│   └── observability/                 # Monitoring stack
│       ├── prometheus/
│       ├── loki/
│       └── grafana/
│
├── pkg/                               # Go code
│   ├── multikueue/                   # Intelligent routing
│   │   ├── router.go
│   │   └── cost_optimizer.go
│   ├── billing/                      # Cost tracking
│   │   ├── tracker.go
│   │   └── api.go
│   └── storage/                      # Storage gateway
│       ├── gateway.go
│       └── sync.go
│
└── cmd/quantum/                      # CLI
    └── main.go
```

---

## Deployment Workflow

### Phase 1: Foundation (Run Once)

```bash
# 1. Deploy AWS foundation
cd infrastructure/foundation/aws
terraform init
terraform apply

# Output:
# vpc_id = "vpc-abc123"
# iam_role_arn = "arn:aws:iam::123:role/capi-controller"
# s3_bucket = "quantum-data-aws"

# 2. Deploy GCP foundation
cd ../gcp
terraform init
terraform apply

# 3. Deploy Azure foundation
cd ../azure
terraform init
terraform apply
```

### Phase 2: Management Cluster

```bash
# Deploy small EKS cluster for Cluster API
cd infrastructure/management/terraform
terraform init
terraform apply

# Configure kubectl
aws eks update-kubeconfig --name quantum-management --region us-east-1

# Verify
kubectl get nodes
# NAME                          STATUS   ROLE    AGE   VERSION
# ip-10-0-1-123.ec2.internal   Ready    <none>  1m    v1.28.0
# ip-10-0-2-456.ec2.internal   Ready    <none>  1m    v1.28.0
```

### Phase 3: Install Cluster API

```bash
# Install clusterctl CLI
curl -L https://github.com/kubernetes-sigs/cluster-api/releases/download/v1.7.0/clusterctl-linux-amd64 -o clusterctl
chmod +x clusterctl
sudo mv clusterctl /usr/local/bin/

# Initialize Cluster API with all providers
clusterctl init \
  --infrastructure aws,gcp,azure \
  --config clusterctl.yaml

# Verify
kubectl get pods -n capi-system
# NAME                                      READY   STATUS    RESTARTS   AGE
# capi-controller-manager-xxx               1/1     Running   0          1m
# capa-controller-manager-xxx               1/1     Running   0          1m
# capg-controller-manager-xxx               1/1     Running   0          1m
# capz-controller-manager-xxx               1/1     Running   0          1m
```

### Phase 4: Create Worker Clusters

```bash
# Apply Cluster API manifests
kubectl apply -f infrastructure/clusters/aws-worker-1.yaml
kubectl apply -f infrastructure/clusters/gcp-worker-1.yaml
kubectl apply -f infrastructure/clusters/azure-worker-1.yaml

# Watch clusters being created
kubectl get clusters -A --watch
# NAMESPACE   NAME            PHASE         AGE
# default     aws-worker-1    Provisioning  2m
# default     gcp-worker-1    Provisioning  2m
# default     azure-worker-1  Provisioning  2m

# After ~10 minutes:
# NAMESPACE   NAME            PHASE         AGE
# default     aws-worker-1    Provisioned   10m
# default     gcp-worker-1    Provisioned   10m
# default     azure-worker-1  Provisioned   10m

# Get kubeconfigs
clusterctl get kubeconfig aws-worker-1 > ~/.kube/aws-worker-1.kubeconfig
clusterctl get kubeconfig gcp-worker-1 > ~/.kube/gcp-worker-1.kubeconfig
clusterctl get kubeconfig azure-worker-1 > ~/.kube/azure-worker-1.kubeconfig

# Test connectivity
kubectl --kubeconfig ~/.kube/aws-worker-1.kubeconfig get nodes
```

### Phase 5: Install Flux GitOps

```bash
# Bootstrap Flux on management cluster
flux bootstrap github \
  --owner=quantumhpc \
  --repository=fleet \
  --branch=main \
  --path=gitops/clusters/management

# Flux will automatically:
# 1. Install itself on management cluster
# 2. Watch gitops/ directory in Git
# 3. Apply all manifests to worker clusters
# 4. Keep everything in sync

# Verify Flux is syncing
flux get kustomizations
# NAME            REVISION        SUSPENDED       READY   MESSAGE
# operators       main@sha1:abc   False           True    Applied
# multikueue      main@sha1:abc   False           True    Applied
# observability   main@sha1:abc   False           True    Applied
```

### Phase 6: Verify Operators on Worker Clusters

```bash
# Check AWS worker cluster
kubectl --kubeconfig ~/.kube/aws-worker-1.kubeconfig get pods -n kueue-system
# NAME                                READY   STATUS    RESTARTS   AGE
# kueue-controller-manager-xxx        2/2     Running   0          5m

kubectl --kubeconfig ~/.kube/aws-worker-1.kubeconfig get pods -n kubeflow
# NAME                                READY   STATUS    RESTARTS   AGE
# training-operator-xxx               1/1     Running   0          5m

# Same operators automatically installed on GCP and Azure workers!
```

---

## Key Cluster API Concepts

### 1. Cluster (Top-Level Resource)

```yaml
apiVersion: cluster.x-k8s.io/v1beta1
kind: Cluster
metadata:
  name: aws-worker-1
  namespace: default
spec:
  clusterNetwork:
    pods:
      cidrBlocks: ["192.168.0.0/16"]
    services:
      cidrBlocks: ["10.96.0.0/12"]

  # Reference to cloud-specific control plane
  controlPlaneRef:
    apiVersion: controlplane.cluster.x-k8s.io/v1beta2
    kind: AWSManagedControlPlane
    name: aws-worker-1-cp

  # Reference to cloud-specific infrastructure
  infrastructureRef:
    apiVersion: infrastructure.cluster.x-k8s.io/v1beta2
    kind: AWSManagedCluster
    name: aws-worker-1
```

### 2. Control Plane (Managed by Cloud)

```yaml
apiVersion: controlplane.cluster.x-k8s.io/v1beta2
kind: AWSManagedControlPlane
metadata:
  name: aws-worker-1-cp
spec:
  region: us-east-1
  version: v1.28
  eksClusterName: aws-worker-1

  # Use VPC from Terraform
  vpcId: vpc-abc123  # From foundation Terraform output

  # IAM role from Terraform
  iamRoleArn: arn:aws:iam::123:role/eks-cluster-role

  # Logging
  logging:
    apiServer: true
    audit: true
    authenticator: true
```

### 3. Node Pools (MachineDeployment)

```yaml
apiVersion: cluster.x-k8s.io/v1beta1
kind: MachineDeployment
metadata:
  name: aws-worker-1-gpu-a100
spec:
  clusterName: aws-worker-1
  replicas: 5

  template:
    spec:
      clusterName: aws-worker-1
      version: v1.28

      bootstrap:
        configRef:
          apiVersion: bootstrap.cluster.x-k8s.io/v1beta2
          kind: EKSConfig

      infrastructureRef:
        apiVersion: infrastructure.cluster.x-k8s.io/v1beta2
        kind: AWSMachineTemplate
        name: gpu-a100-template
---
apiVersion: infrastructure.cluster.x-k8s.io/v1beta2
kind: AWSMachineTemplate
metadata:
  name: gpu-a100-template
spec:
  template:
    spec:
      instanceType: p4d.24xlarge
      ami:
        id: ami-gpu-optimized-2024
      iamInstanceProfile: eks-node-role

      rootVolume:
        size: 500
        type: gp3

      additionalTags:
        workload: gpu-training
        gpu-type: a100
```

---

## Flux GitOps Workflow

### How It Works

1. **Developer pushes to Git:**
   ```bash
   git add gitops/operators/kuberay/helmrelease.yaml
   git commit -m "Update KubeRay to v1.2.0"
   git push
   ```

2. **Flux detects change (within 1 minute)**

3. **Flux applies to ALL worker clusters automatically**

4. **Zero manual kubectl apply needed!**

### Example: Adding New Operator

```bash
# Create new operator manifest
cat > gitops/operators/vllm-operator/helmrelease.yaml <<EOF
apiVersion: helm.toolkit.fluxcd.io/v2beta1
kind: HelmRelease
metadata:
  name: vllm-operator
  namespace: operators
spec:
  interval: 10m
  chart:
    spec:
      chart: vllm-operator
      version: 1.0.0
      sourceRef:
        kind: HelmRepository
        name: vllm-charts
  values:
    # ... config
EOF

# Commit and push
git add gitops/operators/vllm-operator/
git commit -m "Add vLLM operator"
git push

# Flux automatically deploys to AWS, GCP, Azure workers!
# No manual kubectl needed
```

---

## Advantages of This Architecture

### ✅ Kubernetes-Native
- Manage clusters like pods (kubectl apply cluster.yaml)
- No context-switching between Terraform and kubectl
- Consistent API across all clouds

### ✅ GitOps-Ready
- All config in Git (single source of truth)
- Easy rollback (git revert)
- Audit trail (Git history)
- Pull-based deployment (secure)

### ✅ Scalable
- Add new cloud easily (just add YAML)
- Scale to 100+ clusters
- Same operators everywhere (zero config drift)

### ✅ Self-Healing
- Cluster API auto-repairs failed nodes
- Flux auto-syncs if manual changes made
- Automatic operator upgrades

### ✅ Separation of Concerns
- **Platform Team:** Manages foundation (Terraform) + CAPI
- **App Team:** Deploys operators via Flux (GitOps)
- **Users:** Just submit jobs (quantum submit)

---

## Next Steps

1. ✅ Architecture designed
2. 🔄 Create Terraform for foundation (AWS, GCP, Azure)
3. 🔄 Create Terraform for management cluster
4. 🔄 Create Cluster API manifests for worker clusters
5. 🔄 Create Flux GitOps structure
6. 🔄 Deploy end-to-end
7. 🔄 Test with real HPC workload

---

**This is production-grade. Let's build it!** 🚀
