# QuantumHPC: Correct Architecture - Control Plane vs Data Plane

**You're absolutely right - we need Kubernetes clusters and there IS a control/data plane separation!**

---

## Architecture: Two-Layer Design

### Control Plane (Management Cluster)
**Where QuantumHPC's logic runs**

### Data Plane (Workload Clusters)
**Where user jobs actually execute**

---

## Detailed Architecture

```
┌─────────────────────────────────────────────────────────────┐
│  CONTROL PLANE                                              │
│  (Runs on Management Kubernetes Cluster)                    │
│                                                             │
│  ┌───────────────────────────────────────────────────────┐ │
│  │  QuantumHPC Components (Pods in K8s)                  │ │
│  │  ├─ API Server (5 replicas, HPA)                      │ │
│  │  ├─ Parser Service (stateless)                        │ │
│  │  ├─ Router Service (queries clouds)                   │ │
│  │  └─ Translator Service (generates CRDs)               │ │
│  └───────────────────────────────────────────────────────┘ │
│                                                             │
│  ┌───────────────────────────────────────────────────────┐ │
│  │  Data Storage (in Management Cluster)                 │ │
│  │  ├─ PostgreSQL (RDS or in-cluster)                    │ │
│  │  ├─ Redis (ElastiCache or in-cluster)                 │ │
│  │  └─ Prometheus + Grafana (monitoring)                 │ │
│  └───────────────────────────────────────────────────────┘ │
│                                                             │
│  ┌───────────────────────────────────────────────────────┐ │
│  │  Management Services                                   │ │
│  │  ├─ kubectl to workload clusters                      │ │
│  │  ├─ Multi-cluster management                          │ │
│  │  └─ Cluster credentials/kubeconfigs                   │ │
│  └───────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
                            ↓
                    (kubectl apply)
                            ↓
┌─────────────────────────────────────────────────────────────┐
│  DATA PLANE                                                 │
│  (User Workloads Run Here - Can Be Multiple Clusters)      │
│                                                             │
│  ┌──────────────────┐  ┌──────────────────┐               │
│  │ AWS EKS Cluster  │  │ GCP GKE Cluster  │  ...          │
│  │                  │  │                  │               │
│  │ ┌──────────────┐ │  │ ┌──────────────┐ │               │
│  │ │ Kueue        │ │  │ │ Kueue        │ │               │
│  │ │ (Scheduler)  │ │  │ │ (Scheduler)  │ │               │
│  │ └──────────────┘ │  │ └──────────────┘ │               │
│  │                  │  │                  │               │
│  │ ┌──────────────┐ │  │ ┌──────────────┐ │               │
│  │ │ Operators    │ │  │ │ Operators    │ │               │
│  │ │ - Training   │ │  │ │ - Training   │ │               │
│  │ │ - Ray        │ │  │ │ - Ray        │ │               │
│  │ │ - Spark      │ │  │ │ - Spark      │ │               │
│  │ │ - MPI        │ │  │ │ - MPI        │ │               │
│  │ └──────────────┘ │  │ └──────────────┘ │               │
│  │                  │  │                  │               │
│  │ ┌──────────────┐ │  │ ┌──────────────┐ │               │
│  │ │ Karpenter    │ │  │ │ Karpenter    │ │               │
│  │ │ (Autoscaler) │ │  │ │ (Autoscaler) │ │               │
│  │ └──────────────┘ │  │ └──────────────┘ │               │
│  │                  │  │                  │               │
│  │ ┌──────────────┐ │  │ ┌──────────────┐ │               │
│  │ │ GPU Nodes    │ │  │ │ GPU Nodes    │ │               │
│  │ │ (p4d, p3)    │ │  │ │ (a2, a3)     │ │               │
│  │ └──────────────┘ │  │ └──────────────┘ │               │
│  └──────────────────┘  └──────────────────┘               │
└─────────────────────────────────────────────────────────────┘
```

---

## Two Deployment Options

### Option 1: Single Cluster (Simple, Dev/Test)

```
┌─────────────────────────────────────────────┐
│  ONE KUBERNETES CLUSTER                     │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │  Namespace: quantum-control         │   │
│  │  ├─ API Server pods                 │   │
│  │  ├─ Parser/Router/Translator        │   │
│  │  ├─ PostgreSQL (or RDS)             │   │
│  │  └─ Redis                            │   │
│  └─────────────────────────────────────┘   │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │  Namespace: quantum-jobs            │   │
│  │  ├─ Kueue                            │   │
│  │  ├─ Training Operator               │   │
│  │  ├─ KubeRay                          │   │
│  │  ├─ Spark Operator                   │   │
│  │  └─ User workload pods               │   │
│  └─────────────────────────────────────┘   │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │  System Nodes (control plane)       │   │
│  │  c5.2xlarge × 5                      │   │
│  └─────────────────────────────────────┘   │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │  GPU Nodes (user jobs)              │   │
│  │  p4d.24xlarge × 0-20 (autoscaled)   │   │
│  └─────────────────────────────────────┘   │
└─────────────────────────────────────────────┘
```

**Pros:**
- Simpler to deploy and manage
- Lower overhead (one cluster)
- Good for dev/test or small deployments

**Cons:**
- Control plane and user jobs compete for resources
- Can't route to multiple clouds easily
- Less isolation

---

### Option 2: Multi-Cluster (Production, Multi-Cloud)

```
┌─────────────────────────────────────────────┐
│  MANAGEMENT CLUSTER (EKS in us-east-1)      │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │  Namespace: quantum-system          │   │
│  │  ├─ API Server (5 replicas)         │   │
│  │  ├─ Parser Service                   │   │
│  │  ├─ Router Service                   │   │
│  │  ├─ Translator Service               │   │
│  │  ├─ Multi-Cluster Manager            │   │
│  │  └─ Cluster Registry (kubeconfigs)   │   │
│  └─────────────────────────────────────┘   │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │  Data Layer                          │   │
│  │  ├─ RDS PostgreSQL (Multi-AZ)        │   │
│  │  ├─ ElastiCache Redis                │   │
│  │  └─ S3 (kubeconfigs, results)        │   │
│  └─────────────────────────────────────┘   │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │  Monitoring                          │   │
│  │  ├─ Prometheus (federated)           │   │
│  │  ├─ Grafana (all clusters)           │   │
│  │  └─ Jaeger (distributed tracing)     │   │
│  └─────────────────────────────────────┘   │
└─────────────────────────────────────────────┘
            │          │          │
            ↓          ↓          ↓
    (kubectl apply to workload clusters)
            │          │          │
┌───────────┴──────────┴──────────┴───────────┐
│                                              │
│  ┌──────────────┐  ┌──────────────┐         │
│  │ AWS EKS      │  │ GCP GKE      │  ...    │
│  │ us-east-1    │  │ us-central1  │         │
│  │              │  │              │         │
│  │ Kueue        │  │ Kueue        │         │
│  │ Operators    │  │ Operators    │         │
│  │ Karpenter    │  │ Karpenter    │         │
│  │ GPU Nodes    │  │ GPU Nodes    │         │
│  │              │  │              │         │
│  │ User Jobs→   │  │ User Jobs→   │         │
│  └──────────────┘  └──────────────┘         │
│                                              │
│  ┌──────────────┐  ┌──────────────┐         │
│  │ Azure AKS    │  │ Oracle OKE   │  ...    │
│  │ eastus       │  │ us-ashburn   │         │
│  │              │  │              │         │
│  │ Kueue        │  │ Kueue        │         │
│  │ Operators    │  │ Operators    │         │
│  │ Karpenter    │  │ Karpenter    │         │
│  │ GPU Nodes    │  │ GPU Nodes    │         │
│  │              │  │              │         │
│  │ User Jobs→   │  │ User Jobs→   │         │
│  └──────────────┘  └──────────────┘         │
└──────────────────────────────────────────────┘
```

**Pros:**
- True multi-cloud (can route jobs to any cloud)
- Better isolation (control plane separate from user jobs)
- Scalable (add clusters as needed)
- Resilient (one cluster failure doesn't affect control plane)

**Cons:**
- More complex to deploy
- Higher overhead (multiple clusters)
- Need multi-cluster management

---

## Job Submission Flow (Multi-Cluster)

```mermaid
sequenceDiagram
    participant User
    participant API as API Server<br/>(Management Cluster)
    participant Parser
    participant Router
    participant Clouds
    participant Translator
    participant ClusterMgr as Cluster Manager
    participant EKS as AWS EKS<br/>(Workload Cluster)
    participant GKE as GCP GKE<br/>(Workload Cluster)

    User->>API: quantum submit train.sh
    API->>Parser: Parse HPC script
    Parser-->>API: JobSpec (8 GPUs, PyTorch)

    API->>Router: Find best cloud
    Router->>Clouds: Query AWS, GCP, Azure, etc.
    Clouds-->>Router: Pricing responses
    Router-->>API: Decision: GCP $1.10/hr

    API->>Translator: Create PyTorchJob CRD
    Translator-->>API: PyTorchJob YAML

    API->>ClusterMgr: Get GCP cluster kubeconfig
    ClusterMgr-->>API: GKE kubeconfig

    API->>GKE: kubectl apply -f pytorchjob.yaml
    GKE->>GKE: Kueue admits workload
    GKE->>GKE: Karpenter provisions 8× A100 nodes
    GKE->>GKE: Training starts

    GKE-->>API: Job running (webhook/poll)
    API-->>User: Job quantum-pytorch-abc123 running on GCP
```

---

## What Runs Where?

### Management Cluster

**Purpose:** Runs QuantumHPC control plane

**Components:**
```yaml
# API Server Deployment
apiVersion: apps/v1
kind: Deployment
metadata:
  name: quantum-api-server
  namespace: quantum-system
spec:
  replicas: 5
  template:
    spec:
      containers:
      - name: api-server
        image: quantumhpc/api-server:latest
        env:
        - name: DATABASE_URL
          value: postgresql://...
        - name: REDIS_URL
          value: redis://...
        resources:
          requests:
            cpu: 2
            memory: 4Gi
```

**Services:**
- API Server (accepts user requests)
- Parser (parses HPC scripts)
- Router (queries cloud providers)
- Translator (generates Kubernetes CRDs)
- Multi-Cluster Manager (manages kubeconfigs for workload clusters)

**Infrastructure:**
- Small cluster (5-10 nodes, c5.2xlarge)
- RDS PostgreSQL (job metadata)
- ElastiCache Redis (caching)
- S3 (kubeconfigs, results)
- No GPU nodes needed!

---

### Workload Clusters (AWS EKS)

**Purpose:** Execute user jobs

**Components:**
```yaml
# These are installed in EACH workload cluster

# 1. Kueue (job scheduler)
kubectl apply -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.14.0/manifests.yaml

# 2. Training Operator (ML jobs)
kubectl apply -f https://github.com/kubeflow/training-operator/releases/download/v1.8.0/manifests.yaml

# 3. KubeRay (Ray jobs)
kubectl apply -f https://github.com/ray-project/kuberay/releases/download/v1.0.0/install.yaml

# 4. MPI Operator (HPC jobs)
kubectl apply -f https://github.com/kubeflow/mpi-operator/releases/download/v0.4.0/manifests.yaml

# 5. Karpenter (autoscaling)
helm install karpenter karpenter/karpenter --namespace karpenter
```

**Resources:**
- System nodes (3-5 nodes for operators, Kueue)
- GPU nodes (0-100+ nodes, autoscaled by Karpenter)
- User workload pods (PyTorchJob, MPIJob, SparkApplication)

**One cluster per cloud provider/region:**
- aws-us-east-1 (EKS)
- gcp-us-central1 (GKE)
- azure-eastus (AKS)
- oracle-ashburn (OKE)

---

## How QuantumHPC Talks to Multiple Clusters

### Cluster Registry

```go
// pkg/clusters/registry.go
type ClusterRegistry struct {
    clusters map[string]*ClusterConfig
}

type ClusterConfig struct {
    Name       string
    Cloud      string  // "aws", "gcp", "azure"
    Region     string
    Kubeconfig []byte  // kubectl config
    Endpoint   string  // API server URL
}

func (r *ClusterRegistry) GetCluster(cloud, region string) (*ClusterConfig, error) {
    key := fmt.Sprintf("%s-%s", cloud, region)
    return r.clusters[key], nil
}
```

### Job Submission to Remote Cluster

```go
// pkg/clusters/client.go
func (c *ClusterClient) SubmitJob(clusterName string, crd interface{}) error {
    // 1. Get cluster kubeconfig
    config, err := c.registry.GetCluster(clusterName)

    // 2. Create Kubernetes client
    clientset, err := kubernetes.NewForConfig(config.RestConfig())

    // 3. Apply CRD to remote cluster
    _, err = clientset.RESTClient().
        Post().
        Namespace("default").
        Resource("pytorchjobs").  // or "mpijobs", "sparkjobs"
        Body(crd).
        Do(ctx).
        Into(&result)

    return err
}
```

---

## Deployment Options - Which Should You Use?

### Option 1: Single Cluster (Recommended for Beta)

**Use when:**
- Starting out / proof of concept
- Single cloud (AWS only or GCP only)
- < 50 concurrent jobs
- Budget constrained

**Deployment:**
```bash
# Deploy everything to one EKS cluster
cd infrastructure/aws
terraform apply

# This creates:
# - EKS cluster with 2 node pools (system, GPU)
# - Installs: Kueue, operators, Karpenter
# - Deploys: QuantumHPC API server in quantum-system namespace
# - Users submit jobs to same cluster
```

**Cost:** ~$5K/month base + GPU usage

---

### Option 2: Multi-Cluster (Recommended for Production)

**Use when:**
- Production deployment
- Multi-cloud routing (want to use AWS + GCP + Azure)
- > 50 concurrent jobs
- High availability required

**Deployment:**
```bash
# 1. Deploy management cluster
cd infrastructure/production/management
terraform apply
# Creates: Small EKS cluster in us-east-1 for control plane

# 2. Deploy workload cluster on AWS
cd infrastructure/production/aws-workload
terraform apply
# Creates: Large EKS cluster with Kueue, operators, Karpenter

# 3. Deploy workload cluster on GCP
cd infrastructure/production/gcp-workload
terraform apply
# Creates: GKE cluster with same components

# 4. Deploy workload cluster on Azure
cd infrastructure/production/azure-workload
terraform apply
# Creates: AKS cluster with same components

# 5. Register all clusters with management cluster
quantum-admin cluster add aws-us-east-1 --kubeconfig=/path/to/aws-kubeconfig
quantum-admin cluster add gcp-us-central1 --kubeconfig=/path/to/gcp-kubeconfig
quantum-admin cluster add azure-eastus --kubeconfig=/path/to/azure-kubeconfig
```

**Cost:** ~$15K/month base + GPU usage across all clouds

---

## Data Flow: Where Does Data Go?

```
User submits job
    ↓
API Server (Management Cluster)
    ├─ Stores job metadata → PostgreSQL (RDS)
    ├─ Caches routing decision → Redis
    └─ Applies CRD → Workload Cluster (EKS/GKE/AKS)
        ↓
Workload Cluster executes job
    ├─ Reads input data → S3/GCS/Azure Blob
    ├─ Writes checkpoints → S3/GCS/Azure Blob
    └─ Writes results → S3/GCS/Azure Blob
        ↓
Job completes
    ↓
Updates PostgreSQL (RDS) with final status, cost
```

**Key Point:** User data NEVER goes through the API server!
- Input/output data stays in object storage
- API server only handles metadata and control commands

---

## Networking Between Clusters

### Management → Workload Clusters

**VPC Peering (AWS):**
```
Management VPC (10.0.0.0/16)
    ↓ VPC Peering
Workload VPC (10.1.0.0/16)
```

**Or use public Kubernetes API endpoints (simpler):**
```
API Server → Internet → EKS API (with IAM auth)
API Server → Internet → GKE API (with GCP auth)
API Server → Internet → AKS API (with Azure auth)
```

### Workload Cluster → Workload Cluster

**Not needed for basic operation!**

For advanced features (cross-cloud job migration):
- Use Cilium Cluster Mesh (pod-to-pod across clouds)
- Or use shared object storage (S3/GCS) as intermediary

---

## Monitoring Across Clusters

### Federated Prometheus

```
Management Cluster:
    Prometheus (aggregator)
        ↓ (scrape)
        ├─ Prometheus in AWS EKS
        ├─ Prometheus in GCP GKE
        └─ Prometheus in Azure AKS

Grafana (Management Cluster)
    → Queries federated Prometheus
    → Shows metrics from all clusters in one dashboard
```

---

## Summary: Do We Need Kubernetes Clusters?

**YES! Absolutely!**

### Minimum Requirement (Single Cluster)
```
1 Kubernetes Cluster (EKS/GKE/AKS)
├─ Control Plane Namespace (QuantumHPC API, services)
└─ Workload Namespace (User jobs)
```

### Production Deployment (Multi-Cluster)
```
1 Management Cluster (Small, runs QuantumHPC control plane)
    ↓ (submits jobs via kubectl)
N Workload Clusters (Large, runs user jobs)
    ├─ AWS EKS (p4d, p3, g5 GPUs)
    ├─ GCP GKE (a2, a3 GPUs)
    ├─ Azure AKS (ND-series GPUs)
    └─ Oracle OKE (BM.GPU)
```

### Why This Architecture?

✅ **Kubernetes is the orchestration layer** - We don't replace K8s, we build on top of it
✅ **CRDs are the execution mechanism** - PyTorchJob, MPIJob run on K8s
✅ **QuantumHPC is the control plane** - Decides WHERE to run (which cluster/cloud)
✅ **Workload clusters are the data plane** - Actually execute the jobs

**QuantumHPC = Multi-cloud, multi-cluster orchestrator sitting ABOVE Kubernetes**

---

## Your Question Answered

> "So you dont need control plane and data plane?"

**Answer:** We DO need both!

- **Control Plane:** QuantumHPC components (API server, router, parser) - runs on management cluster
- **Data Plane:** User workloads (PyTorchJob, MPIJob, Spark) - runs on workload clusters

> "I understand we are converting into CRDs but we need a kubernetes cluster correct?"

**Answer:** 100% correct!

- Minimum: 1 Kubernetes cluster (for simple deployments)
- Production: 1 management cluster + N workload clusters (for multi-cloud)

**QuantumHPC is NOT a replacement for Kubernetes - it's a layer on TOP of Kubernetes that enables multi-cloud HPC workload management!**

---

*⚛️ QuantumHPC - Kubernetes-based multi-cluster control plane for HPC workloads*
