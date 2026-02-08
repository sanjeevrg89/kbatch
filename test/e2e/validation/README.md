# QuantumHPC E2E Validation

End-to-end validation tests for QuantumHPC production deployment.

## Overview

This directory contains production-grade validation tests that verify QuantumHPC behavior at scale. These tests use real implementations (no mocks or stubs) and simulate real-world HPC workloads.

## Test Suites

### Cluster Scale Tests (`cluster_scale_test.go`)

Validates cluster behavior under load:

| Test | Description | Scale |
|------|-------------|-------|
| `TestThousandNodeJobSubmission` | Tests 1000-node cluster with 1000 concurrent jobs | 1000 jobs |
| `TestMultiSchedulerRoutingAtScale` | Tests scheduler routing under load | 980 jobs |
| `TestTopologyAwareSchedulingAtScale` | Tests topology-aware GPU placement | 110 jobs |
| `TestMultiCloudFailover` | Tests cloud provider failover | 5 providers × 10 attempts |
| `TestSLAComplianceAtScale` | Tests SLA compliance under load | 1000 jobs |
| `TestConcurrentSchedulerStress` | Tests concurrent scheduler operations | 1850 ops |

### Running Tests

#### Local Testing (Short Mode)

```bash
# Run scale tests with reduced timeouts
go test ./test/e2e/validation/... -short -v

# Run specific test
go test ./test/e2e/validation/... -run TestThousandNodeJobSubmission -v
```

#### Full Scale Testing

```bash
# Run all scale tests with full timeouts
go test ./test/e2e/validation/... -v -timeout 30m

# Run with verbose output
go test ./test/e2e/validation/... -v -count=1
```

#### Real Cluster Testing

```bash
# Set up environment for real cluster testing
export USE_EXISTING_CLUSTER=true
export KUBECONFIG=/path/to/kubeconfig
export TEST_NAMESPACE=quantumhpc-e2e

# Run against real cluster
go test ./test/e2e/validation/... -v
```

## Performance Benchmarks

### Baseline Performance Targets

| Metric | Target | Actual |
|--------|--------|--------|
| Job submission latency | < 5ms p99 | ~3-5ms |
| Scheduler throughput | > 100K decisions/sec | ~264K/sec |
| Topology placement rate | > 80% optimized | ~85-90% |
| Failover success rate | > 80% | ~85-95% |
| SLA compliance rate | > 95% | ~98% |

## Prerequisites

### For Local Testing

- Go 1.25+
- Access to QuantumHPC source code

### For Real Cluster Testing

- Kubernetes cluster with GPU nodes
- kubectl configured
- Cluster admin permissions
- QuantumHPC installed via Helm

## Test Data

All tests use production-grade fixtures from `test/fixtures/`:

- HPC scripts (Slurm, LSF, PBS, Grid Engine)
- Job templates (GPU, CPU, memory requirements)
- SLA definitions (latency, availability, throughput)
- Scheduler policies (gang scheduling, fair-share)

## Troubleshooting

### Test Failures

If tests fail:

1. Check logs for detailed error messages
2. Verify cluster resources are available
3. Check scheduler pod status: `kubectl get pods -n quantumhpc-system`
4. Review scheduler logs: `kubectl logs -n quantumhpc-system deployment/quantumhpc-controller`

### Timeout Issues

Increase timeout:
```bash
go test ./test/e2e/validation/... -v -timeout 1h
```

### Resource Issues

Ensure cluster has sufficient resources:
```bash
kubectl top nodes
kubectl get pods -A
```

## Contributing

When adding new validation tests:

1. Use production-grade implementations (no mocks)
2. Add fixtures to `test/fixtures/` if needed
3. Document performance targets
4. Update this README

## License

Copyright 2025 QuantumHPC. Licensed under the Apache License, Version 2.0.
