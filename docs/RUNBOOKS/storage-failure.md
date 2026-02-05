# Storage Failure Runbook

## Overview

This runbook covers recovery procedures for storage-related failures including FSx for Lustre, Filestore, NetApp files, and persistent volumes.

**Severity:** P1 - High
**RTO:** 60 minutes
**RPO:** 15 minutes

---

## Detection

### Symptoms

- Pods failing with volume mount errors
- High I/O latency
- Storage capacity exceeded
- Read-only filesystem errors
- Jobs failing with I/O errors

### Monitoring Alerts

```
ALERT StorageCapacityHigh
  IF kubelet_volume_stats_used_bytes / kubelet_volume_stats_capacity_bytes > 0.9
  FOR 10m

ALERT StorageLatencyHigh
  IF storage_io_latency_seconds > 1.0
  FOR 5m

ALERT StorageIOErrors
  IF rate(storage_io_errors_total[5m]) > 0.1
  FOR 5m

ALERT FSxConnectionLost
  IF fsx_mounted == 0
  FOR 5m
```

---

## Initial Assessment

### Step 1: Identify Storage Type

```bash
# Check what storage is being used
kubectl get pv
kubectl get pvc -n quantumhpc
kubectl get storageclass

# Check storage provisioner
kubectl describe storageclass
```

### Step 2: Check Mount Status

```bash
# Check pod volume mounts
kubectl get pods -n quantumhpc -o wide
kubectl describe pod <pod-name> | grep -A 10 "Mounts:"

# Check if volumes are attached
kubectl exec -it <pod-name> -n quantumhpc -- df -h

# Check mount points
kubectl exec -it <pod-name> -n quantumhpc -- mount | grep fsx
```

### Step 3: Check Storage Service

```bash
# AWS FSx for Lustre
aws fsx describe-file-systems --region us-east-1

# GCP Filestore
gcloud filestore instances list --region us-central1

# Azure NetApp Files
az netappfiles volume list --resource-group quantumhpc-rg
```

---

## Recovery Procedures

### Scenario 1: FSx for Lustre (AWS)

**Diagnosis:** FSx filesystem unavailable or degraded

**Root Causes:**
- FSx service issue
- Network connectivity
- Mount target issues
- Capacity exceeded

**Recovery Steps:**

```bash
# 1. Check FSx filesystem status
aws fsx describe-file-systems \
  --region us-east-1 \
  --query "FileSystems[?Name=='quantumhpc-fsx']"

# 2. Check FSx lifecycle
aws fsx describe-file-systems \
  --region us-east-1 \
  --query "FileSystems[?Lifecycle!='AVAILABLE']"

# 3. Check network connectivity
# a. Check VPC routing
aws ec2 describe-route-tables \
  --filters "Name=vpc-id,Values=<vpc-id>"

# b. Check security groups
aws ec2 describe-security-groups \
  --group-ids <sg-id> \
  --query "SecurityGroups[0].IpPermissions"

# 4. If FSx is degraded/misconfigured:
# a. Check for maintenance
aws fsx describe-file-systems \
  --region us-east-1 \
  --query "FileSystems[0].Maintenance"

# b. If automatic backup in progress, wait
# Maintenance typically takes 30-60 minutes

# 5. If FSx is completely down:
# a. Create new FSx filesystem
aws fsx create-file-system \
  --file-system-type LUSTRE \
  --subnet-id <subnet-id> \
  --security-group-ids <sg-id> \
  --storage-capacity 1200 \
  --lustre-configuration AutoImportPolicy=NONE,AutomaticBackupRetentionDays=7,DailyAutomaticBackupStartTime=03:00,DeploymentType=PERSISTENT_1,PerUnitStorageThroughput=125

# b. Update mount target in Kubernetes
kubectl edit pv fsx-pv-<id>
# Update spec.csi.volumeHandle with new FSx ID

# c. Remount on pods
kubectl delete pod <pod-name> -n quantumhpc

# 6. If capacity issue:
# a. Check usage
aws fsx describe-file-systems \
  --region us-east-1 \
  --query "FileSystems[0].StorageCapacity"

# b. Increase capacity
aws fsx update-file-system \
  --file-system-id fs-xxxxxxxx \
  --storage-capacity 2400

# 7. If performance issue:
# a. Increase throughput capacity
aws fsx update-file-system \
  --file-system-id fs-xxxxxxxx \
  --lustre-configuration PerUnitStorageThroughput=250
```

**Expected Result:** FSx accessible within 30 minutes

### Scenario 2: Filestore (GCP)

**Diagnosis:** Filestore instance unavailable

**Root Causes:**
- Filestore service issue
- Network connectivity
- Capacity exceeded
- Instance issues

**Recovery Steps:**

```bash
# 1. Check Filestore status
gcloud filestore instances describe quantumhpc-filestore \
  --region us-central1

# 2. Check instance state
gcloud filestore instances list --region us-central1 \
  --filter="state:RUNNING"

# 3. Check network connectivity
# a. Check VPC peering
gcloud compute networks peerings list \
  --network=quantumhpc-network

# b. Check firewall rules
gcloud compute firewall-rules list \
  --filter="name~filestore"

# 4. If Filestore is degraded:
# a. Check for maintenance
gcloud filestore instances describe quantumhpc-filestore \
  --region us-central1 \
  --format="value(status.message)"

# b. Wait for maintenance to complete

# 5. If Filestore is down:
# a. Check if it's in a different zone
gcloud filestore instances list --regions us-central1

# b. If available in another zone, update mount
kubectl edit pv filestore-pv-<id>
# Update spec.csi.volumeHandle with new instance

# c. If completely down, create new instance
gcloud filestore instances create quantumhpc-filestore-new \
  --region=us-central1 \
  --zone=us-central1-b \
  --tier=BASIC_HDD \
  --file-share=name="quantumhpc",capacity=1TB \
  --network=name="quantumhpc-network"

# 6. Update connection strings
kubectl edit configmap quantum-storage-config -n quantumhpc
# Update FILESTORE_IP with new instance IP

# 7. Remount volumes
kubectl delete pods -l app=worker-node -n quantumhpc
```

**Expected Result:** Filestore accessible within 30 minutes

### Scenario 3: Persistent Volume Issues

**Diagnosis:** PVC stuck in Pending, PV not binding

**Root Causes:**
- Storage class misconfiguration
- PV provisioning failure
- Capacity issues
- Wrong reclaim policy

**Recovery Steps:**

```bash
# 1. Check PVC status
kubectl get pvc -n quantumhpc
kubectl describe pvc <pvc-name>

# 2. Check PV status
kubectl get pv
kubectl describe pv <pv-name>

# 3. Check events
kubectl get events -n quantumhpc --sort-by='.lastTimestamp'

# 4. Common issues:

# a. PVC stuck in Pending
# Check storage class
kubectl get storageclass
kubectl describe storageclass <storageclass-name>

# Verify provisioner is running
kubectl get pods -n kube-system | grep provisioner

# b. PV not binding
# Check reclaim policy
kubectl get pv <pv-name> -o jsonpath='{.spec.persistentVolumeReclaimPolicy}'

# If set to Retain, manual cleanup required
kubectl delete pv <pv-name>

# c. Capacity issues
# Check node capacity
kubectl describe nodes | grep -A 5 "Allocated resources"

# Check available storage
kubectl get pv -o jsonpath='{.items[*].spec.capacity.storage}'

# 5. Force recreation of PVC/PV
# WARNING: This may cause data loss
kubectl delete pod <pod-name> -n quantumhpc
kubectl delete pvc <pvc-name> -n quantumhpc
kubectl delete pv <pv-name>

# Recreate from manifest
kubectl apply -f k8s/storage/<pvc>.yaml

# 6. For stateful sets:
# a. Delete stuck PVC
kubectl delete pvc <pvc-name> -n quantumhpc

# b. StatefulSet will automatically recreate PVC
kubectl get statefulset -n quantumhpc
```

**Expected Result:** PVCs bound within 10 minutes

### Scenario 4: Network Storage Connectivity

**Diagnosis:** Storage reachable but not mounting

**Root Causes:**
- Network issues
- Firewall rules
- DNS issues
- MTU problems

**Recovery Steps:**

```bash
# 1. Test network connectivity
# a. From pod
kubectl exec -it <pod-name> -n quantumhpc -- \
  ping <storage-ip>

# b. Test port
kubectl exec -it <pod-name> -n quantumhpc -- \
  nc -zv <storage-ip> 988

# 2. Check firewall rules
# AWS:
aws ec2 describe-security-groups \
  --group-ids <sg-id> \
  --query "SecurityGroups[0].IpPermissions"

# GCP:
gcloud compute firewall-rules describe <rule-name>

# 3. Add firewall rules if needed
# AWS:
aws ec2 authorize-security-group-ingress \
  --group-id <sg-id> \
  --protocol tcp \
  --port 988 \
  --source-group <node-sg-id>

# GCP:
gcloud compute firewall-rules create allow-filestore \
  --network=quantumhpc-network \
  --allow=tcp:988 \
  --source-ranges=<node-cidr>

# 4. Check DNS resolution
kubectl exec -it <pod-name> -n quantumhpc -- \
  nslookup <storage-dns-name>

# 5. If DNS issue, update /etc/hosts (temporary)
kubectl exec -it <pod-name> -n quantumhpc -- \
  sh -c "echo '<storage-ip> <storage-dns-name>' >> /etc/hosts"

# 6. For MTU issues:
kubectl edit daemonset cilium -n kube-system
# Set MTU to appropriate value
```

**Expected Result:** Storage accessible within 15 minutes

### Scenario 5: Storage Performance Degradation

**Diagnosis:** High I/O latency, slow jobs

**Root Causes:**
- Insufficient throughput
- Network congestion
- Storage tier limitations
- I/O pattern issues

**Recovery Steps:**

```bash
# 1. Measure I/O performance
kubectl exec -it <pod-name> -n quantumhpc -- \
  fio --name=random-write --ioengine=libaio --rw=randwrite --bs=4k --numjobs=1 --size=1G --runtime=60 --time_based --group_reporting --filename=/data/test-file

# 2. Check storage metrics
# AWS FSx:
aws fsx describe-file-systems \
  --region us-east-1 \
  --query "FileSystems[0].LustreConfiguration.PerUnitStorageThroughput"

# GCP Filestore:
gcloud filestore instances describe quantumhpc-filestore \
  --region us-central1 \
  --format="value(tier)"

# 3. Increase throughput
# AWS FSx:
aws fsx update-file-system \
  --file-system-id fs-xxxxxxxx \
  --lusture-configuration PerUnitStorageThroughput=250

# GCP Filestore:
# May need to upgrade to higher tier
gcloud filestore instances create quantumhpc-filestore-new \
  --region=us-central1 \
  --tier=BASIC_SSD \
  --file-share=name="quantumhpc",capacity=1TB

# 4. Optimize I/O patterns
# a. Increase stripe count for Lustre
kubectl exec -it <pod-name> -n quantumhpc -- \
  lfs setstripe --stripe-count 4 --stripe-size 1M /data

# b. Adjust I/O scheduler
kubectl exec -it <pod-name> -n quantumhpc -- \
  sh -c "echo 'deadline' > /sys/block/sdb/queue/scheduler"

# 5. Add caching layer
# Deploy cache overlay
kubectl apply -f k8s/storage/cache-deployment.yaml
```

**Expected Result:** I/O performance improved within 30 minutes

### Scenario 6: Complete Storage Failure

**Diagnosis:** All storage unavailable, complete data access failure

**When to Use:** Storage service completely down, no recovery possible

**Recovery Steps:**

```bash
# 1. Declare P1 incident
# Notify storage team immediately

# 2. Assess data loss potential
# What data was being written at time of failure?

# 3. If backup available:
# a. Provision new storage
aws fsx create-file-system \
  --file-system-type LUSTRE \
  --subnet-id <subnet-id> \
  --storage-capacity 1200

# b. Restore from backup
# Using S3 backup
aws s3 sync s3://quantumhpc-backups/data/ /fsx/data/

# or using snapshot
aws fsx create-file-system-from-backup \
  --file-system-id fs-xxxxxxxx \
  --backup-id backup-xxxxxxxx

# c. Update mount points
kubectl edit pv fsx-pv-<id>
# Update volumeHandle

# d. Restart pods
kubectl delete pods -l app=worker-node -n quantumhpc

# 4. If using DR region:
# a. Verify DR storage is available
gcloud filestore instances list --region us-west1

# b. Update DNS/connection strings
kubectl edit configmap quantum-storage-config -n quantumhpc
# Update storage endpoint to DR region

# c. Restart pods
kubectl rollout restart deployment -n quantumhpc
```

**Expected Result:** Storage restored within 60 minutes

---

## Verification

### Health Checks

```bash
# 1. Check PVCs are bound
kubectl get pvc -n quantumhpc

# 2. Check PVs are available
kubectl get pv

# 3. Check pods can mount volumes
kubectl get pods -n quantumhpc

# 4. Test I/O
kubectl exec -it <pod-name> -n quantumhpc -- \
  sh -c "echo 'test' > /data/test-file && cat /data/test-file"

# 5. Check storage capacity
kubectl exec -it <pod-name> -n quantumhpc -- df -h

# 6. Test performance
kubectl exec -it <pod-name> -n quantumhpc -- \
  dd if=/dev/zero of=/data/test bs=1M count=100 oflag=direct
```

### Smoke Tests

```bash
# Submit I/O intensive job
cat > /tmp/io-test.sbatch << 'EOF'
#!/bin/bash
#SBATCH --job-name=io-test
#SBATCH --nodes=1
#SBATCH --gpus=1
#SBATCH --time=00:10:00

# Write test
dd if=/dev/zero of=/data/test-write bs=1M count=1000

# Read test
dd if=/data/test-write of=/dev/null bs=1M

# Cleanup
rm /data/test-write

echo "I/O test passed"
EOF

quantum submit /tmp/io-test.sbatch

# Monitor job
quantum queue

# Check logs
quantum logs <job-id>
```

---

## Prevention

### Monitoring

```yaml
# Prometheus alerts
- alert: StorageCapacityHigh
  expr: kubelet_volume_stats_used_bytes / kubelet_volume_stats_capacity_bytes > 0.9
  for: 10m
  annotations:
    summary: "Storage capacity >90%"

- alert: StorageLatencyHigh
  expr: rate(storage_operation_duration_seconds[5m]) > 1.0
  for: 5m
  annotations:
    summary: "Storage latency high"

- alert: StorageIOErrors
  expr: rate(storage_io_errors_total[5m]) > 0.01
  for: 5m
  annotations:
    summary: "Storage I/O errors detected"
```

### Regular Maintenance

```bash
# Weekly: Check storage capacity
kubectl exec -it <pod-name> -n quantumhpc -- df -h

# Monthly: Review storage performance
kubectl exec -it <pod-name> -n quantumhpc -- \
  fio --name=random-rw --ioengine=libaio --rw=randrw --bs=4k --numjobs=4 --size=1G --runtime=60

# Quarterly: Test storage failover
./scripts/dr/test-storage-failover.sh
```

### Capacity Planning

```bash
# Monitor storage growth
# Current: 1TB
# Growth rate: 10% per month
# Recommended: Plan for 2TB in 6 months

# Monitor I/O patterns
# Current throughput: 1GB/s
# Peak: 2GB/s
# Recommended: Provision for 3GB/s (50% buffer)
```

---

## Related Documentation

- [DISASTER-RECOVERY.md](../DISASTER-RECOVERY.md) - Overall DR procedures
- [cluster-failure.md](cluster-failure.md) - Kubernetes cluster recovery
- [database-failure.md](database-failure.md) - Database recovery

---

**Last Updated:** 2025-02-05
**Maintained By:** Storage Team
