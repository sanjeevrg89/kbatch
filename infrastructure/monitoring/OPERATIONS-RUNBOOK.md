# Quantum HPC Operations Runbook

## Overview

This runbook provides step-by-step procedures for operating and troubleshooting the Quantum HPC platform in production.

**Target Audience:** Platform engineers, SREs, On-call engineers

**Prerequisites:**
- Access to Kubernetes cluster
- Access to Grafana dashboards
- Access to PagerDuty/Slack alerts

---

## Table of Contents

1. [Deployment](#deployment)
2. [Monitoring](#monitoring)
3. [Alert Response](#alert-response)
4. [Troubleshooting](#troubleshooting)
5. [Maintenance](#maintenance)
6. [Disaster Recovery](#disaster-recovery)

---

## Deployment

### Initial Setup

```bash
# 1. Create monitoring namespace
kubectl create namespace monitoring

# 2. Deploy Prometheus stack
kubectl apply -f infrastructure/monitoring/manifests/prometheus-stack.yaml

# 3. Deploy Grafana
kubectl apply -f infrastructure/monitoring/manifests/grafana-deployment.yaml

# 4. Deploy Jaeger
kubectl apply -f infrastructure/monitoring/manifests/jaeger-deployment.yaml

# 5. Deploy Elasticsearch
kubectl apply -f infrastructure/monitoring/manifests/elasticsearch-deployment.yaml

# 6. Deploy Fluent Bit
kubectl apply -f infrastructure/monitoring/logging/fluent-bit-config.yaml

# 7. Import Grafana dashboards
kubectl create configmap grafana-dashboards \
  --from-file=infrastructure/monitoring/dashboards/ \
  -n monitoring

# 8. Apply alert rules
kubectl apply -f infrastructure/monitoring/alerts/prometheus-alerts.yaml
```

### Verify Deployment

```bash
# Check all pods are running
kubectl get pods -n monitoring

# Expected output:
# NAME                                READY   STATUS    RESTARTS   AGE
# prometheus-0                        1/1     Running   0          5m
# prometheus-1                        1/1     Running   0          5m
# grafana-xxx                         1/1     Running   0          5m
# jaeger-all-in-one-xxx               1/1     Running   0          5m
# elasticsearch-0                     1/1     Running   0          10m
# elasticsearch-1                     1/1     Running   0          10m
# elasticsearch-2                     1/1     Running   0          10m
# fluent-bit-xxx                      1/1     Running   0          5m

# Get Grafana URL
kubectl get svc grafana -n monitoring

# Get Jaeger URL
kubectl get svc jaeger-query -n monitoring

# Port-forward for local access
kubectl port-forward -n monitoring svc/grafana 3000:80
kubectl port-forward -n monitoring svc/prometheus 9090:9090
kubectl port-forward -n monitoring svc/jaeger-query 16686:16686
```

---

## Monitoring

### Key Dashboards

1. **Platform Overview** - High-level health metrics
   - URL: `http://grafana/d/platform-overview`
   - SLOs: Uptime > 99.99%, Job success > 99.95%

2. **Job Analytics** - Job performance and failures
   - URL: `http://grafana/d/job-analytics`
   - Key metrics: Submission rate, completion rate, failures

3. **Cloud Comparison** - Multi-cloud routing efficiency
   - URL: `http://grafana/d/cloud-comparison`
   - Key metrics: Pricing, availability, routing decisions

4. **API Performance** - API latency and errors
   - URL: `http://grafana/d/api-performance`
   - Key metrics: p99 latency < 500ms, error rate < 0.1%

5. **Database Performance** - Database health
   - URL: `http://grafana/d/database-performance`
   - Key metrics: Query latency, connection pool, replication lag

6. **Cost Analytics** - Cost tracking and optimization
   - URL: `http://grafana/d/cost-analytics`
   - Key metrics: Daily spend, savings, cost by user

7. **SLA Tracking** - SLA compliance
   - URL: `http://grafana/d/sla-tracking`
   - Key metrics: Uptime, success rate, MTTR

### Health Checks

```bash
# API health
curl http://quantum-api:8080/v1/health

# Prometheus health
curl http://prometheus:9090/-/healthy

# Grafana health
curl http://grafana:3000/api/health

# Jaeger health
curl http://jaeger-query:16686/

# Elasticsearch health
curl http://elasticsearch:9200/_cluster/health
```

---

## Alert Response

### High API Error Rate

**Alert:** `HighAPIErrorRate`
**Severity:** Critical
**Threshold:** Error rate > 5% for 5 minutes

**Investigation:**
1. Check Grafana API Performance dashboard
2. Identify failing endpoints:
   ```bash
   # Query Prometheus
   curl 'http://prometheus:9090/api/v1/query?query=topk(5,rate(quantum_api_errors_total[5m]))'
   ```
3. Check recent deployments
4. Review Jaeger traces for failing requests
5. Check logs in Elasticsearch:
   ```bash
   curl 'http://elasticsearch:9200/quantum-logs-*/_search?q=level:error&size=100'
   ```

**Resolution:**
- If deployment-related: Rollback to previous version
- If upstream issue: Check cloud provider status
- If database issue: See database troubleshooting below

**Escalation:**
- > 10% error rate: Page on-call engineer
- > 25% error rate: Declare incident, engage engineering team

---

### Slow API Response

**Alert:** `SlowAPIResponse`
**Severity:** Warning
**Threshold:** p99 latency > 1s for 10 minutes

**Investigation:**
1. Check API Performance dashboard
2. Identify slow endpoints
3. Check database query performance
4. Check cloud provider API latency
5. Review traces in Jaeger

**Resolution:**
- Scale API pods horizontally:
  ```bash
  kubectl scale deployment quantum-api -n quantum --replicas=10
  ```
- Check database connection pool
- Optimize slow queries
- Add caching for frequently accessed data

---

### Database Connection Pool Exhausted

**Alert:** `DatabaseConnectionPoolExhausted`
**Severity:** Critical
**Threshold:** > 10 connections waiting for 2 minutes

**Investigation:**
1. Check Database Performance dashboard
2. Identify long-running queries:
   ```sql
   SELECT pid, now() - pg_stat_activity.query_start AS duration, query
   FROM pg_stat_activity
   WHERE state != 'idle'
   ORDER BY duration DESC
   LIMIT 20;
   ```
3. Check connection pool settings
4. Look for connection leaks in application logs

**Resolution:**
- Increase connection pool size (short-term):
  ```bash
  # Update API deployment
  kubectl set env deployment/quantum-api -n quantum \
    DB_MAX_CONNECTIONS=100
  ```
- Kill long-running queries:
  ```sql
  SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE pid = <PID>;
  ```
- Scale database replicas
- Investigate and fix connection leaks

---

### Cloud Provider Down

**Alert:** `CloudProviderDown`
**Severity:** Critical
**Threshold:** > 0.5 errors/sec for 5 minutes

**Investigation:**
1. Check Cloud Comparison dashboard
2. Verify cloud provider status pages:
   - AWS: https://status.aws.amazon.com
   - GCP: https://status.cloud.google.com
   - Azure: https://status.azure.com
3. Test manual API calls to cloud provider
4. Check authentication/credentials

**Resolution:**
- Route traffic to healthy cloud providers:
  ```bash
  # Temporarily disable failing provider
  kubectl set env deployment/quantum-api -n quantum \
    DISABLE_CLOUD_PROVIDER=aws
  ```
- Wait for cloud provider recovery
- Monitor for cascading failures
- Communicate with customers about degraded service

---

### High Job Failure Rate

**Alert:** `HighJobFailureRate`
**Severity:** Warning
**Threshold:** Failure rate > 1% for 15 minutes

**Investigation:**
1. Check Job Analytics dashboard
2. Identify common failure reasons:
   ```bash
   # Query Prometheus
   curl 'http://prometheus:9090/api/v1/query?query=topk(10,quantum_job_failures_total)'
   ```
3. Check Kubernetes events:
   ```bash
   kubectl get events -n quantum --sort-by='.lastTimestamp'
   ```
4. Review job logs in Elasticsearch
5. Check node availability and health

**Resolution:**
- If infrastructure issue: Scale nodes, check node health
- If configuration issue: Update job templates
- If resource constraint: Increase quotas
- Communicate with affected users

---

### SLA Violation

**Alert:** `SLAJobSuccessRateViolation` or `SLAAPIAvailabilityViolation`
**Severity:** Critical

**Immediate Actions:**
1. Declare incident in PagerDuty
2. Engage on-call engineer and manager
3. Start incident response process
4. Communicate with customers

**Investigation:**
1. Review all dashboards for anomalies
2. Check recent changes (deployments, config changes)
3. Review all active alerts
4. Check external dependencies

**Resolution:**
- Follow incident response playbook
- Implement immediate mitigations
- Document root cause
- Calculate SLA credits if needed

---

## Troubleshooting

### API Server Not Responding

```bash
# Check pod status
kubectl get pods -n quantum -l app=quantum-api

# Check logs
kubectl logs -n quantum -l app=quantum-api --tail=100

# Check events
kubectl describe pod -n quantum <pod-name>

# Check resource usage
kubectl top pod -n quantum -l app=quantum-api

# Restart if needed
kubectl rollout restart deployment/quantum-api -n quantum
```

### Jobs Not Scheduling

```bash
# Check Kueue status
kubectl get clusterqueues
kubectl get localqueues -n quantum

# Check resource quotas
kubectl describe resourcequota -n quantum

# Check node availability
kubectl get nodes
kubectl describe nodes | grep -A 5 "Allocated resources"

# Check pending pods
kubectl get pods -n quantum --field-selector=status.phase=Pending

# Check workload queue
kubectl get workloads -n quantum
```

### High Memory/CPU Usage

```bash
# Identify resource-heavy pods
kubectl top pods -n quantum --sort-by=memory
kubectl top pods -n quantum --sort-by=cpu

# Check node resources
kubectl top nodes

# Scale deployment if needed
kubectl scale deployment/quantum-api -n quantum --replicas=5

# Update resource limits
kubectl set resources deployment/quantum-api -n quantum \
  --limits=cpu=2000m,memory=4Gi \
  --requests=cpu=1000m,memory=2Gi
```

### Database Issues

```bash
# Check database pods
kubectl get pods -n database

# Check database logs
kubectl logs -n database postgres-0 --tail=100

# Connect to database
kubectl exec -it -n database postgres-0 -- psql -U quantum

# Check connections
SELECT count(*) FROM pg_stat_activity;

# Check slow queries
SELECT query, calls, total_time, mean_time
FROM pg_stat_statements
ORDER BY mean_time DESC
LIMIT 20;

# Check table sizes
SELECT schemaname, tablename, pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename))
FROM pg_tables
ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC
LIMIT 10;
```

### Metrics Not Appearing

```bash
# Check Prometheus targets
kubectl port-forward -n monitoring svc/prometheus 9090:9090
# Visit http://localhost:9090/targets

# Check Prometheus config
kubectl get configmap prometheus-config -n monitoring -o yaml

# Reload Prometheus config
kubectl exec -n monitoring prometheus-0 -- curl -X POST http://localhost:9090/-/reload

# Check service discovery
kubectl get servicemonitors -A
kubectl get podmonitors -A
```

### Traces Not Appearing

```bash
# Check Jaeger components
kubectl get pods -n monitoring -l app=jaeger

# Check Jaeger collector logs
kubectl logs -n monitoring -l app=jaeger --tail=100

# Check application is sending traces
# Verify JAEGER_AGENT_HOST env var is set
kubectl get deployment quantum-api -n quantum -o yaml | grep JAEGER

# Test trace collection
curl http://jaeger-collector:14268/api/traces
```

---

## Maintenance

### Backup Procedures

```bash
# Backup Prometheus data
kubectl exec -n monitoring prometheus-0 -- tar czf /tmp/prometheus-backup.tar.gz /prometheus
kubectl cp monitoring/prometheus-0:/tmp/prometheus-backup.tar.gz ./prometheus-backup.tar.gz

# Backup Grafana dashboards
kubectl exec -n monitoring grafana-xxx -- tar czf /tmp/grafana-backup.tar.gz /var/lib/grafana
kubectl cp monitoring/grafana-xxx:/tmp/grafana-backup.tar.gz ./grafana-backup.tar.gz

# Backup Elasticsearch indices
kubectl exec -n monitoring elasticsearch-0 -- \
  curl -X POST "localhost:9200/_snapshot/backup/snapshot_$(date +%Y%m%d)?wait_for_completion=true"
```

### Update Procedures

```bash
# Update Prometheus
kubectl set image deployment/prometheus -n monitoring \
  prometheus=prom/prometheus:v2.46.0

# Update Grafana
kubectl set image deployment/grafana -n monitoring \
  grafana=grafana/grafana:10.2.0

# Verify updates
kubectl rollout status deployment/prometheus -n monitoring
kubectl rollout status deployment/grafana -n monitoring
```

### Capacity Planning

**Weekly Review:**
1. Check storage usage trends
2. Review API request rate growth
3. Monitor database size growth
4. Check node utilization trends

**Action Items:**
- Storage > 80%: Increase PVC size
- CPU > 70% sustained: Scale horizontally
- Memory > 80%: Investigate memory leaks or scale up

---

## Disaster Recovery

### Prometheus Data Loss

1. Restore from backup:
   ```bash
   kubectl cp ./prometheus-backup.tar.gz monitoring/prometheus-0:/tmp/
   kubectl exec -n monitoring prometheus-0 -- tar xzf /tmp/prometheus-backup.tar.gz -C /
   kubectl delete pod -n monitoring prometheus-0  # Force restart
   ```
2. Verify data restoration in Grafana
3. Check for gaps in metrics

### Elasticsearch Data Loss

1. Restore from snapshot:
   ```bash
   kubectl exec -n monitoring elasticsearch-0 -- \
     curl -X POST "localhost:9200/_snapshot/backup/snapshot_YYYYMMDD/_restore"
   ```
2. Verify indices:
   ```bash
   kubectl exec -n monitoring elasticsearch-0 -- \
     curl "localhost:9200/_cat/indices?v"
   ```

### Complete Cluster Failure

1. Deploy new cluster using Terraform
2. Restore monitoring stack from backups
3. Restore application data from database backups
4. Update DNS to point to new cluster
5. Verify all services are operational
6. Run load tests to validate performance

---

## Contact Information

**On-Call:**
- PagerDuty: https://quantumhpc.pagerduty.com
- Slack: #quantum-oncall

**Escalation:**
- Engineering Manager: eng-manager@quantumhpc.io
- VP Engineering: vp-eng@quantumhpc.io

**Support:**
- Email: support@quantumhpc.io
- Slack: #quantum-support

---

## Revision History

| Version | Date       | Author      | Changes                    |
|---------|------------|-------------|----------------------------|
| 1.0     | 2025-10-29 | SRE Team    | Initial version            |

