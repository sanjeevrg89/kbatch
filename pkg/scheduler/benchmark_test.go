// Package scheduler provides performance benchmarks for scheduling operations
package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"
)

// BenchmarkTopologyManager_FindOptimalPlacement benchmarks placement finding
func BenchmarkTopologyManager_FindOptimalPlacement(b *testing.B) {
	tm := setupTestTopology()

	b.Run("4GPUs", func(b *testing.B) {
		req := &PlacementRequest{
			GPUCount:    4,
			GPUType:     "h100",
			PreferNVLink: true,
		}
		for i := 0; i < b.N; i++ {
			_, _ = tm.FindOptimalPlacement(context.Background(), req)
		}
	})

	b.Run("8GPUs", func(b *testing.B) {
		req := &PlacementRequest{
			GPUCount:    8,
			GPUType:     "h100",
			PreferNVLink: true,
		}
		for i := 0; i < b.N; i++ {
			_, _ = tm.FindOptimalPlacement(context.Background(), req)
		}
	})

	b.Run("32GPUs", func(b *testing.B) {
		req := &PlacementRequest{
			GPUCount:    32,
			GPUType:     "h100",
			PreferNVLink: true,
		}
		for i := 0; i < b.N; i++ {
			_, _ = tm.FindOptimalPlacement(context.Background(), req)
		}
	})
}

// BenchmarkCheckpointManager benchmarks checkpoint operations
func BenchmarkCheckpointManager_CreateCheckpoint(b *testing.B) {
	storage := &mockCheckpointStorage{}
	manager := NewCheckpointManager(storage)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = manager.CreateCheckpoint(context.Background(),
			"job-1",
			CheckpointJobState{Status: "running", Progress: 0.5},
			"/tmp/checkpoint")
	}
}

// BenchmarkPreemptionManager benchmarks preemption operations
func BenchmarkPreemptionManager_SelectPreemptionTarget(b *testing.B) {
	tm := NewTopologyManager(nil)
	manager := NewPreemptionManager(tm)

	// Add candidates
	for i := 0; i < 100; i++ {
		manager.AddCandidate(&PreemptionCandidate{
			JobID:  string(rune('a' + i%26)),
			Priority: int32(i),
			CanPreempt: true,
			Resources: JobResources{
				GPUs:  8,
				CPU:   32,
				MemoryMB: 128000,
			},
		})
	}

	required := JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = manager.SelectPreemptionTarget(context.Background(), required)
	}
}

// BenchmarkFairShareScheduler benchmarks fair-share calculations
func BenchmarkFairShareScheduler_GetUserPriority(b *testing.B) {
	scheduler := NewFairShareScheduler()

	// Pre-populate with users
	for i := 0; i < 1000; i++ {
		scheduler.RecordUsage(string(rune('a'+i%26)), float64(i*100))
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = scheduler.GetUserPriority("user-1")
	}
}

// BenchmarkReservationManager benchmarks reservation operations
func BenchmarkReservationManager_CreateReservation(b *testing.B) {
	manager := NewReservationManager()

	resources := JobResources{
		GPUs:  8,
		CPU:   32,
		MemoryMB: 128000,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = manager.CreateReservation(context.Background(),
			"job-1", resources, 1*time.Hour)
	}
}

// BenchmarkGangScheduler benchmarks gang scheduling operations
func BenchmarkGangScheduler_ScheduleGang(b *testing.B) {
	scheduler := NewGangScheduler(2, 10*time.Minute)

	tasks := make([]*TaskInfo, 10)
	for i := 0; i < 10; i++ {
		tasks[i] = &TaskInfo{
			TaskID: string(rune('a' + i%26)),
			Status: "ready",
			Ready:  true,
		}
	}

	spec := &GangSpec{
		JobID:     "job-1",
		TaskCount: 10,
		MinTasks:  8,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = scheduler.ScheduleGang(context.Background(), spec, tasks)
	}
}

// Helper types for benchmarks

type mockCheckpointStorage struct {
	mu    sync.RWMutex
	checkpoints map[string]*Checkpoint
}

func (m *mockCheckpointStorage) Save(ctx context.Context, checkpoint *Checkpoint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.checkpoints == nil {
		m.checkpoints = make(map[string]*Checkpoint)
	}
	m.checkpoints[checkpoint.JobID] = checkpoint
	return nil
}

func (m *mockCheckpointStorage) Load(ctx context.Context, jobID string) (*Checkpoint, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if cp, ok := m.checkpoints[jobID]; ok {
		return cp, nil
	}
	return nil, nil
}

func (m *mockCheckpointStorage) List(ctx context.Context) ([]*Checkpoint, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*Checkpoint, 0, len(m.checkpoints))
	for _, cp := range m.checkpoints {
		result = append(result, cp)
	}
	return result, nil
}

func (m *mockCheckpointStorage) Delete(ctx context.Context, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.checkpoints, jobID)
	return nil
}

func setupTestTopology() *TopologyManager {
	tm := NewTopologyManager(nil)

	// Create 32 nodes with 8 GPUs each
	for i := 0; i < 32; i++ {
		node := &NodeTopology{
			NodeName:  string(rune('a' + i%26)),
			TotalGPUs: 8,
			GPUs:      make([]*GPUTopology, 8),
		}

		for j := 0; j < 8; j++ {
			node.GPUs[j] = &GPUTopology{
				GPUUUID:   string(rune('a'+i%26)) + "-gpu-" + string(rune('0'+j)),
				GPUIndex:  j,
				NodeName:  node.NodeName,
				GPUType:   "h100",
			}
		}

		_ = tm.RegisterNode(context.Background(), node)
	}

	return tm
}
