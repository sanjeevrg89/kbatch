# Quick Start: Framework Translator Configuration

## Basic Usage

### 1. Using Default Configuration

No configuration needed! The system works out of the box with sensible defaults:

```go
import "github.com/quantum/quantum/pkg/translate"

// Just use the translators - defaults are applied automatically
job, err := translate.SlurmToPyTorchJob(spec)
```

### 2. Setting Namespace via Environment Variable

```bash
export QUANTUM_NAMESPACE="ml-workloads"
```

### 3. Using Custom Container Images

```bash
# Custom PyTorch images
export QUANTUM_IMAGE_PYTORCH_GPU="myregistry/pytorch:2.5.0-gpu-custom"
export QUANTUM_IMAGE_PYTORCH_CPU="myregistry/pytorch:2.5.0-cpu-custom"

# Custom Ray version
export QUANTUM_RAY_VERSION="2.10.0"
```

### 4. Adjusting Shared Memory

```bash
export QUANTUM_SHARED_MEMORY_SIZE="128Gi"
```

### 5. Custom Storage Configuration

```bash
export QUANTUM_FSX_LUSTRE_PVC="my-fsx-claim"
```

### 6. Ray Job Configuration

```bash
export QUANTUM_RAY_SHUTDOWN_AFTER_JOB="true"
export QUANTUM_RAY_TTL_SECONDS="3600"
```

## Configuration File

Create `~/.quantum/config.yaml`:

```yaml
defaults:
  namespace: "ml-workloads"
  default_queue: "gpu-queue"

validation:
  max_gpus_per_job: 64
  max_memory_per_job: "512Gi"
  max_cpus_per_job: 512
```

## Complete Example

```bash
# Set up your environment
export QUANTUM_NAMESPACE="production-ml"
export QUANTUM_SHARED_MEMORY_SIZE="128Gi"
export QUANTUM_IMAGE_PYTORCH_GPU="custom/pytorch:2.5.0-gpu"
export QUANTUM_RAY_VERSION="2.10.0"
export QUANTUM_RAY_TTL_SECONDS="7200"

# Run your quantum job
quantum run --partition gpu-queue --nodes=4 --gpus=8 train.py
```

## Programmatic Usage

```go
package main

import (
    "log"
    "github.com/quantum/quantum/pkg/config"
    "github.com/quantum/quantum/pkg/translate"
)

func main() {
    // Load configuration
    qc, err := config.LoadConfig()
    if err != nil {
        log.Fatal(err)
    }

    // Initialize framework configuration
    if err := translate.InitFrameworkConfig(qc); err != nil {
        log.Fatal(err)
    }

    // Now use any translator - they'll use your configuration
    job, err := translate.SlurmToPyTorchJob(spec)
    // ...
}
```

## Default Images Reference

| Framework | GPU Image | CPU Image |
|-----------|-----------|-----------|
| PyTorch | `pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime` | `pytorch/pytorch:2.5.0-runtime` |
| TensorFlow | `tensorflow/tensorflow:2.15.0-gpu` | `tensorflow/tensorflow:2.15.0` |
| JAX | `ghcr.io/google/jax:latest-gpu` | `ghcr.io/google/jax:latest` |
| Ray | `rayproject/ray:2.9.0-gpu` | `rayproject/ray:2.9.0` |
| XGBoost | `dmlc/xgboost:latest-gpu` | `dmlc/xgboost:latest` |
| MPI | `mpioperator/mpi-pi:latest-gpu` | `mpioperator/mpi-pi:latest` |
| Dask | `rapidsai/rapidsai:23.10-cuda12.0-runtime-ubuntu22.04-py3.10` | `daskdev/dask:2024.1.0` |
| Spark | `nvcr.io/nvidia/spark:3.5.0-rapids-23.10-cuda12.0` | `apache/spark:3.5.0-python3` |

## Troubleshooting

### Issue: Jobs not deploying to expected namespace

**Solution**: Check your environment variable:
```bash
echo $QUANTUM_NAMESPACE
```

### Issue: Custom images not being used

**Solution**: Verify environment variable format (must be uppercase):
```bash
echo $QUANTUM_IMAGE_PYTORCH_GPU  # Correct
echo $quantum_image_pytorch_gpu  # Wrong - case sensitive
```

### Issue: Shared memory errors in distributed training

**Solution**: Increase shared memory size:
```bash
export QUANTUM_SHARED_MEMORY_SIZE="128Gi"
```

## Testing Your Configuration

```go
import (
    "testing"
    "github.com/quantum/quantum/pkg/translate"
)

func TestMyConfig(t *testing.T) {
    fc := translate.GetFrameworkConfig()

    // Verify namespace
    if fc.GetNamespace() != "my-namespace" {
        t.Errorf("Expected my-namespace, got %s", fc.GetNamespace())
    }

    // Verify image
    img := fc.GetFrameworkImage("pytorch", true)
    if img != "myregistry/pytorch:custom" {
        t.Errorf("Expected custom image, got %s", img)
    }
}
```

## Migration Guide

### Before (Hardcoded)

```go
// pkg/translate/pytorch.go (line 46)
Namespace: "default", // TODO: Make configurable
```

### After (Configurable)

```go
fc := GetFrameworkConfig()
Namespace: fc.GetNamespace(),
```

Set via environment:
```bash
export QUANTUM_NAMESPACE="my-namespace"
```

## Best Practices

1. **Use config files for persistent settings**
   - Store in `~/.quantum/config.yaml`
   - Commit project-specific config as `./quantum.yaml`

2. **Use environment variables for dynamic settings**
   - CI/CD pipelines
   - Different environments (dev/staging/prod)

3. **Validate configuration on startup**
   ```go
   if err := translate.InitFrameworkConfig(qc); err != nil {
       log.Fatal("Invalid configuration:", err)
   }
   ```

4. **Document custom images**
   - Keep a README with your custom image tags
   - Include build instructions for custom images

## Support

For more details, see:
- Full documentation: `pkg/translate/CONFIG.md`
- Implementation: `pkg/translate/framework_config.go`
- Tests: `pkg/translate/framework_config_test.go`
- Summary: `TODO_FIX_SUMMARY.md`
