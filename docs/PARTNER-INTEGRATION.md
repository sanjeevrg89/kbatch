# Partner Integration Guide

## Overview

QuantumHPC Translator is an "Intel Inside" style component that cloud providers
deploy to offer "Slurm-compatible" HPC on their Kubernetes infrastructure.

## Value Proposition

**For Cloud Partners:**
- Differentiation through "Slurm-compatible" marketing
- Reduced customer onboarding friction
- Enterprise credibility from existing HPC ecosystem
- Zero YAML required for customer workloads

**For End Users:**
- Bring existing HPC scripts (Slurm, PBS, LSF, Grid Engine)
- No Kubernetes knowledge required
- Cloud-native execution on partner infrastructure

## Integration Steps

### 1. Deploy the Translator

```bash
kubectl apply -f deploy/kubernetes/
```

### 2. Configure Partner Settings

Copy and customize the partner config:
```bash
cp deploy/partners/coreweave/config.yaml my-config.yaml
# Edit my-config.yaml with your cloud-specific settings
```

### 3. Create Partner Secret

```bash
kubectl create secret generic quantum-partner-config \
  --from-file=config.yaml=my-config.yaml
```

### 4. Verify Installation

```bash
kubectl get pods -n quantumhpc
```

## Supported Frameworks

| Framework | Status | Notes |
|-----------|--------|-------|
| PyTorch | Stable | Full DDP/DeepSpeed support |
| TensorFlow | Stable | MultiWorkerMirroredStrategy |
| JAX | Beta | pjit/pmap support |
| Dask | Stable | Scheduler/worker auto-config |
| MPI | Alpha | OpenMPI/MPICH support |
| Ray | Beta | Head/worker auto-config |

## API Reference

### REST API

The translator exposes a REST API for programmatic access:

- `POST /translate` - Translate a script to K8s YAML
- `POST /validate` - Validate a script
- `GET /health` - Health check

### CLI

```bash
quantum translate <script.sh>        # Output K8s YAML
quantum validate <script.sh>         # Validate script
quantum serve                        # Run API server
quantum version                      # Version info
```

## Customization

### Custom Framework Images

Edit your partner config to specify custom images:

```yaml
frameworks:
  pytorch:
    image: "your-registry/pytorch:custom"
    node_selector:
      your-custom-label: "value"
```

### Storage Classes

Configure default storage for your cloud:

```yaml
storage:
  default_storage_class: "your-storage-class"
  shared_storage: "your-shared-pvc"
```

## Support

For enterprise integration assistance, contact partners@quantumhpc.io
