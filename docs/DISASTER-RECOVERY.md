# QuantumHPC Disaster Recovery Guide

## Overview

This document provides comprehensive procedures for recovering QuantumHPC services from various failure scenarios. It is designed to be used during actual incidents.

**Recovery Objectives:**
- **RTO (Recovery Time Objective):** < 1 hour for critical services
- **RPO (Recovery Point Objective):** < 5 minutes data loss
- **Testing Frequency:** Quarterly DR drills
- **Multi-Region:** Active-active with hot standby capability

---

## Table of Contents

1. [Architecture Overview](#architecture-overview)
2. [Recovery Targets](#recovery-targets)
3. [Backup Strategy](#backup-strategy)
4. [Recovery Procedures](#recovery-procedures)
5. [Failover Scenarios](#failover-scenarios)
6. [Testing Procedures](#testing-procedures)
7. [Communication Plan](#communication-plan)

---

## Architecture Overview

### Multi-Region Deployment

```
┌─────────────────────────────────────────────────────────────────┐
│                         PRIMARY REGION                          │
│                      (us-east-1 / us-central1)                  │
├─────────────────────────────────────────────────────────────────┤
│  ┌───────────────────────────────────────────────────────────┐  │
│  │  CONTROL PLANE                                            │  │
│  │  • Kubernetes Cluster (EKS/GKE/AKS)                       │  │
│  │  • API Server (3 replicas)                                │  │
│  │  • Orchestration Controller (2 replicas)                  │  │
│  │  • Status Sync Service (2 replicas)                       │  │
│  │  • etcd (3-node cluster)                                  │  │
│  │  • PostgreSQL (HA with streaming replication)             │  │
│  │  • Redis Cluster (3 nodes)                                │  │
│  └───────────────────────────────────────────────────────────┘  │
│  ┌───────────────────────────────────────────────────────────┐  │
│  │  WORKER CLUSTERS                                          │  │
│  │  • GPU Nodes (Auto-scaling 0-N)                           │  │
│  │  • System Nodes (3-5 nodes)                               │  │
│  │  • FSx for Lustre / Filestore / NetApp                    │  │
│  └───────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
                              │
                    Cross-Region Replication
                              │
┌─────────────────────────────────────────────────────────────────┐
│                        DR REGION                                │
│                      (us-west-2 / us-west1)                     │
├─────────────────────────────────────────────────────────────────┤
│  ┌───────────────────────────────────────────────────────────┐  │
│  │  STANDBY CONTROL PLANE (Hot Standby)                      │  │
│  │  • Kubernetes Cluster (Minimized - 2 nodes)               │  │
│  │  • API Server (1 replica - scaled up on failover)         │  │
│  │  • PostgreSQL (Standby replica)                           │  │
│  │  • Redis (Replica)                                        │  │
│  └───────────────────────────────────────────────────────────┘  │
│  ┌───────────────────────────────────────────────────────────┐  │
│  │  STORAGE                                                  │  │
│  │  • S3/GCS Blob Storage (Geo-redundant)                    │  │
│  │  • EBS/Persistent Disk Snapshots (Cross-region)           │  │
│  └───────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
```

### Data Flow

```
Primary Region                    DR Region
     │                                │
     ├─ etcd ──────────────────→ etcd Replica
     │   (Leader)                  (Follower)
     │                                │
     ├─ PostgreSQL Primary ────→ PostgreSQL Standby
     │   (Streaming Replication)    (Streaming Replica)
     │                                │
     ├─ Redis Primary ─────────→ Redis Replica
     │   (Async Replication)        (Async Replica)
     │                                │
     └─ S3/GCS Bucket ─────────→ Cross-Region Copy
         (Geo-redundant)
```

---

## Recovery Targets

### Service-Level RTO/RPO

| Service Component | RTO | RPO | Recovery Priority |
|-------------------|-----|-----|-------------------|
| **API Server** | 15 min | 5 min | P0 - Critical |
| **Scheduler/Controller** | 30 min | 5 min | P0 - Critical |
| **etcd** | 30 min | < 1 min | P0 - Critical |
| **PostgreSQL** | 45 min | 5 min | P0 - Critical |
| **Redis** | 15 min | 5 min | P1 - High |
| **GPU Worker Nodes** | 20 min | N/A | P1 - High |
| **FSx/Filestore** | 60 min | 15 min | P1 - High |
| **Monitoring Stack** | 45 min | 1 hour | P2 - Medium |
| **Logging** | 60 min | 1 hour | P2 - Medium |

### Tiered Recovery Strategy

```
PHASE 1 (0-15 min): Critical Services Recovery
├─ DNS Failover (Route53/Cloud DNS)
├─ API Server Scale-up in DR region
└─ Health Check Verification

PHASE 2 (15-45 min): Data Layer Recovery
├─ PostgreSQL failover/promotion
├─ Redis failover
├─ etcd restore (if needed)
└─ Storage attachment

PHASE 3 (45-60 min): Full Service Recovery
├─ Worker cluster provisioning
├─ Job queue restoration
├─ Monitoring/alerting restoration
└─ Full verification testing
```

---

## Backup Strategy

### Backup Components

#### 1. etcd Backups

**Frequency:** Every 5 minutes
**Retention:** 7 days (daily snapshots kept for 30 days)
**Location:** S3/GCS cross-region replication

```bash
# Automated backup (via CronJob)
kubectl create cronjob etcd-backup \
  --image=quay.io/etcd-io/etcd:v3.5.9 \
  --schedule="*/5 * * * *" \
  -- /bin/sh -c \
  'etcdctl snapshot save /backup/etcd-$(date +%Y%m%d-%H%M%S).db \
  --cacert=/etc/kubernetes/pki/etcd/ca.crt \
  --cert=/etc/kubernetes/pki/etcd/server.crt \
  --key=/etc/kubernetes/pki/etcd/server.key && \
  aws s3 cp /backup/ s3://quantumhpc-backups/etcd/ --recursive'
```

**Backup Contents:**
- etcd keyspace (all cluster state)
- Kubernetes objects (pods, services, configs)
- Custom resource definitions
- Operator state

#### 2. PostgreSQL Backups

**Strategy:** Continuous Archiving + Daily Full Backups

```bash
# WAL Archiving (Continuous - RPO < 5 min)
archive_mode = on
archive_command = 'aws s3 cp %p s3://quantumhpc-backups/postgres-wal/%f'
archive_timeout = 300  # 5 minutes

# Daily Full Backup (02:00 UTC)
pg_dump -h localhost -U quantum -d quantum | \
  gzip > quantum-$(date +%Y%m%d).sql.gz

# Upload to backup location
aws s3 cp quantum-$(date +%Y%m%d).sql.gz \
  s3://quantumhpc-backups/postgres-full/
```

**Retention:**
- WAL files: 7 days
- Full backups: 35 days
- Weekly backups: 12 weeks
- Monthly backups: 12 months

**Physical Backup (Barman):**
```bash
# Continuous physical backup for Point-in-Time Recovery
barman backup quantum
barman list backup quantum
```

#### 3. Redis Backups

**Strategy:** RDB Snapshots + AOF

```bash
# RDB Snapshot (Every 15 minutes)
save 900 1    # Save if 1 key changed in 15 min
save 300 10   # Save if 10 keys changed in 5 min
save 60 10000 # Save if 10000 keys changed in 1 min

# Copy to backup location
redis-cli --rdb /tmp/redis-dump.rdb
aws s3 cp /tmp/redis-dump.rdb \
  s3://quantumhpc-backups/redis/redis-$(date +%Y%m%d-%H%M%S).rdb
```

**Retention:**
- Hourly snapshots: 24 hours
- Daily snapshots: 7 days
- Weekly snapshots: 4 weeks

#### 4. Kubernetes Resource Backups

**Strategy:** Velero with Restic

```bash
# Install Velero
velero install \
  --provider aws \
  --plugins velero/velero-plugin-for-aws:v1.5.0 \
  --bucket quantumhpc-velero \
  --secret-file ./credentials-velero \
  --use-volume-snapshots \
  --backup-location-config region=us-east-1

# Daily backup schedule
velero schedule create daily-backup \
  --schedule="0 2 * * *" \
  --include-cluster-resources \
  --exclude-namespaces kube-system,default \
  --ttl 720h0m0s

# On-demand backup
velero backup create manual-backup-$(date +%Y%m%d) \
  --include-cluster-resources \
  --selector app.kubernetes.io/part-of=quantumhpc
```

**Backup Contents:**
- Deployments, StatefulSets, DaemonSets
- ConfigMaps and Secrets
- Persistent Volume Claims
- Custom Resources

**Retention:** 30 days

#### 5. Configuration Backups

**Strategy:** GitOps with Terraform State

```bash
# Terraform State Backup
cd infrastructure/production
terraform output -json > tf-outputs-$(date +%Y%m%d).json
git add . && git commit -m "Configuration backup $(date +%Y%m%d)"

# Kubernetes Manifests Backup
kubectl get all -n quantumhpc -o yaml > manifests-$(date +%Y%m%d).yaml
kubectl get configmaps -n quantumhpc -o yaml >> manifests-$(date +%Y%m%d).yaml
kubectl get secrets -n quantumhpc -o yaml >> manifests-$(date +%Y%m%d).yaml

# Upload to secure location
aws s3 cp manifests-$(date +%Y%m%d).yaml \
  s3://quantumhpc-backups/configs/
```

#### 6. Terraform State Backup

**Strategy:** State Versioning + Cross-Region Replication

```bash
# Enable state versioning (in S3 backend)
terraform {
  backend "s3" {
    bucket         = "quantumhpc-terraform-state"
    key            = "production/terraform.tfstate"
    region         = "us-east-1"
    encrypt        = true
    dynamodb_table = "terraform-state-lock"
  }
}

# S3 Bucket Configuration
# - Versioning: Enabled
# - Replication: Cross-region to us-west-2
# - Lifecycle: Keep non-current versions for 90 days
```

### Backup Verification

#### Automated Verification (Daily)

```bash
#!/bin/bash
# scripts/backup/verify-backups.sh

# Verify etcd backup
ETCD_BACKUP=$(aws s3 ls s3://quantumhpc-backups/etcd/ | sort -r | head -1)
if [ -z "$ETCD_BACKUP" ]; then
  echo "ERROR: No recent etcd backup found"
  exit 1
fi

# Verify PostgreSQL backup
PG_BACKUP=$(aws s3 ls s3://quantumhpc-backups/postgres-full/ | sort -r | head -1)
if [ -z "$PG_BACKUP" ]; then
  echo "ERROR: No recent PostgreSQL backup found"
  exit 1
fi

# Verify WAL archive
WAL_COUNT=$(aws s3 ls s3://quantumhpc-backups/postgres-wal/ --recursive | wc -l)
if [ $WAL_COUNT -lt 100 ]; then
  echo "WARNING: WAL archive may be incomplete ($WAL_COUNT files)"
fi

# Verify Velero backup
velero backup get $(velero backup get -o name | sort -r | head -1)

echo "Backup verification complete"
```

#### Restore Testing (Weekly)

```bash
#!/bin/bash
# scripts/backup/test-restore.sh

# Create test namespace
kubectl create namespace dr-test

# Test PostgreSQL restore
aws s3 cp s3://quantumhpc-backups/postgres-full/latest.sql.gz - | \
  gunzip | psql -h postgres-test -U quantum -d quantum-test

# Test Kubernetes resource restore
velero restore create test-restore-$(date +%Y%m%d) \
  --from-backup daily-backup-$(date +%Y%m%d --date yesterday) \
  --namespace-mappings quantumhpc:dr-test

# Verify restore
kubectl get all -n dr-test

# Cleanup
kubectl delete namespace dr-test
```

---

## Recovery Procedures

### Pre-Recovery Checklist

**Before starting recovery:**

- [ ] Declare incident and notify on-call team
- [ ] Identify root cause and scope
- [ ] Determine recovery strategy (failover vs. restore)
- [ ] Create incident Slack channel
- [ ] Assign Incident Commander (IC)
- [ ] Assign roles (Communications, Operations, Documentation)
- [ ] Set status page to "Investigating"

### Recovery Decision Tree

```
                    ┌─────────────────┐
                    │  Incident Start │
                    └────────┬────────┘
                             │
                ┌────────────┴────────────┐
                │  Can Primary Region Be  │
                │      Recovered?         │
                └────────────┬────────────┘
                     ┌───────┴───────┐
                     │               │
                    YES              NO
                     │               │
                     ▼               ▼
        ┌────────────────────┐  ┌──────────────────┐
        │ Restore in Primary │  │ Failover to DR   │
        │ Region             │  │ Region           │
        └────────────────────┘  └──────────────────┘
```

### Procedure 1: API Server Recovery

**Symptoms:**
- API endpoints returning 5xx errors
- High latency or timeouts
- All replicas unhealthy

**Recovery Steps:**

```bash
# 1. Check pod status
kubectl get pods -n quantumhpc -l app=api-server

# 2. Check logs for errors
kubectl logs -n quantumhpc deployment/quantum-api --tail=100

# 3. If pods are crash-looping:
# a. Check resource constraints
kubectl describe pod -n quantumhpc <pod-name>

# b. Check for configuration errors
kubectl get configmap -n quantumhpc quantum-api-config -o yaml

# c. Restart deployment
kubectl rollout restart deployment/quantum-api -n quantumhpc

# 4. If all pods are unhealthy, scale up in DR region
kubectl config use-context dr-region
kubectl scale deployment/quantum-api -n quantumhpc --replicas=5

# 5. Update DNS to point to DR region
# Use scripts/dr/failover-dns.sh

# 6. Verify health
curl https://api.quantumhpc.io/health
# Expected: {"status":"ok"}
```

**Verification:**
- All replicas running and healthy
- API responding to requests
- Error rate < 0.1%

### Procedure 2: etcd Recovery

**Critical Warning:** etcd recovery requires cluster downtime. Only perform when absolutely necessary.

**Symptoms:**
- etcd cluster not healthy
- Kubernetes API unavailable
- `etcdctl endpoint health` showing failures

**Recovery Steps:**

```bash
# 1. Assess etcd cluster health
ETCDCTL_API=3 etcdctl \
  --endpoints=https://[ETCD_IP]:2379 \
  --cacert=/etc/kubernetes/pki/etcd/ca.crt \
  --cert=/etc/kubernetes/pki/etcd/server.crt \
  --key=/etc/kubernetes/pki/etcd/server.key \
  endpoint health

# 2. If quorum is lost, restore from latest snapshot
# Stop all etcd services
sudo systemctl stop etcd

# 3. Download latest backup from S3
aws s3 cp s3://quantumhpc-backups/etcd/latest.db /tmp/etcd-snapshot.db

# 4. Restore snapshot on ALL etcd nodes
ETCDCTL_API=3 etcdctl snapshot restore /tmp/etcd-snapshot.db \
  --name=etcd-node-1 \
  --initial-cluster=etcd-node-1=http://NODE1_IP:2380,etcd-node-2=http://NODE2_IP:2380,etcd-node-3=http://NODE3_IP:2380 \
  --initial-cluster-token=etcd-cluster \
  --initial-advertise-peer-urls=http://NODE1_IP:2380 \
  --data-dir=/var/lib/etcd

# 5. Start etcd services
sudo systemctl start etcd

# 6. Verify cluster health
ETCDCTL_API=3 etcdctl endpoint health --endpoints=https://[ETCD_IP]:2379 \
  --cacert=/etc/kubernetes/pki/etcd/ca.crt \
  --cert=/etc/kubernetes/pki/etcd/server.crt \
  --key=/etc/kubernetes/pki/etcd/server.key

# 7. Verify Kubernetes API
kubectl get nodes
```

**Expected Downtime:** 15-30 minutes

**Verification:**
- etcd cluster healthy
- Kubernetes API responding
- All nodes Ready

### Procedure 3: PostgreSQL Recovery

**Symptoms:**
- Database connection failures
- Transaction errors
- High replication lag

**Recovery Steps - Scenario A: Primary Database Failure**

```bash
# 1. Check primary database status
gcloud sql instances describe quantumhpc-db-prod

# 2. If primary is down, promote standby replica
gcloud sql instances patch quantumhpc-db-standby \
  --activation-policy=ALWAYS

# 3. Update application configuration
kubectl set env deployment/quantum-api -n quantumhpc \
  DB_HOST=quantumhpc-db-standby.us-central1.[PROJECT]

# 4. Restart applications to pick up new configuration
kubectl rollout restart deployment/quantum-api -n quantumhpc
kubectl rollout restart deployment/quantum-controller -n quantumhpc

# 5. Verify connectivity
kubectl exec -it -n quantumhpc deployment/quantum-api -- pg_isready \
  -h quantumhpc-db-standby
```

**Recovery Steps - Scenario B: Point-in-Time Recovery**

```bash
# 1. Identify point of recovery
# Find the last consistent transaction before incident
PITR_TARGET="2025-02-05 14:30:00 UTC"

# 2. Create new instance from backup
gcloud sql instances create quantumhpc-db-restored \
  --project=[PROJECT] \
  --region=us-central1 \
  --database-version=POSTGRES_15 \
  --tier=db-custom-8-32768 \
  --storage-auto-increase \
  --backup-id=[BACKUP_ID]

# 3. Restore to point in time
gcloud sql instances clone quantumhpc-db-backup quantumhpc-db-restored \
  --point-in-time="$PITR_TARGET"

# 4. Verify data integrity
psql -h quantumhpc-db-restored -U quantum -d quantum \
  -c "SELECT COUNT(*) FROM jobs WHERE created_at < '$PITR_TARGET'"

# 5. Update DNS/application configuration
# Update to point to restored instance

# 6. Monitor replication lag
gcloud sql instances describe quantumhpc-db-restored \
  --format="value(settings.databaseReplicationEnabled)"
```

**Expected Data Loss:** < 5 minutes (with WAL archiving)

**Verification:**
- Database accepting connections
- Data integrity check passed
- Replication lag < 1 second

### Procedure 4: Redis Recovery

**Symptoms:**
- Cache misses
- Session data loss
- Slow performance

**Recovery Steps:**

```bash
# 1. Check Redis cluster status
kubectl exec -it -n quantumhpc redis-0 -- redis-cli cluster info

# 2. If cluster is down, restore from latest RDB snapshot
# Download latest backup
aws s3 cp s3://quantumhpc-backups/redis/latest.rdb /tmp/redis-dump.rdb

# 3. Copy RDB file to Redis pods
kubectl cp /tmp/redis-dump.rdb quantumhpc/redis-0:/tmp/dump.rdb

# 4. Stop Redis, restore data, start Redis
kubectl exec -it -n quantumhpc redis-0 -- redis-cli SHUTDOWN NOSAVE
kubectl exec -it -n quantumhpc redis-0 -- cp /tmp/dump.rdb /data/dump.rdb
kubectl exec -it -n quantumhpc redis-0 -- redis-server /etc/redis/redis.conf

# 5. Verify cluster
kubectl exec -it -n quantumhpc redis-0 -- redis-cli cluster nodes

# 6. If AOF is enabled, replay AOF file
kubectl exec -it -n quantumhpc redis-0 -- redis-cli --appendonly yes
```

**Expected Downtime:** 5-10 minutes

**Note:** Redis is cache-only. Full recovery not critical, but warm cache improves performance.

### Procedure 5: Full Region Failover

**When to Use:**
- Complete region outage
- Extended network degradation
- Catastrophic infrastructure failure

**Steps:**

```bash
# 1. Pre-Failover Preparation (5 min)
# a. Verify DR region is healthy
kubectl config use-context dr-region
kubectl cluster-info
kubectl get nodes

# b. Verify DR database is up-to-date
gcloud sql instances describe quantumhpc-db-dr \
  --format="value(settings.activationPolicy)"

# c. Scale up DR control plane
kubectl scale deployment/quantum-api -n quantumhpc --replicas=5
kubectl scale deployment/quantum-controller -n quantumhpc --replicas=2
kubectl scale deployment/quantum-status-sync -n quantumhpc --replicas=2

# 2. Database Failover (10 min)
# a. Promote DR database
gcloud sql instances patch quantumhpc-db-dr --activation-policy=ALWAYS

# b. Update connection strings
kubectl set env deployment/quantum-api -n quantumhpc \
  DB_HOST=$(gcloud sql instances describe quantumhpc-db-dr \
    --format="value(ipAddresses[0].ipAddress)")

# c. Verify database connectivity
kubectl exec -it -n quantumhpc deployment/quantum-api -- pg_isready

# 3. DNS Failover (5 min)
# a. Update Route53/Cloud DNS records
./scripts/dr/failover-dns.sh us-west-2

# b. Verify DNS propagation
dig api.quantumhpc.io +short

# c. Wait for TTL to expire (usually 60 seconds)

# 4. Storage Attachment (15 min)
# a. Attach FSx/Filestore in DR region
# Use infrastructure/dr/storage-failover.sh

# b. Verify storage mount points
kubectl exec -it -n quantumhpc deployment/quantum-api -- df -h

# 5. Verification (10 min)
# a. Health checks
curl https://api.quantumhpc.io/health
curl https://api.quantumhpc.io/ready

# b. Test job submission
quantum submit --cloud=gcp test-job.sbatch

# c. Monitor metrics
kubectl top nodes
kubectl top pods -n quantumhpc

# 6. Update Status Page
# Mark service as "Operational"

# 7. Post-Failover Tasks
# a. Monitor for anomalies
# b. Prepare primary region for restoration
# c. Document lessons learned
```

**Total RTO:** 45-60 minutes

### Procedure 6: Worker Cluster Recovery

**Symptoms:**
- Jobs stuck in Pending state
- No worker nodes available
- Nodes in NotReady state

**Recovery Steps:**

```bash
# 1. Check node status
kubectl get nodes
kubectl describe nodes | grep -A 5 "Conditions"

# 2. Check Karpenter status
kubectl get pods -n karpenter
kubectl logs -n karpenter deployment/karpenter

# 3. If nodes are NotReady:
# a. Check node issues
kubectl describe node <node-name>

# b. If hardware issue, cordon and drain node
kubectl cordon <node-name>
kubectl drain <node-name> --ignore-daemonsets --delete-emptydir-data

# c. Delete problematic node (Karpenter will replace)
kubectl delete node <node-name>

# 4. If no nodes are provisioning:
# a. Check Karpenter logs for errors
kubectl logs -n karpenter deployment/karpenter --tail=50

# b. Check cloud provider quotas
aws service-quotas get-service-quota \
  --service-code ec2 --quota-code L-12345678

# c. Check instance availability in region
aws ec2 describe-instance-type-offerings \
  --location-type availability-zone \
  --filters Name=instance-type,Values=p5.48xlarge

# 5. If Karpenter is broken:
# a. Restart Karpenter
kubectl rollout restart deployment/karpenter -n karpenter

# b. Or manually provision nodes
aws ec2 run-instances \
  --image-id ami-xxxxxxxx \
  --instance-type p5.48xlarge \
  --key-name quantumhpc-key \
  --subnet-id subnet-xxxxxxxx \
  --iam-instance-profile Name=KarpenterNodeRole

# 6. Verify nodes are joining
kubectl get nodes -w
```

**Expected Recovery:** 5-10 minutes for new nodes to join

---

## Failover Scenarios

### Scenario 1: Partial Service Degradation

**Symptoms:**
- High error rate but not total outage
- Slow response times
- Some services unavailable

**Response:**

```
1. Identify affected services
   ├─ Check Grafana dashboards
   ├─ Review error rates
   └─ Check pod health

2. Isolate root cause
   ├─ Check logs (kubectl logs, CloudWatch)
   ├─ Review recent changes
   └─ Check dependency health

3. Implement workaround
   ├─ Scale up healthy services
   ├─ Restart failing pods
   └─ Enable circuit breakers

4. Monitor recovery
   └─ Wait 15 minutes for stabilization

5. If not improved → Escalate to P0
```

### Scenario 2: Complete Service Outage

**Symptoms:**
- All API endpoints returning errors
- No metrics/logging available
- Cannot access cluster

**Response:**

```
1. Declare P0 incident (5 min)
   ├─ Page on-call team
   ├─ Create incident channel
   └─ Assign Incident Commander

2. Assess scope (10 min)
   ├─ Check cloud provider status
   ├─ Verify cluster accessibility
   └─ Check DNS configuration

3. Determine recovery path (5 min)
   ├─ Can primary region be restored?
   │  ├─ YES → Restore in primary
   │  └─ NO → Failover to DR region

4. Execute recovery (30-45 min)
   ├─ Follow recovery procedures
   ├─ Update status page
   └─ Communicate with stakeholders

5. Verify recovery (10 min)
   ├─ Health check endpoints
   ├─ Test job submission
   └─ Monitor metrics

6. Post-incident review
   ├─ Write post-mortem
   ├─ Identify root cause
   └─ Create action items
```

### Scenario 3: Data Corruption

**Symptoms:**
- Database integrity errors
- Inconsistent job state
- Missing data

**Response:**

```
1. Stop all writes (immediate)
   ├─ Scale down API servers to 0
   ├─ Stop controllers
   └─ Enable maintenance mode

2. Assess damage (15 min)
   ├─ Identify corrupted data
   ├─ Determine last known good state
   └─ Calculate data loss

3. Restore from backup (30-60 min)
   ├─ Select appropriate backup
   ├─ Restore to new instance
   ├─ Verify data integrity
   └─ Point application to restored instance

4. Replay transactions (if applicable)
   ├─ Apply WAL logs
   ├─ Replay change data capture
   └─ Verify consistency

5. Resume operations
   ├─ Scale up services
   └─ Monitor for errors
```

### Scenario 4: Security Incident

**Symptoms:**
- Unauthorized access detected
- Data breach suspected
- Malicious activity observed

**Response:**

```
1. CONTAIN (immediate)
   ├─ Rotate all credentials
   ├─ Revoke all access tokens
   ├─ Isolate affected systems
   └─ Enable enhanced monitoring

2. ERADICATE (1-2 hours)
   ├─ Identify attack vector
   ├─ Patch vulnerabilities
   ├─ Remove malicious code
   └─ Scan for backdoors

3. RECOVER (2-4 hours)
   ├─ Restore from known-good backup
   ├─ Verify system integrity
   ├─ Update security rules
   └─ Test all systems

4. POST-INCIDENT
   ├─ Forensic analysis
   ├─ Compliance reporting
   ├─ Security review
   └─ Process improvements
```

### Scenario 5: Ransomware Attack

**Symptoms:**
- Files encrypted
- Ransom notes present
- Systems locked

**Response:**

```
1. ISOLATE (immediate)
   ├─ Disconnect all networks
   ├─ Shut down all systems
   └─ Preserve forensic evidence

2. ASSESS (1-2 hours)
   ├─ Identify affected systems
   ├─ Determine encryption scope
   ├─ Check backups for infection
   └─ Engage security team

3. RECOVER (4-8 hours)
   ├─ Wipe all affected systems
   ├─ Rebuild from scratch
   ├─ Restore from clean backups
   ├─ Verify no reinfection
   └─ Gradually bring systems online

4. POST-INCIDENT
   ├─ Security audit
   ├─ Implement additional protections
   ├─ Train staff
   └─ Review backup strategy
```

---

## Testing Procedures

### Quarterly DR Drill

**Objective:** Validate failover procedures and measure actual RTO/RPO

**Scope:**
- Full region failover to DR region
- Database failover
- DNS failover
- Job queue preservation
- End-to-end testing

**Schedule:** Last Saturday of each quarter, 10:00 AM - 2:00 PM

**Procedure:**

```bash
#!/bin/bash
# scripts/dr/quarterly-drill.sh

echo "=== Quarterly DR Drill ==="
echo "Date: $(date)"
echo "Incident Commander: $IC_NAME"
echo ""

# 1. Pre-Drill Checklist
echo "[1/7] Pre-Drill Checklist"
# - [ ] DR region is healthy
# - [ ] Backups are current
# - [ ] Documentation is up to date
# - [ ] Team is available
# - [ ] Status page notification posted

# 2. Initiate Failover
echo "[2/7] Initiating Failover to DR Region"
./scripts/dr/failover-dns.sh us-west-2
kubectl config use-context dr-region

# 3. Scale Up DR Control Plane
echo "[3/7] Scaling Up DR Control Plane"
kubectl scale deployment/quantum-api -n quantumhpc --replicas=5
kubectl scale deployment/quantum-controller -n quantumhpc --replicas=2

# 4. Database Failover
echo "[4/7] Failing Over Database"
gcloud sql instances patch quantumhpc-db-dr --activation-policy=ALWAYS
kubectl set env deployment/quantum-api -n quantumhpc \
  DB_HOST=$(gcloud sql instances describe quantumhpc-db-dr \
    --format="value(ipAddresses[0].ipAddress)")

# 5. Verify Services
echo "[5/7] Verifying Services"
./scripts/dr/verify-dr.sh

# 6. Test Job Submission
echo "[6/7] Testing Job Submission"
quantum submit --cloud=gcp test-jobs/dr-test.sbatch
quantum queue

# 7. Measure RTO/RPO
echo "[7/7] Measuring RTO/RPO"
FAILSTART_TIME=$(date +%s)
FAILBACK_TIME=$(date +%s)
RTO=$((FAILBACK_TIME - FAILSTART_TIME))
RPO=$(aws s3 ls s3://quantumhpc-backups/postgres-wal/ | tail -1 | awk '{print $2}' | tr -d '/')

echo "RTO: $RTO seconds"
echo "RPO: $RPO"

# 8. Failback to Primary Region
echo "[8/7] Failing Back to Primary Region"
./scripts/dr/failover-dns.sh us-east-1
kubectl config use-context primary-region
```

**Success Criteria:**
- RTO < 60 minutes
- RPO < 5 minutes
- All health checks passing
- Test jobs complete successfully
- Zero data loss

**Post-Drill Actions:**
- Document actual RTO/RPO
- Identify any gaps in procedures
- Update documentation with lessons learned
- Create improvement action items

### Monthly Backup Verification

**Objective:** Ensure backups are restorable

**Procedure:**

```bash
#!/bin/bash
# scripts/dr/monthly-backup-test.sh

echo "=== Monthly Backup Verification ==="

# 1. Test etcd Backup Restore
echo "Testing etcd backup restore..."
aws s3 cp s3://quantumhpc-backups/etcd/latest.db /tmp/etcd-test.db
ETCDCTL_API=3 etcdctl snapshot restore /tmp/etcd-test.db \
  --name=test \
  --data-dir=/tmp/etcd-test-data
echo "✓ etcd backup is valid"

# 2. Test PostgreSQL Backup Restore
echo "Testing PostgreSQL backup restore..."
aws s3 cp s3://quantumhpc-backups/postgres-full/latest.sql.gz - | \
  gunzip > /tmp/postgres-test.sql
psql -h postgres-test -U quantum -d quantum-test < /tmp/postgres-test.sql
echo "✓ PostgreSQL backup is valid"

# 3. Test Velero Backup Restore
echo "Testing Velero backup restore..."
velero restore create test-restore-$(date +%Y%m%d) \
  --from-backup daily-backup-$(date +%Y%m%d --date yesterday) \
  --namespace-mappings quantumhpc:dr-test
kubectl wait --for=condition=completed restore/test-restore-$(date +%Y%m%d)
echo "✓ Velero backup is valid"

# 4. Test Terraform State
echo "Testing Terraform state..."
cd infrastructure/production
terraform state pull > /tmp/terraform-test.tfstate
terraform state list
echo "✓ Terraform state is valid"

echo "All backup verifications passed!"
```

### Weekly Tabletop Exercise

**Objective:** Practice incident response procedures

**Format:**
- 1-hour facilitated discussion
- Walk through specific scenario
- No actual system changes
- Focus on decision-making

**Scenarios:**
- Week 1: Complete region outage
- Week 2: Database corruption
- Week 3: Security breach
- Week 4: Ransomware attack

**Participants:**
- Engineering team
- Operations team
- Security team
- Management

**Outcome:**
- Identify gaps in procedures
- Improve team coordination
- Validate runbook clarity

---

## Communication Plan

### Internal Communication

**Severity Levels:**

| Severity | Description | Response Time | Notification |
|----------|-------------|---------------|--------------|
| **P0** | Complete outage, critical data loss | 15 minutes | PagerDuty to all |
| **P1** | Major degradation, many users affected | 30 minutes | PagerDuty to on-call |
| **P2** | Minor degradation, some users affected | 1 hour | Slack #incidents |
| **P3** | No user impact, internal issue only | 4 hours | Slack #ops |
| **P4** | Documentation, process improvement | Next business day | GitHub issue |

**Communication Channels:**

```
Incident Channel: #incident-YYYY-MM-DD
├─ @incident-commander (Lead)
├─ @ops-team (Operations)
├─ @eng-team (Engineering)
└─ @management (Updates every 30 min)

Status Updates:
├─ :15: Initial assessment
├─ :30: Recovery actions
├─ :45: Progress update
├─ :60: Resolution ETA
└─ Every 30 min: Ongoing updates
```

### External Communication

**Status Page Updates:**

```
Status: Investigating
├─ Time: T+0 min
├─ Message: "We are currently investigating an issue affecting QuantumHPC services."
└─ Services Affected: All

Status: Identified
├─ Time: T+15 min
├─ Message: "We have identified the issue and are working on a fix."
└─ Services Affected: API, Job Submission

Status: Monitoring
├─ Time: T+45 min
├─ Message: "We have implemented a fix and are monitoring service recovery."
└─ Services Affected: API, Job Submission

Status: Resolved
├─ Time: T+60 min
├─ Message: "The issue has been resolved. All services are operational."
└─ Services Affected: None
```

**Customer Communication:**

- P0/P1: Email all customers within 30 minutes
- P2: Postmortem published within 48 hours
- P3/P4: No external communication required

### Stakeholder Updates

**Management:**
- P0: Immediate phone call
- P1: Slack/Email within 15 minutes
- P2: Email summary within 1 hour

**Investors:**
- P0: Summary within 24 hours
- P1: Summary within 48 hours
- P2: Monthly summary in board meeting

---

## Post-Incident Process

### Post-Mortem Template

```markdown
# Post-Mortem: [Incident Title]

**Date:** [YYYY-MM-DD]
**Severity:** [P0/P1/P2/P3/P4]
**Duration:** [X hours]
**Incident Commander:** [Name]

## Summary
[Brief description of what happened and impact]

## Timeline
- **T+0 min:** Incident detected
- **T+5 min:** Incident declared, team paged
- **T+15 min:** Root cause identified
- **T+30 min:** Mitigation implemented
- **T+45 min:** Service restored
- **T+60 min:** Incident resolved

## Root Cause Analysis
[Technical deep dive of what went wrong]

## Impact
- **Customers Affected:** [X% of user base]
- **Jobs Failed:** [X jobs]
- **Data Loss:** [Yes/No, details]
- **Revenue Impact:** [$X]

## What Went Well
- [Team responded quickly]
- [Backups worked as expected]
- [DR procedures were effective]

## What Went Wrong
- [Monitoring gaps]
- [Documentation unclear]
- [Communication delays]

## Action Items
1. [ ] [Task 1] - [Owner] - [Due Date]
2. [ ] [Task 2] - [Owner] - [Due Date]
3. [ ] [Task 3] - [Owner] - [Due Date]

## Follow-Up Meeting
**Date:** [YYYY-MM-DD]
**Attendees:** [List]
**Action Items Review:** [Status]
```

### Continuous Improvement

**Quarterly Review:**
- Review all incidents from past quarter
- Identify trends and recurring issues
- Update runbooks based on learnings
- Adjust RTO/RPO targets if needed

**Annual DR Review:**
- Full DR architecture review
- Cost-benefit analysis of improvements
- Technology refresh planning
- Training program updates

---

## Quick Reference

### Emergency Contacts

| Role | Name | Contact |
|------|------|---------|
| Incident Commander | On-call | PagerDuty |
| Engineering Lead | [Name] | [Phone] |
| Operations Lead | [Name] | [Phone] |
| Security Lead | [Name] | [Phone] |
| VP Engineering | [Name] | [Phone] |

### Critical Commands

```bash
# Check service health
curl https://api.quantumhpc.io/health

# Check pod status
kubectl get pods -n quantumhpc

# Check node status
kubectl get nodes

# View recent logs
kubectl logs -n quantumhpc deployment/quantum-api --tail=100

# Scale up service
kubectl scale deployment/quantum-api -n quantumhpc --replicas=5

# Restart service
kubectl rollout restart deployment/quantum-api -n quantumhpc

# Failover DNS
./scripts/dr/failover-dns.sh us-west-2

# Restore etcd
./scripts/dr/restore-etcd.sh s3://quantumhpc-backups/etcd/latest.db

# Verify DR
./scripts/dr/verify-dr.sh
```

### Emergency Escalation

**If unable to resolve after 1 hour:**
1. Escalate to Engineering Director
2. Consider declaring major incident
3. Engage external support if needed
4. Notify executive team

**If data loss or security breach:**
1. Immediately notify Security Team
2. Preserve all evidence
3. Engage legal/compliance if needed
4. Follow security incident response plan

---

## Appendix

### A. Backup Schedule

| Component | Frequency | Retention | Location |
|-----------|-----------|-----------|----------|
| etcd | Every 5 min | 7 days | S3 cross-region |
| PostgreSQL WAL | Continuous | 7 days | S3 cross-region |
| PostgreSQL Full | Daily @ 2am | 35 days | S3 cross-region |
| Redis RDB | Every 15 min | 7 days | S3 cross-region |
| Kubernetes Resources | Daily @ 3am | 30 days | Velero |
| Terraform State | On change | 90 versions | S3 versioning |
| Configuration | On commit | Forever | Git |

### B. Contact Tree

```
P0 Incident
├─ Page On-Call Engineer (Primary)
│  ├─ No response in 15 min → Page On-Call Engineer (Secondary)
│  └─ No response in 30 min → Page Engineering Lead
├─ Email #incidents Slack channel
├─ Notify Operations Team
└─ Notify Engineering Manager

P1 Incident
├─ Page On-Call Engineer
├─ Email #incidents Slack channel
└─ Notify Operations Team Lead

P2 Incident
├─ Email #incidents Slack channel
└─ Create GitHub issue

P3/P4 Incident
└─ Create GitHub issue
```

### C. Related Documentation

- [INCIDENT-RESPONSE.md](INCIDENT-RESPONSE.md) - Detailed incident response procedures
- [RUNBOOKS/](RUNBOOKS/) - Operational runbooks for specific failures
- [DEPLOYMENT-GUIDE.md](DEPLOYMENT-GUIDE.md) - Deployment procedures
- [ARCHITECTURE.md](ARCHITECTURE.md) - System architecture

---

**Last Updated:** 2025-02-05
**Next Review:** 2025-05-05
**Maintained By:** Operations Team
