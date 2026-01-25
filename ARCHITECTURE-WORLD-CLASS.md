# Quantum: World-Class Distributed Systems Architecture

## Design Principles (10/10 Quality)

1. **Separation of Concerns** - Control plane, data plane, and agents are distinct
2. **Event-Driven** - All state changes propagate via events (not polling)
3. **Eventually Consistent** - Handle network partitions gracefully
4. **Horizontally Scalable** - No single point of failure
5. **Observable** - Every operation is traceable
6. **Secure by Default** - mTLS everywhere, zero-trust

---

## System Architecture

```
┌─────────────────────────────────────────────────────────────────────────────────┐
│                           QUANTUM CONTROL PLANE                                  │
│                        (HA Deployment: 3+ replicas)                              │
├─────────────────────────────────────────────────────────────────────────────────┤
│                                                                                  │
│  ┌────────────────────────────────────────────────────────────────────────────┐ │
│  │                          API GATEWAY (Envoy/Kong)                          │ │
│  │   • Rate limiting, auth (JWT/OIDC), TLS termination                       │ │
│  │   • Request routing, load balancing                                        │ │
│  └───────────────────────────────┬────────────────────────────────────────────┘ │
│                                  │                                               │
│  ┌───────────────┐  ┌───────────────┐  ┌───────────────┐  ┌───────────────┐    │
│  │   API Server  │  │ Meta-Scheduler│  │  Job Manager  │  │ Cluster Mgr   │    │
│  │   (gRPC/REST) │  │               │  │               │  │               │    │
│  │               │  │ • Classify    │  │ • State FSM   │  │ • Registration│    │
│  │ • Submit      │  │ • Route       │  │ • Lifecycle   │  │ • Health check│    │
│  │ • Status      │  │ • Balance     │  │ • Retry       │  │ • Capacity    │    │
│  │ • Cancel      │  │               │  │ • Checkpoint  │  │ • Failover    │    │
│  └───────┬───────┘  └───────┬───────┘  └───────┬───────┘  └───────┬───────┘    │
│          │                  │                  │                  │             │
│  ┌───────▼──────────────────▼──────────────────▼──────────────────▼───────────┐ │
│  │                         EVENT BUS (NATS JetStream)                         │ │
│  │   Topics: jobs.submit, jobs.status, clusters.health, metrics.*             │ │
│  └───────────────────────────────┬────────────────────────────────────────────┘ │
│                                  │                                               │
│  ┌───────────────┐  ┌───────────────┐  ┌───────────────┐  ┌───────────────┐    │
│  │  PostgreSQL   │  │    Redis      │  │  TimescaleDB  │  │   S3/MinIO    │    │
│  │  (HA + WAL)   │  │  (Cache/Lock) │  │  (Metrics)    │  │  (Artifacts)  │    │
│  │               │  │               │  │               │  │               │    │
│  │ • Jobs        │  │ • Session     │  │ • GPU metrics │  │ • Logs        │    │
│  │ • Users       │  │ • Rate limit  │  │ • Cost data   │  │ • Checkpoints │    │
│  │ • Clusters    │  │ • Pub/Sub     │  │ • Audit trail │  │ • Models      │    │
│  └───────────────┘  └───────────────┘  └───────────────┘  └───────────────┘    │
│                                                                                  │
└─────────────────────────────────────────────────────────────────────────────────┘
                                       │
                    ┌──────────────────┼──────────────────┐
                    │                  │                  │
                    ▼                  ▼                  ▼
┌───────────────────────────┐ ┌───────────────────────────┐ ┌───────────────────────────┐
│   CLUSTER: TRAINING       │ │   CLUSTER: INFERENCE      │ │   CLUSTER: BATCH          │
│   (SUNK/Slinky + K8s)     │ │   (Native K8s)            │ │   (Kueue/Armada)          │
├───────────────────────────┤ ├───────────────────────────┤ ├───────────────────────────┤
│                           │ │                           │ │                           │
│  ┌─────────────────────┐  │ │  ┌─────────────────────┐  │ │  ┌─────────────────────┐  │
│  │   Quantum Agent     │  │ │  │   Quantum Agent     │  │ │  │   Quantum Agent     │  │
│  │                     │  │ │  │                     │  │ │  │                     │  │
│  │ • gRPC to control   │  │ │  │ • gRPC to control   │  │ │  │ • gRPC to control   │  │
│  │ • Job reconciler    │  │ │  │ • Deployment ctrl   │  │ │  │ • Kueue controller  │  │
│  │ • Metrics collector │  │ │  │ • HPA manager       │  │ │  │ • Workload manager  │  │
│  │ • Log streamer      │  │ │  │ • DRA coordinator   │  │ │  │ • Log streamer      │  │
│  └─────────────────────┘  │ │  └─────────────────────┘  │ │  └─────────────────────┘  │
│           │               │ │           │               │ │           │               │
│           ▼               │ │           ▼               │ │           ▼               │
│  ┌─────────────────────┐  │ │  ┌─────────────────────┐  │ │  ┌─────────────────────┐  │
│  │  SUNK/Slinky        │  │ │  │  Native K8s         │  │ │  │  Kueue              │  │
│  │  slurmctld on K8s   │  │ │  │  Scheduler          │  │ │  │  ClusterQueue       │  │
│  │                     │  │ │  │                     │  │ │  │  LocalQueue         │  │
│  │ • REST API          │  │ │  │ • Karpenter         │  │ │  │                     │  │
│  │ • Topology plugin   │  │ │  │ • HPA/VPA           │  │ │  │ • Fair share        │  │
│  │ • Backfill          │  │ │  │ • DRA               │  │ │  │ • Gang scheduling   │  │
│  │ • Checkpoint        │  │ │  │ • MIG/Time-slice    │  │ │  │ • Preemption        │  │
│  └─────────────────────┘  │ │  └─────────────────────┘  │ │  └─────────────────────┘  │
│           │               │ │           │               │ │           │               │
│           ▼               │ │           ▼               │ │           ▼               │
│  ┌─────────────────────┐  │ │  ┌─────────────────────┐  │ │  ┌─────────────────────┐  │
│  │  GPU Nodes          │  │ │  │  GPU Nodes          │  │ │  │  GPU Nodes          │  │
│  │  H100 (NVLink)      │  │ │  │  L4/T4 (inference)  │  │ │  │  A100 (mixed)       │  │
│  │  InfiniBand         │  │ │  │  Auto-scaled        │  │ │  │  Spot + On-demand   │  │
│  └─────────────────────┘  │ │  └─────────────────────┘  │ │  └─────────────────────┘  │
│                           │ │                           │ │                           │
└───────────────────────────┘ └───────────────────────────┘ └───────────────────────────┘
```

---

## Component Deep-Dives

### 1. Meta-Scheduler (Core IP)

**Location:** `pkg/scheduler/meta/`

```go
// MetaScheduler is the brain of Quantum
type MetaScheduler interface {
    // Classify workload and determine optimal backend
    ClassifyWorkload(ctx context.Context, w *WorkloadCharacteristics) (*SchedulingDecision, error)

    // Multi-factor scoring for backend selection
    ScoreBackends(ctx context.Context, w *WorkloadCharacteristics) ([]BackendScore, error)

    // Real-time rebalancing across clusters
    Rebalance(ctx context.Context) error

    // Predictive scaling based on historical patterns
    PredictCapacity(ctx context.Context, horizon time.Duration) (*CapacityPrediction, error)
}

// Routing decision with full audit trail
type SchedulingDecision struct {
    Backend         SchedulerBackend
    Cluster         string
    Queue           string
    Priority        int
    Reason          string

    // Scoring breakdown (for explainability)
    Scores          map[string]float64

    // Alternatives considered
    Alternatives    []AlternativeDecision

    // Estimated metrics
    EstimatedWaitTime    time.Duration
    EstimatedCost        float64
    EstimatedCompletion  time.Time
}
```

**Routing Algorithm (Production-Grade):**

```go
func (s *UnifiedScheduler) ClassifyWorkload(ctx context.Context, w *WorkloadCharacteristics) (*SchedulingDecision, error) {
    span, ctx := opentracing.StartSpanFromContext(ctx, "MetaScheduler.ClassifyWorkload")
    defer span.Finish()

    // 1. Get eligible backends (filter by capability + availability)
    eligible, err := s.filterEligibleBackends(ctx, w)
    if err != nil {
        return nil, fmt.Errorf("filter backends: %w", err)
    }

    // 2. Score each backend using multi-factor model
    scores := make([]BackendScore, 0, len(eligible))
    for _, backend := range eligible {
        score := s.scoreBackend(ctx, backend, w)
        scores = append(scores, score)
    }

    // 3. Sort by score (descending)
    sort.Slice(scores, func(i, j int) bool {
        return scores[i].Total > scores[j].Total
    })

    // 4. Select best backend
    if len(scores) == 0 {
        return nil, ErrNoEligibleBackend
    }

    best := scores[0]

    // 5. Build decision with full audit trail
    decision := &SchedulingDecision{
        Backend:  best.Backend,
        Cluster:  best.Cluster,
        Queue:    s.selectQueue(ctx, best, w),
        Priority: s.calculatePriority(w),
        Reason:   best.Reason,
        Scores:   best.Factors,
        Alternatives: buildAlternatives(scores[1:]),
        EstimatedWaitTime:   best.EstimatedWait,
        EstimatedCost:       best.EstimatedCost,
        EstimatedCompletion: time.Now().Add(best.EstimatedWait).Add(w.EstimatedDuration),
    }

    // 6. Emit decision event for audit
    s.eventBus.Publish("scheduling.decision", decision)

    return decision, nil
}

// Multi-factor scoring model
func (s *UnifiedScheduler) scoreBackend(ctx context.Context, backend BackendDriver, w *WorkloadCharacteristics) BackendScore {
    factors := make(map[string]float64)

    // Factor 1: Workload fit (40%)
    // Does this backend's optimal workload class match?
    factors["workload_fit"] = s.scoreWorkloadFit(backend.Capabilities(), w) * 0.40

    // Factor 2: Queue depth (20%)
    // Lower queue = faster start
    health, _ := backend.Health(ctx)
    factors["queue_depth"] = s.scoreQueueDepth(health) * 0.20

    // Factor 3: Cost efficiency (20%)
    // Cheaper is better (if cost-sensitive)
    factors["cost"] = s.scoreCost(backend, w) * 0.20

    // Factor 4: Topology match (10%)
    // Does cluster have required topology?
    factors["topology"] = s.scoreTopology(backend.Capabilities(), w) * 0.10

    // Factor 5: Historical success rate (10%)
    // Backends with higher success rates preferred
    factors["success_rate"] = s.scoreSuccessRate(backend.Name()) * 0.10

    total := 0.0
    for _, v := range factors {
        total += v
    }

    return BackendScore{
        Backend: backend.Name(),
        Total:   total,
        Factors: factors,
        Reason:  s.buildReason(factors),
    }
}
```

---

### 2. SUNK/Slinky Integration

**What is SUNK/Slinky?**
- **SUNK** (Slurm Under Kubernetes) - CoreWeave's Slurm controller running on K8s
- **Slinky** - SchedMD's official K8s integration for Slurm

**Why Slurm for Training?**
| Feature | Slurm | Kubernetes |
|---------|-------|------------|
| Topology awareness | Native (tree, dragonfly, fat-tree) | Limited (topology manager) |
| Backfill scheduling | Decades of optimization | Basic |
| Gang scheduling | Native, guaranteed | Best-effort |
| Checkpoint/restart | DMTCP/BLCR integration | Application-level |
| 10,000+ node jobs | Proven (ORNL, NERSC) | Unproven |

**Integration Architecture:**

```go
// pkg/scheduler/meta/backend_sunk.go

// SUNKDriver integrates with SUNK/Slinky via:
// 1. REST API (slurmrestd)
// 2. Kubernetes CRDs (SlurmCluster, SlurmJob)
// 3. Direct slurmd communication (advanced)
type SUNKDriver struct {
    // REST API client for slurmrestd
    restClient    *SlurmRESTClient

    // K8s client for SUNK CRDs
    k8sClient     client.Client

    // NATS connection for job events
    eventBus      *nats.Conn

    // Cluster configuration
    clusterName   string
    partition     string

    // Topology cache (refreshed periodically)
    topologyCache *TopologyCache
}

// Submit job to SUNK
func (d *SUNKDriver) Submit(ctx context.Context, workload interface{}, config map[string]interface{}) (string, error) {
    span, ctx := opentracing.StartSpanFromContext(ctx, "SUNK.Submit")
    defer span.Finish()

    // 1. Convert workload to SlurmJobSpec
    slurmSpec, err := d.toSlurmJobSpec(workload, config)
    if err != nil {
        return "", fmt.Errorf("convert to slurm spec: %w", err)
    }

    // 2. Apply topology hints
    if topology := config["topology"]; topology != nil {
        slurmSpec.Constraint = d.buildTopologyConstraint(topology.(string))
    }

    // 3. Submit via REST API or CRD
    var jobID string
    if d.preferRESTAPI() {
        jobID, err = d.submitViaREST(ctx, slurmSpec)
    } else {
        jobID, err = d.submitViaCRD(ctx, slurmSpec)
    }

    if err != nil {
        return "", err
    }

    // 4. Emit job submitted event
    d.eventBus.Publish("jobs.submitted", &JobSubmittedEvent{
        JobID:   jobID,
        Backend: BackendSlurm,
        Cluster: d.clusterName,
    })

    return fmt.Sprintf("slurm/%s/%s", d.clusterName, jobID), nil
}

// Submit via SUNK CRD (Kubernetes-native)
func (d *SUNKDriver) submitViaCRD(ctx context.Context, spec *SlurmJobSpec) (string, error) {
    // Create SlurmJob CRD
    slurmJob := &unstructured.Unstructured{
        Object: map[string]interface{}{
            "apiVersion": "sunk.coreweave.com/v1alpha1",
            "kind":       "SlurmJob",
            "metadata": map[string]interface{}{
                "name":      spec.Name,
                "namespace": "slurm-system",
            },
            "spec": map[string]interface{}{
                "script":    spec.Script,
                "partition": spec.Partition,
                "nodes":     spec.Nodes,
                "gpus":      spec.GPUs,
                "time":      spec.Time,
                "constraint": spec.Constraint,
            },
        },
    }

    if err := d.k8sClient.Create(ctx, slurmJob); err != nil {
        return "", err
    }

    return slurmJob.GetName(), nil
}
```

---

### 3. Event-Driven Job State Machine

**Job Lifecycle:**

```
                    ┌─────────┐
                    │ CREATED │
                    └────┬────┘
                         │ submit
                         ▼
┌─────────┐        ┌─────────┐        ┌─────────┐
│ FAILED  │◄───────│ PENDING │───────►│ RUNNING │
└─────────┘  error └────┬────┘ start  └────┬────┘
     ▲                  │                  │
     │                  │ cancel           │ complete
     │                  ▼                  ▼
     │           ┌──────────┐       ┌───────────┐
     └───────────│ CANCELLED│       │ COMPLETED │
                 └──────────┘       └───────────┘
                       ▲                  │
                       │                  │ checkpoint
                       │                  ▼
                       │           ┌───────────┐
                       └───────────│CHECKPOINTED│
                                   └───────────┘
```

**Event Bus Topics:**

```
jobs.created      - New job submitted
jobs.pending      - Job queued for scheduling
jobs.scheduled    - Backend selected, job assigned
jobs.running      - Job started execution
jobs.completed    - Job finished successfully
jobs.failed       - Job failed
jobs.cancelled    - Job cancelled by user
jobs.checkpointed - Job checkpointed (for preemption/restart)

clusters.registered  - New cluster joined
clusters.health      - Cluster health update
clusters.capacity    - Capacity change

metrics.gpu         - GPU utilization metrics
metrics.cost        - Cost tracking events
```

---

### 4. Cluster Agent Architecture

**Location:** `cmd/agent/`, `pkg/agent/`

```go
// Agent runs on each cluster and communicates with control plane
type Agent struct {
    // Identity
    clusterID   string
    clusterName string

    // Control plane connection
    controlPlane *grpc.ClientConn

    // Local K8s client
    k8sClient   client.Client

    // Backend driver (Kueue, Volcano, SUNK, Native)
    backend     meta.BackendDriver

    // Event handlers
    eventBus    *nats.Conn

    // Metrics collector
    metrics     *MetricsCollector

    // Log streamer
    logStreamer *LogStreamer
}

func (a *Agent) Run(ctx context.Context) error {
    g, ctx := errgroup.WithContext(ctx)

    // 1. Register with control plane
    g.Go(func() error {
        return a.registerWithControlPlane(ctx)
    })

    // 2. Start heartbeat loop
    g.Go(func() error {
        return a.heartbeatLoop(ctx)
    })

    // 3. Watch for job assignments
    g.Go(func() error {
        return a.watchJobAssignments(ctx)
    })

    // 4. Collect and stream metrics
    g.Go(func() error {
        return a.collectMetrics(ctx)
    })

    // 5. Stream logs to control plane
    g.Go(func() error {
        return a.streamLogs(ctx)
    })

    return g.Wait()
}
```

---

### 5. Production Deployment

```yaml
# deploy/helm/quantum-control-plane/values.yaml
replicaCount: 3

image:
  repository: quantum/control-plane
  tag: v1.0.0

resources:
  requests:
    cpu: 2
    memory: 4Gi
  limits:
    cpu: 4
    memory: 8Gi

# High Availability
podDisruptionBudget:
  minAvailable: 2

# Autoscaling
autoscaling:
  enabled: true
  minReplicas: 3
  maxReplicas: 10
  targetCPUUtilization: 70

# Database
postgresql:
  enabled: true
  replication:
    enabled: true
    slaveReplicas: 2
  persistence:
    size: 100Gi

# Event Bus
nats:
  enabled: true
  cluster:
    enabled: true
    replicas: 3
  jetstream:
    enabled: true

# Cache
redis:
  enabled: true
  cluster:
    enabled: true
    slaveCount: 2

# Observability
prometheus:
  enabled: true
jaeger:
  enabled: true
```

---

## Quality Metrics (10/10 Standard)

| Metric | Target | How |
|--------|--------|-----|
| **Availability** | 99.99% | HA deployment, automatic failover |
| **Latency (p99)** | <100ms | Caching, connection pooling |
| **Throughput** | 10K jobs/sec | Horizontal scaling, event-driven |
| **Data Durability** | 99.999999999% | PostgreSQL WAL + S3 backups |
| **Recovery Time** | <30 sec | Leader election, stateless workers |
| **Test Coverage** | >80% | Unit + integration + E2E tests |

---

## Implementation Priority

### Phase 1: Core (Week 1-2)
1. ✅ Meta-scheduler with multi-factor scoring
2. ✅ Backend drivers (Kueue, Volcano, SUNK, Native)
3. 🔄 Event bus integration (NATS)
4. 🔄 PostgreSQL persistence layer

### Phase 2: Agents (Week 3-4)
1. Cluster agent with gRPC
2. Job reconciliation controller
3. Metrics collection (DCGM)
4. Log streaming

### Phase 3: Production (Week 5-6)
1. Helm charts
2. Observability (Prometheus, Jaeger)
3. Load testing
4. Documentation

### Phase 4: Enterprise (Week 7-8)
1. RBAC / Multi-tenancy
2. Cost allocation
3. Audit logging
4. SLA policies
