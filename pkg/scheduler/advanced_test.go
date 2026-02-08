package scheduler

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MockCheckpointStorage is a mock implementation of CheckpointStorage
type MockCheckpointStorage struct {
	checkpoints map[string]*Checkpoint
	saveErr     error
	loadErr     error
	deleteErr   error
}

func NewMockCheckpointStorage() *MockCheckpointStorage {
	return &MockCheckpointStorage{
		checkpoints: make(map[string]*Checkpoint),
	}
}

func (m *MockCheckpointStorage) Save(ctx context.Context, checkpoint *Checkpoint) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.checkpoints[checkpoint.JobID] = checkpoint
	return nil
}

func (m *MockCheckpointStorage) Load(ctx context.Context, jobID string) (*Checkpoint, error) {
	if m.loadErr != nil {
		return nil, m.loadErr
	}
	if cp, ok := m.checkpoints[jobID]; ok {
		return cp, nil
	}
	return nil, fmt.Errorf("checkpoint not found: %s", jobID)
}

func (m *MockCheckpointStorage) List(ctx context.Context) ([]*Checkpoint, error) {
	checkpoints := make([]*Checkpoint, 0, len(m.checkpoints))
	for _, cp := range m.checkpoints {
		checkpoints = append(checkpoints, cp)
	}
	return checkpoints, nil
}

func (m *MockCheckpointStorage) Delete(ctx context.Context, jobID string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	delete(m.checkpoints, jobID)
	return nil
}

func TestNewCheckpointManager(t *testing.T) {
	storage := NewMockCheckpointStorage()
	manager := NewCheckpointManager(storage)

	assert.NotNil(t, manager)
	assert.NotNil(t, manager.checkpoints)
	assert.Equal(t, storage, manager.storage)
}

func TestCheckpointManager_CreateCheckpoint(t *testing.T) {
	tests := []struct {
		name          string
		jobID         string
		state         CheckpointJobState
		path          string
		expectError   bool
		mockSaveError error
		verifyFunc    func(*testing.T, *Checkpoint)
	}{
		{
			name:  "successful checkpoint creation",
			jobID: "job-123",
			state: CheckpointJobState{
				Status:      "running",
				Progress:    0.5,
				Checkpointed: true,
			},
			path:        "/checkpoints/job-123",
			expectError: false,
			verifyFunc: func(t *testing.T, cp *Checkpoint) {
				assert.Equal(t, "job-123", cp.JobID)
				assert.Equal(t, "running", cp.State.Status)
				assert.Equal(t, 0.5, cp.State.Progress)
				assert.True(t, cp.State.Checkpointed)
				assert.Equal(t, "/checkpoints/job-123", cp.CheckpointPath)
				assert.NotNil(t, cp.Metadata)
				assert.False(t, cp.Timestamp.IsZero())
			},
		},
		{
			name:  "checkpoint with resources",
			jobID: "job-456",
			state: CheckpointJobState{
				Status: "running",
			},
			path:        "/checkpoints/job-456",
			expectError: false,
		},
		{
			name:  "storage save error",
			jobID: "job-error",
			state: CheckpointJobState{},
			path:        "/checkpoints/job-error",
			expectError: true,
			mockSaveError: assert.AnError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := NewMockCheckpointStorage()
			storage.saveErr = tt.mockSaveError
			manager := NewCheckpointManager(storage)

			ctx := context.Background()
			checkpoint, err := manager.CreateCheckpoint(ctx, tt.jobID, tt.state, tt.path)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, checkpoint)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, checkpoint)

			if tt.verifyFunc != nil {
				tt.verifyFunc(t, checkpoint)
			}

			// Verify stored in memory
			assert.Contains(t, manager.checkpoints, tt.jobID)
		})
	}
}

func TestCheckpointManager_RestoreFromCheckpoint(t *testing.T) {
	tests := []struct {
		name           string
		jobID          string
		setupCheckpoint bool
		mockLoadError  error
		expectError    bool
		verifyFunc     func(*testing.T, *Checkpoint)
	}{
		{
			name:           "restore from memory",
			jobID:          "job-123",
			setupCheckpoint: true,
			expectError:    false,
			verifyFunc: func(t *testing.T, cp *Checkpoint) {
				assert.Equal(t, "job-123", cp.JobID)
				assert.Equal(t, "running", cp.State.Status)
			},
		},
		{
			name:           "restore from storage",
			jobID:          "job-456",
			setupCheckpoint: false,
			expectError:    false,
			verifyFunc: func(t *testing.T, cp *Checkpoint) {
				assert.NotNil(t, cp)
				assert.Equal(t, "job-456", cp.JobID)
			},
		},
		{
			name:           "checkpoint not found",
			jobID:          "job-missing",
			setupCheckpoint: false,
			expectError:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := NewMockCheckpointStorage()
			manager := NewCheckpointManager(storage)
			ctx := context.Background()

			if tt.setupCheckpoint {
				// Create checkpoint in memory
				manager.checkpoints[tt.jobID] = &Checkpoint{
					JobID: tt.jobID,
					State: CheckpointJobState{Status: "running"},
				}
			} else if tt.jobID == "job-456" {
				// Create checkpoint in storage
				storage.checkpoints[tt.jobID] = &Checkpoint{
					JobID: tt.jobID,
					State: CheckpointJobState{Status: "running"},
				}
			}

			checkpoint, err := manager.RestoreFromCheckpoint(ctx, tt.jobID)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, checkpoint)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, checkpoint)

			if tt.verifyFunc != nil {
				tt.verifyFunc(t, checkpoint)
			}
		})
	}
}

func TestCheckpointManager_DeleteCheckpoint(t *testing.T) {
	storage := NewMockCheckpointStorage()
	manager := NewCheckpointManager(storage)
	ctx := context.Background()

	// Create a checkpoint first
	checkpoint := &Checkpoint{
		JobID: "job-123",
		State: CheckpointJobState{Status: "running"},
	}
	manager.checkpoints["job-123"] = checkpoint
	storage.checkpoints["job-123"] = checkpoint

	// Delete the checkpoint
	err := manager.DeleteCheckpoint(ctx, "job-123")
	assert.NoError(t, err)

	// Verify removed from memory
	assert.NotContains(t, manager.checkpoints, "job-123")
}

func TestNewPreemptionManager(t *testing.T) {
	tm := NewTopologyManager(nil)
	manager := NewPreemptionManager(tm)

	assert.NotNil(t, manager)
	assert.Equal(t, tm, manager.topologyManager)
	assert.NotNil(t, manager.priorityQueue)
}

func TestPreemptionManager_AddCandidate(t *testing.T) {
	tm := NewTopologyManager(nil)
	manager := NewPreemptionManager(tm)

	candidate1 := &PreemptionCandidate{
		JobID:      "job-1",
		Priority:   100,
		SubmitTime: time.Now(),
		Resources: JobResources{GPUs: 4},
		CanPreempt: true,
	}

	candidate2 := &PreemptionCandidate{
		JobID:      "job-2",
		Priority:   200,
		SubmitTime: time.Now(),
		Resources: JobResources{GPUs: 8},
		CanPreempt: true,
	}

	manager.AddCandidate(candidate1)
	manager.AddCandidate(candidate2)

	assert.Len(t, manager.priorityQueue, 2)
	// Lower priority should be first (100 < 200)
	assert.Equal(t, int32(100), manager.priorityQueue[0].Priority)
}

func TestPreemptionManager_SelectPreemptionTarget(t *testing.T) {
	tm := NewTopologyManager(nil)
	manager := NewPreemptionManager(tm)
	ctx := context.Background()

	// Add candidates
	candidate1 := &PreemptionCandidate{
		JobID:      "job-1",
		Priority:   100,
		Resources:  JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000},
		CanPreempt: true,
	}

	candidate2 := &PreemptionCandidate{
		JobID:      "job-2",
		Priority:   200,
		Resources:  JobResources{GPUs: 8, CPU: 32, MemoryMB: 128000},
		CanPreempt: true,
	}

	candidate3 := &PreemptionCandidate{
		JobID:      "job-3",
		Priority:   50,
		Resources:  JobResources{GPUs: 2, CPU: 8, MemoryMB: 32000},
		CanPreempt: false, // Cannot be preempted
	}

	manager.AddCandidate(candidate1)
	manager.AddCandidate(candidate2)
	manager.AddCandidate(candidate3)

	// Test finding suitable target
	required := JobResources{GPUs: 4, CPU: 8, MemoryMB: 32000}
	target, err := manager.SelectPreemptionTarget(ctx, required)

	assert.NoError(t, err)
	assert.NotNil(t, target)
	// Should select job-1 (priority 100) since it has sufficient resources
	assert.Equal(t, "job-1", target.JobID)
}

func TestPreemptionManager_SelectPreemptionTarget_NotFound(t *testing.T) {
	tm := NewTopologyManager(nil)
	manager := NewPreemptionManager(tm)
	ctx := context.Background()

	// Add candidate that cannot be preempted
	candidate := &PreemptionCandidate{
		JobID:      "job-1",
		Priority:   100,
		Resources:  JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000},
		CanPreempt: false,
	}

	manager.AddCandidate(candidate)

	// Test with insufficient resources
	required := JobResources{GPUs: 8, CPU: 32, MemoryMB: 128000}
	target, err := manager.SelectPreemptionTarget(ctx, required)

	assert.Error(t, err)
	assert.Nil(t, target)
	assert.Contains(t, err.Error(), "no suitable preemption target")
}

func TestPreemptionManager_Preempt(t *testing.T) {
	tm := NewTopologyManager(nil)
	manager := NewPreemptionManager(tm)
	ctx := context.Background()

	candidate := &PreemptionCandidate{
		JobID:     "job-1",
		Priority:  100,
		Resources: JobResources{GPUs: 4},
		CanPreempt: true,
	}

	// Preempt without checkpoint
	err := manager.Preempt(ctx, candidate, false)
	assert.NoError(t, err)

	// Preempt with checkpoint
	err = manager.Preempt(ctx, candidate, true)
	assert.NoError(t, err)
}

func TestNewFairShareScheduler(t *testing.T) {
	scheduler := NewFairShareScheduler()

	assert.NotNil(t, scheduler)
	assert.NotNil(t, scheduler.userShares)
	assert.Equal(t, 0.95, scheduler.decayFactor)
	assert.Equal(t, 10*time.Minute, scheduler.shareInterval)
}

func TestFairShareScheduler_GetUserPriority(t *testing.T) {
	scheduler := NewFairShareScheduler()

	tests := []struct {
		name              string
		username          string
		setupUsage        bool
		usedSeconds       float64
		quotaSeconds      float64
		expectedMinPrio   float64
		expectedMaxPrio   float64
	}{
		{
			name:            "new user gets max priority",
			username:        "newuser",
			setupUsage:      false,
			expectedMinPrio: 1.0,
			expectedMaxPrio: 1.0,
		},
		{
			name:            "user with 50% quota usage",
			username:        "user1",
			setupUsage:      true,
			usedSeconds:     3600,    // 1 hour
			quotaSeconds:     7200,    // 2 hours
			expectedMinPrio: 0.49,
			expectedMaxPrio: 0.51,
		},
		{
			name:            "user at quota limit",
			username:        "user2",
			setupUsage:      true,
			usedSeconds:     7200,
			quotaSeconds:     7200,
			expectedMinPrio: -0.01,
			expectedMaxPrio: 0.01,
		},
		{
			name:            "user with no quota set",
			username:        "user3",
			setupUsage:      true,
			usedSeconds:     3600,
			quotaSeconds:     0,
			expectedMinPrio: 0.49,
			expectedMaxPrio: 0.51,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setupUsage {
				scheduler.SetQuota(tt.username, tt.quotaSeconds)
				scheduler.RecordUsage(tt.username, tt.usedSeconds)
			}

			priority := scheduler.GetUserPriority(tt.username)
			assert.GreaterOrEqual(t, priority, tt.expectedMinPrio)
			assert.LessOrEqual(t, priority, tt.expectedMaxPrio)
		})
	}
}

func TestFairShareScheduler_RecordUsage(t *testing.T) {
	scheduler := NewFairShareScheduler()

	// Record usage for new user
	scheduler.RecordUsage("user1", 3600) // 1 hour

	share, exists := scheduler.userShares["user1"]
	assert.True(t, exists)
	assert.Equal(t, "user1", share.Username)
	assert.Equal(t, 3600.0, share.UsedSeconds)
	assert.False(t, share.LastUpdateTime.IsZero())

	// Record more usage
	scheduler.RecordUsage("user1", 1800) // 30 more minutes
	assert.Equal(t, 5400.0, share.UsedSeconds)
}

func TestFairShareScheduler_SetQuota(t *testing.T) {
	scheduler := NewFairShareScheduler()

	// Set quota for new user
	scheduler.SetQuota("user1", 7200) // 2 hours

	share, exists := scheduler.userShares["user1"]
	assert.True(t, exists)
	assert.Equal(t, "user1", share.Username)
	assert.Equal(t, 7200.0, share.QuotaSeconds)

	// Update quota
	scheduler.SetQuota("user1", 10800) // 3 hours
	assert.Equal(t, 10800.0, share.QuotaSeconds)
}

func TestFairShareScheduler_DecayUsage(t *testing.T) {
	scheduler := NewFairShareScheduler()

	// Set up users with usage
	scheduler.RecordUsage("user1", 1000)
	scheduler.RecordUsage("user2", 2000)

	// Decay usage
	scheduler.DecayUsage()

	// Check that usage was decayed
	assert.InDelta(t, 950.0, scheduler.userShares["user1"].UsedSeconds, 1)
	assert.InDelta(t, 1900.0, scheduler.userShares["user2"].UsedSeconds, 1)
}

func TestNewReservationManager(t *testing.T) {
	manager := NewReservationManager()

	assert.NotNil(t, manager)
	assert.NotNil(t, manager.reservations)
}

func TestReservationManager_CreateReservation(t *testing.T) {
	manager := NewReservationManager()
	ctx := context.Background()

	resources := JobResources{
		GPUs:      4,
		CPU:       16,
		MemoryMB:  64000,
	}

	reservation, err := manager.CreateReservation(ctx, "job-123", resources, 1*time.Hour)

	assert.NoError(t, err)
	assert.NotNil(t, reservation)
	assert.NotEmpty(t, reservation.ReservationID)
	assert.Equal(t, "job-123", reservation.JobID)
	assert.Equal(t, resources, reservation.Resources)
	assert.True(t, reservation.Active)
	assert.False(t, reservation.StartTime.IsZero())
	assert.False(t, reservation.ExpiresAt.IsZero())

	// Verify stored
	assert.Contains(t, manager.reservations, reservation.ReservationID)
}

func TestReservationManager_ActivateReservation(t *testing.T) {
	manager := NewReservationManager()
	ctx := context.Background()

	// Create reservation
	resources := JobResources{GPUs: 4}
	reservation, _ := manager.CreateReservation(ctx, "job-123", resources, 1*time.Hour)

	nodes := []string{"node-1", "node-2", "node-3", "node-4"}
	err := manager.ActivateReservation(ctx, reservation.ReservationID, nodes)

	assert.NoError(t, err)
	assert.Equal(t, nodes, manager.reservations[reservation.ReservationID].Nodes)
}

func TestReservationManager_ActivateReservation_NotFound(t *testing.T) {
	manager := NewReservationManager()
	ctx := context.Background()

	err := manager.ActivateReservation(ctx, "non-existent", []string{"node-1"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "reservation not found")
}

func TestReservationManager_ActivateReservation_Inactive(t *testing.T) {
	manager := NewReservationManager()
	ctx := context.Background()

	// Create and then deactivate reservation
	reservation, _ := manager.CreateReservation(ctx, "job-123", JobResources{GPUs: 4}, 1*time.Hour)
	reservation.Active = false

	err := manager.ActivateReservation(ctx, reservation.ReservationID, []string{"node-1"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "expired or inactive")
}

func TestReservationManager_ReleaseReservation(t *testing.T) {
	manager := NewReservationManager()
	ctx := context.Background()

	// Create reservation
	reservation, _ := manager.CreateReservation(ctx, "job-123", JobResources{GPUs: 4}, 1*time.Hour)

	// Release reservation
	err := manager.ReleaseReservation(ctx, reservation.ReservationID)
	assert.NoError(t, err)

	// Verify removed
	assert.NotContains(t, manager.reservations, reservation.ReservationID)
}

func TestReservationManager_ReleaseReservation_NotFound(t *testing.T) {
	manager := NewReservationManager()
	ctx := context.Background()

	err := manager.ReleaseReservation(ctx, "non-existent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "reservation not found")
}

func TestReservationManager_GetExpiredReservations(t *testing.T) {
	manager := NewReservationManager()
	ctx := context.Background()

	// Create active reservation (expires in 1 hour)
	reservation1, _ := manager.CreateReservation(ctx, "job-123", JobResources{GPUs: 4}, 1*time.Hour)

	// Create expired reservation (expired 1 hour ago)
	reservation2, _ := manager.CreateReservation(ctx, "job-456", JobResources{GPUs: 8}, -1*time.Hour)

	expired := manager.GetExpiredReservations()

	assert.Len(t, expired, 1)
	assert.Equal(t, reservation2.ReservationID, expired[0].ReservationID)
	assert.NotContains(t, expired, reservation1)
}

func TestNewGangScheduler(t *testing.T) {
	scheduler := NewGangScheduler(3, 5*time.Minute)

	assert.NotNil(t, scheduler)
	assert.Equal(t, 3, scheduler.minTaskCount)
	assert.Equal(t, 5*time.Minute, scheduler.timeout)
}

func TestGangScheduler_ScheduleGang(t *testing.T) {
	scheduler := NewGangScheduler(3, 5*time.Minute)
	ctx := context.Background()

	tests := []struct {
		name           string
		spec           *GangSpec
		tasks          []*TaskInfo
		expectError    bool
		expectedResult bool
	}{
		{
			name: "all tasks ready",
			spec: &GangSpec{
				JobID:    "gang-1",
				TaskCount: 5,
				MinTasks:  3,
			},
			tasks: []*TaskInfo{
				{TaskID: "task-1", Ready: true},
				{TaskID: "task-2", Ready: true},
				{TaskID: "task-3", Ready: true},
				{TaskID: "task-4", Ready: true},
				{TaskID: "task-5", Ready: true},
			},
			expectError:    false,
			expectedResult: true,
		},
		{
			name: "exactly minimum tasks ready",
			spec: &GangSpec{
				JobID:    "gang-2",
				TaskCount: 5,
				MinTasks:  3,
			},
			tasks: []*TaskInfo{
				{TaskID: "task-1", Ready: true},
				{TaskID: "task-2", Ready: true},
				{TaskID: "task-3", Ready: true},
				{TaskID: "task-4", Ready: false},
				{TaskID: "task-5", Ready: false},
			},
			expectError:    false,
			expectedResult: true,
		},
		{
			name: "insufficient tasks ready",
			spec: &GangSpec{
				JobID:    "gang-3",
				TaskCount: 5,
				MinTasks:  3,
			},
			tasks: []*TaskInfo{
				{TaskID: "task-1", Ready: true},
				{TaskID: "task-2", Ready: true},
				{TaskID: "task-3", Ready: false},
				{TaskID: "task-4", Ready: false},
				{TaskID: "task-5", Ready: false},
			},
			expectError:    true,
			expectedResult: false,
		},
		{
			name: "allow partial start",
			spec: &GangSpec{
				JobID:        "gang-4",
				TaskCount:    5,
				MinTasks:     3,
				AllowPartial: true,
			},
			tasks: []*TaskInfo{
				{TaskID: "task-1", Ready: true},
				{TaskID: "task-2", Ready: true},
				{TaskID: "task-3", Ready: false},
				{TaskID: "task-4", Ready: false},
				{TaskID: "task-5", Ready: false},
			},
			expectError:    false,
			expectedResult: true,
		},
		{
			name: "uses default min tasks",
			spec: &GangSpec{
				JobID:    "gang-5",
				TaskCount: 5,
			},
			tasks: []*TaskInfo{
				{TaskID: "task-1", Ready: true},
				{TaskID: "task-2", Ready: true},
				{TaskID: "task-3", Ready: true},
			},
			expectError:    false,
			expectedResult: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := scheduler.ScheduleGang(ctx, tt.spec, tt.tasks)

			if tt.expectError {
				assert.Error(t, err)
				assert.False(t, result)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedResult, result)
			}
		})
	}
}

func TestGangScheduler_WaitForGang(t *testing.T) {
	scheduler := NewGangScheduler(3, 100*time.Millisecond)
	ctx := context.Background()

	t.Run("gang ready within timeout", func(t *testing.T) {
		spec := &GangSpec{
			JobID:    "gang-1",
			MinTasks: 3,
		}

		taskChan := make(chan *TaskInfo, 5)

		// Send tasks in goroutine
		go func() {
			taskChan <- &TaskInfo{TaskID: "task-1", Ready: true}
			time.Sleep(20 * time.Millisecond)
			taskChan <- &TaskInfo{TaskID: "task-2", Ready: true}
			time.Sleep(20 * time.Millisecond)
			taskChan <- &TaskInfo{TaskID: "task-3", Ready: true}
			close(taskChan)
		}()

		tasks, err := scheduler.WaitForGang(ctx, spec, taskChan)

		assert.NoError(t, err)
		assert.Len(t, tasks, 3)
	})

	t.Run("timeout waiting for gang", func(t *testing.T) {
		spec := &GangSpec{
			JobID:    "gang-2",
			MinTasks: 5,
		}

		taskChan := make(chan *TaskInfo, 5)

		// Send only 3 tasks then stop sending (but don't close)
		// This will cause the timeout
		go func() {
			taskChan <- &TaskInfo{TaskID: "task-1", Ready: true}
			taskChan <- &TaskInfo{TaskID: "task-2", Ready: true}
			taskChan <- &TaskInfo{TaskID: "task-3", Ready: true}
			// Don't close - let timeout happen
		}()

		tasks, err := scheduler.WaitForGang(ctx, spec, taskChan)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "timeout")
		// We received 3 tasks before timeout
		assert.Len(t, tasks, 3)
	})
}
