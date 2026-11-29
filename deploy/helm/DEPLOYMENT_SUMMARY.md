# kbatch Helm Chart - Deployment Summary

Complete Helm chart for deploying kbatch as a Kubernetes service.

## Files Created

```
deploy/helm/
├── INSTALL.md                                  # Installation guide
├── DEPLOYMENT_SUMMARY.md                       # This file
└── kbatch/
    ├── Chart.yaml                              # Chart metadata
    ├── QUICKSTART.md                           # 30-second quick start
    ├── README.md                               # Full documentation (367 lines)
    ├── .helmignore                             # Files to ignore
    ├── values.yaml                             # Default values (164 lines)
    ├── values-production.yaml                  # Production config (210 lines)
    ├── values-development.yaml                 # Development config (85 lines)
    └── templates/
        ├── _helpers.tpl                        # Helm template helpers
        ├── deployment.yaml                     # Deployment manifest
        ├── service.yaml                        # ClusterIP service
        ├── serviceaccount.yaml                 # ServiceAccount
        ├── rbac.yaml                           # ClusterRole + ClusterRoleBinding
        ├── ingress.yaml                        # Optional ingress with TLS
        ├── configmap.yaml                      # Configuration
        ├── hpa.yaml                            # HorizontalPodAutoscaler
        └── NOTES.txt                           # Post-install instructions
```

**Total:** 16 files, 1,237 lines of production-ready code

## Chart Features

### Core Functionality
- Deploys kbatch as HTTP API service on port 8080
- Supports all kbatch CLI commands via REST API
- Health and readiness probes configured
- Non-root container with read-only root filesystem

### High Availability
- Configurable replica count (default: 1, production: 3)
- Pod anti-affinity for multi-zone distribution
- HorizontalPodAutoscaler support (CPU/memory based)
- Rolling updates with configurable strategy

### Security
- RBAC with ClusterRole for creating ML/batch workloads
- ServiceAccount with minimal permissions
- SecurityContext: non-root, drop all capabilities
- Read-only root filesystem with tmpfs volumes
- Seccomp profile enabled
- Optional ingress with TLS support

### Observability
- Liveness probe: /health endpoint
- Readiness probe: /ready endpoint
- Prometheus metrics annotations (ready for scraping)
- Structured logging configuration

### RBAC Permissions
When `rbac.create=true`, kbatch can create:
- **Kubeflow:** PyTorchJob, TFJob, MPIJob, XGBoostJob
- **Ray:** RayJob, RayCluster, RayService
- **Spark:** SparkApplication
- **KServe:** InferenceService
- **Core K8s:** Job, Deployment, Pod, Service, ConfigMap, Secret

### Deployment Options

**Development:**
- Minimal resources (50m CPU, 64Mi RAM)
- Debug logging enabled
- Single replica
- Cost estimation disabled for speed

**Production:**
- High availability (3+ replicas)
- Autoscaling (3-10 pods)
- Ingress with TLS
- Pod anti-affinity
- Resource limits (1 CPU, 1Gi RAM)
- Prometheus monitoring

## Installation

### Quick Start (30 seconds)
```bash
cd deploy/helm/kbatch
helm install kbatch . --namespace kbatch --create-namespace
kubectl port-forward -n kbatch svc/kbatch 8080:8080
curl http://localhost:8080/health
```

### Development
```bash
helm install kbatch . -f values-development.yaml -n kbatch --create-namespace
```

### Production
```bash
# Edit values-production.yaml first (domain, image tag, etc.)
helm install kbatch . -f values-production.yaml -n kbatch --create-namespace
```

### Custom Configuration
```bash
helm install kbatch . \
  --set image.tag=v1.2.3 \
  --set replicaCount=5 \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=kbatch.example.com \
  -n kbatch --create-namespace
```

## Validation

All configurations validated:
```bash
helm lint .                          # ✓ PASS
helm lint . -f values-production.yaml # ✓ PASS
helm lint . -f values-development.yaml # ✓ PASS
```

Template rendering tested:
```bash
helm template test . --debug         # ✓ 9 resources generated
helm template test . --set ingress.enabled=true --set autoscaling.enabled=true
                                     # ✓ 11 resources generated
```

## API Endpoints (once deployed)

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/health` | GET | Health check |
| `/ready` | GET | Readiness check |
| `/metrics` | GET | Prometheus metrics |
| `/api/v1/translate` | POST | Translate HPC → K8s |
| `/api/v1/intelligence` | POST | Generate intelligence report |
| `/api/v1/validate` | POST | Validate HPC script |
| `/api/v1/apply` | POST | Apply workload to cluster |
| `/api/v1/detect` | POST | Detect scheduler type |
| `/api/v1/convert` | POST | Convert between schedulers |

## Example Usage

### Port-forward for local access
```bash
kubectl port-forward -n kbatch svc/kbatch 8080:8080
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

### Intelligence Report
```bash
curl -X POST http://localhost:8080/api/v1/intelligence \
  -H "Content-Type: application/json" \
  -d '{"script":"#SBATCH --nodes=4\npython train.py"}' | jq .
```

### Apply Directly to Cluster (requires RBAC)
```bash
curl -X POST http://localhost:8080/api/v1/apply \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#SBATCH --nodes=2\npython train.py",
    "namespace": "ml-workloads"
  }' | jq .
```

## Configuration Reference

### Key Values

| Parameter | Default | Production | Description |
|-----------|---------|------------|-------------|
| `replicaCount` | 1 | 3 | Number of pods |
| `image.tag` | latest | v1.2.3 | Image version |
| `resources.requests.cpu` | 100m | 200m | CPU request |
| `resources.requests.memory` | 128Mi | 256Mi | Memory request |
| `resources.limits.cpu` | 500m | 1000m | CPU limit |
| `resources.limits.memory` | 512Mi | 1Gi | Memory limit |
| `autoscaling.enabled` | false | true | Enable HPA |
| `ingress.enabled` | false | true | Enable ingress |
| `rbac.create` | true | true | Enable RBAC |

### kbatch Environment Variables

```yaml
kbatch:
  env:
    LOG_LEVEL: info                    # debug, info, warn, error
    ENABLE_INTELLIGENCE: "true"        # Enable intelligence modules
    ENABLE_COST_ESTIMATION: "true"     # Enable cost estimation
    ENABLE_SECURITY_SCAN: "true"       # Enable security scanning
    ENABLE_CARBON_ESTIMATION: "true"   # Enable carbon footprint
```

## Upgrading

```bash
# Upgrade with new values
helm upgrade kbatch . -n kbatch

# Upgrade with specific version
helm upgrade kbatch . --set image.tag=v1.3.0 -n kbatch

# Upgrade to production config
helm upgrade kbatch . -f values-production.yaml -n kbatch
```

## Uninstalling

```bash
helm uninstall kbatch -n kbatch
kubectl delete namespace kbatch
```

## Troubleshooting

### Pods not starting
```bash
kubectl describe pod -n kbatch -l app.kubernetes.io/name=kbatch
kubectl logs -n kbatch -l app.kubernetes.io/name=kbatch
```

### RBAC issues
```bash
kubectl get clusterrole kbatch
kubectl get clusterrolebinding kbatch
kubectl auth can-i create pytorchjobs --as=system:serviceaccount:kbatch:kbatch
```

### Check operators installed
```bash
kubectl get crd | grep -E "pytorchjobs|rayjobs|sparkapplications"
```

## Documentation

- **Quick Start:** [kbatch/QUICKSTART.md](kbatch/QUICKSTART.md)
- **Full Guide:** [kbatch/README.md](kbatch/README.md)
- **Installation:** [INSTALL.md](INSTALL.md)
- **Configuration:** [kbatch/values.yaml](kbatch/values.yaml)

## Next Steps

1. Install prerequisite operators (optional):
   ```bash
   # Kubeflow Training Operator
   kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone"
   
   # KubeRay
   helm repo add kuberay https://ray-project.github.io/kuberay-helm/
   helm install kuberay-operator kuberay/kuberay-operator
   
   # Spark Operator
   helm repo add spark-operator https://googlecloudplatform.github.io/spark-on-k8s-operator
   helm install spark-operator spark-operator/spark-operator
   ```

2. Deploy kbatch:
   ```bash
   helm install kbatch deploy/helm/kbatch -n kbatch --create-namespace
   ```

3. Test the deployment:
   ```bash
   kubectl port-forward -n kbatch svc/kbatch 8080:8080
   curl http://localhost:8080/health
   ```

4. Start translating HPC workloads to Kubernetes!

## Support

- **Issues:** https://github.com/sanjeevrg89/kbatch/issues
- **Documentation:** https://github.com/sanjeevrg89/kbatch/tree/main/docs
- **License:** Apache 2.0
