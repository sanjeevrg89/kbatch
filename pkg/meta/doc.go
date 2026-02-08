// Package meta provides a meta-scheduler that can orchestrate multiple
// Kubernetes schedulers for HPC workloads.
//
// The meta-scheduler sits above individual schedulers (Volcano, Kueue,
// YuniKorn, and Symphony) and provides:
//
//   - Unified API for workload submission
//   - Intelligent scheduler selection based on workload characteristics
//   - Multi-cluster workload distribution
//   - Automatic failover between schedulers
//   - Policy-based routing and governance
//
// Architecture:
//
//	┌─────────────────────────────────────────────────────────┐
//	│                     Meta-Scheduler                       │
//	│  ┌────────────┐  ┌────────────┐  ┌──────────────────┐  │
//	│  │ Workload   │  │ Scheduler  │  │  Policy          │  │
//	│  │ Controller │  │ Selector   │  │  Engine          │  │
//	│  └────────────┘  └────────────┘  └──────────────────┘  │
//	└─────────────────────────────────────────────────────────┘
//	                           │
//	            ┌──────────────┼──────────────┐
//	            │              │              │
//	    ┌───────▼──────┐ ┌────▼─────┐ ┌─────▼──────┐
//	    │   Volcano    │ │  Kueue   │ │  YuniKorn  │
//	    │  (Gang/HT)   │ │ (Batch)  │ │  (BigData) │
//	    └──────────────┘ └──────────┘ └────────────┘
//	            │              │              │
//	    ┌───────▼──────────────▼──────────────▼───────┐
//	    │          Kubernetes Scheduler API           │
//	    └─────────────────────────────────────────────┘
//
// Supported Schedulers:
//
//   - Volcano: Gang scheduling, fair sharing, task scheduling
//   - Kueue: Cluster-level admission, quota management, fair sharing
//   - YuniKorn: Multi-tenant scheduling, resource fairness
//   - Native: Default Kubernetes scheduler
//
// Note: Symphony is handled separately via pkg/symphony for migration
// from IBM Symphony to native Kubernetes schedulers.
//
// Scheduler Selection:
//
//	The meta-scheduler selects the appropriate scheduler based on:
//
//	1. Workload type (MPI, Spark, batch, service)
//	2. Resource requirements (GPU, topology-aware)
//	3. Scheduling policies (gang, fair, priority)
//	4. User/namespace quotas
//	5. Cluster state and scheduler health
//
// Usage:
//
//	// Create meta-scheduler
//	meta := meta.NewScheduler(
//	    meta.WithVolcanoEnabled(true),
//	    meta.WithKueueEnabled(true),
//	    meta.WithYuniKornEnabled(true),
//	)
//
//	// Submit workload
//	job, err := meta.Submit(ctx, &meta.Workload{
//	    Name: "ml-training",
//	    Type: meta.WorkloadTypeMPI,
//	    Tasks: []meta.Task{
//	        {Replicas: 4, CPU: "4", Memory: "16Gi"},
//	    },
//	    SchedulingPolicy: meta.SchedulingPolicy{
//	        GangScheduling: true,
//	        Priority: 100,
//	    },
//	})
//
//	// Query status
//	status, err := meta.Status(ctx, job.ID)
//
// Configuration:
//
//	The meta-scheduler is configured via CRDs:
//
//	apiVersion: quantumhpc.io/v1
//	kind: SchedulerConfig
//	metadata:
//	  name: meta-scheduler
//	spec:
//	  schedulers:
//	  - name: volcano
//	    enabled: true
//	    weight: 100
//	    workloadTypes: [mpi, tensorflow, pytorch]
//	  - name: kueue
//	    enabled: true
//	    weight: 50
//	    workloadTypes: [batch, job]
//	  - name: yunikorn
//	    enabled: true
//	    weight: 75
//	    workloadTypes: [spark, bigdata]
//	  defaultScheduler: volcano
//	  failoverEnabled: true
//	  healthCheckInterval: 30s
//
package meta
