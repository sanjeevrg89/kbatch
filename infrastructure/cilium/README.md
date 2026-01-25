# Cilium Cluster Mesh - Cross-Cloud Networking

Cilium Cluster Mesh enables pod-to-pod communication across AWS EKS and GCP GKE clusters with unified IP addressing.

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│  Management Cluster (EKS)                               │
│  CIDR: 10.0.0.0/16                                      │
│  - Pods: 10.0.128.0/17                                  │
│  - Services: 10.100.0.0/16                              │
└─────────────────────────────────────────────────────────┘
                      ↕ Cilium Mesh
    ┌─────────────────────────────────────────┐
    ↓                                         ↓
┌──────────────────────┐           ┌──────────────────────┐
│  AWS Worker (EKS)    │           │  GCP Worker (GKE)    │
│  CIDR: 10.1.0.0/16   │←─ Mesh ─→│  CIDR: 10.2.0.0/16   │
│  Pods: 10.1.128.0/17 │           │  Pods: 10.2.128.0/17 │
│  Services:10.101.0.0 │           │  Services:10.102.0.0 │
└──────────────────────┘           └──────────────────────┘
```

## Features

- **Cross-cloud pod-to-pod communication**: Pod in AWS (10.1.50.20) can talk to pod in GCP (10.2.75.30)
- **Global service discovery**: Services discoverable across clusters
- **Load balancing**: Global load balancing across clusters
- **Network policy**: Enforce policies across clouds
- **Encryption**: Automatic WireGuard encryption for cross-cloud traffic

## Prerequisites

- Management cluster deployed (EKS)
- AWS worker cluster deployed (EKS)
- GCP worker cluster deployed (GKE)
- VPN or direct connection between clouds (AWS VPC <-> GCP VPC)

## Installation

### 1. Install Cilium in Management Cluster

```bash
# Add Cilium Helm repo
helm repo add cilium https://helm.cilium.io/
helm repo update

# Install Cilium with Cluster Mesh enabled
helm install cilium cilium/cilium --version 1.16.7 \
  --namespace kube-system \
  --set cluster.name=management \
  --set cluster.id=1 \
  --set ipam.mode=kubernetes \
  --set ipam.operator.clusterPoolIPv4PodCIDRList="{10.0.128.0/17}" \
  --set tunnel=vxlan \
  --set clustermesh.useAPIServer=true \
  --set clustermesh.apiserver.service.type=LoadBalancer
```

### 2. Install Cilium in AWS Worker Cluster

```bash
# Switch context to AWS worker
kubectl config use-context aws-worker-1

# Install Cilium
helm install cilium cilium/cilium --version 1.16.7 \
  --namespace kube-system \
  --set cluster.name=aws-worker-1 \
  --set cluster.id=2 \
  --set ipam.mode=kubernetes \
  --set ipam.operator.clusterPoolIPv4PodCIDRList="{10.1.128.0/17}" \
  --set tunnel=vxlan \
  --set clustermesh.useAPIServer=true \
  --set clustermesh.apiserver.service.type=LoadBalancer
```

### 3. Install Cilium in GCP Worker Cluster

```bash
# Switch context to GCP worker
kubectl config use-context gcp-worker-1

# Install Cilium
helm install cilium cilium/cilium --version 1.16.7 \
  --namespace kube-system \
  --set cluster.name=gcp-worker-1 \
  --set cluster.id=3 \
  --set ipam.mode=kubernetes \
  --set ipam.operator.clusterPoolIPv4PodCIDRList="{10.2.128.0/17}" \
  --set tunnel=vxlan \
  --set clustermesh.useAPIServer=true \
  --set clustermesh.apiserver.service.type=LoadBalancer
```

### 4. Enable Cluster Mesh Connections

```bash
# Install Cilium CLI
curl -L --remote-name-all https://github.com/cilium/cilium-cli/releases/latest/download/cilium-linux-amd64.tar.gz
sudo tar xzvfC cilium-linux-amd64.tar.gz /usr/local/bin
rm cilium-linux-amd64.tar.gz

# Enable mesh between management and AWS worker
kubectl config use-context management
cilium clustermesh enable
cilium clustermesh connect --context management --destination-context aws-worker-1

# Enable mesh between management and GCP worker
cilium clustermesh connect --context management --destination-context gcp-worker-1

# Enable mesh between AWS and GCP workers (direct)
cilium clustermesh connect --context aws-worker-1 --destination-context gcp-worker-1
```

### 5. Verify Cluster Mesh

```bash
# Check mesh status
kubectl config use-context management
cilium clustermesh status

# Expected output:
# ✅ Cluster Connections:
#    - aws-worker-1: 5/5 connected
#    - gcp-worker-1: 5/5 connected
# ✅ Global Services: 0 shared
```

## Testing Cross-Cloud Connectivity

### Test 1: Simple Pod-to-Pod

```bash
# Deploy test pod in AWS
kubectl config use-context aws-worker-1
kubectl run test-aws --image=nicolaka/netshoot --command -- sleep 3600

# Deploy test pod in GCP
kubectl config use-context gcp-worker-1
kubectl run test-gcp --image=nicolaka/netshoot --command -- sleep 3600

# Get GCP pod IP
GCP_POD_IP=$(kubectl get pod test-gcp -o jsonpath='{.status.podIP}')

# Ping from AWS to GCP
kubectl config use-context aws-worker-1
kubectl exec -it test-aws -- ping $GCP_POD_IP

# Expected: Successful ping!
```

### Test 2: Global Service

```bash
# Deploy service in GCP
kubectl config use-context gcp-worker-1
kubectl create deployment nginx --image=nginx
kubectl expose deployment nginx --port=80 --type=ClusterIP
kubectl annotate service nginx io.cilium/global-service="true"

# Access from AWS
kubectl config use-context aws-worker-1
kubectl run test --rm -it --image=nicolaka/netshoot -- curl nginx.default.svc.clustermesh.local

# Expected: nginx welcome page
```

### Test 3: Distributed Ray Cluster

```yaml
# Ray cluster with head in AWS, workers in GCP
apiVersion: ray.io/v1
kind: RayCluster
metadata:
  name: cross-cloud-ray
spec:
  headGroupSpec:
    rayStartParams: {}
    template:
      spec:
        nodeSelector:
          quantum.io/cluster: aws-worker-1  # Head in AWS
        containers:
        - name: ray-head
          image: rayproject/ray:latest
          ports:
          - containerPort: 6379  # Redis
          - containerPort: 8265  # Dashboard
  workerGroupSpecs:
  - groupName: gpu-workers
    replicas: 10
    template:
      spec:
        nodeSelector:
          quantum.io/cluster: gcp-worker-1  # Workers in GCP (cheaper GPUs!)
        containers:
        - name: ray-worker
          image: rayproject/ray:latest
          resources:
            limits:
              nvidia.com/gpu: 8
```

With Cilium Cluster Mesh:
- Ray head (AWS) listens on 10.1.50.20:6379
- Ray workers (GCP) connect to 10.1.50.20:6379 directly
- No NAT, no overlay complexity - just works!

## Network Policies

Enforce policies across clouds:

```yaml
apiVersion: cilium.io/v2
kind: CiliumNetworkPolicy
metadata:
  name: cross-cloud-policy
spec:
  endpointSelector:
    matchLabels:
      app: ray-worker
  ingress:
  - fromEndpoints:
    - matchLabels:
        app: ray-head
    - matchExpressions:
      - key: io.cilium.k8s.policy.cluster
        operator: In
        values:
        - aws-worker-1  # Allow from AWS cluster
```

## Encryption

Enable WireGuard encryption for cross-cloud traffic:

```bash
# Enable on each cluster
helm upgrade cilium cilium/cilium \
  --reuse-values \
  --set encryption.enabled=true \
  --set encryption.type=wireguard
```

All cross-cloud traffic is now encrypted in transit.

## Troubleshooting

### Connectivity Issues

```bash
# Check Cilium status
kubectl -n kube-system exec -it ds/cilium -- cilium status

# Check connectivity to other clusters
kubectl -n kube-system exec -it ds/cilium -- cilium clustermesh status

# Check specific connection
kubectl -n kube-system exec -it ds/cilium -- cilium clustermesh vm status
```

### Service Discovery Not Working

```bash
# Verify global services
kubectl get svc --all-namespaces -o json | jq '.items[] | select(.metadata.annotations["io.cilium/global-service"]=="true")'

# Check CoreDNS config
kubectl -n kube-system get cm coredns -o yaml
```

### Performance Issues

```bash
# Check tunnel overhead (should be minimal with VXLAN)
kubectl -n kube-system exec -it ds/cilium -- cilium bpf tunnel list

# Monitor cross-cloud traffic
kubectl -n kube-system exec -it ds/cilium -- cilium monitor --type trace
```

## Cost Considerations

- **Data Transfer**: Cross-cloud traffic incurs egress fees
  - AWS → GCP: ~$0.02/GB
  - GCP → AWS: ~$0.01/GB
- **VPN/Direct Connect**: Reduces costs for high-volume
  - AWS Direct Connect + GCP Interconnect: ~$0.01/GB
- **Optimization**: Route compute-intensive tasks to same cloud when possible

## References

- [Cilium Cluster Mesh Docs](https://docs.cilium.io/en/stable/network/clustermesh/)
- [Multi-Cloud Networking Guide](https://isovalent.com/blog/post/multi-cloud-kubernetes/)
