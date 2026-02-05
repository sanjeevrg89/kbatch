# Framework Translator Configuration

The framework translator package provides configurable options for customizing container images, namespaces, and other deployment settings for machine learning frameworks.

## Configuration Methods

Configuration can be provided through three mechanisms, in order of precedence:

1. **Environment Variables** - Highest priority
2. **Quantum Config File** - `~/.quantum/config.yaml` or `./quantum.yaml`
3. **Default Values** - Fallback when no configuration is provided

## Configuration Options

### Namespace

The Kubernetes namespace where jobs will be submitted.

- **Environment Variable**: `QUANTUM_NAMESPACE`
- **Config File**: `defaults.namespace`
- **Default**: `default`

### Container Images

Container images can be customized for each framework with separate GPU and CPU variants.

#### Framework-Specific Environment Variables

For each framework, you can set custom images using the following pattern:

- **GPU Image**: `QUANTUM_IMAGE_<FRAMEWORK>_GPU`
- **CPU Image**: `QUANTUM_IMAGE_<FRAMEWORK>_CPU`

Supported frameworks:
- `PYTORCH`
- `TENSORFLOW`
- `JAX`
- `XGBOOST`
- `MPI`
- `RAY`
- `DASK`
- `SPARK`

#### Examples

```bash
# Custom PyTorch images
export QUANTUM_IMAGE_PYTORCH_GPU="custom/pytorch:2.5.0-gpu-custom"
export QUANTUM_IMAGE_PYTORCH_CPU="custom/pytorch:2.5.0-cpu-custom"

# Custom TensorFlow images
export QUANTUM_IMAGE_TENSORFLOW_GPU="custom/tensorflow:2.15.0-gpu"
export QUANTUM_IMAGE_TENSORFLOW_CPU="custom/tensorflow:2.15.0"
```

### Shared Memory Size

Size of `/dev/shm` for distributed training.

- **Environment Variable**: `QUANTUM_SHARED_MEMORY_SIZE`
- **Default**: `64Gi`

### FSx Lustre PVC

Name of the PersistentVolumeClaim for FSx Lustre shared storage.

- **Environment Variable**: `QUANTUM_FSX_LUSTRE_PVC`
- **Default**: `fsx-lustre-claim`

### Ray Configuration

#### Ray Version

Default Ray version to use for Ray jobs.

- **Environment Variable**: `QUANTUM_RAY_VERSION`
- **Default**: `2.9.0`

#### Ray Job Shutdown

Whether to delete Ray clusters after job completion.

- **Environment Variable**: `QUANTUM_RAY_SHUTDOWN_AFTER_JOB`
- **Default**: `true`

#### Ray Job TTL

Time-to-live in seconds before deleting completed Ray jobs.

- **Environment Variable**: `QUANTUM_RAY_TTL_SECONDS`
- **Default**: `86400` (24 hours)

## Default Images

### PyTorch
- **GPU**: `pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime`
- **CPU**: `pytorch/pytorch:2.5.0-runtime`

### TensorFlow
- **GPU**: `tensorflow/tensorflow:2.15.0-gpu`
- **CPU**: `tensorflow/tensorflow:2.15.0`

### JAX
- **GPU**: `ghcr.io/google/jax:latest-gpu`
- **CPU**: `ghcr.io/google/jax:latest`

### XGBoost
- **GPU**: `dmlc/xgboost:latest-gpu`
- **CPU**: `dmlc/xgboost:latest`

### MPI
- **GPU**: `mpioperator/mpi-pi:latest-gpu`
- **CPU**: `mpioperator/mpi-pi:latest`

### Ray
- **GPU**: `rayproject/ray:2.9.0-gpu`
- **CPU**: `rayproject/ray:2.9.0`

### Dask
- **GPU**: `rapidsai/rapidsai:23.10-cuda12.0-runtime-ubuntu22.04-py3.10`
- **CPU**: `daskdev/dask:2024.1.0`

### Spark
- **GPU**: `nvcr.io/nvidia/spark:3.5.0-rapids-23.10-cuda12.0`
- **CPU**: `apache/spark:3.5.0-python3`

## Configuration File Example

```yaml
# quantum.yaml
defaults:
  namespace: "ml-workloads"
  default_queue: "gpu-queue"

validation:
  max_gpus_per_job: 64
  max_memory_per_job: "512Gi"
  max_cpus_per_job: 512
  allowed_registries:
    - docker.io
    - nvcr.io
    - ghcr.io
  deny_privileged: true
```

## Environment Variables Example

```bash
# Set namespace
export QUANTUM_NAMESPACE="ml-workloads"

# Configure shared memory
export QUANTUM_SHARED_MEMORY_SIZE="128Gi"

# Set custom FSx PVC
export QUANTUM_FSX_LUSTRE_PVC="fsx-lustre-claim-custom"

# Configure Ray
export QUANTUM_RAY_VERSION="2.10.0"
export QUANTUM_RAY_SHUTDOWN_AFTER_JOB="true"
export QUANTUM_RAY_TTL_SECONDS="3600"

# Set custom images
export QUANTUM_IMAGE_PYTORCH_GPU="custom/pytorch:2.5.0-gpu"
export QUANTUM_IMAGE_TENSORFLOW_GPU="custom/tensorflow:2.15.0-gpu"
```

## Validation

The framework configuration validates:

1. Namespace is not empty
2. FSx Lustre PVC name is not empty
3. Shared memory size is not empty
4. Required frameworks (PyTorch, TensorFlow, Ray) have images defined
5. At least one image (GPU or CPU) is defined for each required framework

## Backward Compatibility

All changes maintain backward compatibility:

- Hardcoded values are now defaults
- Existing code continues to work without changes
- Configuration is optional - defaults are used if not provided
- Environment variables override config file settings

## Usage in Code

```go
import (
    "github.com/quantum/quantum/pkg/config"
    "github.com/quantum/quantum/pkg/translate"
)

// Initialize framework configuration
qc, err := config.LoadConfig()
if err != nil {
    log.Fatal(err)
}

if err := translate.InitFrameworkConfig(qc); err != nil {
    log.Fatal(err)
}

// Use the translators
job, err := translate.SlurmToPyTorchJob(spec)
```

## Testing

The framework configuration includes comprehensive tests:

```bash
# Run framework config tests
go test ./pkg/translate -run TestFrameworkConfig
```

Tests cover:
- Default configuration values
- Environment variable overrides
- Config file integration
- Validation logic
- Image selection
- Namespace configuration
- Global config management
