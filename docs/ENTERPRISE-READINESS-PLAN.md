# Enterprise Readiness Plan

**Date:** 2025-02-04
**Status:** Draft
**Purpose:** Address expert reviewer concerns and demonstrate production readiness

---

## Executive Summary

This document outlines the plan to address three key concerns raised by technical reviewers:

1. **Testing depth** - Achieve >80% test coverage with load testing
2. **Operational complexity** - Simplify to 3 clouds, 4 backends
3. **Commercial viability** - SLAs, runbooks, partner strategy

---

## Concern #1: Testing Depth

### Current State (Actual Measurement)

```
go test ./... -cover
```

| Package | Coverage | Status |
|---------|----------|--------|
| pkg/validate | 87.1% | ✅ Excellent |
| pkg/parser | 84.9% | ✅ Excellent |
| pkg/translate | 84.2% | ✅ Excellent |
| pkg/slurm | 80.6% | ✅ Good |
| pkg/config | 80.0% | ✅ Good |
| pkg/lambda | 86.3% | ✅ Excellent |
| pkg/admission | 74.5% | ⚠️ Needs +5% |
| pkg/audit | 75.6% | ⚠️ Needs +5% |
| pkg/cloud/aws | 70.9% | ⚠️ Needs +10% |
| pkg/cloud/unified | 61.7% | ⚠️ Needs +20% |
| pkg/autoscaling | 47.1% | ❌ Gap |
| pkg/cloud/coreweave | 49.1% | **Will be removed** |
| pkg/intelligence | 42.3% | ⚠️ Gap |
| pkg/cloud/gcp | 40.1% | ⚠️ Needs +40% |
| pkg/security | 37.7% | ❌ Gap |
| pkg/cloud/crusoe | 41.1% | **Will be removed** |
| pkg/cloud/azure | 31.6% | ❌ Gap |
| pkg/scheduler | 31.9% | ❌ Gap |
| pkg/api | 38.6% | ❌ Gap |
| pkg/jobs | 27.3% | ❌ Gap |
| pkg/events | 22.9% | ❌ Gap |
| pkg/orchestration | 10.0% | ❌ Gap |
| pkg/k8s | 5.6% | ❌ Gap |
| pkg/storage | 8.2% | ❌ Gap |
| **Overall** | **~35%** | ❌ **Below 80% target** |

### Gap Analysis

- **Claimed:** 85% coverage (based on TEST-COVERAGE-REPORT.md estimates)
- **Actual:** ~35% coverage (measured)
- **Gap:** The previous report only covered API/SDK, not core packages

### Action Plan

#### Phase 1: Critical Path Coverage (Week 1-2)
Target: Get core packages to 80%+

| Package | Target | Priority | Effort |
|---------|--------|----------|--------|
| pkg/scheduler | 80% | P0 | 2 days |
| pkg/orchestration | 80% | P0 | 3 days |
| pkg/jobs | 80% | P0 | 2 days |
| pkg/events | 80% | P1 | 1 day |
| pkg/k8s | 70% | P1 | 2 days |

#### Phase 2: Cloud Provider Coverage (Week 3)
Target: AWS/GCP/Azure at 80%+

| Provider | Current | Target | Effort |
|----------|---------|--------|--------|
| AWS | 70.9% | 85% | 2 days |
| GCP | 40.1% | 80% | 3 days |
| Azure | 31.6% | 80% | 3 days |

#### Phase 3: Load Testing (Week 4)
Target: Validate 10K jobs/sec

```bash
# Run load test
cd test/loadtest
go test -v -run TestLoadTest_10KJobs

# Expected results:
# - 10,000 jobs submitted successfully
# - p99 latency < 100ms
# - Zero job loss
# - Throughput: 100+ jobs/sec sustained
```

### CI/CD Integration

```yaml
# .github/workflows/test.yml
name: Tests
on: [push, pull_request]

jobs:
  coverage:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3
      - uses: actions/setup-go@v4
        with:
          go-version: '1.21'
      - name: Run tests with coverage
        run: |
          go test ./... -cover -coverprofile=coverage.out
          go tool cover -func=coverage.out | grep total
      - name: Check coverage threshold
        run: |
          COVERAGE=$(go tool cover -func=coverage.out | grep total | awk '{print $3}' | sed 's/%//')
          if (( $(echo "$COVERAGE < 80" | bc -l) )); then
            echo "Coverage $COVERAGE% is below 80% threshold"
            exit 1
          fi
```

---

## Concern #2: Operational Complexity

### Simplification Strategy

**Before:**
- 12 cloud providers
- 5 backend schedulers
- Combinatorial testing nightmare

**After:**
- 3 cloud providers (AWS, GCP, Azure)
- 2 backend schedulers (Kueue, Native K8s)
- Clear testing matrix

### Cloud Provider Simplification

| Provider | Status | Action |
|----------|--------|--------|
| **AWS** | Keep | Primary focus - 85% of enterprise customers |
| **GCP** | Keep | Strong TPUs + Kubernetes |
| **Azure** | Keep | Enterprise Windows + Linux workloads |
| Oracle | Remove | Move to `pkg/cloud/deprecated/` |
| CoreWeave | Remove | Move to `pkg/cloud/deprecated/` |
| Crusoe | Remove | Move to `pkg/cloud/deprecated/` |
| Lambda | Remove | Move to `pkg/cloud/deprecated/` |
| RunPod | Not implemented | Deprioritize |
| Vast.ai | Not implemented | Deprioritize |
| Modal | Not implemented | Deprioritize |
| Baseten | Not implemented | Deprioritize |

**Implementation:**
```bash
mkdir -p pkg/cloud/deprecated
git mv pkg/cloud/oracle pkg/cloud/deprecated/
git mv pkg/cloud/coreweave pkg/cloud/deprecated/
git mv pkg/cloud/crusoe pkg/cloud/deprecated/
git mv pkg/cloud/lambda pkg/cloud/deprecated/
```

### Backend Scheduler Strategy

| Backend | Status | Use Case | Priority |
|---------|--------|----------|----------|
| **Kueue** | Keep | Batch training, quota management, fair-share, cohort scheduling | ✅ P0 |
| **Native K8s** | Keep | Inference, KEDA scale-to-zero, HPA, **native gang scheduling (1.35+)** | ✅ P0 |
| **QuantumSlurm** | Keep | Large-scale training (256+ GPUs), topology-aware, NVLink, proven at scale | ✅ P0 |
| **Volcano** | Remove | Redundant — K8s 1.35+ has native gang scheduling | ❌ |
| Armada | Remove | Never fully implemented | ❌ |

**3 Backends — Clean Decision Tree:**

```
┌─────────────────────────────────────────────────────────────────┐
│                    META-SCHEDULER DECISION TREE                  │
├─────────────────────────────────────────────────────────────────┤
│                                                                  │
│  Workload Type?                                                  │
│       │                                                          │
│       ├─→ Inference (Serving)                                   │
│  │     │   └─→ Native K8s + KEDA + HPA + Native Gang Sched      │
│  │                                                              │
│       ├─→ Training < 256 GPUs                                   │
│  │     │   └─→ Kueue (batch API, quota, fair-share)             │
│  │                                                              │
│       └─→ Training ≥ 256 GPUs, NVLink, topology-aware           │
│           └─→ QuantumSlurm (our Slurm-on-K8s implementation)    │
│                                                                  │
└─────────────────────────────────────────────────────────────────┘
```

**Why 3 Backends is Optimal:**

| Concern | Solution |
|---------|----------|
| **Gang scheduling** | K8s 1.35+ native (Coscheduling) — no need for Volcano |
| **Batch training** | Kueue with ClusterQueue/LocalQueue, cohort scheduling |
| **Large-scale** | QuantumSlurm for proven 1000+ node jobs |
| **Inference** | Native K8s + KEDA scale-to-zero |

**Testing Matrix (3 Clouds × 3 Backends = 9 Combinations)**

| Cloud × Backend | AWS | GCP | Azure |
|-----------------|-----|-----|-------|
| Kueue | ✅ P0 | ✅ P1 | ✅ P1 |
| Native K8s | ✅ P0 | ✅ P1 | ✅ P1 |
| QuantumSlurm | ✅ P0 | ✅ P1 | ✅ P1 |

Total test combinations: **9** (down from 60, down from 12 with Volcano)

---

## Concern #3: Commercial Viability

### SLA Commitments

#### Service Level Agreement (SLA)

| Metric | Commitment | Measurement | Credit |
|--------|------------|-------------|--------|
| **API Availability** | 99.9% uptime | Monthly | 10% credit for <99.9% |
| **Job Submission** | <100ms p99 latency | Daily | 5% credit for >100ms |
| **Job Success Rate** | 99.5% | Monthly | 10% credit for <99% |
| **Data Durability** | 99.999999999% (11 9's) | Continuous | 100% credit for data loss |
| **Support Response** | <4 hour P1 | Per ticket | 10% credit for >4hr |

#### Exclusions
- Scheduled maintenance (48h notice)
- Customer-provided scripts failures
- Third-party cloud outages
- Beta features

### Support Tiers

| Tier | Target | Price | Response Time | Features |
|------|--------|-------|---------------|----------|
| **Community** | Startups/Dev | Free | 48h | Discord, docs |
| **Professional** | Mid-size | $500/mo | 24h | Email, Slack |
| **Enterprise** | Large orgs | $5,000/mo | 4h P1 | Dedicated, onboarding |
| **Strategic** | F500 | Custom | 1h P1 | 24/7, architecture review |

### Partner Strategy

#### Problem: Solo founder cannot support enterprise SLAs alone

#### Solution: Reseller + MSP Partner Program

**Partner Tiers:**

1. **Referral Partner** (10% commission)
   - Simply refer customers
   - No support responsibility
   - Good for: VCs, advisors, influencers

2. **Reseller Partner** (25% margin)
   - Resell Quantum with their brand
   - Provide first-line support
   - Good for: Regional cloud providers, MSPs

3. **Strategic Partner** (Revenue share)
   - Deep integration (e.g., SUNK, Karpenter)
   - Co-marketing
   - Good for: CoreWeave, cloud vendors

**Target Partners:**

| Company Type | Targets | Value Prop |
|--------------|----------|------------|
| **Cloud MSPs** | Rackspace, DXC Technology | They have support staff, we have tech |
| **Regional Clouds** | Europe/Asia providers | They want K8s expertise |
| **HPC Vars** | Dell HPC, HPE Cray | They want cloud strategy |
| **Kubernetes Vendors** | SUSE, Canonical | Bundle with their K8s distro |

**Partner Enablement:**
- Certification program (2-day training)
- Deal registration
- MDF (Market Development Funds)
- Shared territory assignments

---

## Operational Runbooks

### Deployment Runbook

#### Prerequisites Checklist
- [ ] AWS/GCP/Azure credentials configured
- [ ] Kubernetes cluster (EKS/GKE/AKS) ready
- [ ] Domain name and TLS certificate
- [ ] PostgreSQL database (RDS/Cloud SQL)
- [ ] NATS JetStream (or use managed)
- [ ] Monitoring (Prometheus + Grafana)

#### Deployment Steps

```bash
# 1. Clone and configure
git clone https://github.com/quantum/quantum.git
cd quantum
cp deploy/config.example.yaml deploy/config.yaml
# Edit deploy/config.yaml with your values

# 2. Deploy control plane
helm repo add quantum https://charts.quantumhpc.io
helm install quantum-control-plane deploy/helm/quantum/ \
  --namespace quantum-system \
  --create-namespace \
  --values deploy/config.yaml

# 3. Verify deployment
kubectl get pods -n quantum-system
# Expected: 3/3 pods running

# 4. Run smoke tests
kubectl run smoke-test --image=quantum/smoke-test:latest --restart=Never
```

#### Validation Checks
- [ ] All pods in Running state
- [ ] No crash loops
- [ ] API health endpoint returns 200
- [ ] Smoke test job succeeds
- [ ] Metrics visible in Grafana

### Troubleshooting Runbook

#### Common Issues

**1. Jobs stuck in PENDING state**
```bash
# Check Kueue admission
kubectl get clusterqueue
kubectl get localqueue

# Check resource quotas
kubectl describe resourcequota -n quantum-system

# Common fixes:
# - Increase ClusterQueue quota
# - Check for namespace quota limits
# - Verify Kueue controller is running
```

**2. High API latency (>100ms p99)**
```bash
# Check API server metrics
kubectl top pod -n quantum-system -l app=quantum-api

# Check database connections
kubectl exec -n quantum-system deployment/quantum-api -- \
  psql $DB_URL -c "SELECT count(*) FROM pg_stat_activity;"

# Common fixes:
# - Scale API replicas
# - Add database connection pooling (PgBouncer)
# - Enable API response caching
```

**3. Cloud provider API errors**
```bash
# Check cloud provider status
aws autoscaling describe-scaling-activities --auto-scaling-group-name quantum-nodes

# Check rate limits
kubectl get configmap -n quantum-system quantum-cloud-config -o yaml

# Common fixes:
# - Increase AWS/GCP/Azure API quotas
# - Add exponential backoff
# - Enable request caching
```

**4. Agent not registering**
```bash
# Check agent logs
kubectl logs -n quantum-system -l app=quantum-agent --tail=100

# Check gRPC connectivity
kubectl exec -n quantum-system deployment/quantum-api -- \
  curl -v http://quantum-agent:9000/health

# Common fixes:
# - Verify agent has correct API credentials
# - Check network policies allow agent->API
# - Ensure mTLS certificates are valid
```

### SRE Runbook

#### On-Call Procedures

**Alert: HighJobFailureRate**
```yaml
severity: P1
threshold: >5% job failure rate over 5m
runbook: |
  1. Check job status breakdown
  2. Identify failure pattern (OOM, timeout, API error)
  3. Check recent deployments
  4. Escalate to engineering if >10%
```

**Alert: APILatencyHigh**
```yaml
severity: P2
threshold: p99 latency >200ms over 5m
runbook: |
  1. Check API server CPU/memory
  2. Check database query performance
  3. Check network latency to agents
  4. Scale API if needed
```

**Alert: ClusterNotReady**
```yaml
severity: P1
threshold: Any cluster NotReady for >2m
runbook: |
  1. Check cluster agent health
  2. Verify network connectivity
  3. Check cloud provider API status
  4. Reboot agent if unhealthy
```

#### Escalation Matrix

| Severity | Response Time | Escalation |
|----------|---------------|------------|
| P0 - Outage | 15 min | → CTO → Founder |
| P1 - Critical | 1 hour | → Engineering lead |
| P2 - High | 4 hours | → Engineering |
| P3 - Medium | Next business day | → Support |

---

## Timeline

### Week 1-2: Testing
- [ ] Increase coverage to 80% on core packages
- [ ] Add integration tests
- [ ] Setup CI/CD coverage enforcement

### Week 3: Simplification
- [ ] Remove 4 cloud providers (move to deprecated)
- [ ] Focus on AWS/GCP/Azure
- [ ] Deprioritize Volcano, focus on Kueue

### Week 4: Documentation
- [ ] Complete SLA document
- [ ] Finalize runbooks
- [ ] Publish partner program

### Week 5-6: Validation
- [ ] Run load tests (10K jobs/sec)
- [ ] End-to-end testing
- [ ] Security audit

---

## Success Criteria

| Metric | Target | How to Measure |
|--------|--------|----------------|
| Test Coverage | >80% | `go test -cover` |
| Load Testing | 10K jobs/sec | `test/loadtest` |
| API Latency | <100ms p99 | Prometheus metrics |
| Support Docs | Complete | Runbook checklist |
| Partner Pipeline | 5 signed | CRM tracking |

---

**Next Steps:**
1. Review this plan with technical advisors
2. Prioritize items based on customer feedback
3. Assign owners to each initiative
4. Set weekly check-ins
