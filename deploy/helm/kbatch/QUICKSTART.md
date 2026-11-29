# kbatch Helm Chart - Quick Start

## 30-Second Install

```bash
cd deploy/helm/kbatch
helm install kbatch . --namespace kbatch --create-namespace
kubectl port-forward -n kbatch svc/kbatch 8080:8080
curl http://localhost:8080/health
```

## Common Scenarios

### Local Development

```bash
helm install kbatch . -f values-development.yaml -n kbatch --create-namespace
```

### Production Deployment

```bash
# Edit values-production.yaml first (set your domain, image tag, etc.)
helm install kbatch . -f values-production.yaml -n kbatch --create-namespace
```

### With Custom Domain

```bash
helm install kbatch . \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=kbatch.yourdomain.com \
  -n kbatch --create-namespace
```

### With Autoscaling

```bash
helm install kbatch . \
  --set autoscaling.enabled=true \
  --set autoscaling.minReplicas=3 \
  --set autoscaling.maxReplicas=10 \
  -n kbatch --create-namespace
```

### Specific Version

```bash
helm install kbatch . \
  --set image.tag=v1.2.3 \
  -n kbatch --create-namespace
```

## Verify Installation

```bash
# Check pods
kubectl get pods -n kbatch

# Check service
kubectl get svc -n kbatch

# View logs
kubectl logs -n kbatch -l app.kubernetes.io/name=kbatch -f

# Check all resources
kubectl get all -n kbatch
```

## Test API

```bash
# Port-forward
kubectl port-forward -n kbatch svc/kbatch 8080:8080 &

# Health check
curl http://localhost:8080/health

# Translate example
curl -X POST http://localhost:8080/api/v1/translate \
  -H "Content-Type: application/json" \
  -d '{"script":"#SBATCH --nodes=2\npython train.py","target":"pytorchjob"}' \
  | jq .
```

## Upgrade

```bash
helm upgrade kbatch . -n kbatch
```

## Uninstall

```bash
helm uninstall kbatch -n kbatch
kubectl delete namespace kbatch
```

## Troubleshooting

**Pods not running?**
```bash
kubectl describe pod -n kbatch -l app.kubernetes.io/name=kbatch
```

**Check logs:**
```bash
kubectl logs -n kbatch -l app.kubernetes.io/name=kbatch --tail=100
```

**Helm status:**
```bash
helm status kbatch -n kbatch
helm get values kbatch -n kbatch
```

## Next Steps

- Full documentation: [README.md](README.md)
- Installation guide: [../INSTALL.md](../INSTALL.md)
- Configuration options: [values.yaml](values.yaml)
