# QuantumHPC Production Runbook

Operational procedures for managing production infrastructure.

## Table of Contents
- [Emergency Procedures](#emergency-procedures)
- [Regular Operations](#regular-operations)
- [Monitoring](#monitoring)
- [Incident Response](#incident-response)
- [Maintenance Windows](#maintenance-windows)

---

## Emergency Procedures

### 🚨 Total Primary Region Failure

**Symptoms**: All services down in us-east-1, health checks failing

**Action**:

```bash
# 1. Verify secondary is healthy
aws eks update-kubeconfig --region us-west-2 --name quantum-prod-secondary
kubectl get nodes
kubectl get pods -A

# 2. Promote RDS replica to primary
aws rds promote-read-replica \
  --db-instance-identifier quantum-prod-secondary-postgres-replica \
  --region us-west-2

# 3. Scale up secondary API servers
kubectl scale deployment/quantum-api -n quantum-api --replicas=5

# 4. Update Global Accelerator endpoint groups
cd infrastructure/production/global
terraform apply -var="primary_api_endpoint=$(cd ../us-west-2 && terraform output -raw alb_dns_name)"

# 5. Verify failover
curl https://api.quantumhpc.io/health

# 6. Notify stakeholders
# Email: engineering@company.com
# Slack: #incidents
# Status page: Update quantumhpc.statuspage.io
```

**Recovery Time**: 15 minutes
**Expected Impact**: < 5 minutes downtime

---

### 🔥 Database Corruption

**Symptoms**: Database errors, data inconsistencies

**Action**:

```bash
# 1. Stop all writes
kubectl scale deployment/quantum-api -n quantum-api --replicas=0

# 2. Identify last good backup
aws rds describe-db-snapshots \
  --db-instance-identifier quantum-prod-primary-postgres \
  --query "reverse(sort_by(DBSnapshots, &SnapshotCreateTime))[0]"

# 3. Restore from snapshot
aws rds restore-db-instance-from-db-snapshot \
  --db-instance-identifier quantum-prod-primary-postgres-restored \
  --db-snapshot-identifier <snapshot-id>

# 4. Wait for restoration
aws rds wait db-instance-available \
  --db-instance-identifier quantum-prod-primary-postgres-restored

# 5. Update connection strings
kubectl edit configmap quantum-api-config -n quantum-api
# Update rds_endpoint

# 6. Restart API servers
kubectl scale deployment/quantum-api -n quantum-api --replicas=5

# 7. Verify data integrity
psql -h <new-endpoint> -U quantumadmin -d quantumhpc -c "SELECT COUNT(*) FROM jobs;"
```

**Recovery Time**: 1-2 hours
**Expected Impact**: Full outage during recovery

---

### 💥 API Server Crash Loop

**Symptoms**: All API pods CrashLoopBackOff

**Action**:

```bash
# 1. Get pod logs
kubectl logs -n quantum-api -l app=quantum-api --tail=100

# 2. Check configuration
kubectl get configmap quantum-api-config -n quantum-api -o yaml
kubectl get secret quantum-api-secrets -n quantum-api -o yaml

# 3. Test database connectivity
kubectl run -it --rm debug --image=postgres:15 --restart=Never -- \
  psql -h $RDS_ENDPOINT -U quantumadmin -d quantumhpc

# 4. Rollback if recent deployment
kubectl rollout undo deployment/quantum-api -n quantum-api

# 5. Check resource exhaustion
kubectl top pods -n quantum-api
kubectl describe nodes

# 6. Force restart (last resort)
kubectl delete pods -n quantum-api -l app=quantum-api
```

---

### 🌐 Global Accelerator Failure

**Symptoms**: API unreachable globally, DNS resolution fails

**Action**:

```bash
# 1. Check Global Accelerator status
aws globalaccelerator describe-accelerator \
  --accelerator-arn <accelerator-arn>

# 2. Check endpoint health
aws globalaccelerator describe-endpoint-group \
  --endpoint-group-arn <endpoint-group-arn>

# 3. Fallback to direct ALB access
# Update DNS to point directly to primary ALB
cd infrastructure/production/global
terraform apply -var="use_direct_alb=true"

# 4. Create support ticket
aws support create-case \
  --subject "Global Accelerator Failure" \
  --service-code "global-accelerator" \
  --severity-code "urgent"
```

---

## Regular Operations

### Daily Health Check

**Time**: 09:00 UTC daily

```bash
#!/bin/bash
# health_check.sh

# Check both regions
for region in us-east-1 us-west-2; do
  echo "Checking $region..."

  # EKS cluster
  aws eks describe-cluster --name quantum-prod-${region} --region $region

  # RDS
  aws rds describe-db-instances --region $region \
    --db-instance-identifier quantum-prod-${region}-postgres

  # Redis
  aws elasticache describe-replication-groups --region $region \
    --replication-group-id quantum-prod-${region}-redis
done

# Check Global Accelerator
aws globalaccelerator describe-accelerator \
  --accelerator-arn <arn>

# Check API health
curl -s https://api.quantumhpc.io/health | jq

# Check Grafana dashboards
# Manual review: https://grafana.quantumhpc.io/d/platform
```

**Expected Results**:
- All clusters: ACTIVE
- All databases: available
- API health: 200 OK
- No critical alerts in Grafana

---

### Weekly Backup Verification

**Time**: Sunday 02:00 UTC

```bash
#!/bin/bash
# verify_backups.sh

# List RDS snapshots
aws rds describe-db-snapshots \
  --db-instance-identifier quantum-prod-primary-postgres \
  --query "reverse(sort_by(DBSnapshots, &SnapshotCreateTime))[0:7]"

# Verify last snapshot is < 24 hours old
LAST_SNAPSHOT=$(aws rds describe-db-snapshots \
  --db-instance-identifier quantum-prod-primary-postgres \
  --query "reverse(sort_by(DBSnapshots, &SnapshotCreateTime))[0].SnapshotCreateTime" \
  --output text)

echo "Last snapshot: $LAST_SNAPSHOT"

# Test restore (dry run)
aws rds restore-db-instance-from-db-snapshot \
  --db-instance-identifier quantum-test-restore-$(date +%Y%m%d) \
  --db-snapshot-identifier <latest-snapshot> \
  --db-instance-class db.t3.medium \
  --no-multi-az \
  --publicly-accessible false

# Wait 30 min, then delete test instance
sleep 1800
aws rds delete-db-instance \
  --db-instance-identifier quantum-test-restore-$(date +%Y%m%d) \
  --skip-final-snapshot
```

---

### Monthly Cost Review

**Time**: 1st of month, 10:00 UTC

```bash
#!/bin/bash
# cost_review.sh

# Get last month's costs
LAST_MONTH_START=$(date -d "last month" +%Y-%m-01)
LAST_MONTH_END=$(date -d "last month" +%Y-%m-%d --date="$(date +%Y-%m-01) - 1 day")

aws ce get-cost-and-usage \
  --time-period Start=$LAST_MONTH_START,End=$LAST_MONTH_END \
  --granularity MONTHLY \
  --metrics "UnblendedCost" \
  --group-by Type=SERVICE \
  --output table

# Top 10 resources by cost
aws ce get-cost-and-usage \
  --time-period Start=$LAST_MONTH_START,End=$LAST_MONTH_END \
  --granularity MONTHLY \
  --metrics "UnblendedCost" \
  --group-by Type=DIMENSION,Key=RESOURCE_ID \
  --output json | jq -r '.ResultsByTime[0].Groups | sort_by(.Metrics.UnblendedCost.Amount | tonumber) | reverse | .[0:10]'

# Check for anomalies
aws ce get-anomalies \
  --date-interval Start=$LAST_MONTH_START,End=$LAST_MONTH_END \
  --max-results 10
```

**Actions**:
- Review top cost drivers
- Identify unused resources
- Optimize instance types
- Consider reserved instances

---

## Monitoring

### Key Dashboards

#### 1. Platform Overview
**URL**: https://grafana.quantumhpc.io/d/platform

**Watch for**:
- Job success rate < 99%
- API latency p95 > 100ms
- GPU utilization < 30% (waste)
- Estimated cost spike > 20%

#### 2. API Performance
**URL**: https://grafana.quantumhpc.io/d/api

**Watch for**:
- Request rate drop > 50%
- Error rate > 1%
- Latency p99 > 500ms
- 5xx errors

#### 3. Database Performance
**URL**: https://grafana.quantumhpc.io/d/database

**Watch for**:
- Connection count > 400
- Query latency > 100ms
- Slow queries > 10/min
- Deadlocks

#### 4. Infrastructure Health
**URL**: https://grafana.quantumhpc.io/d/infra

**Watch for**:
- Node CPU > 80%
- Node memory > 85%
- Disk usage > 80%
- Network errors

---

### Alert Thresholds

| Alert | Severity | Threshold | Action |
|-------|----------|-----------|--------|
| API Down | Critical | 0 healthy pods | Page on-call |
| Job Failure Rate | Critical | > 5% | Investigate logs |
| Database CPU | Warning | > 80% | Scale up |
| Disk Full | Critical | > 90% | Expand volume |
| Pod Crash Loop | Warning | > 3 restarts | Check logs |
| GPU Idle | Info | < 20% util | Scale down |

---

## Incident Response

### Severity Levels

**P0 - Critical**
- Complete service outage
- Data loss
- Security breach
- Response: Immediate, page all on-call

**P1 - High**
- Partial service degradation
- High error rates
- Database issues
- Response: 30 minutes

**P2 - Medium**
- Single component failure
- Performance degradation
- Response: 2 hours

**P3 - Low**
- Minor issues
- Non-critical bugs
- Response: Next business day

---

### Incident Template

```markdown
# Incident Report: [Title]

**Severity**: P0 / P1 / P2 / P3
**Date**: YYYY-MM-DD
**Duration**: HH:MM
**Affected**: [Services/Users]

## Summary
Brief description of what happened.

## Timeline
- HH:MM - Incident detected
- HH:MM - Investigation started
- HH:MM - Root cause identified
- HH:MM - Fix applied
- HH:MM - Incident resolved

## Root Cause
Technical explanation of what caused the issue.

## Impact
- Users affected: X
- Downtime: X minutes
- Revenue impact: $X

## Resolution
How the issue was fixed.

## Prevention
- [ ] Action item 1
- [ ] Action item 2
- [ ] Action item 3

## Lessons Learned
What we learned and how to improve.
```

---

## Maintenance Windows

### Preferred Windows

**Minor updates**: Tuesday/Thursday 02:00-04:00 UTC
**Major updates**: Sunday 00:00-06:00 UTC

### Pre-Maintenance Checklist

```bash
# 1. Notify users (24h advance)
# Email: users@company.com
# Slack: #announcements

# 2. Create database snapshot
aws rds create-db-snapshot \
  --db-instance-identifier quantum-prod-primary-postgres \
  --db-snapshot-identifier manual-$(date +%Y%m%d-%H%M)

# 3. Backup current terraform state
aws s3 cp s3://quantumhpc-terraform-state/ \
  s3://quantumhpc-terraform-state-backup/ \
  --recursive

# 4. Scale up secondary region (safety)
kubectl scale deployment/quantum-api -n quantum-api --replicas=5 \
  --context quantum-prod-secondary

# 5. Set monitoring alert thresholds to permissive
# Temporarily disable non-critical alerts
```

### Post-Maintenance Checklist

```bash
# 1. Verify all services
./health_check.sh

# 2. Submit test jobs
quantum submit examples/pytorch_train.sh
quantum queue

# 3. Check monitoring
# Review Grafana dashboards

# 4. Scale down secondary (if needed)
kubectl scale deployment/quantum-api -n quantum-api --replicas=3 \
  --context quantum-prod-secondary

# 5. Re-enable alerts
# Restore normal alert thresholds

# 6. Notify users (completion)
# Email: "Maintenance completed successfully"
```

---

## Disaster Recovery Drills

### Monthly DR Test

**Schedule**: Last Friday of month, 14:00 UTC

**Procedure**:

```bash
# 1. Announce drill
# Slack: "DR drill starting in 5 minutes"

# 2. Simulate primary failure
# Scale down primary to 0 (DO NOT delete)
kubectl scale deployment/quantum-api -n quantum-api --replicas=0 \
  --context quantum-prod-primary

# 3. Execute failover procedure
# Follow "Total Primary Region Failure" section

# 4. Verify secondary handles traffic
curl https://api.quantumhpc.io/health
quantum submit test-job.sh

# 5. Time the recovery
# Target: < 15 minutes

# 6. Fail back to primary
kubectl scale deployment/quantum-api -n quantum-api --replicas=5 \
  --context quantum-prod-primary

# 7. Document results
# Update RUNBOOK.md with lessons learned
```

---

## Contacts

### On-Call Rotation

| Week | Primary | Secondary | Manager |
|------|---------|-----------|---------|
| W1 | Alice | Bob | Carol |
| W2 | Bob | Carol | Alice |
| W3 | Carol | Alice | Bob |
| W4 | Alice | Bob | Carol |

### Escalation

1. **L1**: On-call engineer (PagerDuty)
2. **L2**: Engineering manager
3. **L3**: VP Engineering
4. **L4**: CTO

### External Contacts

- **AWS Support**: Enterprise plan, TAM: John Doe
- **PagerDuty**: support@pagerduty.com
- **Grafana Labs**: support@grafana.com

---

**Last Updated**: 2025-10-29
**Version**: 1.0.0
**Next Review**: 2025-11-29
