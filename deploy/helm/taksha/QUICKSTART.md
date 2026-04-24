# Taksha Helm Chart - Quick Start

## 30-Second Install

```bash
cd deploy/helm/taksha
helm install taksha . --namespace taksha --create-namespace
kubectl port-forward -n taksha svc/taksha 8080:8080
curl http://localhost:8080/health
```

## Common Scenarios

### Local Development

```bash
helm install taksha . -f values-development.yaml -n taksha --create-namespace
```

### Production Deployment

```bash
# Edit values-production.yaml first (set your domain, image tag, etc.)
helm install taksha . -f values-production.yaml -n taksha --create-namespace
```

### With Custom Domain

```bash
helm install taksha . \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=taksha.yourdomain.com \
  -n taksha --create-namespace
```

### With Autoscaling

```bash
helm install taksha . \
  --set autoscaling.enabled=true \
  --set autoscaling.minReplicas=3 \
  --set autoscaling.maxReplicas=10 \
  -n taksha --create-namespace
```

### Specific Version

```bash
helm install taksha . \
  --set image.tag=v1.2.3 \
  -n taksha --create-namespace
```

## Verify Installation

```bash
# Check pods
kubectl get pods -n taksha

# Check service
kubectl get svc -n taksha

# View logs
kubectl logs -n taksha -l app.kubernetes.io/name=taksha -f

# Check all resources
kubectl get all -n taksha
```

## Test API

```bash
# Port-forward
kubectl port-forward -n taksha svc/taksha 8080:8080 &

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
helm upgrade taksha . -n taksha
```

## Uninstall

```bash
helm uninstall taksha -n taksha
kubectl delete namespace taksha
```

## Troubleshooting

**Pods not running?**
```bash
kubectl describe pod -n taksha -l app.kubernetes.io/name=taksha
```

**Check logs:**
```bash
kubectl logs -n taksha -l app.kubernetes.io/name=taksha --tail=100
```

**Helm status:**
```bash
helm status taksha -n taksha
helm get values taksha -n taksha
```

## Next Steps

- Full documentation: [README.md](README.md)
- Installation guide: [../INSTALL.md](../INSTALL.md)
- Configuration options: [values.yaml](values.yaml)
