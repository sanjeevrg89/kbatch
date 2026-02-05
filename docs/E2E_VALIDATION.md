# E2E Test Validation Guide

## Overview

The E2E tests in `test/e2e/tests/` provide comprehensive coverage but have not been validated on real Kubernetes clusters.

## Test Suites

| Test Suite | File | Coverage |
|------------|------|----------|
| Job Submission | `job_submission_test.go` | Job lifecycle, cancellation, logs |
| Multi-Scheduler | `multi_scheduler_test.go` | Kueue, QuantumSlurm, routing |
| Parsers | `parsers_test.go` | Slurm, LSF, PBS, Grid Engine |
| Translators | `translators_test.go` | 13 framework support |
| Scaling | `scaling_test.go` | Auto-scaling, node provisioning |
| Failover | `failover_test.go` | Node failures, recovery |
| Performance | `performance_test.go` | Scheduling latency, throughput |

## Validation Requirements

### 1. Cluster Setup

**Minimum Requirements:**
- Kubernetes 1.25+ (any distribution: EKS, AKS, GKE, or kind/minikube)
- At least 2 nodes with GPU support
- kubectl configured
- QuantumHPC CLI installed

**Test Clusters:**
- **Local**: kind or minikube (for quick validation)
- **AWS**: EKS + Karpenter + FSx + EFA
- **Azure**: AKS + NetApp + InfiniBand
- **GCP**: GKE + Filestore + GVNic

### 2. Deployment

```bash
# Deploy QuantumHPC controller
kubectl apply -f deployments/controller/

# Install RBAC policies
kubectl apply -f deployments/rbac/

# (Optional) Deploy Kueue for multi-cluster and fair sharing
kubectl apply -f deployments/kueue/
```

### 3. Validation Steps

#### Phase 1: Basic Job Submission (Local)
```bash
# Run on kind/minikube
cd test/e2e
go test -v -run TestJobSubmissionSuite/TestSimpleJobSubmission \
  -cluster-type=kind \
  -cleanup=false
```

#### Phase 2: Multi-Scheduler (AWS/AKS/GKE)
```bash
# Run on managed Kubernetes
go test -v -run TestMultiSchedulerSuite \
  -cluster-type=eks \
  -region=us-east-1 \
  -cleanup=false
```

#### Phase 3: Framework Translators
```bash
# Test PyTorch translator
go test -v -run TestTranslatorsSuite/TestPyTorch \
  -framework=pytorch \
  -cleanup=false
```

#### Phase 4: Performance Validation
```bash
# Benchmark scheduling latency
go test -v -run TestPerformanceSuite/TestSchedulingLatency \
  -iterations=1000 \
  -report=results.json
```

### 4. Validation Checklist

- [ ] **Local Cluster (kind)**: Job submission, parsers, basic translators
- [ ] **AWS (EKS)**: Karpenter scaling, Kueue multi-cluster/fair-sharing, FSx parallel filesystem
- [ ] **Azure (AKS)**: NetApp files, InfiniBand networking
- [ ] **GCP (GKE)**: Filestore, GVNic high-performance networking
- [ ] **Multi-Scheduler**: Job routing between Kueue (multi-cluster) and QuantumSlurm (HPC/MPI)
- [ ] **Framework Support**: All 13 translators produce valid K8s resources
- [ ] **Performance**: Sub-4ms scheduling latency maintained
- [ ] **Failover**: Jobs recover from node failures
- [ ] **Scaling**: Auto-scaling responds to load changes

### 5. Success Criteria

| Metric | Target | Status |
|--------|--------|--------|
| Job Submission Success Rate | >99% | Not Validated |
| Scheduling Latency | <4ms p99 | Not Validated |
| Framework Translator Success | 13/13 | Not Validated |
| Parser Accuracy | >99% | Not Validated |
| Multi-Scheduler Routing | 100% | Not Validated |

## Current Status

**E2E Tests:** Created ✅
**Real Cluster Validation:** TODO ⚠️
**Documentation:** This guide ✅

## Next Steps

1. **Short Term** (1-2 weeks):
   - Validate on local kind cluster
   - Validate on at least one managed cloud provider (EKS/AKS/GKE)
   - Document any issues found

2. **Long Term** (1-2 months):
   - Full validation across all 3 cloud providers
   - Performance benchmarking on real GPU clusters
   - Fix any issues discovered during validation

## How to Run E2E Tests

See `test/e2e/README.md` for detailed instructions on running E2E tests.
