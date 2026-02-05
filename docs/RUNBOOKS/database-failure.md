# Database Failure Runbook

## Overview

This runbook covers recovery procedures for PostgreSQL database failures in the QuantumHPC system.

**Severity:** P0 - Critical
**RTO:** 45 minutes
**RPO:** 5 minutes

---

## Detection

### Symptoms

- API returns "database connection failed" errors
- Jobs stuck in database-related errors
- High database connection latency
- Database replication lag increasing
- Transaction failures

### Monitoring Alerts

```
ALERT DatabaseDown
  IF pg_up == 0
  FOR 2m

ALERT DatabaseReplicationLag
  IF pg_replication_lag_seconds > 30
  FOR 5m

ALERT DatabaseConnectionFailure
  IF rate(pg_connection_errors_total[5m]) > 0.1
  FOR 5m

ALERT DatabaseDiskSpace
  IF pg_database_size_bytes / pg_database_size_limit_bytes > 0.9
  FOR 10m
```

---

## Initial Assessment

### Step 1: Check Database Status

```bash
# For Cloud SQL (GCP)
gcloud sql instances describe quantumhpc-db-prod \
  --format="value(state, databaseVersion, settings.tier)"

# For RDS (AWS)
aws rds describe-db-instances \
  --db-instance-identifier quantumhpc-db-prod \
  --query "DBInstances[0].[DBInstanceStatus, DBInstanceClass]"

# For Azure Database
az postgres server show \
  --name quantumhpc-db-prod \
  --resource-group quantumhpc-rg \
  --query "{status: userVisibleState, tier: sku}"
```

### Step 2: Check Connectivity

```bash
# From Kubernetes pod
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  pg_isready -h $DB_HOST -p 5432 -U quantum

# Check connection string
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "SELECT version();"

# Check active connections
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "SELECT count(*) FROM pg_stat_activity;"
```

### Step 3: Check Replication Status

```bash
# Check replication lag (on primary)
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT
    client_addr,
    state,
    sync_state,
    replay_lag
  FROM pg_stat_replication;"

# Check standby status (on standby)
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_STANDBY_HOST -U quantum -d quantum -c "
  SELECT
    pg_is_in_recovery(),
    pg_last_xact_replay_timestamp(),
    now() - pg_last_xact_replay_timestamp() AS replication_lag;"
```

---

## Recovery Procedures

### Scenario 1: Connection Pool Exhaustion

**Diagnosis:** Too many connections, all connection slots in use

**Root Causes:**
- Connection leak
- Insufficient max_connections
- Sudden traffic spike
- Long-running transactions

**Recovery Steps:**

```bash
# 1. Check current connections
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT
    count(*) as total_connections,
    count(*) FILTER (WHERE state = 'active') as active,
    count(*) FILTER (WHERE state = 'idle') as idle,
    count(*) FILTER (WHERE state = 'idle in transaction') as idle_in_trans
  FROM pg_stat_activity;"

# 2. Identify long-running queries
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT
    pid,
    now() - pg_stat_activity.query_start AS duration,
    query,
    state
  FROM pg_stat_activity
  WHERE (now() - pg_stat_activity.query_start) > interval '5 minutes'
  ORDER BY duration DESC;"

# 3. If safe, terminate long-running idle transactions
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT pg_terminate_backend(pid)
  FROM pg_stat_activity
  WHERE state = 'idle in transaction'
  AND now() - query_start > interval '10 minutes';"

# 4. Increase max_connections if needed
# For Cloud SQL:
gcloud sql instances patch quantumhpc-db-prod \
  --database-flags max_connections=200

# 5. Restart applications to release connections
kubectl rollout restart deployment -n quantumhpc quantum-api
kubectl rollout restart deployment -n quantumhpc quantum-controller

# 6. Monitor connection count
watch kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -c 'SELECT count(*) FROM pg_stat_activity;'
```

**Expected Result:** Connections return to normal levels

### Scenario 2: Database Disk Full

**Diagnosis:** Cannot write to database, disk space exhausted

**Root Causes:**
- Too much data
- Bloated tables
- WAL accumulation
- Insufficient storage

**Recovery Steps:**

```bash
# 1. Check disk usage
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT
    pg_database.datname,
    pg_size_pretty(pg_database_size(pg_database.datname)) AS size
  FROM pg_database
  ORDER BY pg_database_size(pg_database.datname) DESC;"

# 2. Check table sizes
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT
    schemaname,
    tablename,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) AS size
  FROM pg_tables
  WHERE schemaname = 'public'
  ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC
  LIMIT 10;"

# 3. Check WAL size
gcloud sql instances describe quantumhpc-db-prod \
  --format="value(settings.backupConfiguration.binaryLogEnabled)"

# 4. Vacuum and analyze (reclaim space)
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "VACUUM FULL ANALYZE;"

# 5. Archive old data (for large tables)
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  -- Archive jobs older than 90 days
  CREATE TABLE jobs_archive_2024_q4 AS
  SELECT * FROM jobs
  WHERE created_at < NOW() - INTERVAL '90 days';

  -- Delete from main table
  DELETE FROM jobs
  WHERE created_at < NOW() - INTERVAL '90 days';

  -- Export archive to S3
  \copy jobs_archive_2024_q4 TO '/tmp/jobs_archive.csv' CSV HEADER"

# 6. Increase storage capacity
gcloud sql instances patch quantumhpc-db-prod \
  --storage-size=1000  # GB

# 7. Set up automatic storage increase
gcloud sql instances patch quantumhpc-db-prod \
  --storage-auto-increase
```

**Expected Result:** Disk usage drops below 80%

### Scenario 3: Database Corruption

**Diagnosis:** Data integrity errors, query failures

**Root Causes:**
- Hardware failure
- File system corruption
- Improper shutdown
- Storage layer issues

**Recovery Steps:**

```bash
# 1. Verify corruption
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT
    schemaname,
    tablename,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) AS size
  FROM pg_tables
  WHERE schemaname = 'public';"

# 2. Check for corrupted tables
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SET statement_timeout = '5s';
  SELECT * FROM jobs LIMIT 1;"

# 3. If corruption detected, initiate recovery

# Option A: Restore from backup (Point-in-Time Recovery)
# a. Create new instance
gcloud sql instances create quantumhpc-db-restored \
  --project=$PROJECT_ID \
  --region=us-central1 \
  --database-version=POSTGRES_15 \
  --tier=db-custom-8-32768

# b. Restore to point before corruption
gcloud sql instances restore-backup quantumhpc-db-prod \
  --restore-instance=quantumhpc-db-restored \
  --backup-id=$(gcloud sql backups list --instance=quantumhpc-db-prod \
    --limit=1 --format="value(id)")

# c. Verify data integrity
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT COUNT(*) FROM jobs;
  SELECT COUNT(*) FROM nodes;
  SELECT COUNT(*) FROM queues;"

# d. Switch applications to restored instance
kubectl set env deployment/quantum-api -n quantumhpc \
  DB_HOST=$(gcloud sql instances describe quantumhpc-db-restored \
    --format="value(ipAddresses[0].ipAddress)")

# Option B: Use standby replica (if primary is corrupted)
# a. Promote standby
gcloud sql instances patch quantumhpc-db-standby \
  --activation-policy=ALWAYS

# b. Update connection strings
kubectl set env deployment/quantum-api -n quantumhpc \
  DB_HOST=$(gcloud sql instances describe quantumhpc-db-standby \
    --format="value(ipAddresses[0].ipAddress)")

# 4. Monitor for errors
kubectl logs -n quantumhpc deployment/quantum-api -c api | grep -i error
```

**Expected Result:** Database accessible, data integrity verified

### Scenario 4: Replication Failure

**Diagnosis:** Standby not receiving updates, high lag

**Root Causes:**
- Network issues
- Standby overload
- WAL archiving failure
- Configuration errors

**Recovery Steps:**

```bash
# 1. Check replication status
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT
    client_addr,
    state,
    sync_state,
    pg_size_pretty(pg_wal_lsn_diff(sent_lsn, write_lsn)) AS write_lag,
    pg_size_pretty(pg_wal_lsn_diff(sent_lsn, flush_lsn)) AS flush_lag,
    pg_size_pretty(pg_wal_lsn_diff(sent_lsn, replay_lsn)) AS replay_lag
  FROM pg_stat_replication;"

# 2. Check standby status
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_STANDBY_HOST -U quantum -d quantum -c "
  SELECT
    pg_is_in_recovery(),
    pg_last_wal_receive_lsn(),
    pg_last_wal_replay_lsn(),
    now() - pg_last_xact_replay_timestamp() AS lag;"

# 3. If standby is down, restart replication
# a. Stop standby
gcloud sql instances patch quantumhpc-db-standby \
  --activation-policy=NEVER

# b. Rebuild standby from scratch
gcloud sql instances clone quantumhpc-db-prod quantumhpc-db-standby \
  --region=us-west1

# c. Start standby
gcloud sql instances patch quantumhpc-db-standby \
  --activation-policy=ALWAYS

# 4. If network issue, check connectivity
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  ping -c 3 $DB_STANDBY_HOST

# 5. Verify replication is working
watch kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT client_addr, state,
  now() - pg_last_xact_replay_timestamp() AS lag
  FROM pg_stat_replication;"
```

**Expected Result:** Replication lag < 5 seconds

### Scenario 5: Complete Database Failure

**Diagnosis:** Primary database completely unavailable

**Recovery Steps:**

```bash
# 1. Declare incident and failover to standby
# This is a P0 emergency

# 2. Promote standby to primary
gcloud sql instances patch quantumhpc-db-standby \
  --activation-policy=ALWAYS \
  --follow-cloud-projects-iam-policy

# 3. Update DNS/connection strings
kubectl set env deployment/quantum-api -n quantumhpc \
  DB_HOST=$(gcloud sql instances describe quantumhpc-db-standby \
    --format="value(ipAddresses[0].ipAddress)")

kubectl set env deployment/quantum-controller -n quantumhpc \
  DB_HOST=$(gcloud sql instances describe quantumhpc-db-standby \
    --format="value(ipAddresses[0].ipAddress)")

# 4. Restart all applications
kubectl rollout restart deployment -n quantumhpc quantum-api
kubectl rollout restart deployment -n quantumhpc quantum-controller
kubectl rollout restart deployment -n quantumhpc quantum-status-sync

# 5. Verify connectivity
kubectl exec -it -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "SELECT 1;"

# 6. Monitor health
watch kubectl get pods -n quantumhpc

# 7. Once primary is fixed, rebuild it as new standby
# (This can be done after emergency is over)
```

**Expected Result:** Services back online within 15 minutes

---

## Verification

### Health Checks

```bash
# 1. Check database is accepting connections
kubectl exec -n quantumhpc deployment/quantum-api -- \
  pg_isready -h $DB_HOST

# 2. Check database size
kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT pg_size_pretty(pg_database_size('quantum'));"

# 3. Check active connections
kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT count(*) FROM pg_stat_activity;"

# 4. Check replication lag
kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT
    client_addr,
    now() - pg_last_xact_replay_timestamp() AS lag
  FROM pg_stat_replication;"

# 5. Test queries
kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT COUNT(*) FROM jobs WHERE status = 'running';"
```

### Smoke Tests

```bash
# Test job submission
quantum submit test-job.sbatch

# Verify job in database
kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT id, name, status FROM jobs ORDER BY created_at DESC LIMIT 5;"

# Test job status update
quantum queue

# Verify updates propagating
kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT id, status, updated_at FROM jobs WHERE status = 'queued';"
```

---

## Prevention

### Monitoring Setup

```yaml
# Prometheus alerts for database
- alert: DatabaseConnectionsHigh
  expr: pg_stat_activity_count > 150
  for: 5m
  annotations:
    summary: "Database connections >80% of max"

- alert: DatabaseReplicationLag
  expr: pg_replication_lag_seconds > 60
  for: 5m
  annotations:
    summary: "Replication lag >1 minute"

- alert: DatabaseSlowQueries
  expr: rate(pg_stat_statements_total_exec_time[5m]) > 1000
  for: 10m
  annotations:
    summary: "Database queries slow"
```

### Maintenance Tasks

```bash
# Daily: Check backup status
gcloud sql backups list --instance=quantumhpc-db-prod --limit=5

# Weekly: Vacuum and analyze
kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "VACUUM ANALYZE;"

# Monthly: Review and tune performance
kubectl exec -n quantumhpc deployment/quantum-api -- \
  psql -h $DB_HOST -U quantum -d quantum -c "
  SELECT query, calls, total_exec_time, mean_exec_time
  FROM pg_stat_statements
  ORDER BY total_exec_time DESC
  LIMIT 10;"

# Quarterly: Test failover procedures
./scripts/dr/test-db-failover.sh
```

### Capacity Planning

```bash
# Monitor storage growth
gcloud sql instances get quantumhpc-db-prod

# Plan capacity increases
# Current: 500GB
# Growth rate: 10% per month
# Recommended: 1000GB (6 months headroom)

# Monitor connection pool
# Current max: 200
# Peak usage: 150
# Recommended: increase to 300
```

---

## Related Documentation

- [DISASTER-RECOVERY.md](../DISASTER-RECOVERY.md) - Overall DR procedures
- [scheduler-failure.md](scheduler-failure.md) - Scheduler recovery
- [storage-failure.md](storage-failure.md) - Storage recovery

---

**Last Updated:** 2025-02-05
**Maintained By:** Data Engineering Team
