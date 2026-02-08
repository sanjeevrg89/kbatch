# QuantumHPC Helm Chart

Production-ready Helm chart for deploying QuantumHPC on Kubernetes.

## Prerequisites

- Kubernetes 1.28+
- Helm 3.0+
- kubectl configured

## Installation

### Add the QuantumHPC Helm Repository (Coming Soon)

```bash
helm repo add quantumhpc https://charts.quantumhpc.io
helm repo update
```

### Install from Local Directory

```bash
# Install QuantumHPC with default configuration
helm install quantumhpc ./deployments/helm/quantumhpc \
  --namespace quantumhpc-system \
  --create-namespace

# Install with custom values
helm install quantumhpc ./deployments/helm/quantumhpc \
  --namespace quantumhpc-system \
  --create-namespace \
  --values custom-values.yaml

# Install with Volcano scheduler
helm install quantumhpc ./deployments/helm/quantumhpc \
  --namespace quantumhpc-system \
  --create-namespace \
  --set volcano.enabled=true

# Install with Kueue for job queueing
helm install quantumhpc ./deployments/helm/quantumhpc \
  --namespace quantumhpc-system \
  --create-namespace \
  --set kueue.enabled=true
```

### Upgrade

```bash
helm upgrade quantumhpc ./deployments/helm/quantumhpc \
  --namespace quantumhpc-system \
  --values custom-values.yaml
```

### Uninstall

```bash
helm uninstall quantumhpc -n quantumhpc-system
```

## Configuration

### Global Settings

| Parameter | Description | Default |
|-----------|-------------|---------|
| `global.imageRegistry` | Global image registry | `ghcr.io/quantum/quantumhpc` |
| `global.imagePullPolicy` | Global image pull policy | `IfNotPresent` |
| `global.labels` | Global labels for all resources | `{}` |

### Controller

| Parameter | Description | Default |
|-----------|-------------|---------|
| `controller.enabled` | Enable controller | `true` |
| `controller.replicas` | Number of replicas | `2` |
| `controller.resources` | Resource requests/limits | See values.yaml |
| `controller.nodeSelector` | Node selector | `{}` |
| `controller.tolerations` | Tolerations | `[]` |

### API Server

| Parameter | Description | Default |
|-----------|-------------|---------|
| `apiServer.enabled` | Enable API server | `true` |
| `apiServer.replicas` | Number of replicas | `2` |
| `apiServer.service.type` | Service type | `ClusterIP` |
| `apiServer.ingress.enabled` | Enable ingress | `false` |
| `apiServer.auth.jwt.enabled` | Enable JWT auth | `true` |

### Cloud Providers

Configure cloud providers for multi-cloud orchestration:

```yaml
cloudProviders:
  aws:
    enabled: true
    region: us-west-2
  azure:
    enabled: true
  gcp:
    enabled: true
```

### Monitoring

| Parameter | Description | Default |
|-----------|-------------|---------|
| `monitoring.enabled` | Enable monitoring | `true` |
| `monitoring.serviceMonitor.enabled` | Enable ServiceMonitor | `true` |
| `monitoring.prometheusRules.enabled` | Enable PrometheusRules | `true` |
| `monitoring.grafanaDashboards.enabled` | Enable Grafana dashboards | `true` |

### SLA Monitoring

```yaml
sla:
  enabled: true
  slos:
    - name: job-submission-latency
      target: 100
      threshold: 500
    - name: job-success-rate
      target: 99.9
      threshold: 99.0
```

## Production Deployment

### High Availability Configuration

```yaml
# production-values.yaml
controller:
  replicas: 3

podDisruptionBudget:
  enabled: true
  minAvailable: 2

# Enable monitoring
monitoring:
  enabled: true

# Enable audit logging
audit:
  enabled: true
  hashChain:
    enabled: true

# Enable SLA monitoring
sla:
  enabled: true
```

### Multi-Cloud Setup

```yaml
# multi-cloud-values.yaml
cloudProviders:
  aws:
    enabled: true
    region: us-west-2
  azure:
    enabled: true
  gcp:
    enabled: true

scheduler:
  registry:
    defaultScheduler: volcano

  routing:
    gangScheduling:
      enabled: true
      scheduler: volcano
```

## Troubleshooting

### Check Controller Logs

```bash
kubectl logs -n quantumhpc-system -l app.kubernetes.io/component=controller -f
```

### Check API Server Logs

```bash
kubectl logs -n quantumhpc-system -l app.kubernetes.io/component=api-server -f
```

### Verify CRDs

```bash
kubectl get crds | grep quantumhpc
```

### Check Custom Resources

```bash
kubectl get jobs -n quantumhpc-system
kubectl get schedulers -n quantumhpc-system
```

## Development

### Build the Chart

```bash
cd deployments/helm/quantumhpc
helm dependency update
helm lint
```

### Test the Chart

```bash
helm template quantumhpc . --namespace quantumhpc-system --debug
```

### Install to Kind Cluster

```bash
kind create cluster --name quantumhpc-test
helm install quantumhpc . --namespace quantumhpc-system --create-namespace
```

## Support

- **Documentation**: https://docs.quantumhpc.io
- **GitHub**: https://github.com/quantum/quantumhpc
- **Discord**: https://discord.gg/quantumhpc
- **Email**: support@quantumhpc.io
