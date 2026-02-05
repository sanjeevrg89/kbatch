# Scheduler Failure Runbook

## Overview

This runbook covers the recovery procedures when the QuantumHPC scheduler (controller/orchestration service) fails or becomes unavailable.

**Severity:** P0 - Critical
**RTO:** 30 minutes
**RPO:** 5 minutes

---

## Detection

### Symptoms

- Jobs stuck in "Queued" state indefinitely
- `quantum queue` showing no progress
- API returning errors for job submission
- High CPU/memory on scheduler pods
- Scheduler pods crash-looping

### Monitoring Alerts

```
ALERT SchedulerPodsNotReady
  IF kubeDeploymentStatusReplicasUnavailable{deployment="quantum-controller"} > 0
  FOR 5m

ALERT SchedulerHighErrorRate
  IF rate(scheduler_errors_total[5m]) > 0.1
  FOR 5m

ALERT JobsStuckInQueue
  IF scheduler_jobs_queued > 100
  FOR 15m
```

---

## Initial Assessment

### Step 1: Verify Scheduler Status

```bash
# Check pod status
kubectl get pods -n quantumhpc -l app=quantum-controller

# Expected output:
# NAME                                  READY   STATUS    RESTARTS   AGE
# quantum-controller-xxxxxxxxxx-xxxxx   2/2     Running   0          2d

# Check pod health
kubectl get pod -n quantumhpc -l app=quantum-controller -o jsonpath='{.items[0].status.phase}'

# Check recent restarts
kubectl get pods -n quantumhpc -l app=quantum-controller -o jsonpath='{.items[0].status.containerStatuses[0].restartCount}'
```

### Step 2: Check Logs

```bash
# Check controller logs
kubectl logs -n quantumhpc deployment/quantum-controller -c controller --tail=100

# Check for errors
kubectl logs -n quantumhpc deployment/quantum-controller -c controller --tail=1000 | grep -i error

# Check for crash loops
kubectl logs -n quantumhpc deployment/quantum-controller -c controller --previous --tail=100
```

### Step 3: Check Resources

```bash
# Check resource usage
kubectl top pod -n quantumhpc -l app=quantum-controller

# Check resource limits
kubectl describe deployment -n quantumhpc quantum-controller | grep -A 10 "Resources:"

# Check node capacity
kubectl top nodes
```

---

## Recovery Procedures

### Scenario 1: Scheduler Pods Crash-Looping

**Diagnosis:** Pods restarting repeatedly

**Root Causes:**
- Configuration error
- Missing secrets/configmaps
- Resource constraints
- Dependency failure (database, Redis)

**Recovery Steps:**

```bash
# 1. Check pod events
kubectl describe pod -n quantumhpc <pod-name> | grep -A 20 "Events:"

# 2. Check for missing secrets
kubectl get secrets -n quantumhpc | grep quantum
# Expected: quantum-db-credentials, quantum-api-keys, etc.

# 3. Check for missing configmaps
kubectl get configmap -n quantumhpc | grep quantum

# 4. If secrets/configmaps missing, recreate from backup
kubectl get configmap -n quantumhpc quantum-controller-config -o yaml > /tmp/config-backup.yaml
kubectl apply -f /tmp/config-backup.yaml

# 5. Check resource constraints
kubectl edit deployment -n quantumhpc quantum-controller
# Increase limits if needed:
# resources:
#   limits:
#     cpu: "4"
#     memory: "8Gi"
#   requests:
#     cpu: "2"
#     memory: "4Gi"

# 6. Restart deployment
kubectl rollout restart deployment -n quantumhpc quantum-controller

# 7. Monitor rollout
kubectl rollout status deployment -n quantumhpc quantum-controller
```

**Expected Result:** Pods become Ready within 2-3 minutes

### Scenario 2: Scheduler Not Processing Jobs

**Diagnosis:** Pods are healthy but jobs not moving

**Root Causes:**
- Database connection failure
- Queue service down
- Leader election issues
- Internal deadlock

**Recovery Steps:**

```bash
# 1. Check database connectivity
kubectl exec -n quantumhpc deployment/quantum-controller -c controller -- \
  pg_isready -h $DB_HOST -p 5432

# 2. Check Redis connectivity
kubectl exec -n quantumhpc deployment/quantum-controller -c controller -- \
  redis-cli -h $REDIS_HOST ping

# 3. Check scheduler metrics
kubectl exec -n quantumhpc deployment/quantum-controller -c controller -- \
  curl http://localhost:8080/metrics

# 4. Check for leader election issues
kubectl logs -n quantumhpc deployment/quantum-controller -c controller | grep -i "leaderelection"

# 5. If no leader, restart pods
kubectl rollout restart deployment -n quantumhpc quantum-controller

# 6. If stuck in deadlock, force restart all pods
kubectl delete pods -n quantumhpc -l app=quantum-controller

# 7. Monitor job queue
watch kubectl get jobs -n quantumhpc
```

**Expected Result:** Jobs start processing within 5 minutes

### Scenario 3: Scheduler High Memory/CPU

**Diagnosis:** Pods running but resource usage excessive

**Root Causes:**
- Memory leak
- Large job queue backlog
- Inefficient scheduling algorithm
- Resource exhaustion

**Recovery Steps:**

```bash
# 1. Check current usage
kubectl top pod -n quantumhpc -l app=quantum-controller

# 2. Check job queue size
kubectl exec -n quantumhpc deployment/quantum-controller -c controller -- \
  curl http://localhost:8080/api/v1/queue/stats

# 3. If queue is large (>1000 jobs), consider scaling up
kubectl scale deployment -n quantumhpc quantum-controller --replicas=3

# 4. Enable debugging
kubectl set env deployment/quantum-controller -n quantumhpc \
  GODEBUG=gctrace=1 \
  -c controller

# 5. Get memory profile
kubectl exec -n quantumhpc <pod-name> -c controller -- \
  curl http://localhost:8080/debug/pprof/heap > heap.prof

# 6. If memory leak suspected, restart pods
kubectl rollout restart deployment -n quantumhpc quantum-controller

# 7. Consider increasing resource limits
kubectl patch deployment -n quantumhpc quantum-controller -p '{"spec":{"template":{"spec":{"containers":[{"name":"controller","resources":{"limits":{"memory":"16Gi"}}}]}}}}'
```

**Expected Result:** Resource usage stabilizes, jobs process normally

### Scenario 4: Scheduler Database Corruption

**Diagnosis:** Database errors in logs, inconsistent state

**Root Causes:**
- Transaction failure
- Schema mismatch
- Data corruption

**Recovery Steps:**

```bash
# 1. Check database logs
kubectl logs -n quantumhpc deployment/quantum-controller -c controller | grep -i "database"

# 2. Connect to database and check consistency
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum

# In psql:
SELECT COUNT(*) FROM jobs;
SELECT COUNT(*) FROM nodes;
SELECT COUNT(*) FROM queues;
SELECT pg_database_size('quantum');

# 3. Check for table corruption
REINDEX DATABASE quantum;
VACUUM FULL ANALYZE;

# 4. If corruption detected, restore from backup
# a. Stop scheduler
kubectl scale deployment -n quantumhpc quantum-controller --replicas=0

# b. Restore database
./scripts/restore-postgres.sh <backup-id>

# c. Restart scheduler
kubectl scale deployment -n quantumhpc quantum-controller --replicas=2

# 5. Verify data integrity
kubectl exec -n quantumhpc deployment/quantum-controller -c controller -- \
  curl http://localhost:8080/api/v1/health
```

**Expected Result:** Scheduler connects to database successfully

---

## Verification

### Health Checks

```bash
# 1. Check scheduler health endpoint
kubectl exec -n quantumhpc deployment/quantum-controller -c controller -- \
  curl http://localhost:8080/health

# Expected: {"status":"healthy"}

# 2. Check ready endpoint
kubectl exec -n quantumhpc deployment/quantum-controller -c controller -- \
  curl http://localhost:8080/ready

# Expected: {"status":"ready"}

# 3. Test job submission
quantum submit --cloud=gcp test-job.sbatch

# 4. Monitor job progress
quantum queue

# 5. Check metrics
kubectl exec -n quantumhpc deployment/quantum-controller -c controller -- \
  curl http://localhost:8080/metrics | grep scheduler_jobs_processed
```

### Smoke Tests

```bash
# Submit test job
cat > /tmp/test-job.sbatch << 'EOF'
#!/bin/bash
#SBATCH --job-name=test-scheduler
#SBATCH --nodes=1
#SBATCH --gpus=1
#SBATCH --time=00:05:00

echo "Scheduler test job"
hostname
nvidia-smi
EOF

quantum submit /tmp/test-job.sbatch

# Verify job is scheduled
quantum queue | grep test-scheduler

# Wait for completion (max 5 minutes)
timeout 300 bash -c 'until quantum logs $(quantum queue --format=json | jq -r ".[] | select(.name==\"test-scheduler\") | .id") 2>&1 | grep -q "Scheduler test job"; do sleep 5; done'
```

---

## Escalation

### If Not Resolved After 30 Minutes

1. **Escalate to Engineering Lead**
   - Slack: @engineering-lead
   - Create incident channel: #incident-scheduler-$(date +%Y%m%d)

2. **Consider Failing Over to DR Region**
   ```bash
   ./scripts/dr/failover-dns.sh us-west-2
   kubectl config use-context dr-region
   ```

3. **Enable Enhanced Monitoring**
   ```bash
   kubectl set env deployment/quantum-controller -n quantumhpc \
     LOG_LEVEL=debug \
     METRICS_LEVEL=detailed
   ```

4. **Engage Platform Team**
   - Database specialists
   - Kubernetes experts
   - Network engineers

---

## Prevention

### Monitoring Improvements

Add these alerts to catch issues earlier:

```yaml
# Prometheus alerts
- alert: SchedulerHighMemory
  expr: container_memory_usage_bytes{namespace="quantumhpc",pod=~"quantum-controller-.*"} / container_spec_memory_limit_bytes > 0.9
  for: 5m
  annotations:
    summary: "Scheduler using >90% memory"

- alert:SchedulerHighErrorRate
  expr: rate(scheduler_errors_total[5m]) > 0.05
  for: 5m
  annotations:
    summary: "Scheduler error rate >5%"

- alert: SchedulerQueueBacklog
  expr: scheduler_jobs_queued > 500
  for: 15m
  annotations:
    summary: "Job queue backlog >500 jobs"
```

### Capacity Planning

```bash
# Right-size scheduler based on load
# For 1000 concurrent jobs:
resources:
  limits:
    cpu: "8"
    memory: "16Gi"

# For 5000 concurrent jobs:
resources:
  limits:
    cpu: "16"
    memory: "32Gi"

# Scale horizontally
replicas: 3  # With leader election
```

### Regular Maintenance

```bash
# Weekly: Check resource trends
kubectl top pod -n quantumhpc -l app=quantum-controller --sum

# Monthly: Review and tune resource limits
kubectl describe deployment -n quantumhpc quantum-controller

# Quarterly: Load test scheduler
./scripts/scheduler-load-test.sh
```

---

## Related Documentation

- [DISASTER-RECOVERY.md](../DISASTER-RECOVERY.md) - Overall DR procedures
- [database-failure.md](database-failure.md) - Database recovery
- [cluster-failure.md](cluster-failure.md) - Kubernetes cluster recovery

---

**Last Updated:** 2025-02-05
**Maintained By:** Platform Team
