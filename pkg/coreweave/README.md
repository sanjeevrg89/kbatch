# CoreWeave Kubernetes Client

Production-ready Kubernetes client for deploying workloads to CoreWeave's managed Kubernetes service.

## Features

- **Easy Authentication**: Load kubeconfig from file or bytes
- **CRD Support**: Deploy PyTorchJob, RayJob, MPIJob, TensorFlowJob, and other CRDs
- **Status Monitoring**: Get real-time job status
- **Pod Logs**: Retrieve logs from running jobs
- **Automatic Labeling**: Adds tracking labels to all deployed resources

## Installation

```bash
go get github.com/quantumhpc/quantum/pkg/coreweave
```

## Quick Start

```go
package main

import (
    "context"
    "log"
    
    "github.com/quantumhpc/quantum/pkg/coreweave"
    pytorchv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
)

func main() {
    // Create client from kubeconfig file
    client, err := coreweave.NewClientFromFile("/path/to/kubeconfig", "default")
    if err != nil {
        log.Fatal(err)
    }
    
    // Create a PyTorchJob
    job := &pytorchv1.PyTorchJob{
        // ... job specification
    }
    
    // Deploy to CoreWeave
    ctx := context.Background()
    if err := client.DeployJob(ctx, job); err != nil {
        log.Fatal(err)
    }
    
    // Get status
    status, _ := client.GetJobStatus(ctx, "job-name", "kubeflow.org/v1", "PyTorchJob")
    log.Printf("Job status: %s", status)
}
```

## API Reference

### Client Creation

```go
// From kubeconfig file
client, err := coreweave.NewClientFromFile(kubeconfigPath, namespace)

// From kubeconfig bytes
client, err := coreweave.NewClient(kubeconfigBytes, namespace)
```

### Job Management

```go
// Deploy a CRD (PyTorchJob, RayJob, etc.)
err := client.DeployJob(ctx, crd)

// Deploy an unstructured resource
err := client.DeployUnstructured(ctx, unstructuredObj)

// Get job status
status, err := client.GetJobStatus(ctx, jobName, apiVersion, kind)

// Delete a job
err := client.DeleteJob(ctx, jobName, apiVersion, kind)

// List all jobs of a type
jobs, err := client.ListJobs(ctx, apiVersion, kind)
```

### Utilities

```go
// Get pod logs
logs, err := client.GetPodLogs(ctx, podName)

// Get namespace
namespace := client.GetNamespace()

// Get underlying k8s client for advanced operations
k8sClient := client.GetK8sClient()
```

## Authentication

### Loading Kubeconfig

```go
// From file
kubeconfig, err := coreweave.LoadKubeconfigFromFile("/path/to/kubeconfig")

// From environment variable
kubeconfig, err := coreweave.LoadKubeconfigFromEnv()

// Validate kubeconfig
err := coreweave.ValidateKubeconfig(kubeconfig)
```

### Context Management

```go
// Get available contexts
contexts, err := coreweave.GetContexts(kubeconfig)

// Get current context
current, err := coreweave.GetCurrentContext(kubeconfig)

// Set current context
updated, err := coreweave.SetCurrentContext(kubeconfig, "coreweave-ord1")
```

## Examples

See `examples/coreweave/deploy-pytorch.go` for a complete example of deploying a distributed PyTorch training job to CoreWeave.

```bash
# Run the example
go run examples/coreweave/deploy-pytorch.go
```

## Testing

```bash
# Run unit tests
go test ./pkg/coreweave/... -v -short

# Run integration tests (requires real CoreWeave cluster)
export COREWEAVE_KUBECONFIG=/path/to/kubeconfig
go test ./pkg/coreweave/... -v
```

## Architecture

The CoreWeave client wraps our existing `pkg/k8s` client and adds:
- Kubeconfig-based authentication
- CoreWeave-specific labeling
- Simplified API for common operations
- Helper functions for kubeconfig management

```
┌─────────────────────────────────┐
│   CoreWeave Client              │
│   (pkg/coreweave)               │
└────────────┬────────────────────┘
             │
             ▼
┌─────────────────────────────────┐
│   Kubernetes Client             │
│   (pkg/k8s)                     │
└────────────┬────────────────────┘
             │
             ▼
┌─────────────────────────────────┐
│   CoreWeave Kubernetes API      │
│   (k8s.ord1.coreweave.com)     │
└─────────────────────────────────┘
```

## Supported Workloads

- PyTorchJob (Kubeflow Training Operator)
- TensorFlowJob (Kubeflow Training Operator)
- MPIJob (MPI Operator)
- RayJob / RayCluster (KubeRay)
- SparkApplication (Spark Operator)
- DaskJob (Dask Operator)
- Custom CRDs via unstructured API

## Integration with QuantumHPC

This client integrates seamlessly with QuantumHPC's HPC-to-Kubernetes translation:

```go
// Parse HPC script (Slurm, LSF, PBS, etc.)
spec, _ := slurm.ParseJobScript(script)

// Translate to PyTorchJob
job, _ := translate.SlurmToPyTorchJob(spec)

// Deploy to CoreWeave
client, _ := coreweave.NewClientFromFile(kubeconfig, "default")
client.DeployJob(ctx, job)
```

## License

Part of QuantumHPC project.
