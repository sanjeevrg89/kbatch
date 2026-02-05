# Network Failure Runbook

## Overview

This runbook covers recovery procedures for network-related failures including connectivity issues, DNS problems, and VPC issues.

**Severity:** P1 - High
**RTO:** 30 minutes
**RPO:** N/A (network is stateless)

---

## Detection

### Symptoms

- Intermittent connection failures
- High latency
- DNS resolution failures
- Pods cannot communicate
- Load balancer issues
- Network policy blocking traffic

### Monitoring Alerts

```
ALERT NetworkConnectivityLost
  IF probe_success{job="blackbox"} == 0
  FOR 5m

ALERT DNSResolutionFailure
  IF dns_lookup_failures_total > 100
  FOR 5m

ALERT NetworkLatencyHigh
  IF network_latency_seconds > 1.0
  FOR 5m

ALERT PodNetworkErrors
  IF rate(container_network_transmit_errors_total[5m]) > 10
  FOR 5m
```

---

## Initial Assessment

### Step 1: Identify Network Scope

```bash
# 1. Check if it's pod-to-pod
kubectl run test-pod-1 --image=busybox --restart=Never -it --rm -- \
  ping -c 3 <other-pod-ip>

# 2. Check if it's pod-to-service
kubectl run test-pod-2 --image=busybox --restart=Never -it --rm -- \
  wget -O- http://quantum-api.quantumhpc.svc.cluster.local:8080/health

# 3. Check if it's pod-to-external
kubectl run test-pod-3 --image=busybox --restart=Never -it --rm -- \
  ping -c 3 8.8.8.8

# 4. Check if it's external-to-pod
# From outside cluster:
curl https://api.quantumhpc.io/health
```

### Step 2: Check Network Components

```bash
# 1. Check CNI status
kubectl get pods -n kube-system | grep cilium

# 2. Check DNS
kubectl get pods -n kube-system | grep coreDNS
kubectl get svc -n kube-system kube-dns

# 3. Check load balancers
kubectl get svc -A | grep LoadBalancer

# 4. Check network policies
kubectl get networkpolicies -A
```

### Step 3: Check Cloud Networking

```bash
# AWS
aws ec2 describe-vpcs
aws ec2 describe-subnets
aws ec2 describe-route-tables
aws ec2 describe-internet-gateways

# GCP
gcloud compute networks list
gcloud compute subnets list
gcloud compute routes list

# Azure
az network vnet list
az network subnet list
az network route-table list
```

---

## Recovery Procedures

### Scenario 1: Pod-to-Pod Communication Failure

**Diagnosis:** Pods cannot communicate with each other

**Root Causes:**
- CNI plugin failure
- Network policies blocking
- Node network issues
- Overlay network problems

**Recovery Steps:**

```bash
# 1. Verify CNI is running
kubectl get pods -n kube-system | grep cilium

# 2. Check CNI logs
kubectl logs -n kube-system -l k8s-app=cilium --tail=100

# 3. Test pod-to-pod connectivity
# Get pod IPs
POD1_IP=$(kubectl get pod <pod1-name> -n quantumhpc -o jsonpath='{.status.podIP}')
POD2_IP=$(kubectl get pod <pod2-name> -n quantumhpc -o jsonpath='{.status.podIP}')

# Test from pod1
kubectl exec -it <pod1-name> -n quantumhpc -- ping -c 3 $POD2_IP

# 4. Check network policies
kubectl get networkpolicies -n quantumhpc
kubectl describe networkpolicy <policy-name> -n quantumhpc

# 5. If network policy blocking, fix or delete
kubectl delete networkpolicy <policy-name> -n quantumhpc

# 6. If CNI issue, restart CNI pods
kubectl delete pods -n kube-system -l k8s-app=cilium

# 7. If overlay issue, restart kubelet on affected nodes
ssh <node-name>
sudo systemctl restart kubelet

# 8. Verify CNI configuration
kubectl get configmap -n kube-system cilium-config -o yaml
```

**Expected Result:** Pods can communicate within 15 minutes

### Scenario 2: DNS Resolution Failures

**Diagnosis:** DNS not resolving, service names not working

**Root Causes:**
- CoreDNS pods down
- DNS configuration issues
- Network plugin issues
- Upstream DNS problems

**Recovery Steps:**

```bash
# 1. Check CoreDNS pods
kubectl get pods -n kube-system -l k8s-app=kube-dns

# 2. Check CoreDNS logs
kubectl logs -n kube-system -l k8s-app=kube-dns --tail=100

# 3. Test DNS resolution
kubectl run test-dns --image=busybox --restart=Never -it --rm -- \
  nslookup kubernetes.default.svc.cluster.local

# 4. Check DNS service
kubectl get svc kube-dns -n kube-system
kubectl describe svc kube-dns -n kube-system

# 5. Check DNS configuration
kubectl get configmap coredns -n kube-system -o yaml

# 6. If CoreDNS pods are crash-looping:
# a. Check logs for errors
kubectl logs -n kube-system -l k8s-app=kube-dns --previous

# b. Check for configuration errors
kubectl get configmap coredns -n kube-system -o yaml

# c. Restart CoreDNS
kubectl rollout restart deployment/coredns -n kube-system

# 7. If DNS service issues:
# a. Check service endpoints
kubectl get endpoints kube-dns -n kube-system

# b. If no endpoints, delete and recreate service
kubectl delete svc kube-dns -n kube-system
kubectl apply -f k8s/coredns-service.yaml

# 8. If upstream DNS issue:
# a. Check /etc/resolv.conf on nodes
cat /etc/resolv.conf

# b. Update CoreDNS configuration
kubectl edit configmap coredns -n kube-system
# Add forward to different upstream
# forward . 8.8.8.8 8.8.4.4

# 9. Increase CoreDNS replicas if under load
kubectl scale deployment/coredns -n kube-system --replicas=3
```

**Expected Result:** DNS resolving within 10 minutes

### Scenario 3: Service-to-External Network Failure

**Diagnosis:** Pods cannot reach external services/internet

**Root Causes:**
- Internet gateway issues
- NAT gateway problems
- Firewall rules
- Route table issues

**Recovery Steps:**

```bash
# 1. Test external connectivity
kubectl run test-ext --image=busybox --restart=Never -it --rm -- \
  ping -c 3 8.8.8.8

kubectl run test-ext --image=busybox --restart=Never -it --rm -- \
  wget -O- http://example.com

# 2. Check if nodes can reach external
ssh <node-name>
ping -c 3 8.8.8.8
curl http://example.com

# 3. Check cloud networking components

# AWS:
# a. Check internet gateway
aws ec2 describe-internet-gateways

# b. Check NAT gateways
aws ec2 describe-nat-gateways

# c. Check route tables
aws ec2 describe-route-tables \
  --filters "Name=vpc-id,Values=<vpc-id>"

# d. Add missing route if needed
aws ec2 create-route \
  --route-table-id <rtb-id> \
  --destination-cidr-block 0.0.0.0/0 \
  --gateway-id <igw-id>

# GCP:
# a. Check NAT configuration
gcloud compute routers list
gcloud compute routers nats list

# b. Check routes
gcloud compute routes list \
  --filter="destRange=0.0.0.0/0"

# c. Create NAT if missing
gcloud compute routers nats create quantumhpc-nat \
  --router=quantumhpc-router \
  --router-region=us-central1 \
  --nat-all-subnet-ip-ranges \
  --auto-allocate-nat-external-ips

# Azure:
# a. Check NAT gateway
az network nat gateway list

# b. Check routes
az network route-table list

# 4. Check firewall rules
# AWS:
aws ec2 describe-security-groups \
  --group-ids <sg-id> \
  --query "SecurityGroups[0].IpPermissionsEgress"

# GCP:
gcloud compute firewall-rules list

# 5. Add egress rules if needed
# AWS:
aws ec2 authorize-security-group-egress \
  --group-id <sg-id> \
  --protocol all \
  --cidr 0.0.0.0/0

# GCP:
gcloud compute firewall-rules create allow-all-egress \
  --network=quantumhpc-network \
  --direction=EGRESS \
  --action=ALLOW \
  --rules=all \
  --destination-ranges=0.0.0.0/0
```

**Expected Result:** External connectivity within 20 minutes

### Scenario 4: Load Balancer Issues

**Diagnosis:** External traffic not reaching services

**Root Causes:**
- Load balancer misconfigured
- Health check failures
- Target group issues
- SSL certificate problems

**Recovery Steps:**

```bash
# 1. Check load balancer status
kubectl get svc -n quantumhpc
kubectl describe svc quantum-api -n quantumhpc

# 2. Check load balancer in cloud console
# AWS:
aws elbv2 describe-load-balancers \
  --query "LoadBalancers[?DNSName=='api.quantumhpc.io']"

# GCP:
gcloud compute target-pools list
gcloud compute forwarding-rules list

# Azure:
az network lb list

# 3. Check health checks
# AWS:
aws elbv2 describe-target-health \
  --target-group-arn <tg-arn>

# GCP:
gcloud compute health-checks list

# 4. If health checks failing:
# a. Check if service is listening
kubectl get endpoints quantum-api -n quantumhpc

# b. Check pod health
kubectl get pods -n quantumhpc -l app=api-server

# c. Test service endpoint
kubectl exec -it <pod-name> -n quantumhpc -- \
  curl http://quantum-api.quantumhpc.svc.cluster.local:8080/health

# 5. If load balancer is misconfigured:
# a. Delete and recreate service
kubectl delete svc quantum-api -n quantumhpc
kubectl apply -f k8s/services/api-server.yaml

# b. Or patch service
kubectl patch svc quantum-api -n quantumhpc -p '{"spec":{"type":"LoadBalancer"}}'

# 6. If SSL certificate issue:
# a. Check certificate
aws acm list-certificates

# b. Update certificate on load balancer
aws elbv2 add-listener-certificates \
  --load-balancer-arn <lb-arn> \
  --listener-arn <listener-arn> \
  --certificates CertificateArn=<cert-arn>
```

**Expected Result:** Load balancer working within 15 minutes

### Scenario 5: Network Partition

**Diagnosis:** Cluster split into network partitions, partial connectivity

**Root Causes:**
- VPC peering issues
- Transit gateway problems
- Availability zone network issues
- Cloud provider network issues

**Recovery Steps:**

```bash
# 1. Identify scope of partition
# Check which nodes can communicate
for node in $(kubectl get nodes -o name); do
  echo "Testing $node"
  kubectl debug -it $node --image=busybox -- ping -c 3 kubernetes.default.svc.cluster.local
done

# 2. Check VPC connectivity
# AWS:
# a. Check VPC peering
aws ec2 describe-vpc-peering-connections

# b. Check transit gateway
aws ec2 describe-transit-gateway-attachments

# GCP:
# a. Check VPC peering
gcloud compute networks peerings list

# b. Check shared VPC
gcloud compute shared-vpc list-associated-projects

# 3. If VPC peering issue:
# a. Check peering status
aws ec2 describe-vpc-peering-connections \
  --query "VpcPeerings[?Status.Code!='active']"

# b. Accept peering request
aws ec2 accept-vpc-peering-connection \
  --vpc-peering-connection-id <pcx-id>

# 4. If AZ-specific issue:
# a. Identify affected AZ
aws ec2 describe-availability-zones \
  --query "AvailabilityZones[?State=='available']"

# b. Evacuate nodes in affected AZ
kubectl cordon <node-name>
kubectl drain <node-name> --ignore-daemonsets --delete-emptydir-data

# 5. If transit gateway issue:
# a. Check route tables
aws ec2 describe-route-tables \
  --filters "Name=vpc-id,Values=<vpc-id>"

# b. Add static route if needed
aws ec2 create-route \
  --route-table-id <rtb-id> \
  --destination-cidr-block <destination-cidr> \
  --transit-gateway-id <tgw-id>

# 6. If cloud provider issue:
# a. Check status page
# https://status.aws.amazon.com/
# https://status.cloud.google.com/
# https://status.azure.com/

# b. Wait for cloud provider to resolve
# c. Or failover to different region/AZ
```

**Expected Result:** Network partition resolved within 30 minutes

### Scenario 6: Network Policy Blocking

**Diagnosis:** Legitimate traffic blocked by network policies

**Root Causes:**
- Overly restrictive policies
- Missing allow rules
- Policy conflicts

**Recovery Steps:**

```bash
# 1. List all network policies
kubectl get networkpolicies -A

# 2. Check specific namespace
kubectl get networkpolicies -n quantumhpc
kubectl describe networkpolicy -n quantumhpc

# 3. Test connectivity with policies
kubectl run test-netpol --image=busybox --restart=Never -it --rm -- \
  wget -O- http://quantum-api.quantumhpc.svc.cluster.local:8080/health

# 4. Identify blocking policy
kubectl get networkpolicies -n quantumhpc -o yaml

# 5. Temporarily delete policy
kubectl delete networkpolicy <policy-name> -n quantumhpc

# 6. Test connectivity again
# If works, policy was the issue

# 7. Fix policy and recreate
cat > /tmp/fixed-policy.yaml << 'EOF'
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: quantumhpc-policy
  namespace: quantumhpc
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          name: quantumhpc
    ports:
    - protocol: TCP
      port: 8080
  egress:
  - to:
    - namespaceSelector: {}
    ports:
    - protocol: TCP
      port: 53
  - to:
    - namespaceSelector: {}
    ports:
    - protocol: UDP
      port: 53
EOF

kubectl apply -f /tmp/fixed-policy.yaml

# 8. Verify with kubectl auth can-i
kubectl auth can-i get pods --as=system:anonymous -n quantumhpc
```

**Expected Result:** Traffic flowing within 10 minutes

---

## Verification

### Health Checks

```bash
# 1. Check pod-to-pod
kubectl run test-1 --image=busybox --restart=Never -it --rm -- \
  ping -c 3 <other-pod-ip>

# 2. Check DNS
kubectl run test-2 --image=busybox --restart=Never -it --rm -- \
  nslookup kubernetes.default.svc.cluster.local

# 3. Check service connectivity
kubectl run test-3 --image=busybox --restart=Never -it --rm -- \
  wget -O- http://quantum-api.quantumhpc.svc.cluster.local:8080/health

# 4. Check external connectivity
kubectl run test-4 --image=busybox --restart=Never -it --rm -- \
  wget -O- http://example.com

# 5. Check load balancer
curl https://api.quantumhpc.io/health

# 6. Check network policies
kubectl get networkpolicies -A
```

### Smoke Tests

```bash
# Submit test job that uses network
cat > /tmp/network-test.sbatch << 'EOF'
#!/bin/bash
#SBATCH --job-name=network-test
#SBATCH --nodes=1
#SBATCH --gpus=1
#SBATCH --time=00:05:00

# Test DNS
nslookup google.com

# Test external download
curl -O https://example.com

# Test internal communication
curl http://quantum-api.quantumhpc.svc.cluster.local:8080/health

echo "Network test passed"
EOF

quantum submit /tmp/network-test.sbatch
quantum logs <job-id>
```

---

## Prevention

### Monitoring

```yaml
# Prometheus alerts
- alert: NetworkConnectivityLost
  expr: probe_success{job="blackbox"} == 0
  for: 5m
  annotations:
    summary: "Network connectivity lost"

- alert: DNSResolutionFailure
  expr: rate(dns_lookup_failures_total[5m]) > 10
  for: 5m
  annotations:
    summary: "DNS resolution failures high"

- alert: NetworkLatencyHigh
  expr: network_latency_seconds > 0.5
  for: 10m
  annotations:
    summary: "Network latency high"
```

### Network Design Best Practices

```yaml
# 1. Use multiple AZs for high availability
# 2. Implement network policies carefully
# 3. Monitor network metrics
# 4. Test failover regularly
# 5. Use appropriate load balancer types
```

### Regular Testing

```bash
# Weekly: Network connectivity test
./scripts/monitoring/test-network-connectivity.sh

# Monthly: DNS resolution test
./scripts/monitoring/test-dns.sh

# Quarterly: Network failover test
./scripts/dr/test-network-failover.sh
```

---

## Related Documentation

- [DISASTER-RECOVERY.md](../DISASTER-RECOVERY.md) - Overall DR procedures
- [cluster-failure.md](cluster-failure.md) - Kubernetes cluster recovery
- [scheduler-failure.md](scheduler-failure.md) - Scheduler recovery

---

**Last Updated:** 2025-02-05
**Maintained By:** Network Team
