package advanced

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
)

// IntelligentScheduler implements advanced HPC scheduling algorithms
// Features:
// - Priority-based scheduling with preemption
// - Backfill scheduling (maximize utilization)
// - Fair-share scheduling (prevent starvation)
// - Gang scheduling (all-or-nothing for multi-node jobs)
// - Topology-aware placement (minimize network latency)
type IntelligentScheduler struct {
	baseScheduler scheduler.Scheduler
	
	// Configuration
	enablePreemption  bool
	enableBackfill    bool
	enableFairShare   bool
	enableGangScheduling bool
	enableTopologyAware  bool
	
	// State
	runningJobs   map[string]*ScheduledJob
	pendingQueue  *PriorityQueue
	resourcePool  *ResourcePool
	fairShareTree *FairShareTree
	
	// Metrics
	metricsCollector *MetricsCollector
}

// ScheduledJob represents a job with scheduling metadata
type ScheduledJob struct {
	Job          *slurm.JobSpec
	Priority     float64
	SubmitTime   time.Time
	StartTime    *time.Time
	Preemptible  bool
	BackfillEligible bool
	
	// Gang scheduling
	RequiresGangScheduling bool
	GangSize              int
	AllocatedNodes        []string
	
	// Fair share
	Account      string
	FairShareUsage float64
	
	// Topology
	TopologyPreference *TopologyPreference
}

// PriorityQueue implements a heap-based priority queue for jobs
type PriorityQueue struct {
	jobs []*ScheduledJob
}

func (pq *PriorityQueue) Push(job *ScheduledJob) {
	pq.jobs = append(pq.jobs, job)
	pq.heapifyUp(len(pq.jobs) - 1)
}

func (pq *PriorityQueue) Pop() *ScheduledJob {
	if len(pq.jobs) == 0 {
		return nil
	}
	
	top := pq.jobs[0]
	lastIdx := len(pq.jobs) - 1
	pq.jobs[0] = pq.jobs[lastIdx]
	pq.jobs = pq.jobs[:lastIdx]
	
	if len(pq.jobs) > 0 {
		pq.heapifyDown(0)
	}
	
	return top
}

func (pq *PriorityQueue) Peek() *ScheduledJob {
	if len(pq.jobs) == 0 {
		return nil
	}
	return pq.jobs[0]
}

func (pq *PriorityQueue) heapifyUp(idx int) {
	for idx > 0 {
		parent := (idx - 1) / 2
		if pq.jobs[idx].Priority <= pq.jobs[parent].Priority {
			break
		}
		pq.jobs[idx], pq.jobs[parent] = pq.jobs[parent], pq.jobs[idx]
		idx = parent
	}
}

func (pq *PriorityQueue) heapifyDown(idx int) {
	size := len(pq.jobs)
	for {
		largest := idx
		left := 2*idx + 1
		right := 2*idx + 2
		
		if left < size && pq.jobs[left].Priority > pq.jobs[largest].Priority {
			largest = left
		}
		if right < size && pq.jobs[right].Priority > pq.jobs[largest].Priority {
			largest = right
		}
		
		if largest == idx {
			break
		}
		
		pq.jobs[idx], pq.jobs[largest] = pq.jobs[largest], pq.jobs[idx]
		idx = largest
	}
}

// ResourcePool tracks available cluster resources
type ResourcePool struct {
	TotalCPUs   int
	TotalMemory int64 // GB
	TotalGPUs   int
	
	AvailableCPUs   int
	AvailableMemory int64
	AvailableGPUs   int
	
	// Per-node tracking
	Nodes map[string]*NodeResources
}

type NodeResources struct {
	Name     string
	CPUs     int
	Memory   int64
	GPUs     int
	
	UsedCPUs   int
	UsedMemory int64
	UsedGPUs   int
	
	// Topology
	Zone       string
	Rack       string
	GPUType    string
	Interconnect string // "efa", "rdma", "tcp"
}

func (rp *ResourcePool) CanFit(job *ScheduledJob) bool {
	requiredCPUs := job.Job.Nodes * job.Job.CPUsPerTask
	requiredGPUs := job.Job.Nodes * job.Job.GPUsPerNode
	requiredMemory := int64(job.Job.Nodes) * parseMemory(job.Job.Memory)
	
	return rp.AvailableCPUs >= requiredCPUs &&
		rp.AvailableGPUs >= requiredGPUs &&
		rp.AvailableMemory >= requiredMemory
}

// FairShareTree implements hierarchical fair-share scheduling
// Prevents any single account from monopolizing resources
type FairShareTree struct {
	Root     *FairShareNode
	Accounts map[string]*FairShareNode
}

type FairShareNode struct {
	Name     string
	Parent   *FairShareNode
	Children []*FairShareNode
	
	// Fair share configuration
	Shares       int32  // Allocated shares (weight)
	MaxJobs      int32  // Max concurrent jobs
	MaxCPUs      int32  // Max CPUs
	MaxGPUs      int32  // Max GPUs
	
	// Current usage
	CurrentJobs  int32
	CurrentCPUs  int32
	CurrentGPUs  int32
	
	// Computed fair share (0.0 - 1.0)
	FairShare    float64
	EffectiveUsage float64 // Normalized usage
}

func (fst *FairShareTree) CalculatePriority(account string, baselinePriority float64) float64 {
	node := fst.Accounts[account]
	if node == nil {
		return baselinePriority
	}
	
	// Fair share priority adjustment
	// Under-utilized accounts get priority boost
	// Over-utilized accounts get priority penalty
	
	fairShareFactor := 1.0
	if node.EffectiveUsage > 0 {
		fairShareFactor = node.FairShare / node.EffectiveUsage
	}
	
	// Priority = baseline * fair_share_factor
	// Under-utilized: factor > 1.0 (boost)
	// Over-utilized: factor < 1.0 (penalty)
	return baselinePriority * fairShareFactor
}

// TopologyPreference specifies network topology requirements
type TopologyPreference struct {
	PreferSameZone       bool
	PreferSameRack       bool
	RequireInterconnect  string // "efa", "rdma", ""
	RequireGPUType       string // "a100", "h100", ""
}

// NewIntelligentScheduler creates an advanced HPC scheduler
func NewIntelligentScheduler(base scheduler.Scheduler) *IntelligentScheduler {
	return &IntelligentScheduler{
		baseScheduler:        base,
		enablePreemption:     true,
		enableBackfill:       true,
		enableFairShare:      true,
		enableGangScheduling: true,
		enableTopologyAware:  true,
		
		runningJobs:  make(map[string]*ScheduledJob),
		pendingQueue: &PriorityQueue{jobs: make([]*ScheduledJob, 0)},
		resourcePool: &ResourcePool{
			Nodes: make(map[string]*NodeResources),
		},
		fairShareTree: &FairShareTree{
			Accounts: make(map[string]*FairShareNode),
		},
		metricsCollector: NewMetricsCollector(),
	}
}

// ScheduleJob submits a job for scheduling with advanced algorithms
func (is *IntelligentScheduler) ScheduleJob(ctx context.Context, spec *slurm.JobSpec) (*ScheduledJob, error) {
	job := &ScheduledJob{
		Job:          spec,
		SubmitTime:   time.Now(),
		Priority:     is.calculatePriority(spec),
		Preemptible:  spec.QOS != "high", // High QoS jobs are not preemptible
		BackfillEligible: true,
		Account:      spec.Account,
		RequiresGangScheduling: spec.Nodes > 1, // Multi-node = gang scheduling
		GangSize:     spec.Nodes,
	}
	
	// Apply fair-share priority adjustment
	if is.enableFairShare {
		job.Priority = is.fairShareTree.CalculatePriority(spec.Account, job.Priority)
	}
	
	// Try immediate scheduling
	if is.canScheduleNow(job) {
		return is.scheduleNow(ctx, job)
	}
	
	// Try backfill scheduling (fit in gaps)
	if is.enableBackfill && is.canBackfill(job) {
		return is.scheduleBackfill(ctx, job)
	}
	
	// Try preemption (evict lower-priority jobs)
	if is.enablePreemption && is.canPreempt(job) {
		return is.scheduleWithPreemption(ctx, job)
	}
	
	// Queue for later scheduling
	is.pendingQueue.Push(job)
	is.metricsCollector.RecordJobQueued(job)
	
	return job, nil
}

func (is *IntelligentScheduler) calculatePriority(spec *slurm.JobSpec) float64 {
	priority := 1000.0 // Base priority
	
	// QoS-based priority
	switch spec.QOS {
	case "high":
		priority += 5000.0
	case "normal":
		priority += 1000.0
	case "low":
		priority += 100.0
	}
	
	// Age-based priority (older jobs get higher priority)
	// Prevents starvation
	// age := time.Since(submitTime)
	// priority += age.Hours() * 10.0
	
	// Size-based priority (smaller jobs first - better utilization)
	jobSize := float64(spec.Nodes * spec.GPUsPerNode)
	if jobSize > 0 {
		priority -= math.Log10(jobSize) * 100.0
	}
	
	return priority
}

func (is *IntelligentScheduler) canScheduleNow(job *ScheduledJob) bool {
	// Check resource availability
	if !is.resourcePool.CanFit(job) {
		return false
	}
	
	// Gang scheduling: need ALL nodes at once
	if is.enableGangScheduling && job.RequiresGangScheduling {
		return is.canAllocateGang(job)
	}
	
	return true
}

func (is *IntelligentScheduler) canAllocateGang(job *ScheduledJob) bool {
	// For gang scheduling, we need to find N nodes that satisfy:
	// 1. Have enough resources
	// 2. Meet topology requirements (same zone/rack if needed)
	
	requiredNodes := job.GangSize
	candidateNodes := make([]*NodeResources, 0, requiredNodes)
	
	for _, node := range is.resourcePool.Nodes {
		// Check node has enough resources
		if node.CPUs-node.UsedCPUs >= job.Job.CPUsPerTask &&
			node.GPUs-node.UsedGPUs >= job.Job.GPUsPerNode {
			candidateNodes = append(candidateNodes, node)
		}
	}
	
	if len(candidateNodes) < requiredNodes {
		return false
	}
	
	// Topology-aware placement
	if is.enableTopologyAware && job.TopologyPreference != nil {
		candidateNodes = is.filterByTopology(candidateNodes, job.TopologyPreference)
	}
	
	return len(candidateNodes) >= requiredNodes
}

func (is *IntelligentScheduler) filterByTopology(nodes []*NodeResources, pref *TopologyPreference) []*NodeResources {
	if pref == nil {
		return nodes
	}
	
	filtered := make([]*NodeResources, 0, len(nodes))
	
	for _, node := range nodes {
		// Filter by interconnect type (EFA, RDMA, etc)
		if pref.RequireInterconnect != "" && node.Interconnect != pref.RequireInterconnect {
			continue
		}
		
		// Filter by GPU type
		if pref.RequireGPUType != "" && node.GPUType != pref.RequireGPUType {
			continue
		}
		
		filtered = append(filtered, node)
	}
	
	// Group by zone/rack if preferred
	if pref.PreferSameZone || pref.PreferSameRack {
		// Sort by zone/rack to cluster nodes together
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].Zone != filtered[j].Zone {
				return filtered[i].Zone < filtered[j].Zone
			}
			return filtered[i].Rack < filtered[j].Rack
		})
	}
	
	return filtered
}

func (is *IntelligentScheduler) scheduleNow(ctx context.Context, job *ScheduledJob) (*ScheduledJob, error) {
	// Allocate resources
	nodes := is.allocateNodes(job)
	if len(nodes) == 0 {
		return nil, fmt.Errorf("failed to allocate nodes")
	}
	
	job.AllocatedNodes = nodes
	now := time.Now()
	job.StartTime = &now
	
	// Update resource pool
	is.updateResourceUsage(job, true)
	
	// Track running job
	is.runningJobs[job.Job.Name] = job
	
	// Submit to underlying scheduler (Kueue)
	_, err := is.baseScheduler.SubmitJob(job.Job, &scheduler.SchedulingPolicy{
		Priority: int32(job.Priority),
	})
	
	is.metricsCollector.RecordJobStarted(job)
	
	return job, err
}

func (is *IntelligentScheduler) canBackfill(job *ScheduledJob) bool {
	// Backfill: schedule smaller jobs in "gaps" left by larger jobs
	// Only backfill if job won't delay higher-priority jobs
	
	// Check if any higher-priority job is waiting
	if is.pendingQueue.Peek() != nil {
		highestPriority := is.pendingQueue.Peek().Priority
		if job.Priority < highestPriority {
			return false
		}
	}
	
	// Estimate if we can fit this job before next scheduled job
	return is.estimateCompletionTime(job).Before(is.getNextScheduledStartTime())
}

func (is *IntelligentScheduler) scheduleBackfill(ctx context.Context, job *ScheduledJob) (*ScheduledJob, error) {
	// Same as scheduleNow but marked as backfill
	job.BackfillEligible = true
	is.metricsCollector.RecordBackfillScheduled(job)
	return is.scheduleNow(ctx, job)
}

func (is *IntelligentScheduler) canPreempt(job *ScheduledJob) bool {
	if !is.enablePreemption {
		return false
	}
	
	// Can we free enough resources by preempting lower-priority jobs?
	requiredCPUs := job.Job.Nodes * job.Job.CPUsPerTask
	requiredGPUs := job.Job.Nodes * job.Job.GPUsPerNode
	
	freedCPUs := 0
	freedGPUs := 0
	
	// Find preemptible jobs with lower priority
	for _, runningJob := range is.runningJobs {
		if runningJob.Preemptible && runningJob.Priority < job.Priority {
			freedCPUs += runningJob.Job.Nodes * runningJob.Job.CPUsPerTask
			freedGPUs += runningJob.Job.Nodes * runningJob.Job.GPUsPerNode
			
			if freedCPUs >= requiredCPUs && freedGPUs >= requiredGPUs {
				return true
			}
		}
	}
	
	return false
}

func (is *IntelligentScheduler) scheduleWithPreemption(ctx context.Context, job *ScheduledJob) (*ScheduledJob, error) {
	// Find jobs to preempt
	toPreempt := is.selectJobsToPreempt(job)
	
	// Preempt selected jobs
	for _, victim := range toPreempt {
		if err := is.preemptJob(ctx, victim); err != nil {
			return nil, fmt.Errorf("failed to preempt job %s: %w", victim.Job.Name, err)
		}
	}
	
	is.metricsCollector.RecordPreemption(job, len(toPreempt))
	
	// Now schedule the high-priority job
	return is.scheduleNow(ctx, job)
}

func (is *IntelligentScheduler) selectJobsToPreempt(job *ScheduledJob) []*ScheduledJob {
	// Select minimum set of jobs to preempt to free resources
	candidates := make([]*ScheduledJob, 0)
	
	for _, runningJob := range is.runningJobs {
		if runningJob.Preemptible && runningJob.Priority < job.Priority {
			candidates = append(candidates, runningJob)
		}
	}
	
	// Sort by priority (lowest first)
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})
	
	// Greedily select jobs until we have enough resources
	selected := make([]*ScheduledJob, 0)
	requiredCPUs := job.Job.Nodes * job.Job.CPUsPerTask
	requiredGPUs := job.Job.Nodes * job.Job.GPUsPerNode
	freedCPUs := 0
	freedGPUs := 0
	
	for _, candidate := range candidates {
		selected = append(selected, candidate)
		freedCPUs += candidate.Job.Nodes * candidate.Job.CPUsPerTask
		freedGPUs += candidate.Job.Nodes * candidate.Job.GPUsPerNode
		
		if freedCPUs >= requiredCPUs && freedGPUs >= requiredGPUs {
			break
		}
	}
	
	return selected
}

func (is *IntelligentScheduler) preemptJob(ctx context.Context, job *ScheduledJob) error {
	// Checkpoint job state (if supported)
	if err := is.checkpointJob(ctx, job); err != nil {
		// Log warning but continue (not all jobs support checkpointing)
	}
	
	// Cancel job via base scheduler
	if err := is.baseScheduler.CancelJob(job.Job.Name); err != nil {
		return err
	}
	
	// Free resources
	is.updateResourceUsage(job, false)
	delete(is.runningJobs, job.Job.Name)
	
	// Re-queue preempted job
	is.pendingQueue.Push(job)
	
	is.metricsCollector.RecordJobPreempted(job)
	
	return nil
}

func (is *IntelligentScheduler) allocateNodes(job *ScheduledJob) []string {
	// Simple allocation for now
	// TODO: Implement topology-aware allocation
	nodes := make([]string, 0, job.GangSize)
	
	for _, node := range is.resourcePool.Nodes {
		if node.CPUs-node.UsedCPUs >= job.Job.CPUsPerTask &&
			node.GPUs-node.UsedGPUs >= job.Job.GPUsPerNode {
			nodes = append(nodes, node.Name)
			
			if len(nodes) == job.GangSize {
				break
			}
		}
	}
	
	return nodes
}

func (is *IntelligentScheduler) updateResourceUsage(job *ScheduledJob, allocate bool) {
	factor := 1
	if !allocate {
		factor = -1
	}
	
	cpuDelta := factor * job.Job.Nodes * job.Job.CPUsPerTask
	gpuDelta := factor * job.Job.Nodes * job.Job.GPUsPerNode
	memDelta := int64(factor * job.Job.Nodes) * parseMemory(job.Job.Memory)
	
	is.resourcePool.AvailableCPUs -= cpuDelta
	is.resourcePool.AvailableGPUs -= gpuDelta
	is.resourcePool.AvailableMemory -= memDelta
}

func (is *IntelligentScheduler) estimateCompletionTime(job *ScheduledJob) time.Time {
	// Use historical data or time limit
	if job.Job.TimeLimit > 0 {
		return time.Now().Add(job.Job.TimeLimit)
	}
	
	// Default estimate: 1 hour
	return time.Now().Add(1 * time.Hour)
}

func (is *IntelligentScheduler) getNextScheduledStartTime() time.Time {
	// Find earliest expected start time of queued jobs
	if is.pendingQueue.Peek() == nil {
		return time.Now().Add(24 * time.Hour) // Far future
	}
	
	// Estimate based on current job completion times
	earliestFree := time.Now().Add(24 * time.Hour)
	for _, runningJob := range is.runningJobs {
		completionTime := is.estimateCompletionTime(runningJob)
		if completionTime.Before(earliestFree) {
			earliestFree = completionTime
		}
	}
	
	return earliestFree
}

func (is *IntelligentScheduler) checkpointJob(ctx context.Context, job *ScheduledJob) error {
	// TODO: Implement checkpoint/restart
	// Save job state to storage for later resumption
	return fmt.Errorf("checkpointing not yet implemented")
}

func parseMemory(memStr string) int64 {
	// Simple parser: "64G" -> 64
	if memStr == "" {
		return 0
	}
	
	var value int64
	var unit string
	fmt.Sscanf(memStr, "%d%s", &value, &unit)
	
	switch unit {
	case "G", "GB", "Gi", "GiB":
		return value
	case "M", "MB", "Mi", "MiB":
		return value / 1024
	case "T", "TB", "Ti", "TiB":
		return value * 1024
	default:
		return value
	}
}

// MetricsCollector tracks scheduler performance metrics
type MetricsCollector struct {
	JobsQueued     int64
	JobsStarted    int64
	JobsPreempted  int64
	JobsBackfilled int64
	
	AverageQueueTime    time.Duration
	AverageUtilization  float64
}

func NewMetricsCollector() *MetricsCollector {
	return &MetricsCollector{}
}

func (mc *MetricsCollector) RecordJobQueued(job *ScheduledJob) {
	mc.JobsQueued++
}

func (mc *MetricsCollector) RecordJobStarted(job *ScheduledJob) {
	mc.JobsStarted++
}

func (mc *MetricsCollector) RecordJobPreempted(job *ScheduledJob) {
	mc.JobsPreempted++
}

func (mc *MetricsCollector) RecordBackfillScheduled(job *ScheduledJob) {
	mc.JobsBackfilled++
}

func (mc *MetricsCollector) RecordPreemption(job *ScheduledJob, victimsCount int) {
	// Track preemption events
}
