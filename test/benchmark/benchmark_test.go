// Package benchmark provides performance benchmarks for QuantumHPC
package benchmark

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	quantumhpc "github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
)

// BenchmarkSchedulerThroughput benchmarks scheduler throughput
func BenchmarkSchedulerThroughput(b *testing.B) {
	scheduler := newMockScheduler()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		job := createRandomJobSpec(i)
		_, err := scheduler.Submit(context.Background(), job)
		if err != nil {
			b.Fatalf("Failed to submit job: %v", err)
		}
	}
}

// BenchmarkTopologyScoring benchmarks topology scoring performance
func BenchmarkTopologyScoring(b *testing.B) {
	topologyManager := setupBenchmarkTopology()

	// Create various placement candidates
	placements := make([]*quantumhpc.PlacementCandidate, 100)
	for i := 0; i < 100; i++ {
		placements[i] = createRandomPlacement(i)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		placement := placements[i%100]
		_ = topologyManager.ScorePlacement(context.Background(), placement)
	}
}

// BenchmarkNVLinkDetection benchmarks NVLink topology detection
func BenchmarkNVLinkDetection(b *testing.B) {
	detector := quantumhpc.NewTopologyDetector("test-node")

	b.Run("DetectLocalTopology", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = detector.DetectLocalTopology(context.Background())
		}
	})
}

// BenchmarkStateSync benchmarks state synchronization performance
func BenchmarkStateSync(b *testing.B) {
	syncController := newMockStateSyncController()

	b.Run("SyncSingleJob", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = syncController.SyncJobNow(context.Background(),
				fmt.Sprintf("job-%d", i%1000), 0)
		}
	})
}

// BenchmarkAuthorization benchmarks authorization checks
func BenchmarkAuthorization(b *testing.B) {
	authorizer := setupBenchmarkAuthorizer()
	subjects := createBenchmarkSubjects(100)
	permissions := createBenchmarkPermissions(50)

	b.Run("Authorize", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			subject := subjects[i%100]
			perm := permissions[i%50]
			_ = authorizer.Authorize(context.Background(), subject, perm)
		}
	})
}

// BenchmarkConflictResolution benchmarks conflict resolution
func BenchmarkConflictResolution(b *testing.B) {
	resolver := newMockConflictResolver()
	states := createConflictStates(100)

	b.Run("ResolveConflict", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			state1 := states[i%100]
			state2 := states[(i+50)%100]
			_, _ = resolver.ResolveConflict(context.Background(), state1, state2)
		}
	})
}

// BenchmarkConcurrentJobSubmission benchmarks concurrent job submission
func BenchmarkConcurrentJobSubmission(b *testing.B) {
	scheduler := newMockScheduler()

	b.Run("Parallel-4", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				job := createRandomJobSpec(rand.Int())
				_, _ = scheduler.Submit(context.Background(), job)
			}
		})
	})
}

// BenchmarkPlacementOptimization benchmarks placement optimization
func BenchmarkPlacementOptimization(b *testing.B) {
	topologyManager := setupBenchmarkTopology()

	b.Run("FindOptimalPlacement-4GPUs", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = topologyManager.FindOptimalPlacement(context.Background(),
				&quantumhpc.PlacementRequest{GPUCount: 4})
		}
	})

	b.Run("FindOptimalPlacement-8GPUs", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = topologyManager.FindOptimalPlacement(context.Background(),
				&quantumhpc.PlacementRequest{GPUCount: 8})
		}
	})

	b.Run("FindOptimalPlacement-32GPUs", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = topologyManager.FindOptimalPlacement(context.Background(),
				&quantumhpc.PlacementRequest{GPUCount: 32})
		}
	})

	b.Run("FindOptimalPlacement-64GPUs", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = topologyManager.FindOptimalPlacement(context.Background(),
				&quantumhpc.PlacementRequest{GPUCount: 64})
		}
	})
}

// BenchmarkSchedulerComparison compares different scheduler backends
func BenchmarkSchedulerComparison(b *testing.B) {
	schedulers := map[string]mockSchedulerBackend{
		"volcano": newMockVolcanoBackend(),
		"kueue":   newMockKueueBackend(),
		"slurm":   newMockSlurmBackend(),
	}

	for name, scheduler := range schedulers {
		b.Run(name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				job := createRandomJobSpec(i)
				_, _ = scheduler.Submit(context.Background(), job)
			}
		})
	}
}

// BenchmarkLargeCluster benchmarks performance with large clusters
func BenchmarkLargeCluster(b *testing.B) {
	clusters := map[string]int{
		"100-nodes":   100,
		"500-nodes":   500,
		"1000-nodes":  1000,
	}

	for name, nodeCount := range clusters {
		b.Run(name, func(b *testing.B) {
			topologyManager := setupLargeCluster(nodeCount)

			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = topologyManager.FindOptimalPlacement(context.Background(),
					&quantumhpc.PlacementRequest{GPUCount: 32})
			}
		})
	}
}

// BenchmarkMultiQueue benchmarks multi-queue scheduling
func BenchmarkMultiQueue(b *testing.B) {
	queues := []string{"default", "high-priority", "batch", "interactive"}
	scheduler := setupMultiQueueScheduler(queues)

	b.Run("SubmitToQueues", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			queue := queues[i%len(queues)]
			job := createRandomJobSpec(i)
			_, _ = scheduler.SubmitToQueue(context.Background(), queue, job)
		}
	})
}

// BenchmarkMemoryAllocation benchmarks memory allocation patterns
func BenchmarkMemoryAllocation(b *testing.B) {
	b.Run("JobStateAllocation", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = &quantumhpc.JobInfo{
				JobID:        fmt.Sprintf("job-%d", i),
				State:        quantumhpc.JobStateRunning,
				GPUs:         4,
				CPUs:         16,
				NodeList:     []string{"node-1", "node-2"},
				SubmitTime:   time.Now(),
			}
		}
	})
}

// BenchmarkSerialization benchmarks JSON serialization
func BenchmarkSerialization(b *testing.B) {
	states := createJobStates(100)

	b.Run("Marshal", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = marshalJSON(states[i%100])
		}
	})

	b.Run("Unmarshal", func(b *testing.B) {
		data := marshalJSON(states[0])
		for i := 0; i < b.N; i++ {
			_ = unmarshalJobState(data)
		}
	})
}

// BenchmarkCachePerformance benchmarks cache performance
func BenchmarkCachePerformance(b *testing.B) {
	cache := newBenchmarkCache(1000)

	// Warm up cache
	for i := 0; i < 1000; i++ {
		cache.Set(fmt.Sprintf("key-%d", i), fmt.Sprintf("value-%d", i))
	}

	b.Run("CacheHit", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = cache.Get(fmt.Sprintf("key-%d", i%1000))
		}
	})

	b.Run("CacheMiss", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = cache.Get(fmt.Sprintf("key-%d", i+10000))
		}
	})

	b.Run("CacheSet", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			cache.Set(fmt.Sprintf("key-%d", i), fmt.Sprintf("value-%d", i))
		}
	})
}

// BenchmarkPriorityQueue benchmarks priority queue operations
func BenchmarkPriorityQueue(b *testing.B) {
	pq := newPriorityQueue()

	items := make([]*priorityItem, 1000)
	for i := 0; i < 1000; i++ {
		items[i] = &priorityItem{
			ID:       fmt.Sprintf("job-%d", i),
			Priority: rand.Int31(),
		}
	}

	b.Run("Enqueue", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = pq.Enqueue(items[i%1000])
		}
	})

	b.Run("Dequeue", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = pq.Dequeue()
		}
	})
}

// BenchmarkMetrics benchmark metrics collection and aggregation
func BenchmarkMetrics(b *testing.B) {
	metrics := newBenchmarkMetrics()

	b.Run("RecordMetric", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			metrics.RecordCounter("job_submissions", 1)
			metrics.RecordGauge("active_jobs", rand.Intn(100))
			metrics.RecordHistogram("job_duration", float64(rand.Intn(3600)))
		}
	})

	b.Run("AggregateMetrics", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = metrics.GetCounter("job_submissions")
			_ = metrics.GetGauge("active_jobs")
			_ = metrics.GetHistogram("job_duration")
		}
	})
}

// Helper types and functions for benchmarks

type mockScheduler struct {
	jobs map[string]*jobSpec
	mu   sync.RWMutex
}

func newMockScheduler() *mockScheduler {
	return &mockScheduler{
		jobs: make(map[string]*jobSpec),
	}
}

func (m *mockScheduler) Submit(ctx context.Context, job *jobSpec) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	jobID := fmt.Sprintf("job-%d", len(m.jobs))
	m.jobs[jobID] = job
	return jobID, nil
}

type jobSpec struct {
	Name  string
	GPUs  int32
	CPUs  int32
	Image string
}

func createRandomJobSpec(seed int) *jobSpec {
	rand.Seed(int64(seed))
	return &jobSpec{
		Name:  fmt.Sprintf("job-%d", seed),
		GPUs:  int32(rand.Intn(64) + 1),
		CPUs:  int32(rand.Intn(256) + 1),
		Image: "ubuntu:22.04",
	}
}

func createRandomPlacement(seed int) *quantumhpc.PlacementCandidate {
	gpuCount := (seed % 64) + 1
	gpus := make([]string, gpuCount)
	nodes := []string{"node-1", "node-2", "node-3", "node-4"}

	for i := 0; i < gpuCount; i++ {
		gpus[i] = fmt.Sprintf("gpu-%d", i)
	}

	return &quantumhpc.PlacementCandidate{
		ID:    fmt.Sprintf("placement-%d", seed),
		GPUs:  gpus,
		Nodes: nodes,
	}
}

func setupBenchmarkTopology() *quantumhpc.TopologyManager {
	tm := quantumhpc.NewTopologyManager(nil)

	// Create a 32-node cluster with 8 GPUs each
	for i := 0; i < 32; i++ {
		node := &quantumhpc.NodeTopology{
			NodeName:  fmt.Sprintf("node-%d", i),
			TotalGPUs: 8,
			GPUs:      make([]*quantumhpc.GPUTopology, 8),
		}

		for j := 0; j < 8; j++ {
			node.GPUs[j] = &quantumhpc.GPUTopology{
				GPUUUID:   fmt.Sprintf("node-%d-gpu-%d", i, j),
				GPUIndex:  j,
				NodeName:  node.NodeName,
			}
		}

		_ = tm.RegisterNode(context.Background(), node)
	}

	return tm
}

func setupLargeCluster(nodeCount int) *quantumhpc.TopologyManager {
	tm := quantumhpc.NewTopologyManager(nil)

	for i := 0; i < nodeCount; i++ {
		node := &quantumhpc.NodeTopology{
			NodeName:  fmt.Sprintf("node-%d", i),
			TotalGPUs: 8,
			GPUs:      make([]*quantumhpc.GPUTopology, 8),
		}

		for j := 0; j < 8; j++ {
			node.GPUs[j] = &quantumhpc.GPUTopology{
				GPUUUID:   fmt.Sprintf("node-%d-gpu-%d", i, j),
				GPUIndex:  j,
				NodeName:  node.NodeName,
			}
		}

		_ = tm.RegisterNode(context.Background(), node)
	}

	return tm
}

type mockStateSyncController struct{}

func newMockStateSyncController() *mockStateSyncController {
	return &mockStateSyncController{}
}

func (s *mockStateSyncController) SyncJobNow(ctx context.Context, jobID string, direction int) (*syncResult, error) {
	return &syncResult{Success: true}, nil
}

type syncResult struct {
	Success bool
}

type mockAuthorizer struct{}

func setupBenchmarkAuthorizer() *mockAuthorizer {
	return &mockAuthorizer{}
}

func (a *mockAuthorizer) Authorize(ctx context.Context, subject *subject, perm *permission) authzResult {
	return authzResult{Allowed: true}
}

type subject struct {
	ID       string
	Username string
	Roles    []string
}

type permission struct {
	Resource string
	Action   string
}

type authzResult struct {
	Allowed bool
}

func createBenchmarkSubjects(count int) []*subject {
	subjects := make([]*subject, count)
	for i := 0; i < count; i++ {
		subjects[i] = &subject{
			ID:       fmt.Sprintf("user-%d", i),
			Username: fmt.Sprintf("user-%d", i),
			Roles:    []string{"user"},
		}
	}
	return subjects
}

func createBenchmarkPermissions(count int) []*permission {
	perms := make([]*permission, count)
	resources := []string{"jobs", "queues", "clusters"}
	actions := []string{"create", "read", "update", "delete"}

	for i := 0; i < count; i++ {
		perms[i] = &permission{
			Resource: resources[i%len(resources)],
			Action:   actions[i%len(actions)],
		}
	}
	return perms
}

type mockConflictResolver struct{}

func newMockConflictResolver() *mockConflictResolver {
	return &mockConflictResolver{}
}

func (r *mockConflictResolver) ResolveConflict(ctx context.Context, s1, s2 *jobState) (*jobState, error) {
	if s1.LastSyncTime.After(s2.LastSyncTime) {
		return s1, nil
	}
	return s2, nil
}

func createConflictStates(count int) []*jobState {
	states := make([]*jobState, count)
	for i := 0; i < count; i++ {
		states[i] = &jobState{
			JobID:        fmt.Sprintf("job-%d", i),
			Status:       "running",
			LastSyncTime: time.Now().Add(-time.Duration(i) * time.Minute),
		}
	}
	return states
}

type multiQueueScheduler struct {
	queues map[string]mockSchedulerBackend
}

func setupMultiQueueScheduler(queues []string) *multiQueueScheduler {
	mqs := &multiQueueScheduler{
		queues: make(map[string]mockSchedulerBackend),
	}

	for _, q := range queues {
		mqs.queues[q] = newMockScheduler()
	}

	return mqs
}

func (m *multiQueueScheduler) SubmitToQueue(ctx context.Context, queue string, job *jobSpec) (string, error) {
	scheduler, _ := m.queues[queue]
	return scheduler.Submit(ctx, job)
}

type mockSchedulerBackend interface {
	Submit(ctx context.Context, job *jobSpec) (string, error)
}

type mockVolcanoBackend struct{}

func newMockVolcanoBackend() *mockVolcanoBackend {
	return &mockVolcanoBackend{}
}

func (m *mockVolcanoBackend) Submit(ctx context.Context, job *jobSpec) (string, error) {
	return fmt.Sprintf("volcano-job-%d", rand.Int()), nil
}

type mockKueueBackend struct{}

func newMockKueueBackend() *mockKueueBackend {
	return &mockKueueBackend{}
}

func (m *mockKueueBackend) Submit(ctx context.Context, job *jobSpec) (string, error) {
	return fmt.Sprintf("kueue-job-%d", rand.Int()), nil
}

type mockSlurmBackend struct{}

func newMockSlurmBackend() *mockSlurmBackend {
	return &mockSlurmBackend{}
}

func (m *mockSlurmBackend) Submit(ctx context.Context, job *jobSpec) (string, error) {
	return fmt.Sprintf("slurm-job-%d", rand.Int()), nil
}

type benchmarkCache struct {
	items map[string]interface{}
	mu    sync.RWMutex
	size  int
}

func newBenchmarkCache(size int) *benchmarkCache {
	return &benchmarkCache{
		items: make(map[string]interface{}),
		size:  size,
	}
}

func (c *benchmarkCache) Set(key, value string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[key] = value
	return nil
}

func (c *benchmarkCache) Get(key string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	val, ok := c.items[key]
	if !ok {
		return "", false
	}
	return val.(string), true
}

type priorityItem struct {
	ID       string
	Priority int32
}

type priorityQueue struct {
	items []*priorityItem
	mu    sync.Mutex
}

func newPriorityQueue() *priorityQueue {
	return &priorityQueue{
		items: make([]*priorityItem, 0),
	}
}

func (pq *priorityQueue) Enqueue(item *priorityItem) (string, error) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	pq.items = append(pq.items, item)
	return item.ID, nil
}

func (pq *priorityQueue) Dequeue() (*priorityItem, error) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	if len(pq.items) == 0 {
		return nil, fmt.Errorf("queue empty")
	}
	item := pq.items[0]
	pq.items = pq.items[1:]
	return item, nil
}

func createJobStates(count int) []*jobState {
	states := make([]*jobState, count)
	for i := 0; i < count; i++ {
		states[i] = &jobState{
			JobID:        fmt.Sprintf("job-%d", i),
			Status:       "running",
			LastSyncTime: time.Now(),
		}
	}
	return states
}

func marshalJSON(state *jobState) []byte {
	// Simplified - in production use encoding/json
	return []byte(fmt.Sprintf(`{"job_id":"%s"}`, state.JobID))
}

func unmarshalJobState(data []byte) *jobState {
	// Simplified
	return &jobState{JobID: "test"}
}

type benchmarkMetrics struct {
	counters   map[string]int64
	gauges     map[string]int64
	histograms map[string][]float64
	mu         sync.RWMutex
}

func newBenchmarkMetrics() *benchmarkMetrics {
	return &benchmarkMetrics{
		counters:   make(map[string]int64),
		gauges:     make(map[string]int64),
		histograms: make(map[string][]float64),
	}
}

func (m *benchmarkMetrics) RecordCounter(name string, value int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counters[name] += value
}

func (m *benchmarkMetrics) RecordGauge(name string, value int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gauges[name] = int64(value)
}

func (m *benchmarkMetrics) RecordHistogram(name string, value float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.histograms[name] = append(m.histograms[name], value)
}

func (m *benchmarkMetrics) GetCounter(name string) int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.counters[name]
}

func (m *benchmarkMetrics) GetGauge(name string) int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.gauges[name]
}

func (m *benchmarkMetrics) GetHistogram(name string) []float64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.histograms[name]
}

type jobState struct {
	JobID        string
	Status       string
	LastSyncTime time.Time
}
