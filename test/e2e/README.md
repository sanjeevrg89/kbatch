# QuantumHPC E2E Testing Framework

A comprehensive End-to-End (E2E) testing framework for QuantumHPC, providing automated testing of job submission, scheduler integration, HPC parsers, framework translators, scaling behavior, and failure scenarios.

## Table of Contents

- [Overview](#overview)
- [Features](#features)
- [Architecture](#architecture)
- [Prerequisites](#prerequisites)
- [Quick Start](#quick-start)
- [Test Suites](#test-suites)
- [Running Tests](#running-tests)
- [Configuration](#configuration)
- [CI/CD Integration](#cicd-integration)
- [Troubleshooting](#troubleshooting)
- [Contributing](#contributing)

## Overview

The E2E testing framework validates the entire QuantumHPC stack by:

1. **Testing job submission and lifecycle management** through the complete job workflow
2. **Validating scheduler integration** with Kueue, Kubernetes native scheduling, and QuantumSlurm
3. **Verifying HPC script parsers** for Slurm, LSF, PBS, and Grid Engine
4. **Testing framework translators** for PyTorch, TensorFlow, Ray, MPI, Spark, and more
5. **Validating auto-scaling behavior** with HPA and cluster autoscalers
6. **Testing failure scenarios** and recovery mechanisms
7. **Performance benchmarking** of job submission, scheduling, and throughput

## Features

### Cluster Management

- **Kind Integration**: Automatic creation and management of local kind clusters
- **Real Cluster Support**: Test against EKS, AKS, GKE, or any Kubernetes cluster
- **Parallel Execution**: Run tests in parallel for faster feedback
- **Artifact Collection**: Automatic collection of logs, events, and test artifacts

### Test Capabilities

- **Job Submission Tests**: Validate job creation, execution, cancellation, and status tracking
- **Multi-Scheduler Tests**: Test intelligent routing between Kueue, K8s, and QuantumSlurm
- **Parser Tests**: Validate parsing of Slurm, LSF, PBS, and Grid Engine scripts
- **Translator Tests**: Test translation to PyTorchJob, TFJob, RayCluster, MPIJob, etc.
- **Scaling Tests**: Validate HPA, cluster autoscaling, and elastic scaling
- **Failover Tests**: Test pod failures, node failures, and disaster recovery
- **Performance Tests**: Benchmark latency, throughput, and resource utilization

### Advanced Features

- **Retry Logic**: Built-in retry mechanisms for flaky tests
- **Log Collection**: Automatic log collection from all pods and namespaces
- **Screenshot Collection**: Capture failure state for debugging
- **Detailed Reporting**: Generate comprehensive test reports with metrics
- **Flexible Configuration**: Easy configuration via flags and environment variables

## Architecture

```
test/e2e/
├── framework.go           # Core testing framework
├── main_test.go           # Test suite entry point
├── Makefile               # Build automation
├── cluster/               # Cluster management
│   ├── kind.go           # Kind cluster setup
│   ├── kubectl.go        # kubectl helpers
│   ├── wait.go           # Wait helpers
│   └── logs.go           # Log collection
├── tests/                # Test suites
│   ├── job_submission_test.go
│   ├── multi_scheduler_test.go
│   ├── parsers_test.go
│   ├── translators_test.go
│   ├── scaling_test.go
│   ├── failover_test.go
│   └── performance_test.go
└── fixtures/             # Test fixtures
    ├── slurm/           # Slurm scripts
    ├── lsf/             # LSF scripts
    ├── pbs/             # PBS scripts
    ├── gridengine/      # Grid Engine scripts
    └── pytorch/         # PyTorch examples
```

## Prerequisites

### Required Tools

- **Go**: 1.25.0 or later
- **kubectl**: Latest version
- **kind**: v0.22.0 or later (for local testing)
- **Docker**: For running kind clusters
- **make**: For build automation

### Optional Tools

- **helm**: For deploying additional components
- **metrics-server**: For resource metrics
- **Kubeflow Training Operator**: For distributed training tests
- **KubeRay Operator**: For Ray cluster tests
- **Kueue**: For gang scheduling tests

### Installation

```bash
# Install Go
brew install go  # macOS
# or download from https://golang.org/dl/

# Install kubectl
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/darwin/amd64/kubectl"
chmod +x kubectl
sudo mv kubectl /usr/local/bin/

# Install kind
go install sigs.k8s.io/kind@v0.22.0

# Or use the Makefile
make install-tools
```

## Quick Start

### 1. Run Tests with Kind (Recommended)

```bash
# Create a kind cluster and run all tests
make test-kind

# Or run specific test suites
make test-job          # Job submission tests
make test-scheduler    # Scheduler tests
make test-parser       # Parser tests
make test-translator   # Translator tests
make test-scaling      # Scaling tests
```

### 2. Run Tests Against Existing Cluster

```bash
# Set your kubeconfig
export KUBECONFIG=~/.kube/config

# Run tests
make test-local

# Or specify cluster type
CLUSTER_TYPE=eks make test-cluster
```

### 3. Run Specific Tests

```bash
# Run only job submission tests
go test -v ./test/e2e/... -run TestJobSubmissionSuite -kubeconfig=$KUBECONFIG

# Run only performance tests
go test -v ./test/e2e/... -run TestPerformanceSuite -kubeconfig=$KUBECONFIG

# Run with timeout
go test -v ./test/e2e/... -timeout 1h -kubeconfig=$KUBECONFIG
```

## Test Suites

### Job Submission Tests

Tests the complete job lifecycle:

- **Simple Job Submission**: Basic job creation and execution
- **Job with Resources**: Jobs with CPU, memory, and GPU requirements
- **Job Cancellation**: Cancel running jobs
- **Retry Policies**: Test job retry on failure
- **Volume Mounts**: Jobs with ConfigMaps, Secrets, and volumes
- **Parallel Jobs**: Submit multiple concurrent jobs
- **Status Tracking**: Monitor job state transitions
- **Environment Variables**: Jobs with environment configuration

### Multi-Scheduler Tests

Tests the QuantumLink scheduler registry:

- **Kubernetes Native**: Default Kubernetes scheduling
- **Kueue Integration**: Gang scheduling with Kueue
- **Scheduler Routing**: Intelligent routing based on job size
- **Scheduler Failover**: Failover between schedulers
- **MultiKueue**: Multi-cluster scheduling
- **Priority Scheduling**: Priority-based job scheduling
- **Gang Scheduling**: All-or-nothing pod scheduling
- **Quota Management**: Resource quota enforcement

### Parser Tests

Validates HPC script parsing:

- **Slurm Parser**: Parse SBATCH scripts
- **LSF Parser**: Parse BSUB scripts
- **PBS Parser**: Parse PBS scripts
- **Grid Engine Parser**: Parse QSUB scripts
- **GPU Directives**: Parse GPU resource specifications
- **Resource Mapping**: Map HPC resources to Kubernetes
- **Time Directives**: Parse time limit specifications
- **Array Jobs**: Parse array job specifications

### Translator Tests

Tests framework translators:

- **PyTorch**: PyTorchJob creation and execution
- **TensorFlow**: TFJob creation and execution
- **Ray**: RayCluster creation and management
- **MPI**: MPIJob creation and execution
- **Spark**: SparkApplication submission
- **Dask**: Dask cluster deployment
- **Inference**: Inference service deployment
- **Multi-Framework**: Mixed framework workloads

### Scaling Tests

Validates auto-scaling behavior:

- **HPA**: Horizontal Pod Autoscaler
- **Cluster Autoscaling**: Node provisioning with Karpenter
- **Queue Depth**: Job queue management
- **Elastic Scaling**: Dynamic scale up/down
- **GPU Scaling**: GPU resource scaling
- **Scaling Limits**: Respect min/max constraints
- **Scale to Zero**: Scale to zero and recovery

### Failover Tests

Tests failure scenarios:

- **Pod Failures**: Pod restart and replacement
- **Node Failures**: Rescheduling on node failure
- **Scheduler Failover**: Failover to backup scheduler
- **Storage Failures**: Volume mount failures
- **Network Partitions**: Network isolation scenarios
- **Resource Exhaustion**: Out-of-resource scenarios
- **Automatic Recovery**: Self-healing mechanisms
- **Graceful Shutdown**: Graceful termination

### Performance Tests

Benchmarks system performance:

- **Job Submission Latency**: Time to submit jobs
- **Pod Startup Latency**: Time to pod ready
- **Throughput**: Jobs per second/minute
- **Concurrent Submission**: Parallel job submission
- **Scheduler Performance**: Scheduling latency
- **API Performance**: API server responsiveness
- **Resource Utilization**: CPU/memory usage
- **Scalability**: Performance under load

## Running Tests

### Command-Line Options

```bash
go test ./test/e2e/... \
  -cluster-type=kind \          # kind, local, eks, aks, gke
  -kubeconfig=/path/to/kubeconfig \
  -artifact-dir=/tmp/artifacts \  # Artifact directory
  -skip-cleanup=true \           # Don't cleanup after tests
  -retain-namespace=true \       # Keep test namespace
  -parallel=true \               # Run tests in parallel
  -test-timeout=30m \            # Test timeout
  -kind-image=kindest/node:v1.29.0 \  # Kind node image
  -kind-nodes=3                  # Number of kind nodes
```

### Test Selection

```bash
# Run specific test suites
-run-job-tests=true
-run-scheduler-tests=true
-run-parser-tests=true
-run-translator-tests=true
-run-scaling-tests=true
-run-failover-tests=false       # Skip failover tests
-run-performance-tests=false    # Skip performance tests
```

### Makefile Targets

```bash
make help              # Show all targets
make test-kind         # Run tests with kind
make test-local        # Run tests against local cluster
make test-job          # Run job submission tests
make test-scheduler    # Run scheduler tests
make test-parser       # Run parser tests
make test-translator   # Run translator tests
make test-scaling      # Run scaling tests
make test-failover     # Run failover tests
make test-performance  # Run performance tests
make clean             # Clean artifacts
make kind-delete       # Delete kind cluster
make kind-logs         # Export kind logs
```

## Configuration

### Environment Variables

```bash
# Cluster configuration
export KUBECONFIG=/path/to/kubeconfig
export CLUSTER_TYPE=kind

# Test configuration
export TEST_TIMEOUT=30m
export TEST_PARALLEL=false
export TEST_SKIP_CLEANUP=false

# Kind configuration
export KIND_CLUSTER_NAME=quantumhpc-e2e
export KIND_IMAGE=kindest/node:v1.29.0
export KIND_NODES=3
```

### Test Configuration File

Create a `test-config.yaml`:

```yaml
cluster:
  type: kind
  kubeconfig: /tmp/kubeconfig-e2e
  name: quantumhpc-e2e

tests:
  timeout: 30m
  parallel: false
  skipCleanup: false
  suites:
    jobSubmission: true
    scheduler: true
    parsers: true
    translators: true
    scaling: true
    failover: false
    performance: false

artifacts:
  directory: /tmp/quantumhpc-e2e
  collectLogs: true
  collectEvents: true
```

## CI/CD Integration

### GitHub Actions

```yaml
name: E2E Tests

on:
  push:
    branches: [main, develop]
  pull_request:
    branches: [main]

jobs:
  e2e:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3

      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.25'

      - name: Install kind
        run: go install sigs.k8s.io/kind@v0.22.0

      - name: Run E2E tests
        run: make ci-kind

      - name: Upload artifacts
        if: failure()
        uses: actions/upload-artifact@v3
        with:
          name: e2e-artifacts
          path: ./artifacts/
```

### GitLab CI

```yaml
e2e:
  image: golang:1.25
  services:
    - docker:dind
  variables:
    DOCKER_HOST: tcp://docker:2376
  script:
    - go install sigs.k8s.io/kind@v0.22.0
    - make ci-kind
  artifacts:
    when: on_failure
    paths:
      - artifacts/
```

## Troubleshooting

### Common Issues

#### 1. Kind Cluster Creation Fails

```bash
# Ensure Docker is running
docker ps

# Check kind version
kind version

# Use a specific kind image
KIND_IMAGE=kindest/node:v1.28.0 make test-kind
```

#### 2. Tests Timeout

```bash
# Increase timeout
TEST_TIMEOUT=1h make test-kind

# Run fewer tests in parallel
TEST_PARALLEL=false make test-kind
```

#### 3. Pods Stuck in Pending

```bash
# Check pod status
kubectl get pods -n quantumhpc-e2e

# Describe pod to see why it's pending
kubectl describe pod <pod-name> -n quantumhpc-e2e

# Check events
kubectl get events -n quantumhpc-e2e
```

#### 4. GPU Tests Fail

```bash
# Check if GPUs are available
kubectl get nodes -o jsonpath='{.items[*].status.allocatable.nvidia\.com/gpu}'

# Ensure GPU nodes are labeled
kubectl label nodes <node-name> gpu=true
```

### Debug Mode

```bash
# Run with verbose output
make test-verbose

# Skip cleanup to inspect cluster
TEST_SKIP_CLEANUP=true make test-kind

# Collect logs for debugging
make kind-logs
```

### Log Analysis

```bash
# View test logs
cat artifacts/test-summary.txt

# View pod logs
cat artifacts/<namespace>/<pod-name>/*.log

# View events
cat artifacts/<namespace>/events.log
```

## Contributing

### Adding New Tests

1. Create a new test file in `test/e2e/tests/`:

```go
package tests

import (
    "testing"
    "github.com/quantum/quantum/test/e2e"
)

func TestMyNewTest(t *testing.T) {
    suite := tests.NewMyTestSuite(framework)
    suite.TestMyFeature(t)
}
```

2. Add to `main_test.go`:

```go
func TestMyNewSuite(t *testing.T) {
    suite := tests.NewMyTestSuite(framework)
    suite.TestMyFeature(t)
}
```

3. Add Makefile target:

```makefile
test-mynew: ## Run my new tests
    @$(GO) test -v ./test/e2e/... -run='TestMyNewSuite'
```

### Best Practices

- **Use Test Suites**: Organize related tests into suites
- **Cleanup Resources**: Always clean up created resources
- **Retry Logic**: Use retry logic for flaky operations
- **Logging**: Add descriptive log messages
- **Assertions**: Use clear assertion messages
- **Documentation**: Document test purpose and behavior

### Code Review Checklist

- [ ] Tests are idempotent (can be run multiple times)
- [ ] Tests clean up resources properly
- [ ] Tests have clear documentation
- [ ] Tests handle failures gracefully
- [ ] Tests have appropriate timeouts
- [ ] Tests log important information

## License

Copyright 2025 QuantumHPC. Licensed under the Apache License, Version 2.0.
