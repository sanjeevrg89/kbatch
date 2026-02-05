# Kubernetes Cluster Failure Runbook

## Overview

This runbook covers recovery procedures when the Kubernetes control plane or worker nodes fail.

**Severity:** P0 - Critical
**RTO:** 45 minutes
**RPO:** 5 minutes

---

## Detection

### Symptoms

- `kubectl` commands failing
- API server unavailable
- All nodes in NotReady state
- Pods stuck in Pending/Unknown state
- Cannot access cluster endpoints

### Monitoring Alerts

```
ALERT KubernetesAPIDown
  IF up{job="kubernetes-apiservers"} == 0
  FOR 5m

ALERT KubernetesNodesNotReady
  IF kube_node_status_condition{condition="Ready",status!="true"} > 0
  FOR 10m

ALERT KubernetesPodsStuck
  IF kube_pod_status_phase{phase="Pending"} > 50
  FOR 15m

ALERT EtcdClusterDown
  IF etcd_up == 0
  FOR 2m
```

---

## Initial Assessment

### Step 1: Check Cluster Status

```bash
# Check cluster info
kubectl cluster-info

# Check nodes
kubectl get nodes -o wide

# Check control plane pods
kubectl get pods -n kube-system

# Check API server endpoints
kubectl config view --minify
```

### Step 2: Determine Scope

```bash
# Is it the control plane or worker nodes?
kubectl get nodes -l node-role.kubernetes.io/control-plane
kubectl get nodes -l node-role.kubernetes.io/worker

# Is it network or compute?
ping kubernetes.default.svc.cluster.local

# Is it a single node or the cluster?
kubectl get nodes -o jsonpath='{.items[*].status.conditions}'
```

### Step 3: Check Cloud Provider

```bash
# AWS EKS
aws eks describe-cluster --name quantumhpc-prod --query "cluster.status"

# GCP GKE
gcloud container clusters describe quantumhpc-prod \
  --region us-central1 --format="value(status)"

# Azure AKS
az aks show --name quantumhpc-prod --resource-group quantumhpc-rg \
  --query "provisioningState"
```

---

## Recovery Procedures

### Scenario 1: Control Plane Unavailable

**Diagnosis:** API server not responding, cannot run kubectl commands

**Root Causes:**
- Managed control plane outage
- etcd quorum lost
- Network connectivity issues
- Cloud provider issues

**Recovery Steps:**

```bash
# 1. Verify managed service status
# For EKS:
aws eks describe-cluster --name quantumhpc-prod

# For GKE:
gcloud container clusters describe quantumhpc-prod --region us-central1

# 2. Check cloud provider status page
# AWS: https://status.aws.amazon.com/
# GCP: https://status.cloud.google.com/
# Azure: https://status.azure.com/

# 3. If managed service is down:
# a. Open support ticket with cloud provider
# b. Estimated recovery time: 15-30 minutes
# c. Monitor status page

# 4. If partial outage (some control plane components down):
# a. Check which components are affected
kubectl get pods -n kube-system

# b. If etcd is affected, check cluster health
ETCDCTL_API=3 etcdctl \
  --endpoints=https://[ETCD_IP]:2379 \
  --cacert=/etc/kubernetes/pki/etcd/ca.crt \
  --cert=/etc/kubernetes/pki/etcd/server.crt \
  --key=/etc/kubernetes/pki/etcd/server.key \
  endpoint health

# c. If quorum is lost, restore from backup
./scripts/dr/restore-etcd.sh s3://quantumhpc-backups/etcd/latest.db

# 5. If network issue, check VPC configuration
# a. Verify VPC peering
# b. Check route tables
# c. Verify firewall rules

# 6. For self-managed clusters, restart control plane components
ssh control-plane-node
sudo systemctl restart kubelet
sudo systemctl restart containerd
```

**Expected Result:** API server responding within 30 minutes

### Scenario 2: Worker Nodes NotReady

**Diagnosis:** Nodes show NotReady status

**Root Causes:**
- Kubelet failure
- Container runtime issues
- Resource exhaustion
- Network problems
- Node hardware failure

**Recovery Steps:**

```bash
# 1. Identify affected nodes
kubectl get nodes -o wide

# 2. Check node status and conditions
kubectl describe node <node-name>

# 3. Check common issues:

# a. Kubelet not running
ssh <node-name>
sudo systemctl status kubelet
sudo journalctl -u kubelet -f

# b. Container runtime issues
sudo systemctl status containerd  # or docker
sudo crictl ps

# c. Disk pressure
df -h
sudo du -sh /var/lib/kubelet/*

# d. Memory pressure
free -h
top

# e. Network issues
ip addr show
ip route show

# 4. Fix common issues:

# a. Restart kubelet
ssh <node-name>
sudo systemctl restart kubelet

# b. Clear node condition if stuck
kubectl patch node <node-name> -p '{"spec":{"unschedulable":false}}'

# c. If node is permanently broken, cordon and drain
kubectl cordon <node-name>
kubectl drain <node-name> --ignore-daemonsets --delete-emptydir-data

# d. Delete problematic node (if using auto-scaling)
kubectl delete node <node-name>

# 5. Monitor node rejoining
kubectl get nodes -w
```

**Expected Result:** Nodes become Ready within 10 minutes

### Scenario 3: All Pods Pending

**Diagnosis:** Pods stuck in Pending state

**Root Causes:**
- No available nodes
- Insufficient resources
- Taints/Tolerations mismatch
- Scheduler failure
- Storage issues

**Recovery Steps:**

```bash
# 1. Check why pods are pending
kubectl get pods -n quantumhpc
kubectl describe pod <pod-name> | grep -A 20 "Events:"

# 2. Common issues:

# a. No nodes available
kubectl get nodes
kubectl top nodes

# Solution: Scale up node pool
# For EKS:
aws eks update-nodegroup-config \
  --cluster-name quantumhpc-prod \
  --nodegroup-name gpu-nodes \
  --scaling-config desiredSize=10

# For GKE:
gcloud container clusters resize quantumhpc-prod \
  --node-pool gpu-pool \
  --num-nodes 10 \
  --region us-central1

# b. Insufficient resources
kubectl describe nodes | grep -A 5 "Allocated resources"

# Solution: Add nodes or increase node size
# See above scaling commands

# c. Taints/Tolerations
kubectl describe node <node-name> | grep -A 10 "Taints"

# Solution: Remove taints or add tolerations
kubectl taint nodes <node-name> key=value:NoSchedule-

# d. PVC pending
kubectl get pvc -n quantumhpc
kubectl describe pvc <pvc-name>

# Solution: Fix storage class or provision storage
kubectl get storageclass
# Check PV provisioning

# 3. If Karpenter is not provisioning:
kubectl get pods -n karpenter
kubectl logs -n karpenter deployment/karpenter

# Check logs for errors
kubectl logs -n karpenter deployment/karpenter --tail=100 | grep -i error

# Restart Karpenter if needed
kubectl rollout restart deployment/karpenter -n karpenter
```

**Expected Result:** Pods start scheduling within 15 minutes

### Scenario 4: Network Partition

**Diagnosis:** Pods cannot communicate, DNS failures

**Root Causes:**
- CNI plugin failure
- VPC network issues
- Firewall rules
- Load balancer issues

**Recovery Steps:**

```bash
# 1. Check CNI status (Cilium, Calico, etc.)
kubectl get pods -n kube-system | grep cilium

# 2. Check CNI logs
kubectl logs -n kube-system -l k8s-app=cilium

# 3. Test network connectivity
# a. DNS resolution
kubectl run -it --rm debug --image=busybox --restart=Never -- \
  nslookup kubernetes.default.svc.cluster.local

# b. Pod-to-pod communication
kubectl run -it --rm test-pod --image=busybox --restart=Never -- \
  ping <other-pod-ip>

# c. Service discovery
kubectl run -it --rm debug --image=busybox --restart=Never -- \
  wget -O- http://quantum-api.quantumhpc.svc.cluster.local:8080/health

# 4. If CNI is broken, restart CNI pods
kubectl delete pods -n kube-system -l k8s-app=cilium

# 5. Check VPC networking (cloud-specific)
# AWS:
aws ec2 describe-route-tables
aws ec2 describe-security-groups

# GCP:
gcloud compute routes list
gcloud compute firewall-rules list

# 6. If load balancer is down:
kubectl get svc -n quantumhpc
kubectl describe svc quantum-api

# Recreate load balancer if needed
kubectl delete svc quantum-api -n quantumhpc
kubectl apply -f k8s/services/api-server.yaml
```

**Expected Result:** Network connectivity restored within 20 minutes

### Scenario 5: Storage Issues

**Diagnosis:** PVCs not binding, pods crash with volume errors

**Root Causes:**
- Storage class misconfiguration
- PV provisioning failure
- FSx/Filestore issues
- Network storage connectivity

**Recovery Steps:**

```bash
# 1. Check PVC status
kubectl get pvc -n quantumhpc
kubectl describe pvc <pvc-name>

# 2. Check PV status
kubectl get pv
kubectl describe pv <pv-name>

# 3. Check storage class
kubectl get storageclass
kubectl describe storageclass <storageclass-name>

# 4. For dynamic provisioning issues:
# a. Check provisioner logs
kubectl logs -n kube-system -l app=csi-provisioner

# b. Verify cloud storage service
# AWS EBS:
aws ec2 describe-volumes

# GCP PD:
gcloud compute disks list

# Azure Disk:
az disk list

# 5. For FSx/Filestore issues:
# AWS FSx:
aws fsx describe-file-systems --region us-east-1

# GCP Filestore:
gcloud filestore instances list --region us-central1

# 6. Remount or recreate storage:
# a. Delete PVC and PV (data loss risk!)
kubectl delete pod <pod-name> -n quantumhpc
kubectl delete pvc <pvc-name> -n quantumhpc

# b. Recreate PVC
kubectl apply -f k8s/storage/<pvc>.yaml

# 7. For read-only issues, check mount options
kubectl get pod <pod-name> -n quantumhpc -o yaml | grep -A 10 volumeMounts
```

**Expected Result:** PVCs bound and pods running within 15 minutes

### Scenario 6: Complete Cluster Recovery

**Diagnosis:** Entire cluster needs to be rebuilt

**When to Use:**
- Catastrophic failure
- Region outage
- Complete control plane loss

**Recovery Steps:**

```bash
# 1. Assess if cluster can be recovered
# If yes, try recovery first
# If no, proceed with full rebuild

# 2. If rebuilding cluster:

# a. Create new cluster (using existing infrastructure)
cd infrastructure/production/gke
terraform apply

# or
cd infrastructure/production/eks
terraform apply

# b. Install core components
./scripts/install-cni.sh
./scripts/install-storage-class.sh
./scripts/install-metrics-server.sh

# c. Restore Kubernetes resources
velero restore create --from-backup daily-backup-$(date +%Y%m%d)

# d. Verify restoration
kubectl get all -n quantumhpc

# e. Update DNS to point to new cluster
./scripts/dr/failover-dns.sh <new-cluster-region>

# 3. If using DR region:
# a. Verify DR cluster is healthy
kubectl config use-context dr-region
kubectl get nodes

# b. Scale up services
kubectl scale deployment/quantum-api -n quantumhpc --replicas=5
kubectl scale deployment/quantum-controller -n quantumhpc --replicas=2

# c. Update DNS
./scripts/dr/failover-dns.sh dr-region
```

**Expected Result:** New cluster operational within 60 minutes

---

## Verification

### Health Checks

```bash
# 1. Check control plane
kubectl cluster-info
kubectl get componentstatuses

# 2. Check nodes
kubectl get nodes
kubectl top nodes

# 3. Check system pods
kubectl get pods -n kube-system

# 4. Check application pods
kubectl get pods -n quantumhpc

# 5. Test DNS
kubectl run -it --rm debug --image=busybox --restart=Never -- \
  nslookup kubernetes.default.svc.cluster.local

# 6. Test API
kubectl run -it --rm debug --image=busybox --restart=Never -- \
  wget -O- http://quantum-api.quantumhpc.svc.cluster.local:8080/health
```

### Smoke Tests

```bash
# Submit test job
quantum submit test-job.sbatch

# Verify job runs
quantum queue

# Check logs
quantum logs <job-id>

# Verify GPU access
kubectl exec -it -n quantumhpc <gpu-pod> -- nvidia-smi
```

---

## Prevention

### Monitoring

```yaml
# Prometheus alerts
- alert: KubernetesNodesNotReady
  expr: kube_node_status_ready{condition="true"} == 0
  for: 10m
  annotations:
    summary: "Node NotReady"

- alert: KubernetesPodsStuckPending
  expr: kube_pod_status_phase{phase="Pending"} > 50
  for: 15m
  annotations:
    summary: "Too many Pending pods"

- alert: KubernetesAPIDown
  expr: up{job="apiserver"} == 0
  for: 5m
  annotations:
    summary: "API server down"
```

### Regular Maintenance

```bash
# Weekly: Check node health
kubectl get nodes
kubectl top nodes

# Monthly: Upgrade cluster (rolling)
gcloud container clusters upgrade quantumhpc-prod \
  --region us-central1 \
  --master-version latest \
  --node-pool gpu-pool

# Quarterly: Test disaster recovery
./scripts/dr/quarterly-drill.sh
```

### Capacity Planning

```bash
# Monitor node utilization
kubectl top nodes

# Plan for growth
# Current: 100 nodes
# Peak: 80 nodes
# Recommended: 120 nodes (20% buffer)

# Monitor resource quotas
kubectl describe namespace quantumhpc
```

---

## Related Documentation

- [DISASTER-RECOVERY.md](../DISASTER-RECOVERY.md) - Overall DR procedures
- [scheduler-failure.md](scheduler-failure.md) - Scheduler recovery
- [network-failure.md](network-failure.md) - Network recovery

---

**Last Updated:** 2025-02-05
**Maintained By:** Infrastructure Team
