# QuantumHPC Production Infrastructure

Production-grade multi-region AWS infrastructure with high availability, disaster recovery, and comprehensive monitoring.

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────┐
│  GLOBAL LAYER                                               │
│  ├─ Route53 (quantumhpc.io DNS)                            │
│  ├─ CloudFront CDN (static assets)                         │
│  ├─ Global Accelerator (low-latency API routing)           │
│  └─ ACM Certificates (TLS)                                 │
└─────────────────────────────────────────────────────────────┘
                          ↓
        ┌─────────────────────────────────┐
        │                                 │
┌───────▼──────────┐           ┌──────────▼────────┐
│  US-EAST-1       │           │  US-WEST-2        │
│  (Primary)       │◄──────────┤  (Secondary)      │
│                  │  Replication │                  │
│  ├─ EKS 1.32     │           │  ├─ EKS 1.32      │
│  ├─ RDS Primary  │───────────┤  ├─ RDS Replica   │
│  ├─ Redis (3AZ)  │           │  ├─ Redis (3AZ)   │
│  ├─ FSx Lustre   │           │  ├─ FSx Lustre    │
│  └─ 5 API Servers│           │  └─ 3 API Servers │
└──────────────────┘           └───────────────────┘
```

## Infrastructure Components

### Global Resources (`global/`)
- **Route53**: DNS management with health checks
- **CloudFront**: CDN for static assets and API caching
- **Global Accelerator**: Anycast IPs for low-latency routing
- **ACM Certificates**: TLS certificates for HTTPS
- **S3**: Terraform state storage (encrypted)
- **DynamoDB**: Terraform state locking

### Primary Region: US-EAST-1 (`us-east-1/`)

#### Compute
- **EKS Cluster**: Kubernetes 1.32
  - Control plane: 3 nodes (managed by AWS)
  - System nodes: 5x c5.2xlarge (critical services)
  - General nodes: 10x c5.xlarge-2xlarge (autoscaling 5-30)
  - GPU training: 0-20x p4d/p3/g5 (on-demand)
  - GPU inference: 0-10x g5 (spot)

#### Database
- **RDS PostgreSQL 15.7**
  - Primary: db.r6g.2xlarge (Multi-AZ)
  - Read replicas: 3x db.r6g.xlarge
  - Storage: 100GB (autoscale to 1TB)
  - Backups: 7-day retention, automated
  - Encryption: KMS at rest, TLS in transit

#### Cache
- **ElastiCache Redis 7.1**
  - Node type: cache.r6g.xlarge
  - Cluster: 3 nodes (Multi-AZ)
  - Encryption: KMS + TLS
  - Backups: 5-day retention

#### Storage
- **FSx for Lustre**
  - Capacity: 10TB
  - Type: PERSISTENT_2
  - Throughput: 250 MB/s/TiB
  - Compression: LZ4

#### Networking
- **VPC**: 10.0.0.0/16
  - 3 AZs with public/private/database/cache subnets
  - NAT Gateways: 3 (one per AZ for HA)
  - VPC Flow Logs: Enabled
- **Load Balancer**: Application LB with WAF
- **Security Groups**: Least-privilege access

### Secondary Region: US-WEST-2 (`us-west-2/`)

Similar architecture to primary with reduced capacity:
- **EKS**: 3 system nodes, 3 general nodes
- **RDS**: Cross-region read replica (db.r6g.xlarge)
- **Redis**: Independent 3-node cluster
- **FSx**: 10TB Lustre
- **VPC**: 10.1.0.0/16

### Monitoring (`monitoring/`)

#### Prometheus
- **Metrics**: 30-day retention, 200GB storage
- **Scrapers**: Kueue, operators, nodes, pods, databases
- **Alerts**: PagerDuty (critical), Slack (warnings)

#### Grafana
- **Dashboards**:
  - Platform Overview (jobs, costs, uptime)
  - API Performance (latency, throughput, errors)
  - Job Analytics (submissions, completions, failures)
  - Cloud Provider Metrics (spot usage, costs)
  - Database Performance (queries, connections, slow logs)

#### Loki
- **Log aggregation**: 7-day retention
- **Sources**: All pods, system logs

### Kubernetes Resources (`kubernetes/`)

#### Namespaces
- `quantum-system`: Core platform components
- `quantum-api`: API servers
- `quantum-jobs`: User job execution
- `monitoring`: Prometheus, Grafana, Loki
- `kueue-system`: Scheduler

#### API Deployment
- **Replicas**: 5 (primary), 3 (secondary)
- **Resources**: 1-2 CPU, 2-4Gi memory per pod
- **Autoscaling**: HPA (5-20 replicas, 70% CPU)
- **Health checks**: Liveness & readiness probes
- **Disruption budget**: Min 3 available

## Deployment

### Prerequisites

```bash
# Required tools
aws --version        # AWS CLI 2.x
terraform --version  # Terraform 1.5+
kubectl version      # kubectl 1.32+
helm version         # Helm 3.x
jq --version         # jq 1.6+

# AWS credentials
aws configure
aws sts get-caller-identity
```

### Full Deployment

```bash
# Clone repository
git clone https://github.com/quantumhpc/quantumhpc.git
cd quantumhpc/infrastructure/production

# Deploy everything (automated)
./deploy.sh
```

The script will:
1. ✅ Check prerequisites
2. ✅ Deploy global resources (Route53, CloudFront, etc.)
3. ✅ Deploy primary region (EKS, RDS, Redis, FSx)
4. ✅ Deploy secondary region (standby cluster)
5. ✅ Install Kubernetes operators (Kueue, Training Operator, etc.)
6. ✅ Setup monitoring (Prometheus, Grafana)
7. ✅ Deploy QuantumHPC API
8. ✅ Run health checks
9. ✅ Print deployment summary

**Estimated time**: 45-60 minutes

### Manual Deployment (Step-by-Step)

#### 1. Global Resources

```bash
cd global/
terraform init
terraform apply
```

**Outputs**:
- Route53 zone ID
- CloudFront distribution ID
- Global Accelerator IPs
- API endpoint URL

#### 2. Primary Region

```bash
cd us-east-1/
terraform init
terraform plan -out=tfplan
terraform apply tfplan

# Configure kubectl
aws eks update-kubeconfig --region us-east-1 --name quantum-prod-primary
```

#### 3. Secondary Region

```bash
cd us-west-2/

# Get primary RDS ARN
export PRIMARY_RDS_ARN=$(cd ../us-east-1 && terraform output -raw rds_endpoint | cut -d':' -f1-6)

# Create tfvars
cat > terraform.tfvars <<EOF
primary_rds_arn = "$PRIMARY_RDS_ARN"
EOF

terraform init
terraform apply
```

#### 4. Kubernetes Operators

```bash
# Kueue
kubectl apply --server-side -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.14.0/manifests.yaml

# Training Operator
kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone?ref=v1.8.0"

# KubeRay
helm repo add kuberay https://ray-project.github.io/kuberay-helm/
helm install kuberay-operator kuberay/kuberay-operator --version 1.1.1 -n kuberay-system --create-namespace

# Spark Operator
helm repo add spark-operator https://kubeflow.github.io/spark-operator
helm install spark-operator spark-operator/spark-operator -n spark-operator --create-namespace

# MPI Operator
kubectl apply -f https://raw.githubusercontent.com/kubeflow/mpi-operator/master/deploy/v2beta1/mpi-operator.yaml

# NVIDIA GPU Operator
helm repo add nvidia https://helm.ngc.nvidia.com/nvidia
helm install --wait --generate-name nvidia/gpu-operator -n gpu-operator --create-namespace
```

#### 5. Monitoring

```bash
# Create namespaces
kubectl apply -f kubernetes/namespace.yaml

# Install Prometheus & Grafana
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm install prometheus prometheus-community/kube-prometheus-stack \
  -n monitoring \
  -f monitoring/prometheus-values.yaml

# Install Loki
helm repo add grafana https://grafana.github.io/helm-charts
helm install loki grafana/loki-stack -n monitoring
```

#### 6. QuantumHPC Application

```bash
# Deploy API
kubectl apply -f kubernetes/api-deployment.yaml

# Check status
kubectl rollout status deployment/quantum-api -n quantum-api
```

## Post-Deployment Configuration

### 1. DNS Configuration

Update your domain registrar to use Route53 nameservers:

```bash
# Get nameservers
terraform output -raw route53_name_servers

# Example output:
# ns-123.awsdns-12.com
# ns-456.awsdns-45.net
# ns-789.awsdns-78.org
# ns-012.awsdns-01.co.uk
```

Point your domain to these nameservers.

### 2. Access Grafana

```bash
# Port forward
kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80

# Get password
kubectl get secret -n monitoring prometheus-grafana \
  -o jsonpath="{.data.admin-password}" | base64 --decode

# Open browser
open http://localhost:3000
# Login: admin / <password>
```

### 3. Configure Alerting

Edit `monitoring/prometheus-values.yaml`:

```yaml
alertmanager:
  config:
    receivers:
      - name: 'pagerduty'
        pagerduty_configs:
          - service_key: 'YOUR_PAGERDUTY_KEY'
      - name: 'slack'
        slack_configs:
          - api_url: 'YOUR_SLACK_WEBHOOK'
            channel: '#quantum-alerts'
```

Apply changes:

```bash
helm upgrade prometheus prometheus-community/kube-prometheus-stack \
  -n monitoring \
  -f monitoring/prometheus-values.yaml
```

### 4. Test Job Submission

```bash
# Submit a test job
quantum submit examples/pytorch_train.sh

# Check queue
quantum queue

# View logs
quantum logs <job-id>
```

## Disaster Recovery

### RTO (Recovery Time Objective): 15 minutes
### RPO (Recovery Point Objective): 1 hour

### Failover to Secondary Region

```bash
# 1. Update Global Accelerator to route to secondary
cd global/
terraform apply -var="primary_api_endpoint=<secondary-alb-dns>"

# 2. Promote RDS replica to primary
aws rds promote-read-replica \
  --db-instance-identifier quantum-prod-secondary-postgres-replica \
  --region us-west-2

# 3. Update DNS (if needed)
# Route53 health checks will automatically failover

# 4. Scale up secondary cluster
kubectl scale deployment/quantum-api -n quantum-api --replicas=5
```

### Failback to Primary

```bash
# 1. Verify primary is healthy
kubectl get nodes

# 2. Re-establish replication
# Create new read replica in us-west-2 from us-east-1

# 3. Update Global Accelerator
terraform apply -var="primary_api_endpoint=<primary-alb-dns>"

# 4. Scale down secondary
kubectl scale deployment/quantum-api -n quantum-api --replicas=3
```

## Cost Breakdown

### Monthly Estimated Costs

| Component | Primary | Secondary | Total |
|-----------|---------|-----------|-------|
| **EKS Control Plane** | $73 | $73 | $146 |
| **EC2 Instances** |  |  |  |
| - System (5x c5.2xlarge) | $614 | $368 | $982 |
| - General (10x c5.xlarge) | $1,228 | $368 | $1,596 |
| - GPU (on-demand, avg 5 nodes) | $12,000 | $6,000 | $18,000 |
| **RDS PostgreSQL** |  |  |  |
| - Primary (db.r6g.2xlarge) | $584 | - | $584 |
| - Replicas (3x db.r6g.xlarge) | $876 | $292 | $1,168 |
| **ElastiCache Redis** | $438 | $219 | $657 |
| **FSx Lustre (10TB)** | $1,500 | $1,500 | $3,000 |
| **Data Transfer** | $500 | $300 | $800 |
| **CloudFront** | $200 | - | $200 |
| **Global Accelerator** | $54 | - | $54 |
| **Monitoring & Logs** | $300 | $150 | $450 |
| **Backups & Storage** | $200 | $100 | $300 |
| **TOTAL (no GPU)** | ~$5,400 | ~$2,700 | **~$8,100** |
| **TOTAL (with GPU)** | ~$17,400 | ~$8,700 | **~$26,100** |

**Notes**:
- GPU costs vary significantly based on usage
- Spot instances can reduce GPU costs by 70%
- Data transfer varies with workload
- First year may include reserved instance savings

### Cost Optimization

```bash
# 1. Use Spot for GPU inference
# Already configured in terraform

# 2. Scale to zero when idle
kubectl scale deployment/quantum-api --replicas=1  # Off-hours

# 3. Use reserved instances (1-year commitment)
# Save 30-40% on EC2, RDS, ElastiCache

# 4. Enable S3 lifecycle policies
# Already configured for old logs
```

## Monitoring & Observability

### Key Metrics

| Metric | Threshold | Alert |
|--------|-----------|-------|
| API Latency (p95) | < 100ms | Warning at 200ms |
| Job Success Rate | > 99% | Critical at 95% |
| GPU Utilization | > 70% | Warning at 30% |
| Database Connections | < 400 | Warning at 450 |
| Disk Usage | < 80% | Critical at 90% |

### Dashboards

1. **Platform Overview** (`/d/platform`)
   - Total jobs, success rate, costs
   - Active nodes, GPU utilization
   - API health, queue depth

2. **API Performance** (`/d/api`)
   - Request latency (p50, p95, p99)
   - Throughput (req/sec)
   - Error rates

3. **Job Analytics** (`/d/jobs`)
   - Submission trends
   - Completion times
   - Framework breakdown

4. **Infrastructure** (`/d/infra`)
   - Node health, CPU/memory
   - Database performance
   - Redis cache hit rate

### Logs

```bash
# API logs
kubectl logs -n quantum-api -l app=quantum-api -f

# Job logs
quantum logs <job-id>

# System logs (Loki)
# Query in Grafana: {namespace="quantum-api"}
```

## Troubleshooting

### Issue: Deployment Fails

```bash
# Check Terraform state
terraform show

# View detailed errors
terraform plan -out=tfplan
terraform apply tfplan

# Check AWS quotas
aws service-quotas list-service-quotas \
  --service-code ec2 \
  --region us-east-1
```

### Issue: Pods Not Starting

```bash
# Check pod status
kubectl get pods -n quantum-api

# View events
kubectl describe pod <pod-name> -n quantum-api

# Check logs
kubectl logs <pod-name> -n quantum-api

# Common issues:
# - ImagePullBackOff: Check image name/registry
# - CrashLoopBackOff: Check logs for errors
# - Pending: Check node resources
```

### Issue: Database Connection Fails

```bash
# Test connectivity
kubectl run -it --rm debug --image=postgres:15 --restart=Never -- \
  psql -h <rds-endpoint> -U quantumadmin -d quantumhpc

# Check security groups
aws ec2 describe-security-groups \
  --group-ids <rds-sg-id> \
  --region us-east-1

# Verify DNS resolution
kubectl run -it --rm debug --image=busybox --restart=Never -- \
  nslookup <rds-endpoint>
```

### Issue: High Costs

```bash
# Check EC2 instances
aws ec2 describe-instances \
  --filters "Name=instance-state-name,Values=running" \
  --region us-east-1

# Identify expensive resources
aws ce get-cost-and-usage \
  --time-period Start=2025-01-01,End=2025-02-01 \
  --granularity MONTHLY \
  --metrics "UnblendedCost" \
  --group-by Type=SERVICE

# Scale down non-production
kubectl scale deployment/quantum-api --replicas=1
```

## Security

### Network Security
- All traffic encrypted (TLS 1.3)
- Private subnets for compute/database
- Security groups: least-privilege
- WAF rules enabled
- VPC Flow Logs for auditing

### Data Security
- KMS encryption at rest (RDS, Redis, FSx, S3)
- Secrets Manager for credentials
- IRSA for pod IAM roles
- No hardcoded credentials

### Access Control
- IAM roles for operators
- Kubernetes RBAC
- MFA for admin access
- Audit logs enabled

### Compliance
- SOC 2 Type II ready
- HIPAA compliant infrastructure
- GDPR compliant data handling

## Maintenance

### Regular Tasks

#### Daily
- Monitor Grafana dashboards
- Check alert notifications
- Review error logs

#### Weekly
- Review cost reports
- Check for security updates
- Validate backups

#### Monthly
- Update Kubernetes operators
- Review and optimize costs
- Performance tuning
- Disaster recovery drill

### Updates

```bash
# Update Kubernetes version
# 1. Update terraform variable
cd us-east-1/
vim variables.tf  # Change kubernetes_version

# 2. Apply update
terraform apply

# 3. Update node groups (rolling)
# Terraform will handle this automatically
```

## Support

### Documentation
- Architecture: `ARCHITECTURE.md`
- API Reference: `docs/api.md`
- User Guide: `QUICKSTART.md`

### Community
- GitHub Issues: https://github.com/quantumhpc/quantumhpc/issues
- Slack: https://quantumhpc.slack.com
- Email: support@quantumhpc.io

### Enterprise Support
- 24/7 on-call: support@quantumhpc.io
- SLA: 99.9% uptime guarantee
- Response time: < 1 hour (critical)

---

**Last Updated**: 2025-10-29
**Version**: 1.0.0
**Status**: Production Ready ✅
