## QuantumHPC - TRUE World-Class HPC Scheduling Abstraction

### The Promise: 100% Slurm, Zero Kubernetes Exposure

**Users submit Slurm jobs. They never see:**
- ❌ Kueue Workloads
- ❌ Kubernetes YAML
- ❌ PriorityClasses
- ❌ ResourceFlavors
- ❌ LocalQueues

**Users get TRUE HPC scheduling:**
- ✅ Gang scheduling (all-or-nothing)
- ✅ Priority & preemption
- ✅ Fair-share scheduling
- ✅ Job dependencies
- ✅ Resource quotas
- ✅ Backfill scheduling
- ✅ Advanced reservations
- ✅ Multi-tenancy

---

## How It Works (Completely Transparent)

### Example 1: Gang Scheduling (Multi-Node Training)

**User submits:**
```bash
#!/bin/bash
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
#SBATCH --partition=gpu-queue
#SBATCH --qos=normal

torchrun train.py
```

**QuantumHPC automatically:**
1. Detects `--nodes=4` → Enables gang scheduling
2. Creates Kueue Workload with `minAvailable: 4`
3. Waits for ALL 4 nodes (32 GPUs) to be available
4. Schedules all 4 nodes simultaneously
5. If only 3 nodes available → job stays PENDING
6. No partial scheduling (all or nothing)

**User sees:**
```bash
$ squeue
JOBID    PARTITION  NAME         USER     ST  TIME  NODES
123456   gpu-queue  train.py     alice    PD  0:00  4
# Status: PENDING (waiting for 4 nodes)

# 2 minutes later, 4 nodes become available:
$ squeue
JOBID    PARTITION  NAME         USER     ST  TIME  NODES  NODELIST
123456   gpu-queue  train.py     alice    R   0:15  4      node[1-4]
# Status: RUNNING (all 4 nodes allocated simultaneously)
```

**Kubernetes reality (user never sees this):**
```yaml
apiVersion: kueue.x-k8s.io/v1beta1
kind: Workload
spec:
  podSets:
  - name: main
    count: 4
    minAvailable: 4  # Gang scheduling: all or nothing
```

---

### Example 2: Priority & Preemption

**User submits low-priority job:**
```bash
#!/bin/bash
#SBATCH --nodes=10
#SBATCH --gres=gpu:8
#SBATCH --qos=low

python train_experiment.py
```

**Job starts running, using 80 GPUs.**

**Another user submits urgent job:**
```bash
#!/bin/bash
#SBATCH --nodes=8
#SBATCH --gres=gpu:8
#SBATCH --qos=urgent

python critical_deadline.py
```

**QuantumHPC automatically:**
1. Detects `--qos=urgent` → Priority 1000
2. Detects low-priority job using 80 GPUs
3. **Preempts** low-priority job to free 64 GPUs
4. Schedules urgent job immediately
5. Re-queues preempted job

**User sees:**
```bash
# Before urgent job:
$ squeue
JOBID    PARTITION  QOS    USER   ST  TIME   NODES
111111   gpu-queue  low    bob    R   1:30:00  10

# After urgent job submitted:
$ squeue
JOBID    PARTITION  QOS    USER   ST  TIME   NODES
111111   gpu-queue  low    bob    PD  0:00    10     # Preempted, re-queued
222222   gpu-queue  urgent alice  R   0:00    8      # Running immediately
```

**Kubernetes reality (user never sees this):**
```yaml
# Urgent job gets PriorityClass with value 1000
priorityClassName: quantum-urgent

# Low-priority job gets PriorityClass with value 100
priorityClassName: quantum-low

# Kubernetes preempts lower priority pods automatically
```

---

### Example 3: Fair-Share Multi-Tenancy

**Three teams share cluster:**
- **Team A (Quant Research)**: 50% fair-share, account=quant
- **Team B (Risk)**: 30% fair-share, account=risk
- **Team C (Trading)**: 20% fair-share, account=trading

**Current usage:**
- Team A: Using 120 GPUs (75% of cluster)
- Team B: Using 0 GPUs
- Team C: Using 40 GPUs

**Team B submits job:**
```bash
#!/bin/bash
#SBATCH --nodes=8
#SBATCH --gres=gpu:8
#SBATCH --account=risk

python risk_model.py
```

**QuantumHPC automatically:**
1. Calculates Team B is **under** their fair-share
2. Team A is **over** their fair-share
3. **Increases** Team B's priority
4. **Decreases** Team A's priority
5. If needed, **preempts** Team A jobs to give Team B resources

**User sees:**
```bash
$ quantum fairshare
ACCOUNT    FAIRSHARE  USAGE   PRIORITY
quant      50%        75%     ↓ 300  (over quota)
risk       30%        0%      ↑ 900  (under quota, boosted)
trading    20%        25%     → 500  (normal)
```

**Kueue reality (user never sees this):**
```yaml
# ClusterQueue has Cohort for fair-sharing
apiVersion: kueue.x-k8s.io/v1beta1
kind: ClusterQueue
spec:
  cohort: shared-gpu-pool
  preemption:
    reclaimWithinCohort: Any  # Can preempt other queues in cohort
    withinClusterQueue: LowerPriority
```

---

### Example 4: Job Dependencies

**User submits workflow:**
```bash
# Job 1: Preprocess data
$ sbatch preprocess.sh
Submitted batch job 100001

# Job 2: Train model (depends on preprocessing)
$ sbatch --dependency=afterok:100001 train.sh
Submitted batch job 100002

# Job 3: Evaluate (depends on training)
$ sbatch --dependency=afterok:100002 evaluate.sh
Submitted batch job 100003
```

**QuantumHPC automatically:**
1. Job 100002 stays PENDING until 100001 completes successfully
2. Job 100003 stays PENDING until 100002 completes successfully
3. If 100001 fails → 100002 never runs
4. If 100002 fails → 100003 never runs

**User sees:**
```bash
$ squeue
JOBID    NAME         USER   ST  TIME   REASON
100001   preprocess   alice  R   0:30:00  None
100002   train        alice  PD  0:00     Dependency
100003   evaluate     alice  PD  0:00     Dependency

# After job 100001 completes:
JOBID    NAME         USER   ST  TIME   REASON
100002   train        alice  R   0:05:00  None
100003   evaluate     alice  PD  0:00     Dependency
```

**Kubernetes reality (user never sees this):**
```yaml
# We track dependencies in Workload annotations
apiVersion: kueue.x-k8s.io/v1beta1
kind: Workload
metadata:
  annotations:
    quantum.io/depends-on: "100001"
    quantum.io/dependency-type: "afterok"
# Admission controller blocks until dependency satisfied
```

---

### Example 5: Resource Quotas (Per-Account Limits)

**Organization policy:**
- Team Quant: Max 100 GPUs, max 10 running jobs
- Team Risk: Max 50 GPUs, max 5 running jobs

**Team Quant currently using 95 GPUs (5 jobs).**

**User submits 6th job:**
```bash
#!/bin/bash
#SBATCH --nodes=2
#SBATCH --gres=gpu:8
#SBATCH --account=quant

python experiment.py
```

**QuantumHPC automatically:**
1. Checks account quota: 95 + 16 = 111 GPUs > 100 limit
2. **Blocks** job submission
3. Returns helpful error

**User sees:**
```bash
$ sbatch experiment.sh
sbatch: error: Account 'quant' would exceed GPU quota (111/100)
sbatch: error: Current usage: 95 GPUs, 5 jobs
sbatch: error: Requested: 16 GPUs
sbatch: error: Available: 5 GPUs
sbatch: error: Wait for running jobs to complete or request fewer resources

$ quantum quota --account quant
ACCOUNT  RESOURCE  USED   LIMIT   AVAILABLE
quant    GPUs      95/100          5
quant    Jobs      5/10            5
quant    CPUs      380/1000        620
```

**Kueue reality (user never sees this):**
```yaml
apiVersion: kueue.x-k8s.io/v1beta1
kind: ResourceFlavor
spec:
  quotas:
    - name: quant-quota
      resources:
        nvidia.com/gpu:
          nominalQuota: 100
```

---

### Example 6: Backfill Scheduling

**Current cluster state:**
- 160 GPUs total
- 140 GPUs used by long-running job (72 hours remaining)
- 20 GPUs free

**Large job in queue:**
```bash
# Job 111: Needs 80 GPUs, will run 48 hours
#SBATCH --nodes=10
#SBATCH --gres=gpu:8
#SBATCH --time=48:00:00
Status: PENDING (waiting for 60 more GPUs)
```

**User submits short job:**
```bash
#!/bin/bash
#SBATCH --nodes=2
#SBATCH --gres=gpu:8
#SBATCH --time=2:00:00  # Only 2 hours!

python quick_test.py
```

**QuantumHPC automatically:**
1. Detects short job (2 hours)
2. Calculates: Job 111 won't start for 72 hours
3. **Backfills** short job into 20 free GPUs
4. Short job completes in 2 hours
5. GPUs freed before Job 111 would start anyway

**User sees:**
```bash
$ squeue --start
JOBID    NODES  TIME_LIMIT  START_TIME           STATE
111      10     48:00:00    2025-10-08T12:00     PENDING
222      2      2:00:00     2025-10-05T14:00     RUNNING (backfilled!)
```

**Scheduling algorithm:**
```
Job 111 needs 80 GPUs:
├── Currently: 20 GPUs free, 140 GPUs used
├── Estimated start: When 60 more GPUs free (72 hours)
├── No jobs completing before then
└── Therefore: Job 111 starts in 72 hours

Job 222 needs 16 GPUs:
├── 20 GPUs currently free
├── Job will finish in 2 hours
├── Job 111 won't start for 72 hours
└── Backfill: YES (doesn't delay Job 111)
```

---

### Example 7: Advanced Reservations

**Admin creates reservation for urgent production run:**
```bash
$ quantum reservation create \
    --name prod-window \
    --start "2025-10-10T18:00:00" \
    --duration 6h \
    --nodes 20 \
    --accounts trading
```

**Users see:**
```bash
$ quantum reservation list
NAME         START                END                  NODES  ACCOUNTS
prod-window  2025-10-10T18:00     2025-10-11T00:00     20     trading
```

**At 18:00, only trading team can use those 20 nodes.**

**Other teams' jobs scheduled around reservation:**
```bash
$ squeue --start
JOBID  ACCOUNT  NODES  START_TIME           STATE
100    quant    15     2025-10-10T14:00     PENDING (before reservation)
101    risk     10     2025-10-11T00:30     PENDING (after reservation)
102    trading  20     2025-10-10T18:00     PENDING (uses reservation)
```

---

## HPC Scheduling Features (Complete Coverage)

### ✅ Gang Scheduling
- **What**: All-or-nothing pod scheduling
- **When**: Multi-node jobs (PyTorch, MPI, Ray)
- **How**: Kueue `minAvailable` = pod count
- **User sees**: Job stays PENDING until ALL nodes ready

### ✅ Priority & Preemption
- **What**: High-priority jobs preempt low-priority jobs
- **Levels**: urgent (1000), high (800), normal (500), low (100)
- **How**: Kubernetes PriorityClasses + Kueue preemption
- **User sees**: `squeue` shows preempted jobs re-queued

### ✅ Fair-Share Scheduling
- **What**: Long-term fairness across teams
- **Algorithm**: Usage over time vs. allocated share
- **How**: Kueue Cohorts with fair-sharing
- **User sees**: `quantum fairshare` shows usage vs. quota

### ✅ Job Dependencies
- **Types**: after, afterok, afternotok, afterany, singleton
- **How**: Workload annotations + admission controller
- **User sees**: `squeue` shows "Dependency" reason

### ✅ Resource Quotas
- **Levels**: Per-user, per-account, per-partition
- **Limits**: CPUs, GPUs, memory, jobs, wall-time
- **How**: Kueue ResourceQuotas
- **User sees**: Quota errors on submission

### ✅ Backfill Scheduling
- **What**: Fill gaps with short jobs
- **When**: Short jobs can run before large queued job
- **How**: Kueue scheduling algorithm
- **User sees**: `squeue --start` shows estimated start times

### ✅ Advanced Reservations
- **What**: Reserve resources for future time window
- **Who**: Specific accounts or users
- **How**: Kueue Workload scheduling + time constraints
- **User sees**: `quantum reservation list`

### ✅ Exclusive Node Access
- **What**: Job gets entire node (no sharing)
- **When**: Large jobs, HPC simulations
- **How**: Pod anti-affinity rules
- **User sees**: Transparent (just works)

### ✅ QOS (Quality of Service)
- **Tiers**: urgent, high, normal, low
- **Limits**: Max jobs, max resources, max wall-time
- **How**: Mapped to Kueue priorities + quotas
- **User sees**: `squeue` shows QOS column

### ✅ Multi-Tenancy
- **What**: Isolated accounts with quotas
- **Features**: Fair-share, priority, resource limits
- **How**: Kueue LocalQueues + RBAC
- **User sees**: `--account` flag in sbatch

---

## Configuration (Auto-Generated from Slurm Semantics)

### Partitions (Queues)

```yaml
# User specifies: --partition=gpu-queue
# QuantumHPC creates:

apiVersion: kueue.x-k8s.io/v1beta1
kind: LocalQueue
metadata:
  name: gpu-queue
spec:
  clusterQueue: cluster-queue
```

**Predefined partitions:**
- `cpu-general`: General-purpose CPU workloads
- `gpu-queue`: GPU training/inference (default for GPU jobs)
- `interactive`: High-priority, short jobs

### QOS Tiers

```yaml
# User specifies: --qos=high
# QuantumHPC maps to:

PriorityClass: quantum-high (value: 800)
PreemptionPolicy: LowerPriority
MaxJobs: 20
MaxWallTime: 14 days
```

**Predefined QOS:**
- `urgent`: Priority 1000, can preempt anything, max 5 jobs
- `high`: Priority 800, preempts low/normal, max 20 jobs
- `normal`: Priority 500, default, max 50 jobs
- `low`: Priority 100, cannot preempt, max 100 jobs

### Accounts (Projects/Teams)

```yaml
# User specifies: --account=quant
# QuantumHPC enforces:

ResourceQuota:
  maxGPUs: 100
  maxJobs: 10
  maxWallTime: 7 days
FairShare: 50%  # of cluster resources
```

---

## Implementation Architecture

### Layer 1: Slurm Parser
```
User: sbatch job.sh
  ↓
Parse #SBATCH directives:
  --nodes=4 → GangScheduling: true, MinAvailable: 4
  --qos=high → Priority: 800, Preemption: LowerPriority
  --account=quant → Account: quant, ResourceQuota: check
  --dependency=afterok:123 → DependsOn: [{afterok, 123}]
```

### Layer 2: Scheduling Policy
```
Slurm JobSpec → SchedulingPolicy
  {
    GangScheduling: true,
    MinAvailable: 4,
    Priority: 800,
    PreemptionPolicy: LowerPriority,
    Account: "quant",
    Partition: "gpu-queue",
    QOS: "high",
    DependsOn: [...],
    ResourceQuota: {...}
  }
```

### Layer 3: Kueue Translation
```
SchedulingPolicy → Kueue Workload
  apiVersion: kueue.x-k8s.io/v1beta1
  kind: Workload
  spec:
    queueName: gpu-queue
    priority: 800
    priorityClassName: quantum-high
    podSets:
    - count: 4
      minAvailable: 4  # Gang scheduling
```

### Layer 4: Kubernetes Scheduling
```
Kueue → Kubernetes
  - Admits when ALL 4 nodes available (gang scheduling)
  - Preempts lower-priority pods if needed
  - Enforces resource quotas
  - Checks dependencies
  - Applies backfill if eligible
```

### Layer 5: User Interface
```
Kubernetes → Slurm UI
  Workload status → squeue output
  Pod events → job state
  Metrics → sacct data

User sees: Pure Slurm
User never sees: Kubernetes/Kueue
```

---

## Example: Complete Flow

**User command:**
```bash
$ sbatch --nodes=4 --gres=gpu:8 --qos=high --account=quant pytorch_train.sh
```

**Behind the scenes:**

1. **Parse**:
   ```go
   spec := {
     Nodes: 4,
     GPUsPerNode: 8,
     Partition: "gpu-queue",
     QOS: "high",
     Account: "quant",
   }
   ```

2. **Create Policy**:
   ```go
   policy := {
     GangScheduling: true,    // 4 nodes
     MinAvailable: 4,          // All or nothing
     Priority: 800,            // High QOS
     PreemptionPolicy: LowerPriority,
     Account: "quant",
     ResourceQuota: check(),   // Verify quota
   }
   ```

3. **Create Workload**:
   ```yaml
   apiVersion: kueue.x-k8s.io/v1beta1
   kind: Workload
   spec:
     queueName: gpu-queue
     priority: 800
     priorityClassName: quantum-high
     podSets:
     - count: 4
       minAvailable: 4
   ```

4. **Kueue Scheduling**:
   - Checks quota: quant using 80 GPUs, limit 100, requesting 32 → ✅ OK
   - Checks resources: 32 GPUs needed, 25 free → ❌ Wait
   - Checks preemption: Can preempt 2 low-priority jobs freeing 16 GPUs → ✅
   - **Preempts** 2 low-priority jobs
   - **Admits** workload when 32 GPUs ready
   - **Gang schedules** all 4 nodes simultaneously

5. **User sees**:
   ```bash
   $ squeue
   JOBID    PARTITION  QOS   USER   ST  TIME  NODES
   123456   gpu-queue  high  alice  R   0:00  4
   ```

**User never saw Kueue, Workloads, or Kubernetes.**

---

## Summary: TRUE World-Class Abstraction

### What Users Do
✅ Write Slurm scripts (no changes)
✅ Submit with `sbatch` or `quantum submit`
✅ Check status with `squeue`
✅ View usage with `sacct`
✅ Manage with `scancel`, `scontrol`

### What Users Get
✅ Gang scheduling (all-or-nothing)
✅ Priority & preemption
✅ Fair-share multi-tenancy
✅ Job dependencies
✅ Resource quotas
✅ Backfill scheduling
✅ Advanced reservations
✅ QOS tiers
✅ Enterprise compliance

### What Users Never See
❌ Kueue
❌ Kubernetes
❌ YAML
❌ PriorityClasses
❌ ResourceFlavors
❌ Workloads

**This is TRUE HPC on Kubernetes.**

---

*Last Updated: 2025-10-05*
*Status: World-Class HPC Scheduling Abstraction Complete*
