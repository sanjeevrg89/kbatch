# QuantumHPC - Production Deployment Plan

**Date:** October 29, 2025
**Status:** Ready to deploy to production
**Execution Clouds:** CoreWeave + Oracle OKE + GKE Autopilot

---

## Architecture Clarification

### Execution Plane vs Control Plane

```
┌─────────────────────────────────────────────────────────────┐
│                  CONTROL PLANE                              │
│  (Where our platform runs)                                  │
│  - API Server                                               │
│  - Orchestration Controller                                 │
│  - Status Sync                                              │
│  - PostgreSQL Database                                      │
│                                                             │
│  Options:                                                   │
│  A) Run on GKE Standard (recommended)                       │
│  B) Run on AWS EC2 (traditional)                            │
│  C) Run on existing infrastructure                          │
└─────────────────────────────────────────────────────────────┘
                          ↓
                   Routes jobs to ↓
                          ↓
┌─────────────────────────────────────────────────────────────┐
│                  EXECUTION PLANE                            │
│  (Where customer jobs run)                                  │
│                                                             │
│  ✅ CoreWeave Kubernetes - InfiniBand, GB200/GB300          │
│  ✅ Oracle OKE - Cheapest H100 ($0.60/hr)                   │
│  ✅ GKE Autopilot - Enterprise, compliance                  │
│                                                             │
│  DECIDED ✅                                                 │
└─────────────────────────────────────────────────────────────┘
```

---

## Control Plane: 2 Realistic Options

### Option A: GKE Standard (Recommended for Production) 🏆

**Why this makes sense:**
- ✅ Kubernetes-native (matches our tech stack)
- ✅ Managed control plane (Google manages masters)
- ✅ High availability built-in
- ✅ Easy to deploy (kubectl/Helm)
- ✅ Can scale to enterprise
- ✅ Lower cost than AWS EC2

**Architecture:**
```
GKE Standard Cluster (us-central1)
├── API Server Deployment (3 replicas)
│   └── Service: LoadBalancer (external)
├── Orchestration Controller Deployment (2 replicas)
│   └── Leader election via Kubernetes leases
├── Status Sync Deployment (2 replicas)
│   └── Leader election via Kubernetes leases
├── Cloud SQL Proxy (connects to managed PostgreSQL)
└── Redis (managed Memorystore)

PostgreSQL: Cloud SQL (Multi-AZ, 35-day backups)
```

**Deployment:**
```bash
# 1. Create GKE cluster
gcloud container clusters create quantumhpc-control \
  --region=us-central1 \
  --machine-type=n2-standard-4 \
  --num-nodes=3 \
  --enable-autoscaling --min-nodes=3 --max-nodes=10 \
  --enable-ip-alias \
  --enable-stackdriver-kubernetes

# 2. Deploy Cloud SQL
gcloud sql instances create quantumhpc-db \
  --database-version=POSTGRES_15 \
  --tier=db-custom-4-16384 \
  --region=us-central1 \
  --availability-type=REGIONAL \
  --backup-start-time=03:00

# 3. Deploy our services
kubectl apply -f k8s/api-server.yaml
kubectl apply -f k8s/orchestration-controller.yaml
kubectl apply -f k8s/status-sync.yaml
```

**Cost:**
- GKE cluster: $0.10/hr/cluster + compute = **$220/month**
- Nodes: 3 × n2-standard-4 = **$290/month**
- Cloud SQL HA: **$520/month**
- Memorystore Redis: **$150/month**
- Load Balancer: **$18/month**
- **Total: ~$1,198/month**

---

### Option B: AWS EC2 (Traditional) 💼

**Why this makes sense:**
- ✅ More control over infrastructure
- ✅ RDS PostgreSQL (proven at scale)
- ✅ Familiar to most ops teams

**Architecture:**
```
VPC (us-east-1)
├── Application Load Balancer (public)
│   └── 3 × c6i.xlarge (API servers)
├── Private subnet
│   ├── 2 × c6i.large (Orchestration controllers)
│   ├── 2 × c6i.medium (Status sync)
│   └── ElastiCache Redis
└── RDS PostgreSQL Multi-AZ
```

**Deployment:**
```bash
cd infrastructure/control-plane-aws
terraform init
terraform apply
```

**Cost:**
- 3 × c6i.xlarge (API): **$360/month**
- 2 × c6i.large (Controller): **$120/month**
- 2 × c6i.medium (Status sync): **$60/month**
- RDS Multi-AZ: **$675/month**
- ElastiCache: **$165/month**
- ALB: **$23/month**
- **Total: ~$1,403/month**

---

## Recommended: Option A (GKE Standard)

**Why:**
1. **Kubernetes-native** - Our entire stack is Kubernetes (CoreWeave, Oracle OKE, GKE Autopilot all use K8s)
2. **16% cheaper** - $1,198 vs $1,403/month
3. **Easier operations** - kubectl, Helm, GitOps
4. **Faster deployment** - Can deploy in 1 day vs 3 days for AWS EC2
5. **Better DX** - Developers already know Kubernetes

**Consistency:**
- Control plane: Kubernetes on GKE
- Execution plane: Kubernetes on CoreWeave/Oracle/GKE
- Same tools, same workflows, same deployment patterns

---

## Complete 3-Cloud Production Architecture

```
┌─────────────────────────────────────────────────────────────┐
│              CONTROL PLANE (GKE Standard)                   │
│                    us-central1                              │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  ┌──────────────────────────────────────────────────────┐  │
│  │  API Server (Deployment, 3 replicas)                  │  │
│  │  Service: LoadBalancer                                │  │
│  │  External IP: 34.x.x.x                                │  │
│  └──────────────────────────────────────────────────────┘  │
│           ↓                                                │
│  ┌──────────────────────────────────────────────────────┐  │
│  │  Cloud SQL Proxy (sidecar)                            │  │
│  │  Connects to: Cloud SQL PostgreSQL                    │  │
│  └──────────────────────────────────────────────────────┘  │
│           ↓                                                │
│  ┌──────────────────────────────────────────────────────┐  │
│  │  PostgreSQL (Cloud SQL, Multi-Region HA)             │  │
│  │  - Primary: us-central1-a                             │  │
│  │  - Replica: us-central1-b                             │  │
│  │  - Backups: 35 days, point-in-time recovery          │  │
│  └──────────────────────────────────────────────────────┘  │
│           ↓                                                │
│  ┌──────────────────────────────────────────────────────┐  │
│  │  Orchestration Controller (Deployment, 2 replicas)   │  │
│  │  - Leader election (Kubernetes leases)               │  │
│  │  - Polls DB every 5 seconds                           │  │
│  │  - Routes to: CoreWeave | Oracle | GKE               │  │
│  └──────────────────────────────────────────────────────┘  │
│           ↓                                                │
│  ┌──────────────────────────────────────────────────────┐  │
│  │  Status Sync (Deployment, 2 replicas)                │  │
│  │  - Monitors all 3 clouds                              │  │
│  │  - Updates DB every 10 seconds                        │  │
│  └──────────────────────────────────────────────────────┘  │
│                                                            │
└─────────────────────────────────────────────────────────────┘
                          ↓
        ┌─────────────────┼─────────────────┐
        ↓                 ↓                 ↓
┌──────────────┐  ┌──────────────┐  ┌──────────────┐
│  COREWEAVE   │  │  ORACLE OKE  │  │ GKE AUTOPILOT│
│  Kubernetes  │  │  Kubernetes  │  │  Kubernetes  │
│              │  │              │  │              │
│ Performance  │  │     Cost     │  │  Enterprise  │
│ $2.50/GPU/hr │  │ $0.60/GPU/hr │  │ $2.00/GPU/hr │
│              │  │              │  │              │
│ InfiniBand   │  │ Standard Net │  │ Global       │
│ Multi-node   │  │ Single-node  │  │ Compliance   │
└──────────────┘  └──────────────┘  └──────────────┘
```

---

## Deployment Timeline

### Week 1: Control Plane Setup (GKE)

**Day 1: GKE Cluster + Database**
```bash
# 1. Create GKE cluster
gcloud container clusters create quantumhpc-control \
  --region=us-central1 \
  --machine-type=n2-standard-4 \
  --num-nodes=3 \
  --enable-autoscaling --min-nodes=3 --max-nodes=10

# 2. Create Cloud SQL
gcloud sql instances create quantumhpc-db \
  --database-version=POSTGRES_15 \
  --tier=db-custom-4-16384 \
  --region=us-central1 \
  --availability-type=REGIONAL

# 3. Create database
gcloud sql databases create quantumhpc --instance=quantumhpc-db
```

**Day 2: Deploy Services**
```bash
# 1. Build Docker images
docker build -t gcr.io/PROJECT/quantum-api:v1 -f Dockerfile.api .
docker build -t gcr.io/PROJECT/quantum-controller:v1 -f Dockerfile.controller .
docker build -t gcr.io/PROJECT/quantum-status-sync:v1 -f Dockerfile.status-sync .

# 2. Push to Google Container Registry
docker push gcr.io/PROJECT/quantum-api:v1
docker push gcr.io/PROJECT/quantum-controller:v1
docker push gcr.io/PROJECT/quantum-status-sync:v1

# 3. Deploy to GKE
kubectl apply -f k8s/
```

**Day 3: CoreWeave Integration**
```bash
# 1. Store CoreWeave kubeconfig in Secret Manager
gcloud secrets create coreweave-kubeconfig \
  --data-file=coreweave-kubeconfig.yaml

# 2. Test deployment
kubectl exec -it deployment/quantum-controller -- \
  quantum-cli test-cloud coreweave
```

**Day 4: Test End-to-End**
```bash
# Submit test job
curl -X POST https://api.quantumhpc.com/v1/jobs \
  -F "script=@test/pytorch_train.sh"

# Monitor
kubectl logs -f deployment/quantum-controller
```

---

### Week 2: Add Oracle OKE

**Day 1-2: Oracle Infrastructure**
```bash
cd infrastructure/oracle
terraform init
terraform apply

# Creates:
# - OKE cluster
# - GPU node pool (managed, not virtual nodes)
# - Kueue + Training Operator
```

**Day 3: Oracle Integration**
```bash
# 1. Get Oracle kubeconfig
oci ce cluster create-kubeconfig \
  --cluster-id $CLUSTER_ID \
  --file oracle-kubeconfig.yaml

# 2. Store in Secret Manager
gcloud secrets create oracle-kubeconfig \
  --data-file=oracle-kubeconfig.yaml

# 3. Update controller to include Oracle client
kubectl set env deployment/quantum-controller \
  ORACLE_KUBECONFIG_SECRET=oracle-kubeconfig
```

**Day 4: Test Multi-Cloud Routing**
```bash
# Submit single-node job (should route to Oracle)
curl -X POST https://api.quantumhpc.com/v1/jobs \
  -F "script=@test/single-node-pytorch.sh" \
  -F "optimize=cost"

# Submit multi-node job (should route to CoreWeave)
curl -X POST https://api.quantumhpc.com/v1/jobs \
  -F "script=@test/multi-node-pytorch.sh" \
  -F "optimize=performance"
```

---

### Week 3: Add GKE Autopilot

**Day 1-2: GKE Autopilot Infrastructure**
```bash
cd infrastructure/gcp
terraform apply

# Creates:
# - GKE Autopilot cluster
# - Kueue + Training Operator
```

**Day 3: GKE Integration**
```bash
# 1. Get GKE kubeconfig
gcloud container clusters get-credentials quantumhpc-gke \
  --region=us-central1

# 2. Store in Secret Manager
gcloud secrets create gke-kubeconfig \
  --data-file=$HOME/.kube/config

# 3. Update controller
kubectl set env deployment/quantum-controller \
  GCP_KUBECONFIG_SECRET=gke-kubeconfig
```

**Day 4: Test 3-Cloud Routing**
```bash
# Test all routing scenarios
./test/test-3-cloud-routing.sh
```

---

### Week 4: Production Hardening

**Day 1: Monitoring**
```bash
# Deploy Prometheus + Grafana
kubectl apply -f k8s/monitoring/

# Dashboards:
# - Job submission rate
# - Cloud routing decisions
# - Job success rate by cloud
# - API latency
```

**Day 2: Alerting**
```bash
# Configure alerts
kubectl apply -f k8s/alerts/

# Alerts:
# - Database connection failures
# - Cloud API errors
# - Job submission failures
# - High API latency
```

**Day 3-4: Security**
```bash
# Network policies
kubectl apply -f k8s/network-policies/

# RBAC
kubectl apply -f k8s/rbac/

# TLS certificates (Let's Encrypt)
kubectl apply -f k8s/cert-manager/
```

**Day 5: Load Testing**
```bash
# Simulate 1000 concurrent job submissions
./test/load-test.sh

# Verify:
# - API handles load
# - Controllers process jobs
# - Database performance
# - No errors
```

---

## Production Infrastructure Costs

### Control Plane (GKE Standard)

| Component | Specs | Monthly Cost |
|-----------|-------|--------------|
| **GKE cluster fee** | Regional cluster | $73 |
| **Compute nodes** | 3 × n2-standard-4 (4 vCPU, 16 GB) | $290 |
| **Cloud SQL** | db-custom-4-16384 (HA) | $520 |
| **Memorystore Redis** | 5 GB | $150 |
| **Load Balancer** | External | $18 |
| **Cloud Storage** | Logs, backups | $10 |
| **Monitoring** | Cloud Monitoring + Logging | $30 |
| **Secret Manager** | 10 secrets | $5 |
| **Total** | | **$1,096/month** |

### Execution Plane (Pay-per-use)

| Cloud | Usage (example) | Monthly Cost |
|-------|----------------|--------------|
| **CoreWeave** | 100 jobs × 8 H100 × 5hr @ $2.50/hr | $10,000 |
| **Oracle** | 200 jobs × 8 H100 × 2hr @ $0.60/hr | $1,920 |
| **GKE Autopilot** | 50 jobs × 8 A100 × 3hr @ $1.20/hr | $1,440 |
| **Total** | | **$13,360/month** |

**Customer revenue (15% platform fee):** $2,004/month

---

## What We're Deploying

### Control Plane Services

#### 1. API Server
**File:** `cmd/api/main.go`
```go
package main

import (
    "github.com/quantumhpc/quantum/pkg/api"
    "github.com/quantumhpc/quantum/pkg/db"
)

func main() {
    // Connect to Cloud SQL
    dbClient, err := db.NewClient(
        os.Getenv("DB_HOST"),
        os.Getenv("DB_NAME"),
        os.Getenv("DB_USER"),
        os.Getenv("DB_PASSWORD"),
    )

    // Start API server
    apiServer := api.NewServer(dbClient)
    apiServer.Start(":8080")
}
```

**Kubernetes manifest:**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: quantum-api
spec:
  replicas: 3
  selector:
    matchLabels:
      app: quantum-api
  template:
    metadata:
      labels:
        app: quantum-api
    spec:
      containers:
      - name: api
        image: gcr.io/PROJECT/quantum-api:v1
        ports:
        - containerPort: 8080
        env:
        - name: DB_HOST
          value: "127.0.0.1"  # Cloud SQL proxy
        - name: DB_NAME
          value: "quantumhpc"
        - name: DB_USER
          valueFrom:
            secretKeyRef:
              name: db-credentials
              key: username
        - name: DB_PASSWORD
          valueFrom:
            secretKeyRef:
              name: db-credentials
              key: password
        resources:
          requests:
            cpu: "1"
            memory: "2Gi"
          limits:
            cpu: "2"
            memory: "4Gi"

      # Cloud SQL Proxy sidecar
      - name: cloud-sql-proxy
        image: gcr.io/cloud-sql-connectors/cloud-sql-proxy:2.8.0
        args:
        - "--structured-logs"
        - "--port=5432"
        - "PROJECT:us-central1:quantumhpc-db"
        securityContext:
          runAsNonRoot: true
---
apiVersion: v1
kind: Service
metadata:
  name: quantum-api
spec:
  type: LoadBalancer
  selector:
    app: quantum-api
  ports:
  - port: 80
    targetPort: 8080
```

---

#### 2. Orchestration Controller
**File:** `cmd/controller/main.go`
```go
package main

import (
    "context"
    "github.com/quantumhpc/quantum/pkg/orchestration"
    "github.com/quantumhpc/quantum/pkg/db"
    "github.com/quantumhpc/quantum/pkg/coreweave"
    "github.com/quantumhpc/quantum/pkg/oracle"
    "github.com/quantumhpc/quantum/pkg/gcp"
)

func main() {
    ctx := context.Background()

    // Database
    dbClient, _ := db.NewClient(...)

    // Cloud clients
    coreweaveClient, _ := coreweave.NewClient(loadSecret("coreweave-kubeconfig"), "default")
    oracleClient, _ := oracle.NewClient(loadSecret("oracle-kubeconfig"), "default")
    gcpClient, _ := gcp.NewClient(loadSecret("gke-kubeconfig"), "default")

    // Start controller
    controller := orchestration.NewController(
        dbClient,
        coreweaveClient,
        oracleClient,
        gcpClient,
        5*time.Second, // poll interval
    )

    controller.Start(ctx)
}
```

**Kubernetes manifest:**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: quantum-controller
spec:
  replicas: 2
  selector:
    matchLabels:
      app: quantum-controller
  template:
    metadata:
      labels:
        app: quantum-controller
    spec:
      serviceAccountName: quantum-controller
      containers:
      - name: controller
        image: gcr.io/PROJECT/quantum-controller:v1
        env:
        - name: DB_HOST
          value: "127.0.0.1"
        - name: COREWEAVE_KUBECONFIG_SECRET
          value: "coreweave-kubeconfig"
        - name: ORACLE_KUBECONFIG_SECRET
          value: "oracle-kubeconfig"
        - name: GCP_KUBECONFIG_SECRET
          value: "gke-kubeconfig"
        resources:
          requests:
            cpu: "500m"
            memory: "1Gi"

      # Cloud SQL Proxy
      - name: cloud-sql-proxy
        image: gcr.io/cloud-sql-connectors/cloud-sql-proxy:2.8.0
        args:
        - "--structured-logs"
        - "--port=5432"
        - "PROJECT:us-central1:quantumhpc-db"
```

---

#### 3. Status Sync
**File:** `cmd/status-sync/main.go`
```go
package main

import (
    "context"
    "github.com/quantumhpc/quantum/pkg/orchestration"
    // same imports as controller
)

func main() {
    ctx := context.Background()

    // Same setup as controller
    dbClient, _ := db.NewClient(...)
    coreweaveClient, _ := coreweave.NewClient(...)
    oracleClient, _ := oracle.NewClient(...)
    gcpClient, _ := gcp.NewClient(...)

    // Start status sync
    statusSync := orchestration.NewStatusSyncController(
        dbClient,
        coreweaveClient,
        oracleClient,
        gcpClient,
        10*time.Second, // sync interval
    )

    statusSync.Start(ctx)
}
```

---

## Summary

**Decision made:**
- ✅ Execution plane: CoreWeave + Oracle OKE + GKE Autopilot
- ✅ Control plane: GKE Standard cluster (recommended)

**Timeline:**
- Week 1: Control plane on GKE + CoreWeave integration
- Week 2: Add Oracle OKE
- Week 3: Add GKE Autopilot
- Week 4: Production hardening (monitoring, security)

**Cost:**
- Control plane: **$1,096/month**
- Execution plane: Pay-per-use (customer pays)
- **Total QuantumHPC infrastructure: $1,096/month**

**Next steps:**
1. Create GCP project
2. Deploy GKE cluster + Cloud SQL
3. Deploy our services (API, controller, status-sync)
4. Integrate CoreWeave
5. Test end-to-end

**Ready to start building?**

---

*⚛️ QuantumHPC - Production-ready 3-cloud platform*
