# QuantumHPC Production - Quick Start Guide

**5-Minute Reference for Deploying Production Infrastructure**

---

## Prerequisites Check

```bash
# Verify tools installed
aws --version        # Need 2.x
terraform --version  # Need 1.5+
kubectl version      # Need 1.32+
helm version         # Need 3.x
jq --version         # Need 1.6+

# Verify AWS access
aws sts get-caller-identity
```

---

## One-Command Deployment

```bash
# Clone repo
git clone https://github.com/quantumhpc/quantumhpc.git
cd quantumhpc/infrastructure/production

# Deploy everything (45-60 minutes)
./deploy.sh
```

**What it deploys**:
- ✅ Global: Route53, CloudFront, Global Accelerator
- ✅ Primary (us-east-1): EKS, RDS, Redis, FSx
- ✅ Secondary (us-west-2): Standby cluster
- ✅ K8s Operators: Kueue, Training, Ray, Spark, MPI, GPU
- ✅ Monitoring: Prometheus, Grafana
- ✅ QuantumHPC API

---

## Manual Deployment (Step-by-Step)

### 1. Global Resources (5 minutes)

```bash
cd global/
terraform init
terraform apply -auto-approve

# Save nameservers
terraform output route53_name_servers
```

### 2. Primary Region (25 minutes)

```bash
cd us-east-1/
terraform init
terraform apply -auto-approve

# Configure kubectl
aws eks update-kubeconfig --region us-east-1 --name quantum-prod-primary
```

### 3. Secondary Region (20 minutes)

```bash
cd us-west-2/

# Get primary RDS ARN
export PRIMARY_RDS_ARN=$(cd ../us-east-1 && terraform output -raw rds_endpoint | cut -d':' -f1-6)

# Deploy
cat > terraform.tfvars <<EOF
primary_rds_arn = "$PRIMARY_RDS_ARN"
EOF

terraform init
terraform apply -auto-approve
```

### 4. Install Operators (10 minutes)

```bash
# Switch to primary cluster
aws eks update-kubeconfig --region us-east-1 --name quantum-prod-primary

# Kueue
kubectl apply --server-side -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.14.0/manifests.yaml

# Training Operator
kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone?ref=v1.8.0"

# KubeRay
helm repo add kuberay https://ray-project.github.io/kuberay-helm/
helm install kuberay-operator kuberay/kuberay-operator --version 1.1.1 -n kuberay-system --create-namespace

# Spark
helm repo add spark-operator https://kubeflow.github.io/spark-operator
helm install spark-operator spark-operator/spark-operator -n spark-operator --create-namespace

# MPI
kubectl apply -f https://raw.githubusercontent.com/kubeflow/mpi-operator/master/deploy/v2beta1/mpi-operator.yaml

# GPU Operator
helm repo add nvidia https://helm.ngc.nvidia.com/nvidia
helm install --wait --generate-name nvidia/gpu-operator -n gpu-operator --create-namespace --set driver.enabled=false
```

### 5. Deploy Monitoring (5 minutes)

```bash
# Create namespaces
kubectl apply -f kubernetes/namespace.yaml

# Install Prometheus & Grafana
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm install prometheus prometheus-community/kube-prometheus-stack \
  -n monitoring \
  -f monitoring/prometheus-values.yaml
```

### 6. Deploy API (5 minutes)

```bash
# Deploy
kubectl apply -f kubernetes/api-deployment.yaml

# Wait for ready
kubectl rollout status deployment/quantum-api -n quantum-api
```

---

## Post-Deployment

### Configure DNS

```bash
# Get nameservers
cd global/
terraform output route53_name_servers

# Update your domain registrar to point quantumhpc.io to these nameservers
```

### Access Grafana

```bash
# Port forward
kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80

# Get password
kubectl get secret -n monitoring prometheus-grafana \
  -o jsonpath="{.data.admin-password}" | base64 --decode

# Open: http://localhost:3000
# Login: admin / <password>
```

### Test Job Submission

```bash
# Submit test job
quantum submit examples/pytorch_train.sh

# Check queue
quantum queue

# View logs
quantum logs <job-id>
```

---

## Common Commands

### Check Cluster Health

```bash
# Primary
aws eks update-kubeconfig --region us-east-1 --name quantum-prod-primary
kubectl get nodes
kubectl get pods -A

# Secondary
aws eks update-kubeconfig --region us-west-2 --name quantum-prod-secondary
kubectl get nodes
```

### View API Logs

```bash
kubectl logs -n quantum-api -l app=quantum-api -f
```

### Check Database

```bash
# Get endpoint
cd us-east-1/
terraform output rds_endpoint

# Connect
psql -h <endpoint> -U quantumadmin -d quantumhpc
```

### Monitor Costs

```bash
# This month
aws ce get-cost-and-usage \
  --time-period Start=$(date +%Y-%m-01),End=$(date +%Y-%m-%d) \
  --granularity DAILY \
  --metrics "UnblendedCost"
```

---

## Emergency Procedures

### Failover to Secondary

```bash
# 1. Promote RDS replica
aws rds promote-read-replica \
  --db-instance-identifier quantum-prod-secondary-postgres-replica \
  --region us-west-2

# 2. Scale up API
kubectl scale deployment/quantum-api -n quantum-api --replicas=5 \
  --context quantum-prod-secondary

# 3. Update Global Accelerator
cd global/
terraform apply -var="primary_api_endpoint=<secondary-alb-dns>"
```

### Scale Down (Cost Saving)

```bash
# Off-hours scaling
kubectl scale deployment/quantum-api -n quantum-api --replicas=1
```

---

## Resource URLs

| Resource | URL |
|----------|-----|
| **API Endpoint** | https://api.quantumhpc.io |
| **Grafana** | https://grafana.quantumhpc.io |
| **Prometheus** | Port-forward to localhost:9090 |
| **GitHub** | https://github.com/quantumhpc/quantumhpc |

---

## Cost Summary

| Configuration | Monthly Cost |
|---------------|--------------|
| Base (no GPU) | $10,965 |
| With GPU (realistic) | $24,757 |
| Optimized | $18,000 |

**Target Budget**: $15,000/month

---

## Support

| Issue | Contact |
|-------|---------|
| Deployment help | README.md (section 5) |
| Operations | RUNBOOK.md |
| Cost questions | COST-ESTIMATE.md |
| Architecture | ARCHITECTURE.md |
| On-call | PagerDuty |
| Email | support@quantumhpc.io |

---

## File Structure

```
infrastructure/production/
├── deploy.sh                      # One-command deployment
├── README.md                      # Full documentation (882 lines)
├── RUNBOOK.md                     # Operations manual (526 lines)
├── COST-ESTIMATE.md               # Cost analysis (550 lines)
├── DEPLOYMENT-SUMMARY.md          # Executive summary (567 lines)
├── QUICK-START.md                 # This file
│
├── global/                        # Global resources
│   ├── main.tf                    # Route53, CloudFront, etc.
│   └── variables.tf
│
├── us-east-1/                     # Primary region
│   ├── main.tf                    # EKS, RDS, Redis, FSx
│   └── variables.tf
│
├── us-west-2/                     # Secondary region
│   ├── main.tf
│   └── variables.tf
│
├── monitoring/                    # Observability
│   ├── prometheus-values.yaml
│   └── dashboards/
│       └── platform-overview.json
│
└── kubernetes/                    # K8s manifests
    ├── namespace.yaml
    └── api-deployment.yaml
```

**Total Code**: 3,291 lines (Terraform + YAML + JSON)
**Total Docs**: 2,264 lines (Markdown)

---

## Next Steps

1. **Deploy**: Run `./deploy.sh`
2. **Configure DNS**: Update nameservers
3. **Access Grafana**: Verify monitoring
4. **Test**: Submit example jobs
5. **Onboard**: Add beta customers

---

**Status**: ✅ Ready for Production
**Version**: 1.0.0
**Last Updated**: 2025-10-29
