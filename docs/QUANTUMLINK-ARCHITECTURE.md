# QuantumSlurm vs QuantumLink: Clear Distinction

## The Relationship

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                        USER WORKFLOW                                     │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  User submits: sbatch train.sh                                            │
│       │                                                                     │
│       ▼                                                                     │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                    QuantumSlurm Parser Bridge                          │ │
│  │  • Parses #SBATCH directives                                         │ │
│  │  • Detects workload type (PyTorch, MPI, etc.)                       │ │
│  │  • Routes: small→Kueue, large→Slurm                                 │ │
│  │  • Returns: job_id, queue position                                   │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│       │                                                                     │
│       │ Large job (256+ GPUs, needs NVLink/topology)                     │
│       ▼                                                                     │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                    Slurm-on-Kubernetes                                │ │
│  │  ┌──────────────────────────────────────────────────────────────────┐ │ │
│  │  │  slurmctld StatefulSet (controller)                            │ │ │
│  │  │  • Manages job scheduling                                        │ │ │
│  │  │  • Runs slurmrestd for API                                      │ │ │
│  │  └──────────────────────────────────────────────────────────────────┘ │ │
│  │                              │                                         │ │
│  │  ┌──────────────────────────────────────────────────────────────────┐ │ │
│  │  │  QuantumLink Admission Controller (NEW - our Slinky alt)       │ │ │
│  │  │  • Creates K8s Pods for Slurm jobs                             │ │ │
│  │  │  • Syncs state: Slurm ↔ K8s                                   │ │ │
│  │  │  • Handles topology, gang scheduling, preemption              │ │ │
│  │  └──────────────────────────────────────────────────────────────────┘ │ │
│  │                              │                                         │ │
│  │  ┌──────────────────────────────────────────────────────────────────┐ │ │
│  │  │  slurmd DaemonSet (GPU nodes)                                  │ │ │
│  │  │  • Runs on every GPU node                                       │ │ │
│  │  │  • Executes job steps                                             │ │ │
│  │  └──────────────────────────────────────────────────────────────────┘ │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│       │                                                                     │
│       ▼                                                                     │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │  K8s Pods running on GPU nodes (with topology awareness)              │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

## Key Differences

| Aspect | QuantumSlurm | QuantumLink |
|--------|--------------|--------------|
| **Type** | Parser/Translator | Admission Controller |
| **Input** | `#SBATCH` scripts | Slurm job state |
| **Output** | Routing decision | K8s Pods |
| **State** | Stateless | Stateful (tracks jobs) |
| **Scale** | Parse rate (100s/sec) | Job throughput (10K/sec) |
| **Complexity** | ~1,000 LOC | ~10,000 LOC |
| **Existing** | ✅ Built | ❌ Building now |

## Data Flow

```
1. User: sbatch train.sh
   ↓
2. QuantumSlurm: Parse → Detect "large PyTorch job"
   ↓
3. QuantumSlurm: Route to Slurm backend
   ↓
4. QuantumLink: Receive job from Slurm
   ↓
5. QuantumLink: Create K8s Pod with topology annotations
   ↓
6. K8s Scheduler: Schedule Pod to appropriate GPU node
   ↓
7. slurmd: Execute job step on GPU node
   ↓
8. QuantumLink: Watch Pod status → Update Slurm job state
```

## Summary

**QuantumSlurm** = Entry point, parses scripts, routes to backend
**QuantumLink** = Execution engine, manages Slurm jobs on K8s (replaces Slinky)

---

Now let's build everything. Starting with the core topology discovery that includes NVLink, NVSwitch, NUMA, RDMA, and InfiniBand.
