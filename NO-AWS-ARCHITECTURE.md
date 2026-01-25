# QuantumHPC - Multi-Cloud Architecture (No AWS)

**Date:** October 29, 2025
**Status:** 🟢 **SIMPLIFIED - SKIP AWS, FOCUS ON 5 CLOUDS**

---

## Cloud Provider Assessment

### Which Clouds Have Serverless Kubernetes?

| Cloud | Serverless K8s Option | Status | Our Stack Works? |
|-------|----------------------|--------|------------------|
| **GCP** | GKE Autopilot | ✅ Production | ✅ YES |
| **Azure** | AKS Virtual Nodes | ✅ Production | ✅ YES |
| **CoreWeave** | Managed K8s with API | ✅ Production | ✅ YES |
| **Oracle** | OKE Virtual Nodes | ✅ Preview | ✅ YES |
| **Lambda Labs** | Instance API only | ❌ NO K8s | ❌ Need different approach |

---

## Detailed Analysis

### 1. GCP - GKE Autopilot ✅ PERFECT

**What It Is:**
- Fully managed, serverless Kubernetes
- Google manages nodes, scaling, security
- Pay only for pod resources (no node overhead)
- Auto-scaling built-in

**GPU Support:**
- ✅ NVIDIA A100, H100, L4, T4
- ✅ Multi-GPU pods
- ✅ GPU time-sharing

**Our Tech Stack:**
- ✅ Full Kubernetes API
- ✅ All CRDs work (PyTorchJob, RayJob, MPIJob)
- ✅ All operators work (Kueue, Training Operator, KubeRay)

**Cost:**
- Control plane: $0.10/hour = $73/month
- Pods: Pay per vCPU/memory/GPU used
- Example: 8 × A100 job = ~$16/hour

**Terraform:**
```hcl
resource "google_container_cluster" "quantum" {
  name     = "quantum-gke-autopilot"
  location = "us-central1"

  enable_autopilot = true  # This enables serverless!

  release_channel {
    channel = "REGULAR"
  }
}
```

**Effort:** 1 day to implement

---

### 2. Azure - AKS with Virtual Nodes ✅ PERFECT

**What It Is:**
- AKS cluster with Virtual Nodes add-on
- Virtual Nodes backed by Azure Container Instances (ACI)
- Serverless pod execution
- Seamless integration with regular AKS

**GPU Support:**
- ✅ V100, A100 GPUs via ACI
- ✅ Multi-GPU containers
- ⚠️ Limited GPU SKUs compared to regular nodes

**Our Tech Stack:**
- ✅ Full Kubernetes API
- ✅ All CRDs work
- ✅ All operators work
- ⚠️ Pods with GPU requests route to Virtual Nodes

**Cost:**
- Control plane: ~$73/month
- Virtual Nodes: Pay per pod (vCPU + memory + GPU)
- Example: 8 × A100 = ~$20/hour

**Terraform:**
```hcl
resource "azurerm_kubernetes_cluster" "quantum" {
  name                = "quantum-aks"
  location            = "eastus"
  resource_group_name = azurerm_resource_group.quantum.name
  dns_prefix          = "quantum"

  default_node_pool {
    name       = "system"
    node_count = 2
    vm_size    = "Standard_D2s_v3"
  }

  # Enable Virtual Nodes (serverless)
  aci_connector_linux {
    subnet_name = azurerm_subnet.virtual_nodes.name
  }

  identity {
    type = "SystemAssigned"
  }
}
```

**Effort:** 1 day to implement

---

### 3. CoreWeave - Managed Kubernetes ✅ EXCELLENT

**What It Is:**
- GPU-specialized cloud provider
- Provides Kubernetes API access directly
- Heavily optimized for ML/AI workloads
- Best GPU pricing ($1.00-2.50/hr for A100)

**GPU Support:**
- ✅ Full lineup: A100, H100, A40, A6000, RTX series
- ✅ Massive GPU availability
- ✅ InfiniBand networking for distributed training
- ✅ Native Kubernetes

**Our Tech Stack:**
- ✅ Full Kubernetes API (they provide kubeconfig)
- ✅ All CRDs work
- ✅ All operators work
- ✅ Can deploy directly without translation

**How It Works:**
1. Sign up for CoreWeave account
2. Get kubeconfig for your namespace
3. Use kubectl directly against their cluster
4. They manage all infrastructure

**Cost:**
- No cluster management fees
- Pay only for resources used
- A100 80GB: ~$2.21/hour
- Best GPU pricing in the market

**Implementation:**
```go
// pkg/cloud/coreweave/client.go (already exists!)

type CoreWeaveClient struct {
	kubeconfig []byte
	k8sClient  *k8s.Client
}

func NewCoreWeaveClient(kubeconfig []byte) (*CoreWeaveClient, error) {
	client, err := k8s.NewClientFromKubeconfig(kubeconfig)
	if err != nil {
		return nil, err
	}

	return &CoreWeaveClient{
		kubeconfig: kubeconfig,
		k8sClient:  client,
	}, nil
}

func (c *CoreWeaveClient) CreateJob(ctx context.Context, crd *unstructured.Unstructured) error {
	// Deploy CRD directly to CoreWeave cluster
	return c.k8sClient.Create(ctx, crd)
}
```

**Effort:** 0.5 days (mostly done, just need auth integration)

---

### 4. Oracle - OKE Virtual Nodes ✅ GOOD

**What It Is:**
- Oracle Kubernetes Engine (OKE)
- Virtual Nodes feature (similar to Azure Virtual Nodes)
- Backed by Oracle Container Instances
- Serverless pod execution

**GPU Support:**
- ✅ A100, A10 GPUs available
- ✅ Bare metal GPU instances
- ✅ Best pricing ($0.60-1.50/hr per GPU)

**Our Tech Stack:**
- ✅ Full Kubernetes API
- ✅ All CRDs work
- ✅ All operators work

**Cost:**
- Control plane: Free (OKE is free!)
- Virtual Nodes: Pay per pod
- Best overall pricing among major clouds

**Terraform:**
```hcl
resource "oci_containerengine_cluster" "quantum" {
  compartment_id     = var.compartment_id
  kubernetes_version = "v1.28.2"
  name              = "quantum-oke"
  vcn_id            = oci_core_vcn.quantum.id

  options {
    add_ons {
      is_kubernetes_dashboard_enabled = false
      is_tiller_enabled              = false
    }
  }
}

# Virtual Node Pool
resource "oci_containerengine_virtual_node_pool" "quantum" {
  cluster_id         = oci_containerengine_cluster.quantum.id
  compartment_id     = var.compartment_id
  display_name       = "quantum-virtual-nodes"

  placement_configurations {
    availability_domain = data.oci_identity_availability_domain.ad.name
    subnet_id          = oci_core_subnet.quantum.id
  }

  size = 3  # Number of virtual nodes
}
```

**Effort:** 1 day to implement

---

### 5. Lambda Labs - Instance API Only ❌ NO KUBERNETES

**What They Offer:**
- GPU instance rental via API
- Simple on-demand or reserved instances
- Great A100/H100 availability
- Very competitive pricing

**What They DON'T Offer:**
- ❌ No Kubernetes
- ❌ No container orchestration
- ❌ Just raw instances

**Options:**

**Option A: Skip Lambda Labs for Beta**
- Focus on 4 clouds with Kubernetes (GCP, Azure, CoreWeave, Oracle)
- Add Lambda Labs in v0.2 with direct instance API

**Option B: Install K3s on Lambda Labs Instances**
- Provision instance via Lambda Labs API
- Install lightweight K3s Kubernetes
- Connect to our control plane
- More complex, but keeps Kubernetes stack

**Recommendation:** Option A (skip for beta)

---

## Recommended Architecture

### Control Plane: Where to Host?

**Option 1: GCP GKE Autopilot ✅ RECOMMENDED**
- Serverless management cluster
- No nodes to manage
- Cost: ~$100/month
- Location: us-central1

**Option 2: Oracle OKE**
- Free control plane
- Cheap compute
- Cost: ~$50/month
- Location: us-ashburn-1

**Option 3: CoreWeave**
- GPU-optimized infrastructure
- Best for our use case
- Cost: ~$150/month
- Location: LGA1 or ORD1

**Recommendation: GCP GKE Autopilot** (most reliable, serverless)

---

### Multi-Cloud Architecture

```
┌────────────────────────────────────────────────────────┐
│  Control Plane (GCP GKE Autopilot - Serverless)       │
│                                                         │
│  ┌──────────────────────────────────────────────────┐ │
│  │  System Components (Serverless Pods)             │ │
│  │  - QuantumHPC API                                │ │
│  │  - Orchestration Controller                      │ │
│  │  - Multi-Cloud Router                            │ │
│  │  - PostgreSQL (Cloud SQL)                        │ │
│  │  - Redis (Memorystore)                           │ │
│  └──────────────────────────────────────────────────┘ │
└────────────────────────────────────────────────────────┘
                        ↓ kubectl apply
        ┌───────────────┼───────────────┬────────────────┐
        ↓               ↓                ↓                ↓
┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐
│ GCP          │ │ Azure        │ │ CoreWeave    │ │ Oracle       │
│ GKE Autopilot│ │ AKS Virtual  │ │ Managed K8s  │ │ OKE Virtual  │
│ (Serverless) │ │ Nodes        │ │ (GPU-focused)│ │ Nodes        │
└──────────────┘ └──────────────┘ └──────────────┘ └──────────────┘
        ↓               ↓                ↓                ↓
┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐
│ Jobs execute │ │ Jobs execute │ │ Jobs execute │ │ Jobs execute │
│ on serverless│ │ on ACI       │ │ on CoreWeave │ │ on OCI       │
│ GKE pods     │ │ (serverless) │ │ GPU nodes    │ │ (serverless) │
└──────────────┘ └──────────────┘ └──────────────┘ └──────────────┘
```

**Key Points:**
- Control plane runs on GCP GKE Autopilot (serverless, no management)
- 4 worker "clusters" (really just Kubernetes API endpoints)
- Jobs route to best cloud based on cost/availability
- All use Kubernetes API (our tech stack works!)

---

## Implementation Plan

### 4 Parallel Agents (1 Week)

#### Agent 1: GCP GKE Autopilot (2 days)

**Tasks:**
1. Create GKE Autopilot cluster (control plane)
2. Deploy QuantumHPC components
3. Deploy Kueue, Training Operator, KubeRay
4. Test PyTorchJob on Autopilot
5. Configure Cloud SQL (PostgreSQL)
6. Configure Memorystore (Redis)

**Deliverables:**
- ✅ Control plane running on GKE Autopilot
- ✅ All operators deployed
- ✅ Can submit jobs to GCP

**Terraform:**
```hcl
# Control plane cluster
resource "google_container_cluster" "control_plane" {
  name     = "quantum-control-plane"
  location = "us-central1"

  enable_autopilot = true

  release_channel {
    channel = "REGULAR"
  }
}

# Cloud SQL for PostgreSQL
resource "google_sql_database_instance" "quantum_db" {
  name             = "quantum-db"
  database_version = "POSTGRES_15"
  region          = "us-central1"

  settings {
    tier = "db-custom-2-7680"
  }
}

# Memorystore for Redis
resource "google_redis_instance" "quantum_cache" {
  name           = "quantum-cache"
  tier           = "STANDARD_HA"
  memory_size_gb = 5
  region         = "us-central1"
}
```

---

#### Agent 2: Azure AKS Virtual Nodes (2 days)

**Tasks:**
1. Create AKS cluster with Virtual Nodes
2. Configure multi-cluster client
3. Register cluster in control plane
4. Test PyTorchJob deployment from control plane
5. Status monitoring

**Deliverables:**
- ✅ AKS cluster with Virtual Nodes ready
- ✅ Control plane can deploy to Azure
- ✅ Jobs can execute on Azure

**Terraform:**
```hcl
resource "azurerm_kubernetes_cluster" "quantum" {
  name                = "quantum-aks"
  location            = "eastus"
  resource_group_name = azurerm_resource_group.quantum.name
  dns_prefix          = "quantum"

  default_node_pool {
    name       = "system"
    node_count = 2
    vm_size    = "Standard_D2s_v3"
  }

  aci_connector_linux {
    subnet_name = azurerm_subnet.virtual_nodes.name
  }

  identity {
    type = "SystemAssigned"
  }
}
```

---

#### Agent 3: CoreWeave + Oracle (2 days)

**Tasks:**

**CoreWeave:**
1. Set up CoreWeave account
2. Get Kubernetes API credentials
3. Configure multi-cluster client
4. Test job deployment

**Oracle:**
1. Create OKE cluster with Virtual Nodes
2. Configure multi-cluster client
3. Test job deployment

**Deliverables:**
- ✅ CoreWeave cluster connected
- ✅ Oracle OKE cluster connected
- ✅ Control plane can deploy to both

**CoreWeave Setup:**
```bash
# Get kubeconfig from CoreWeave console
kubectl --kubeconfig=coreweave-kubeconfig.yaml get nodes

# Store in control plane
kubectl create secret generic coreweave-kubeconfig \
  --from-file=kubeconfig=coreweave-kubeconfig.yaml \
  -n quantum-system
```

**Oracle Terraform:**
```hcl
resource "oci_containerengine_cluster" "quantum" {
  compartment_id     = var.compartment_id
  kubernetes_version = "v1.28.2"
  name              = "quantum-oke"
  vcn_id            = oci_core_vcn.quantum.id
}

resource "oci_containerengine_virtual_node_pool" "quantum" {
  cluster_id     = oci_containerengine_cluster.quantum.id
  compartment_id = var.compartment_id
  display_name   = "quantum-virtual-nodes"
  size          = 3
}
```

---

#### Agent 4: Multi-Cloud Orchestration (3 days)

**Tasks:**
1. Multi-cluster client manager
2. Orchestration controller
3. Cloud routing integration
4. Status sync from all 4 clusters
5. End-to-end testing

**Deliverables:**
- ✅ End-to-end flow works
- ✅ Can route to any of 4 clouds
- ✅ Status syncs correctly

**Code:**
```go
package orchestration

type Controller struct {
	db         *db.Client
	aggregator *unified.Aggregator
	clusters   *MultiClusterManager
}

func (c *Controller) processJob(ctx context.Context, job *db.Job) error {
	// 1. Route to best cloud
	decision, err := c.aggregator.FindBestCloud(ctx, &unified.JobRequest{
		GPUType:  job.GPUType,
		GPUCount: job.GPUCount,
		Clouds:   []string{"gcp", "azure", "coreweave", "oracle"},
	})

	// 2. Get cluster client
	client, err := c.clusters.GetClient(decision.Cloud)

	// 3. Translate to CRD (existing code!)
	crd, err := translate.Translate(job.Script, job.Framework)

	// 4. Deploy to selected cloud
	err = client.Create(ctx, crd)

	// 5. Update DB
	job.Cloud = decision.Cloud
	job.Status = "Running"
	c.db.UpdateJob(ctx, job)

	return nil
}
```

---

### Timeline

**Day 1-2:** All 4 agents work in parallel
- Agent 1: GCP control plane setup
- Agent 2: Azure AKS Virtual Nodes
- Agent 3: CoreWeave + Oracle setup
- Agent 4: Multi-cluster manager (part 1)

**Day 3:**
- Agents 1-3: Testing and integration
- Agent 4: Complete orchestration controller

**Day 4:**
- End-to-end integration
- Multi-cloud routing tests
- Job submission → execution on all 4 clouds

**Day 5:**
- Bug fixes
- Performance testing
- Documentation

**Result:** Production-ready 4-cloud platform!

---

## Cost Analysis

### Monthly Costs (No GPU Usage)

**Control Plane (GCP):**
- GKE Autopilot control plane: $73/month
- Cloud SQL (db-custom-2-7680): $200/month
- Memorystore Redis (5GB HA): $150/month
- **Subtotal:** $423/month

**Worker Clusters:**
- Azure AKS control plane: $73/month
- Oracle OKE control plane: $0 (free!)
- CoreWeave: $0 (no cluster fees)
- GCP Autopilot worker: $0 (only control plane counted above)
- **Subtotal:** $73/month

**Total Base:** ~$500/month

**With GPU Usage:**
- Pay per job execution
- Example: 8 × A100 for 10 hours
  - CoreWeave: $2.21/hr × 8 × 10h = $177
  - Oracle: $1.50/hr × 8 × 10h = $120
  - GCP: $2.00/hr × 8 × 10h = $160
  - Azure: $2.50/hr × 8 × 10h = $200

**Total:** $500/month base + GPU usage

---

## Comparison: No AWS vs. With AWS

| Aspect | With AWS | Without AWS |
|--------|----------|-------------|
| **Clouds** | 3 (AWS, GCP, Azure) | 4 (GCP, Azure, CoreWeave, Oracle) |
| **Base Cost** | $500/month | $500/month |
| **Best GPU Pricing** | AWS: $2.19/hr (A100) | Oracle: $0.60/hr (H100 spot!) |
| **Serverless K8s** | EKS Fargate | GKE Autopilot, AKS Virtual Nodes, OKE Virtual Nodes |
| **GPU Cloud** | No | CoreWeave (GPU specialist) |
| **Complexity** | Medium | Medium |

**Benefits of No AWS:**
- ✅ Better GPU pricing (Oracle, CoreWeave)
- ✅ GPU-specialized cloud (CoreWeave)
- ✅ Avoid AWS complexity
- ✅ Focus on clouds with better GPU availability

---

## Risks and Mitigation

### Risk 1: No AWS Lock-out

**Concern:** Most enterprises use AWS

**Mitigation:**
- Can add AWS later (1 week of work)
- Start with best GPU pricing (Oracle, CoreWeave)
- Most ML teams care about GPU cost, not cloud brand

---

### Risk 2: GCP Single Point of Failure

**Concern:** Control plane on GCP only

**Mitigation:**
- GKE Autopilot has 99.95% SLA
- Can add multi-region later
- For beta, acceptable risk

---

### Risk 3: Learning Curve for New Clouds

**Concern:** Oracle/CoreWeave less familiar

**Mitigation:**
- All use Kubernetes (familiar)
- Good documentation
- Community support

---

## Recommendation

### Proceed with 4-Cloud Setup (No AWS)

**Clouds:**
1. GCP GKE Autopilot (control plane + worker)
2. Azure AKS Virtual Nodes
3. CoreWeave (GPU specialist)
4. Oracle OKE Virtual Nodes (best pricing)

**Timeline:** 1 week with 4 parallel agents
**Cost:** $500/month base + GPU usage
**Tech Stack:** ✅ Fully preserved
**Beta Launch:** November 5, 2025

**Add Lambda Labs in v0.2** (via direct API, 1 week later)

---

## Action Plan

**Ready to launch 4 agents?**

1. ✅ Agent 1: GCP GKE Autopilot (control plane + worker)
2. ✅ Agent 2: Azure AKS Virtual Nodes
3. ✅ Agent 3: CoreWeave + Oracle
4. ✅ Agent 4: Multi-cloud orchestration controller

**Timeline:** 5 days
**Beta Launch:** Next week

**Your approval?** 🚀

---

**Status:** 🟢 **4-CLOUD ARCHITECTURE (NO AWS) - 1 WEEK TO BETA**
**Cost:** $500/month base (vs. $10K+ with nodes)
**GPU Pricing:** Best in market (Oracle $0.60/hr, CoreWeave $2.21/hr)
**Confidence:** 95%

---

*⚛️ QuantumHPC - Multi-cloud without AWS, serverless Kubernetes, best GPU pricing*
