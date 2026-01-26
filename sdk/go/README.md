# Quantum Go SDK

Official Go client for the Quantum HPC API.

## Installation

```bash
go get github.com/quantum/quantum/sdk/go/quantum
```

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/quantum/quantum/sdk/go/quantum"
)

func main() {
	// Create client
	client, err := quantum.NewClient(quantum.Config{
		APIKey: "qhpc_your_api_key", // Or set QUANTUM_API_KEY env var
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()

	// Submit a job
	job, err := client.Submit(ctx, &quantum.SubmitRequest{
		Script: `#!/bin/bash
#SBATCH --job-name=my-training
#SBATCH --gpus=8
#SBATCH --nodes=2

torchrun --nproc_per_node=4 train.py`,
		Name: "llama-finetune",
		Resources: &quantum.ResourceRequirements{
			Nodes: 2,
			GPUs:  8,
		},
		OptimizeFor: quantum.OptimizeForCost,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Submitted job: %s\n", job.ID)

	// Wait for completion
	job, err = client.Wait(ctx, job.ID, &quantum.WaitOptions{
		PollInterval: 10 * time.Second,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Job completed with status: %s\n", job.Status)
	fmt.Printf("Duration: %s, Cost: $%.2f\n", job.Duration(), job.Cost)
}
```

## Features

- **Zero Dependencies**: Pure Go stdlib implementation
- **Type-Safe**: Fully typed API with Go structs
- **Automatic Retries**: Built-in retry with exponential backoff
- **Idempotency**: Support for idempotency keys
- **Context Support**: Full context.Context integration
- **Error Handling**: Rich error types with helpers

## API Reference

### Client Creation

```go
// With API key
client, err := quantum.NewClient(quantum.Config{
	APIKey: "qhpc_...",
})

// With custom endpoint
client, err := quantum.NewClient(quantum.Config{
	APIKey:   "qhpc_...",
	Endpoint: "https://api.example.com",
})

// With custom HTTP client
client, err := quantum.NewClient(quantum.Config{
	APIKey:     "qhpc_...",
	HTTPClient: customHTTPClient,
})
```

### Job Submission

```go
// Submit from script string
job, err := client.Submit(ctx, &quantum.SubmitRequest{
	Script: "#!/bin/bash\npython train.py",
	Name:   "my-job",
	Resources: &quantum.ResourceRequirements{
		GPUs: 8,
	},
})

// Submit from file
job, err := client.SubmitFile(ctx, "train.sh", nil)

// With optimization preference
job, err := client.Submit(ctx, &quantum.SubmitRequest{
	Script:      script,
	OptimizeFor: quantum.OptimizeForSpeed,
	PreferredClouds: []quantum.CloudProvider{
		quantum.CloudProviderCoreWeave,
		quantum.CloudProviderAWS,
	},
})

// With idempotency key
job, err := client.Submit(ctx, &quantum.SubmitRequest{
	Script:         script,
	IdempotencyKey: "unique-request-id",
})
```

### Job Management

```go
// Get job by ID
job, err := client.Get(ctx, "job-123")

// List jobs
jobs, err := client.List(ctx, &quantum.ListOptions{
	Status: []quantum.JobStatus{quantum.JobStatusRunning},
	Limit:  50,
})

// Cancel job
err := client.Cancel(ctx, "job-123")

// Get logs
logs, err := client.Logs(ctx, "job-123", 100) // Last 100 lines

// Wait for completion
job, err := client.Wait(ctx, "job-123", &quantum.WaitOptions{
	Timeout:      30 * time.Minute,
	PollInterval: 10 * time.Second,
})
```

### Cluster Information

```go
// List clusters
clusters, err := client.Clusters(ctx)
for _, c := range clusters.Clusters {
	fmt.Printf("%s (%s): %d GPUs available\n",
		c.Name, c.Cloud, c.AvailableGPUs)
}
```

### Quota Information

```go
quota, err := client.Quota(ctx)
fmt.Printf("GPUs: %d/%d used\n", quota.GPUsUsed, quota.GPUsLimit)
```

## Error Handling

```go
job, err := client.Submit(ctx, req)
if err != nil {
	switch {
	case quantum.IsAuthenticationError(err):
		log.Fatal("Invalid API key")
	case quantum.IsQuotaExceededError(err):
		log.Fatal("Quota exceeded")
	case quantum.IsValidationError(err):
		log.Fatal("Invalid request:", err)
	case quantum.IsRateLimitError(err):
		// Retry with backoff
	default:
		log.Fatal("API error:", err)
	}
}
```

## Job Status

```go
if job.IsComplete() {
	if job.IsSuccessful() {
		fmt.Println("Job succeeded!")
	} else {
		fmt.Printf("Job failed: %s\n", job.Reason)
	}
}
```

## Environment Variables

- `QUANTUM_API_KEY`: API key (required if not set in Config)
- `QUANTUM_ENDPOINT`: API endpoint (optional)

## License

Apache 2.0
