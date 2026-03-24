# CoreWeave Client - Quick Start

## 1-Minute Setup

```go
import "github.com/quantumhpc/quantum/pkg/coreweave"

// Create client
client, err := coreweave.NewClientFromFile("/path/to/kubeconfig", "default")

// Deploy a job
err = client.DeployJob(ctx, job)

// Get status
status, err := client.GetJobStatus(ctx, "job-name", "kubeflow.org/v1", "PyTorchJob")
```

## Complete Example

```go
package main

import (
    "context"
    "log"
    
    "github.com/quantumhpc/quantum/pkg/coreweave"
    pytorchv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
    corev1 "k8s.io/api/core/v1"
    metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
    "k8s.io/apimachinery/pkg/api/resource"
)

func main() {
    // 1. Create client
    client, err := coreweave.NewClientFromFile(
        "/path/to/coreweave-kubeconfig.yaml",
        "default",
    )
    if err != nil {
        log.Fatal(err)
    }
    
    // 2. Create PyTorchJob
    replicas := int32(4)
    job := &pytorchv1.PyTorchJob{
        TypeMeta: metav1.TypeMeta{
            APIVersion: "kubeflow.org/v1",
            Kind:       "PyTorchJob",
        },
        ObjectMeta: metav1.ObjectMeta{
            Name: "my-training-job",
        },
        Spec: pytorchv1.PyTorchJobSpec{
            PyTorchReplicaSpecs: map[pytorchv1.ReplicaType]*pytorchv1.ReplicaSpec{
                pytorchv1.PyTorchJobReplicaTypeMaster: {
                    Replicas: &replicas,
                    Template: corev1.PodTemplateSpec{
                        Spec: corev1.PodSpec{
                            Containers: []corev1.Container{{
                                Name:  "pytorch",
                                Image: "pytorch/pytorch:2.0.0-cuda11.7-cudnn8-runtime",
                                Command: []string{"python", "train.py"},
                                Resources: corev1.ResourceRequirements{
                                    Limits: corev1.ResourceList{
                                        "nvidia.com/gpu": resource.MustParse("8"),
                                    },
                                },
                            }},
                        },
                    },
                },
            },
        },
    }
    
    // 3. Deploy
    ctx := context.Background()
    if err := client.DeployJob(ctx, job); err != nil {
        log.Fatal(err)
    }
    log.Println("Job deployed successfully!")
    
    // 4. Monitor status
    status, _ := client.GetJobStatus(ctx, "my-training-job", "kubeflow.org/v1", "PyTorchJob")
    log.Printf("Status: %s", status)
}
```

## Common Use Cases

### Deploy PyTorchJob
```go
client.DeployJob(ctx, pytorchJob)
```

### Get Job Status
```go
status, err := client.GetJobStatus(ctx, "job-name", "kubeflow.org/v1", "PyTorchJob")
```

### List All Jobs
```go
jobs, err := client.ListJobs(ctx, "kubeflow.org/v1", "PyTorchJob")
```

### Delete Job
```go
err := client.DeleteJob(ctx, "job-name", "kubeflow.org/v1", "PyTorchJob")
```

### Get Pod Logs
```go
logs, err := client.GetPodLogs(ctx, "pod-name")
```

## Environment Variables

```bash
# Set CoreWeave kubeconfig path
export COREWEAVE_KUBECONFIG=/path/to/kubeconfig.yaml

# Set namespace (optional, defaults to "default")
export COREWEAVE_NAMESPACE=production
```

## Run Example

```bash
go run examples/coreweave/deploy-pytorch.go
```

## Need Help?

See full documentation: `pkg/coreweave/README.md`
