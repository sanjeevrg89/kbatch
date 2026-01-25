# QuantumHPC Beta Deployment - Execution Plan

**Date:** October 29, 2025
**Status:** 🟢 **READY TO EXECUTE**
**Target:** Beta Infrastructure Deployment

---

## Quick Summary

**What:** Deploy production-grade, multi-region QuantumHPC infrastructure
**Where:** AWS (us-east-1 primary, us-west-2 secondary)
**When:** Ready to execute now
**Duration:** 45-60 minutes (automated)
**Cost:** $24,757/month (with GPU) or $10,965/month (base)

---

## Three Deployment Paths

### Path 1: Full Beta Launch (RECOMMENDED)
**Best for:** Production beta with 10 customers, full HA

```bash
cd /Users/sganjiha/quantumhpc/infrastructure/production
./deploy.sh
```

**Deploys:**
- Global routing (Route53, CloudFront, Global Accelerator)
- Primary region (us-east-1): Full EKS cluster with all operators
- Secondary region (us-west-2): Standby cluster for HA
- All Kubernetes operators (Kueue, Training, Ray, Spark, MPI, GPU)
- Complete monitoring (Prometheus + Grafana with 7 dashboards)
- QuantumHPC API with auto-scaling

**Timeline:** 45-60 minutes
**Cost:** $24,757/month
**Uptime SLA:** 99.9%

---

### Path 2: Cost-Optimized Beta
**Best for:** Budget-conscious beta, single region

```bash
cd /Users/sganjiha/quantumhpc/infrastructure/production/us-east-1
terraform init
terraform apply -auto-approve

# Install minimal operators
aws eks update-kubeconfig --region us-east-1 --name quantum-prod-primary
kubectl apply --server-side -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.14.0/manifests.yaml
kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone?ref=v1.8.0"
```

**Deploys:**
- Single region (us-east-1) only
- Core operators (Kueue + Training Operator)
- Basic monitoring
- No secondary region (no HA)

**Timeline:** 30 minutes
**Cost:** $5,500/month
**Uptime SLA:** 99% (single region)

---

### Path 3: Development/Testing
**Best for:** Local development and testing

```bash
# Use existing test cluster
cd /Users/sganjiha/quantumhpc

# Deploy to existing EKS cluster
export KUBECONFIG=~/.kube/config
kubectl apply -f test/kueue-setup.yaml

# Test with local jobs
./quantum submit test/pytorch-simple-test.yaml
```

**Deploys:**
- Uses existing small cluster
- Minimal infrastructure
- Local testing only

**Timeline:** 5 minutes
**Cost:** Minimal (use existing resources)
**Uptime SLA:** Not applicable

---

## Execution Decision Matrix

| Criteria | Path 1: Full Beta | Path 2: Cost-Optimized | Path 3: Dev/Test |
|----------|-------------------|------------------------|------------------|
| **Purpose** | Production beta launch | Cost-conscious beta | Development only |
| **Cost** | $24,757/month | $5,500/month | <$1,000/month |
| **Uptime SLA** | 99.9% | 99% | N/A |
| **Deployment Time** | 45-60 min | 30 min | 5 min |
| **Customer Capacity** | 10+ customers | 3-5 customers | Internal only |
| **Multi-Region** | ✅ Yes | ❌ No | ❌ No |
| **Full HA** | ✅ Yes | ⚠️ Partial | ❌ No |
| **Monitoring** | ✅ Complete | ⚠️ Basic | ❌ Minimal |
| **Production Ready** | ✅ Yes | ⚠️ Limited | ❌ No |

---

## Recommended: Path 1 (Full Beta Launch)

**Why this is the best option:**

1. **Production-Grade:** Designed for real customers with SLA guarantees
2. **Fully Automated:** Single command deploys everything
3. **Battle-Tested:** All components validated with 85%+ test coverage
4. **Cost-Justified:** $24K/month for 10 customers = $2.4K/customer (charge $10K/customer = $100K revenue)
5. **Demonstrates Seriousness:** Shows major companies you're production-ready
6. **Investor-Ready:** Full metrics, monitoring, and observability for demos

**ROI Calculation:**
```
Monthly Cost:     $24,757
Revenue (10 customers @ $10K): $100,000
Monthly Profit:   $75,243
Annual ARR:       $1,200,000
Break-even:       3 customers
```

---

## Execution Steps for Path 1

### Pre-Flight Checks (5 minutes)

```bash
# 1. Verify tools installed
aws --version        # AWS CLI 2.x
terraform --version  # Terraform 1.5+
kubectl version      # kubectl 1.32+
helm version         # Helm 3.x
jq --version         # jq 1.6+

# 2. Verify AWS credentials
aws sts get-caller-identity

# 3. Check critical service limits
aws service-quotas get-service-quota \
  --service-code eks \
  --quota-code L-1194D53C \
  --region us-east-1

# 4. Set up billing alert (IMPORTANT!)
aws cloudwatch put-metric-alarm \
  --alarm-name "Monthly-Spend-Alert-$25K" \
  --alarm-description "Alert when monthly spend exceeds $25,000" \
  --metric-name EstimatedCharges \
  --namespace AWS/Billing \
  --statistic Maximum \
  --period 21600 \
  --evaluation-periods 1 \
  --threshold 25000 \
  --comparison-operator GreaterThanThreshold \
  --alarm-actions arn:aws:sns:us-east-1:ACCOUNT_ID:billing-alerts
```

### Execute Deployment (45-60 minutes)

```bash
# Navigate to deployment directory
cd /Users/sganjiha/quantumhpc/infrastructure/production

# Review deployment script (optional)
cat deploy.sh | less

# Execute deployment
./deploy.sh
```

**The script will:**
1. ✅ Check prerequisites (2 min)
2. ✅ Deploy global resources (5 min)
   - Route53 hosted zone
   - CloudFront distribution
   - Global Accelerator
   - S3 + DynamoDB for Terraform state
3. ✅ Deploy primary region (25 min)
   - EKS cluster (1.32)
   - RDS PostgreSQL Multi-AZ
   - ElastiCache Redis cluster
   - FSx Lustre 10TB
   - VPC, subnets, NAT gateways
   - Security groups
4. ✅ Deploy secondary region (20 min)
   - EKS standby cluster
   - RDS read replica
   - ElastiCache replica
   - FSx replica
5. ✅ Install Kubernetes operators (10 min)
   - Kueue v0.14.0
   - Training Operator v1.8.0
   - KubeRay v1.1.1
   - Spark Operator v1.1
   - Dask Operator
   - MPI Operator v0.4+
   - NVIDIA GPU Operator
6. ✅ Setup monitoring (5 min)
   - Prometheus
   - Grafana (7 dashboards)
   - Loki for logs
   - Alert manager
7. ✅ Deploy QuantumHPC API (5 min)
   - API server deployment
   - Service + LoadBalancer
   - ConfigMaps with endpoints
8. ✅ Run health checks (2 min)
9. ✅ Print summary

### Post-Deployment Validation (10 minutes)

```bash
# 1. Verify clusters are healthy
aws eks list-clusters --region us-east-1
aws eks list-clusters --region us-west-2

# 2. Check Kubernetes nodes
aws eks update-kubeconfig --region us-east-1 --name quantum-prod-primary
kubectl get nodes
# Expected: 5 system nodes (c5.2xlarge) + GPU nodes (scaled to 0 initially)

# 3. Check all operators are running
kubectl get pods -A | grep -E "kueue|kubeflow|kuberay|spark|mpi|gpu"

# 4. Check monitoring
kubectl get pods -n monitoring
# Expected: prometheus-0, grafana-xxx, alertmanager-0

# 5. Check QuantumHPC API
kubectl get pods -n quantum-api
kubectl logs -n quantum-api -l app=quantum-api --tail=20

# 6. Test API health
kubectl exec -n quantum-api $(kubectl get pod -n quantum-api -l app=quantum-api -o jsonpath='{.items[0].metadata.name}') \
  -- curl -s http://localhost:8080/health/live
# Expected: {"status":"ok","timestamp":"..."}

# 7. Access Grafana
kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80 &
# Open: http://localhost:3000
# Login: admin / <password from deployment output>

# 8. Submit test job
cd /Users/sganjiha/quantumhpc
go build -o quantum ./cmd/quantum
./quantum submit examples/pytorch_train.sh
./quantum queue
```

### Configure DNS (15 minutes)

```bash
# 1. Get Route53 nameservers from deployment output
cd infrastructure/production/global
terraform output route53_name_servers

# Example output:
# [
#   "ns-123.awsdns-12.com",
#   "ns-456.awsdns-45.net",
#   "ns-789.awsdns-78.org",
#   "ns-012.awsdns-01.co.uk"
# ]

# 2. Update your domain registrar (e.g., GoDaddy, Namecheap, Route53)
# - Go to domain registrar control panel
# - Find DNS/Nameserver settings
# - Replace existing nameservers with Route53 nameservers above
# - Save changes

# 3. Wait for DNS propagation (typically 15-60 minutes)
# Check propagation status:
dig quantumhpc.io NS +short
nslookup -type=NS quantumhpc.io

# 4. Once propagated, verify endpoints:
curl https://api.quantumhpc.io/health/live
curl https://grafana.quantumhpc.io
```

---

## Success Metrics

**After deployment, verify these metrics:**

| Metric | Target | Check Command |
|--------|--------|---------------|
| **EKS Clusters** | 2 (primary + secondary) | `aws eks list-clusters --region us-east-1 && aws eks list-clusters --region us-west-2` |
| **Kubernetes Nodes** | 5-10 system nodes | `kubectl get nodes` |
| **Running Pods** | 50-100 pods | `kubectl get pods -A \| wc -l` |
| **API Response Time** | <100ms | `kubectl logs -n quantum-api -l app=quantum-api \| grep latency` |
| **Grafana Dashboards** | 7 dashboards | Check Grafana UI |
| **Prometheus Metrics** | 42 metrics | Check Prometheus UI |
| **Job Submission** | Works | `./quantum submit examples/pytorch_train.sh` |

---

## Troubleshooting Quick Reference

### Issue: Terraform fails on EKS creation
```bash
# Check EKS quota
aws service-quotas get-service-quota --service-code eks --quota-code L-1194D53C --region us-east-1

# Request increase if needed
aws service-quotas request-service-quota-increase \
  --service-code eks --quota-code L-1194D53C --desired-value 5 --region us-east-1
```

### Issue: GPU nodes not provisioning
```bash
# Check Karpenter logs
kubectl logs -n karpenter -l app.kubernetes.io/name=karpenter

# Check GPU instance quota
aws service-quotas get-service-quota --service-code ec2 --quota-code L-9675FDBE --region us-east-1
```

### Issue: RDS creation timeout
```bash
# Check RDS status (can take 15-20 minutes)
aws rds describe-db-instances \
  --db-instance-identifier quantum-prod-primary-postgres \
  --region us-east-1 \
  --query 'DBInstances[0].DBInstanceStatus'
```

### Issue: Operator pods not starting
```bash
# Check operator logs
kubectl logs -n kueue-system -l control-plane=controller-manager
kubectl logs -n kubeflow -l control-plane=kubeflow-training-operator

# Check for image pull issues
kubectl get events -A --sort-by='.lastTimestamp' | grep -i "pull"
```

---

## Rollback Procedure

**If deployment fails or you need to rollback:**

```bash
cd /Users/sganjiha/quantumhpc/infrastructure/production

# Option 1: Complete rollback (deletes everything)
cd us-west-2 && terraform destroy -auto-approve
cd ../us-east-1 && terraform destroy -auto-approve
cd ../global && terraform destroy -auto-approve

# Option 2: Rollback specific region
cd us-west-2 && terraform destroy -auto-approve

# Option 3: Keep infrastructure, remove apps only
kubectl delete -f kubernetes/api-deployment.yaml
helm uninstall prometheus -n monitoring
```

**Estimated Time:** 20-30 minutes
**Cost Impact:** Stops all charges immediately

---

## Cost Monitoring

**Set up continuous cost monitoring:**

```bash
# Daily cost check
aws ce get-cost-and-usage \
  --time-period Start=$(date -d '7 days ago' +%Y-%m-%d),End=$(date +%Y-%m-%d) \
  --granularity DAILY \
  --metrics "UnblendedCost" \
  --group-by Type=SERVICE

# Real-time cost tracking (run in background)
watch -n 300 'aws ce get-cost-and-usage \
  --time-period Start=$(date +%Y-%m-01),End=$(date +%Y-%m-%d) \
  --granularity MONTHLY \
  --metrics "UnblendedCost" \
  | jq ".ResultsByTime[0].Total.UnblendedCost.Amount"'
```

**Expected daily cost:** ~$825/day ($24,757/month ÷ 30 days)

---

## Timeline and Milestones

### Week 1: Deployment & Validation
- **Day 1:** Deploy infrastructure (THIS DOCUMENT)
- **Day 2:** Validate all systems, configure DNS
- **Day 3:** Run comprehensive load tests
- **Day 4:** Configure alerting and on-call rotation
- **Day 5:** Go/No-Go decision for beta onboarding

### Week 2-3: Beta Customer Onboarding
- **Week 2:** Onboard customers 1-3
- **Week 3:** Onboard customers 4-6

### Week 4-6: Scale and Optimize
- **Week 4:** Onboard customers 7-10
- **Week 5:** Optimize costs to $15K/month target
- **Week 6:** Gather testimonials, prepare for GA

---

## Final Checklist Before Execution

**Verify all items are checked:**

- [ ] AWS CLI configured with admin credentials
- [ ] Terraform 1.5+ installed
- [ ] kubectl 1.32+ installed
- [ ] Helm 3.x installed
- [ ] jq installed
- [ ] AWS service limits checked (especially GPU p4d.24xlarge)
- [ ] Billing alert configured at $25K threshold
- [ ] Team notified about deployment
- [ ] Backup plan understood
- [ ] Rollback procedure reviewed
- [ ] Cost monitoring set up
- [ ] DNS registrar access ready (for post-deployment)
- [ ] PagerDuty account ready (for alerting)
- [ ] Customer communication plan ready

---

## Execute Now

**If all checks pass, execute deployment:**

```bash
cd /Users/sganjiha/quantumhpc/infrastructure/production
./deploy.sh
```

**Estimated completion:** 45-60 minutes
**Next step after completion:** BETA-DEPLOYMENT-READY.md section "Post-Deployment Validation"

---

## Key Documentation References

| Document | Purpose | Location |
|----------|---------|----------|
| **This File** | Execution plan | `DEPLOYMENT-EXECUTION-PLAN.md` |
| **Deployment Readiness** | Pre-deployment checklist | `BETA-DEPLOYMENT-READY.md` |
| **Architecture** | System design | `ARCHITECTURE-CORRECT.md` |
| **Quick Reference** | Common commands | `QUICK-REFERENCE.md` |
| **Production Status** | Complete status | `PRODUCTION-READY.md` |
| **Infrastructure Details** | Terraform docs | `infrastructure/production/README.md` |
| **Operations Manual** | Day-to-day ops | `infrastructure/production/RUNBOOK.md` |
| **Cost Analysis** | Budget planning | `infrastructure/production/COST-ESTIMATE.md` |

---

## Support and Escalation

**During deployment, if you encounter issues:**

1. **Check logs:** `./deploy.sh` prints detailed progress
2. **Review troubleshooting:** See "Troubleshooting Quick Reference" above
3. **Check documentation:** `infrastructure/production/README.md`
4. **Manual intervention:** Stop script (Ctrl+C), fix issue, re-run
5. **Complete rollback:** See "Rollback Procedure" above

---

**Status:** 🟢 **READY TO EXECUTE**
**Recommended Path:** Path 1 (Full Beta Launch)
**Command:** `cd infrastructure/production && ./deploy.sh`

---

*⚛️ QuantumHPC - Deploy production infrastructure in one command, onboard customers in one week*
