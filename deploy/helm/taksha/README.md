# Taksha Helm Chart

Deploy Taksha as a service on Kubernetes. Taksha exposes an HTTP API for translating HPC scheduler scripts (Slurm, PBS, LSF, etc.) to Kubernetes manifests with built-in intelligence for optimization, cost estimation, and security scanning.

## TL;DR

```bash
helm repo add taksha https://lifeiscrazy.github.io/quantumhpc
helm install taksha taksha/taksha
```

Or install from source:

```bash
cd deploy/helm/taksha
helm install taksha . --namespace taksha --create-namespace
```

## Prerequisites

- Kubernetes 1.19+
- Helm 3.2.0+
- (Optional) ML/batch operators installed:
  - [Kubeflow Training Operator](https://github.com/kubeflow/training-operator) for PyTorchJob, TFJob, MPIJob
  - [KubeRay](https://github.com/ray-project/kuberay) for RayJob
  - [Spark Operator](https://github.com/GoogleCloudPlatform/spark-on-k8s-operator) for SparkApplication
  - [KServe](https://kserve.github.io/website/) for InferenceService

## Installing the Chart

### Basic installation

```bash
helm install taksha taksha/taksha
```

### With custom values

```bash
helm install taksha taksha/taksha \
  --set image.tag=v1.2.3 \
  --set replicaCount=3 \
  --set resources.limits.memory=1Gi
```

### With ingress enabled

```bash
helm install taksha taksha/taksha \
  --set ingress.enabled=true \
  --set ingress.className=nginx \
  --set ingress.hosts[0].host=taksha.example.com \
  --set ingress.hosts[0].paths[0].path=/ \
  --set ingress.hosts[0].paths[0].pathType=Prefix
```

### Production deployment with TLS

```bash
helm install taksha taksha/taksha -f production-values.yaml
```

**production-values.yaml:**
```yaml
replicaCount: 3

image:
  tag: "v1.2.3"
  pullPolicy: Always

resources:
  limits:
    cpu: 1000m
    memory: 1Gi
  requests:
    cpu: 200m
    memory: 256Mi

autoscaling:
  enabled: true
  minReplicas: 3
  maxReplicas: 10
  targetCPUUtilizationPercentage: 70

ingress:
  enabled: true
  className: nginx
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
    nginx.ingress.kubernetes.io/ssl-redirect: "true"
    nginx.ingress.kubernetes.io/rate-limit: "100"
  hosts:
    - host: taksha.example.com
      paths:
        - path: /
          pathType: Prefix
  tls:
    - secretName: taksha-tls
      hosts:
        - taksha.example.com

rbac:
  create: true

affinity:
  podAntiAffinity:
    preferredDuringSchedulingIgnoredDuringExecution:
      - weight: 100
        podAffinityTerm:
          labelSelector:
            matchExpressions:
              - key: app.kubernetes.io/name
                operator: In
                values:
                  - taksha
          topologyKey: kubernetes.io/hostname
```

## Uninstalling the Chart

```bash
helm uninstall taksha
```

## Configuration

The following table lists the configurable parameters of the Taksha chart and their default values.

| Parameter | Description | Default |
|-----------|-------------|---------|
| `replicaCount` | Number of Taksha replicas | `1` |
| `image.repository` | Taksha image repository | `ghcr.io/lifeiscrazy/taksha` |
| `image.tag` | Taksha image tag | `latest` |
| `image.pullPolicy` | Image pull policy | `IfNotPresent` |
| `imagePullSecrets` | Image pull secrets | `[]` |
| `nameOverride` | Override chart name | `""` |
| `fullnameOverride` | Override full name | `""` |
| `serviceAccount.create` | Create service account | `true` |
| `serviceAccount.annotations` | Service account annotations | `{}` |
| `serviceAccount.name` | Service account name | `""` |
| `rbac.create` | Create RBAC resources | `true` |
| `rbac.rules` | RBAC rules for workload creation | See values.yaml |
| `podAnnotations` | Pod annotations | `{}` |
| `podLabels` | Pod labels | `{}` |
| `podSecurityContext` | Pod security context | See values.yaml |
| `securityContext` | Container security context | See values.yaml |
| `service.type` | Kubernetes service type | `ClusterIP` |
| `service.port` | Service port | `8080` |
| `service.targetPort` | Container port | `8080` |
| `service.annotations` | Service annotations | `{}` |
| `ingress.enabled` | Enable ingress | `false` |
| `ingress.className` | Ingress class name | `""` |
| `ingress.annotations` | Ingress annotations | `{}` |
| `ingress.hosts` | Ingress hosts | See values.yaml |
| `ingress.tls` | Ingress TLS configuration | `[]` |
| `resources.limits` | Resource limits | `cpu: 500m, memory: 512Mi` |
| `resources.requests` | Resource requests | `cpu: 100m, memory: 128Mi` |
| `livenessProbe` | Liveness probe configuration | See values.yaml |
| `readinessProbe` | Readiness probe configuration | See values.yaml |
| `autoscaling.enabled` | Enable HPA | `false` |
| `autoscaling.minReplicas` | Minimum replicas | `1` |
| `autoscaling.maxReplicas` | Maximum replicas | `10` |
| `autoscaling.targetCPUUtilizationPercentage` | Target CPU utilization | `80` |
| `nodeSelector` | Node selector | `{}` |
| `tolerations` | Tolerations | `[]` |
| `affinity` | Affinity rules | `{}` |
| `taksha.env` | Environment variables | `{}` |
| `taksha.config` | Taksha configuration | `{}` |

### Taksha-Specific Configuration

```yaml
taksha:
  env:
    LOG_LEVEL: info
    ENABLE_INTELLIGENCE: "true"
    ENABLE_COST_ESTIMATION: "true"
  config:
    aws:
      region: us-west-2
    gcp:
      project: my-ml-project
    azure:
      subscription: my-subscription
```

## Usage Examples

### Port-forward for local access

```bash
kubectl port-forward svc/taksha 8080:8080
```

### Translate Slurm script to PyTorchJob

```bash
curl -X POST http://localhost:8080/api/v1/translate \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#!/bin/bash\n#SBATCH --nodes=4\n#SBATCH --gpus-per-node=8\n#SBATCH --ntasks-per-node=8\npython -m torch.distributed.launch train.py",
    "target": "pytorchjob"
  }' | jq .
```

### Get intelligence report

```bash
curl -X POST http://localhost:8080/api/v1/intelligence \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#!/bin/bash\n#SBATCH --nodes=4\n#SBATCH --gpus-per-node=8\npython train.py"
  }' | jq .
```

### Validate HPC script

```bash
curl -X POST http://localhost:8080/api/v1/validate \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#!/bin/bash\n#SBATCH --nodes=4\npython train.py"
  }' | jq .
```

### Apply workload directly to cluster

```bash
curl -X POST http://localhost:8080/api/v1/apply \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#!/bin/bash\n#SBATCH --nodes=2\npython train.py",
    "namespace": "ml-workloads",
    "wait": true
  }' | jq .
```

## API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/health` | GET | Health check |
| `/ready` | GET | Readiness check |
| `/api/v1/translate` | POST | Translate HPC script to K8s manifest |
| `/api/v1/intelligence` | POST | Generate intelligence report |
| `/api/v1/validate` | POST | Validate HPC script |
| `/api/v1/apply` | POST | Apply workload to cluster |
| `/api/v1/detect` | POST | Detect scheduler type |
| `/api/v1/convert` | POST | Convert between schedulers |

## RBAC Permissions

When `rbac.create=true`, Taksha receives permissions to create:

- **Kubeflow Training Operator:**
  - PyTorchJob, TFJob, XGBoostJob, MPIJob

- **KubeRay:**
  - RayJob, RayCluster, RayService

- **Spark Operator:**
  - SparkApplication

- **KServe:**
  - InferenceService

- **Core Kubernetes:**
  - Job, Deployment, Pod, Service, ConfigMap, Secret

To customize RBAC permissions, override `rbac.rules` in values.yaml.

## Security

The chart follows security best practices:

- Non-root container (UID 1000)
- Read-only root filesystem
- Dropped all capabilities
- No privilege escalation
- Seccomp profile enabled
- ServiceAccount with minimal permissions

## Monitoring

Taksha exposes Prometheus metrics at `/metrics` (coming soon). To enable monitoring:

```yaml
podAnnotations:
  prometheus.io/scrape: "true"
  prometheus.io/port: "8080"
  prometheus.io/path: "/metrics"
```

## Troubleshooting

### Pods not starting

```bash
kubectl describe pod -l app.kubernetes.io/name=taksha
kubectl logs -l app.kubernetes.io/name=taksha
```

### RBAC errors when using /apply endpoint

Ensure RBAC is enabled and the required operators are installed:

```bash
helm upgrade taksha taksha/taksha --set rbac.create=true
kubectl get crd | grep -E "pytorchjobs|rayjobs|sparkapplications"
```

### Ingress not working

Verify ingress controller is installed:

```bash
kubectl get ingressclass
kubectl get ingress
```

## Upgrading

```bash
helm repo update
helm upgrade taksha taksha/taksha
```

### Upgrade with new values

```bash
helm upgrade taksha taksha/taksha -f custom-values.yaml
```

## Development

### Lint chart

```bash
helm lint .
```

### Template chart

```bash
helm template taksha . --debug
```

### Install from local chart

```bash
helm install taksha . --dry-run --debug
helm install taksha .
```

## Contributing

See [CONTRIBUTING.md](../../../CONTRIBUTING.md) in the main repository.

## License

Apache License 2.0 - see [LICENSE](../../../LICENSE) for details.

## Links

- **Project Homepage:** https://github.com/lifeiscrazy/quantumhpc
- **Documentation:** https://github.com/lifeiscrazy/quantumhpc/tree/main/docs
- **Issues:** https://github.com/lifeiscrazy/quantumhpc/issues
