# Taksha Helm Chart Installation Guide

Quick guide for deploying Taksha to Kubernetes using Helm.

## Prerequisites

- Kubernetes cluster (1.19+)
- Helm 3.2.0+
- kubectl configured to access your cluster

## Quick Start

### 1. Install from local chart

```bash
cd deploy/helm/taksha
helm install taksha . --namespace taksha --create-namespace
```

### 2. Verify installation

```bash
kubectl get pods -n taksha
kubectl get svc -n taksha
```

### 3. Access Taksha

```bash
kubectl port-forward -n taksha svc/taksha 8080:8080
```

Then test:

```bash
curl http://localhost:8080/health
```

## Installation Options

### Development (minimal resources)

```bash
helm install taksha . \
  --namespace taksha \
  --create-namespace \
  --set resources.requests.cpu=50m \
  --set resources.requests.memory=64Mi \
  --set resources.limits.cpu=200m \
  --set resources.limits.memory=256Mi
```

### Production (with ingress and autoscaling)

```bash
helm install taksha . \
  --namespace taksha \
  --create-namespace \
  --set replicaCount=3 \
  --set autoscaling.enabled=true \
  --set autoscaling.minReplicas=3 \
  --set autoscaling.maxReplicas=10 \
  --set ingress.enabled=true \
  --set ingress.className=nginx \
  --set ingress.hosts[0].host=taksha.example.com \
  --set ingress.hosts[0].paths[0].path=/ \
  --set ingress.hosts[0].paths[0].pathType=Prefix
```

### With specific image version

```bash
helm install taksha . \
  --namespace taksha \
  --create-namespace \
  --set image.tag=v1.2.3
```

### Without RBAC (read-only mode)

```bash
helm install taksha . \
  --namespace taksha \
  --create-namespace \
  --set rbac.create=false
```

Note: The `/api/v1/apply` endpoint will not work without RBAC.

## Upgrading

```bash
helm upgrade taksha . --namespace taksha
```

### Upgrade with new values

```bash
helm upgrade taksha . \
  --namespace taksha \
  --set replicaCount=5 \
  --set resources.limits.memory=1Gi
```

## Uninstalling

```bash
helm uninstall taksha --namespace taksha
kubectl delete namespace taksha
```

## Testing

### Dry-run installation

```bash
helm install taksha . --dry-run --debug
```

### Template rendering

```bash
helm template taksha . > rendered.yaml
```

### Lint chart

```bash
helm lint .
```

## Accessing Taksha API

### Via port-forward (development)

```bash
kubectl port-forward -n taksha svc/taksha 8080:8080
```

### Via LoadBalancer (cloud)

```bash
helm upgrade taksha . \
  --namespace taksha \
  --set service.type=LoadBalancer

# Get external IP
kubectl get svc -n taksha taksha -o jsonpath='{.status.loadBalancer.ingress[0].ip}'
```

### Via Ingress (production)

```bash
helm upgrade taksha . \
  --namespace taksha \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=taksha.example.com

# Access at https://taksha.example.com
```

## Example API Calls

### Health check

```bash
curl http://localhost:8080/health
```

### Translate Slurm to PyTorchJob

```bash
curl -X POST http://localhost:8080/api/v1/translate \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#!/bin/bash\n#SBATCH --nodes=4\n#SBATCH --gpus-per-node=8\npython train.py",
    "target": "pytorchjob"
  }' | jq .
```

### Intelligence report

```bash
curl -X POST http://localhost:8080/api/v1/intelligence \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#!/bin/bash\n#SBATCH --nodes=4\npython train.py"
  }' | jq .
```

## Troubleshooting

### Pods not starting

```bash
kubectl describe pod -n taksha -l app.kubernetes.io/name=taksha
kubectl logs -n taksha -l app.kubernetes.io/name=taksha
```

### Check Helm release status

```bash
helm status taksha -n taksha
helm get values taksha -n taksha
```

### View all resources

```bash
kubectl get all -n taksha
```

### RBAC issues

Verify RBAC is enabled:

```bash
kubectl get clusterrole taksha
kubectl get clusterrolebinding taksha
```

### Check if operators are installed

```bash
kubectl get crd | grep -E "pytorchjobs|rayjobs|tfjobs|mpijobs"
```

## Configuration Reference

See [README.md](taksha/README.md) for complete configuration options.

## Support

- Issues: https://github.com/lifeiscrazy/quantumhpc/issues
- Documentation: https://github.com/lifeiscrazy/quantumhpc/tree/main/docs
