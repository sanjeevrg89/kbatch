package orchestration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestNewStateSyncController(t *testing.T) {
	controller := NewStateSyncController()

	assert.NotNil(t, controller)
	assert.NotNil(t, controller.orchestrators)
	assert.Equal(t, 10*time.Second, controller.syncInterval)
	assert.NotNil(t, controller.stopCh)
	assert.NotNil(t, controller.reconciler)
	assert.NotNil(t, controller.conflictResolver)
}

func TestStateSyncController_RegisterOrchestrator(t *testing.T) {
	controller := NewStateSyncController()
	mockClient := &MockOrchestratorClientSync{}

	// Register a Kubernetes orchestrator
	controller.RegisterOrchestrator(OrchestratorKubernetes, mockClient)
	assert.Equal(t, mockClient, controller.orchestrators[OrchestratorKubernetes])

	// Register a Slurm orchestrator
	controller.RegisterOrchestrator(OrchestratorSlurm, mockClient)
	assert.Equal(t, mockClient, controller.orchestrators[OrchestratorSlurm])

	// Verify both are registered
	assert.Len(t, controller.orchestrators, 2)
}

func TestStateSyncController_SetSyncInterval(t *testing.T) {
	controller := NewStateSyncController()

	intervals := []time.Duration{
		5 * time.Second,
		30 * time.Second,
		1 * time.Minute,
		5 * time.Minute,
	}

	for _, interval := range intervals {
		controller.SetSyncInterval(interval)
		assert.Equal(t, interval, controller.syncInterval)
	}
}

func TestStateSyncController_GetSyncStats(t *testing.T) {
	controller := NewStateSyncController()
	ctx := context.Background()

	// Initial stats
	stats := controller.GetSyncStats(ctx)
	assert.NotNil(t, stats)
	assert.Equal(t, int64(0), stats.TotalJobsSynced)
	assert.Equal(t, int64(0), stats.ErrorCount)
	assert.Equal(t, 0, stats.ActiveJobs)

	// Register some orchestrators
	mockClient := &MockOrchestratorClientSync{}
	controller.RegisterOrchestrator(OrchestratorKubernetes, mockClient)
	controller.RegisterOrchestrator(OrchestratorSlurm, mockClient)

	// Stats should reflect registered orchestrators
	stats = controller.GetSyncStats(ctx)
	assert.Equal(t, 2, stats.ActiveJobs)
}

func TestStateSyncController_SyncJobNow(t *testing.T) {
	tests := []struct {
		name          string
		direction     SyncDirection
		setupMock     func(*MockOrchestratorClientSync)
		expectError   bool
		verifyFunc    func(*testing.T, *SyncResult)
	}{
		{
			name:      "pull direction - success",
			direction: SyncDirectionPull,
			setupMock: func(m *MockOrchestratorClientSync) {
				now := time.Now()
				m.On("PullState", mock.Anything, "job-1").Return(&JobState{
					JobID:           "job-1",
					Status:          "running",
					LastSyncTime:    now,
					LastSyncSource:  "kubernetes",
					Version:         1,
				}, nil)
			},
			expectError: false,
			verifyFunc: func(t *testing.T, result *SyncResult) {
				assert.True(t, result.Success)
				assert.Equal(t, "job-1", result.JobID)
				assert.Equal(t, SyncDirectionPull, result.Direction)
				assert.Equal(t, 1, result.RecordsSynced)
			},
		},
		{
			name:      "pull direction - error",
			direction: SyncDirectionPull,
			setupMock: func(m *MockOrchestratorClientSync) {
				m.On("PullState", mock.Anything, "job-1").Return((*JobState)(nil), errors.New("pull failed"))
			},
			expectError: true,
			verifyFunc: func(t *testing.T, result *SyncResult) {
				assert.False(t, result.Success)
				assert.NotEmpty(t, result.Errors)
			},
		},
		{
			name:      "push direction - success",
			direction: SyncDirectionPush,
			setupMock: func(m *MockOrchestratorClientSync) {
				// Push is a placeholder, no actual calls made
			},
			expectError: false,
			verifyFunc: func(t *testing.T, result *SyncResult) {
				assert.True(t, result.Success)
			},
		},
		{
			name:      "bidirectional direction",
			direction: SyncDirectionBidirectional,
			setupMock: func(m *MockOrchestratorClientSync) {
				// Bidirectional is a placeholder, no actual calls made
			},
			expectError: false,
			verifyFunc: func(t *testing.T, result *SyncResult) {
				assert.True(t, result.Success)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			controller := NewStateSyncController()
			ctx := context.Background()

			mockClient := new(MockOrchestratorClientSync)
			if tt.setupMock != nil {
				tt.setupMock(mockClient)
			}

			controller.RegisterOrchestrator(OrchestratorKubernetes, mockClient)

			result, err := controller.SyncJobNow(ctx, "job-1", tt.direction)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.NotNil(t, result)
			assert.Greater(t, result.Duration, time.Duration(0))

			if tt.verifyFunc != nil {
				tt.verifyFunc(t, result)
			}

			mockClient.AssertExpectations(t)
		})
	}
}

func TestStateSyncController_SyncJobNow_NoOrchestrators(t *testing.T) {
	controller := NewStateSyncController()
	ctx := context.Background()

	result, err := controller.SyncJobNow(ctx, "job-1", SyncDirectionPull)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "no orchestrator clients")
}

func TestStateSyncController_TriggerReconciliation(t *testing.T) {
	controller := NewStateSyncController()
	ctx := context.Background()

	mockClient := new(MockOrchestratorClientSync)
	mockClient.On("GetStatus", ctx).Return(nil)
	controller.RegisterOrchestrator(OrchestratorKubernetes, mockClient)

	err := controller.TriggerReconciliation(ctx)
	assert.NoError(t, err)
	mockClient.AssertExpectations(t)
}

func TestStateSyncController_SyncFromOrchestrator(t *testing.T) {
	tests := []struct {
		name          string
		setupMock     func(*MockOrchestratorClientSync)
		expectedCalls int
		verifyFunc    func(*testing.T, *StateSyncController)
	}{
		{
			name: "successful sync with multiple jobs",
			setupMock: func(m *MockOrchestratorClientSync) {
				now := time.Now()
				m.On("ListJobs", mock.Anything).Return([]string{"job-1", "job-2", "job-3"}, nil)
				m.On("PullState", mock.Anything, "job-1").Return(&JobState{
					JobID:          "job-1",
					Status:         "running",
					LastSyncTime:   now,
					LastSyncSource: "",
					Version:        1,
				}, nil)
				m.On("PullState", mock.Anything, "job-2").Return(&JobState{
					JobID:          "job-2",
					Status:         "running",
					LastSyncTime:   now,
					Version:        1,
				}, nil)
				m.On("PullState", mock.Anything, "job-3").Return(&JobState{
					JobID:          "job-3",
					Status:         "running",
					LastSyncTime:   now,
					Version:        1,
				}, nil)
			},
			expectedCalls: 3,
			verifyFunc: func(t *testing.T, c *StateSyncController) {
				stats := c.GetSyncStats(context.Background())
				assert.Equal(t, int64(3), stats.TotalJobsSynced)
			},
		},
		{
			name: "empty job list",
			setupMock: func(m *MockOrchestratorClientSync) {
				m.On("ListJobs", mock.Anything).Return([]string{}, nil)
			},
			expectedCalls: 0,
		},
		{
			name: "list jobs error",
			setupMock: func(m *MockOrchestratorClientSync) {
				m.On("ListJobs", mock.Anything).Return([]string{}, errors.New("failed to list jobs"))
			},
			expectedCalls: 0,
			verifyFunc: func(t *testing.T, c *StateSyncController) {
				stats := c.GetSyncStats(context.Background())
				assert.Equal(t, int64(0), stats.TotalJobsSynced)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			controller := NewStateSyncController()
			ctx := context.Background()

			mockClient := new(MockOrchestratorClientSync)
			if tt.setupMock != nil {
				tt.setupMock(mockClient)
			}

			err := controller.syncFromOrchestrator(ctx, OrchestratorKubernetes, mockClient)
			assert.NoError(t, err)

			if tt.verifyFunc != nil {
				tt.verifyFunc(t, controller)
			}

			mockClient.AssertExpectations(t)
		})
	}
}

func TestStateSyncController_SyncToOrchestrator(t *testing.T) {
	controller := NewStateSyncController()
	ctx := context.Background()

	mockClient := &MockOrchestratorClientSync{}

	err := controller.syncToOrchestrator(ctx, OrchestratorKubernetes, mockClient)
	assert.NoError(t, err)
}

func TestStateSyncController_Start(t *testing.T) {
	controller := NewStateSyncController()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	mockClient := new(MockOrchestratorClientSync)
	mockClient.On("ListJobs", mock.Anything).Return([]string{"job-1"}, nil)
	mockClient.On("PullState", mock.Anything, "job-1").Return(&JobState{JobID: "job-1", Status: "running"}, nil)
	mockClient.On("PushState", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockClient.On("GetStatus", mock.Anything).Return(nil)

	controller.RegisterOrchestrator(OrchestratorKubernetes, mockClient)

	errCh := make(chan error, 1)
	go func() {
		errCh <- controller.Start(ctx)
	}()

	// Wait for context timeout
	select {
	case err := <-errCh:
		assert.Equal(t, context.DeadlineExceeded, err)
	case <-time.After(1 * time.Second):
		t.Fatal("Start did not return in time")
	}

	mockClient.AssertExpectations(t)
}

func TestStateSyncController_Start_ImmediateSync(t *testing.T) {
	controller := NewStateSyncController()
	ctx, cancel := context.WithCancel(context.Background())

	mockClient := new(MockOrchestratorClientSync)
	mockClient.On("ListJobs", mock.Anything).Return([]string{"job-1"}, nil)
	mockClient.On("PullState", mock.Anything, "job-1").Return(&JobState{JobID: "job-1", Status: "running"}, nil)
	mockClient.On("PushState", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockClient.On("GetStatus", mock.Anything).Return(nil)
	controller.RegisterOrchestrator(OrchestratorKubernetes, mockClient)

	// Cancel immediately after starting
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	_ = controller.Start(ctx)

	mockClient.AssertExpectations(t)
}

func TestStateSyncController_Stop(t *testing.T) {
	controller := NewStateSyncController()

	// Stop should not panic
	assert.NotPanics(t, func() {
		controller.Stop()
	})
}

func TestSyncStats(t *testing.T) {
	stats := &SyncStats{
		LastSyncTime:    time.Now(),
		TotalJobsSynced: 100,
		ErrorCount:      5,
		ActiveJobs:      10,
		ConflictCount:   2,
	}

	assert.Equal(t, int64(100), stats.TotalJobsSynced)
	assert.Equal(t, int64(5), stats.ErrorCount)
	assert.Equal(t, 10, stats.ActiveJobs)
	assert.Equal(t, int64(2), stats.ConflictCount)
}

func TestJobState_Comprehensive(t *testing.T) {
	now := time.Now()
	startTime := now.Add(-1 * time.Hour)
	exitCode := int32(0)

	state := &JobState{
		JobID:            "test-job-123",
		Name:             "Test Training Job",
		Orchestrator:     OrchestratorKubernetes,
		ExternalID:       "k8s-pod-12345",
		Status:           "running",
		DesiredStatus:    "completed",
		Priority:         1000,
		Resources: JobResources{
			GPUs:      8,
			CPU:       64,
			MemoryMB:  262144,
			StorageGB: 500,
		},
		Nodes:      []string{"node-1", "node-2", "node-3", "node-4"},
		StartTime:  &startTime,
		EndTime:    nil,
		ExitCode:   nil,
		Error:      "",
		Metadata: map[string]string{
			"namespace":    "default",
			"pod-name":     "training-pod",
			"gpu-type":     "A100",
			"workload":     "pytorch",
		},
		LastSyncTime:     now,
		LastSyncSource:   "kubernetes",
		Version:          42,
		ConflictDetected: false,
	}

	assert.Equal(t, "test-job-123", state.JobID)
	assert.Equal(t, OrchestratorKubernetes, state.Orchestrator)
	assert.Equal(t, "k8s-pod-12345", state.ExternalID)
	assert.Equal(t, int32(8), state.Resources.GPUs)
	assert.Equal(t, int32(64), state.Resources.CPU)
	assert.Len(t, state.Nodes, 4)
	assert.NotNil(t, state.StartTime)
	assert.Nil(t, state.EndTime)
	assert.Nil(t, state.ExitCode)
	assert.Len(t, state.Metadata, 4)
	assert.Equal(t, int64(42), state.Version)

	// Mark as completed with exit code
	state.Status = "completed"
	endTime := time.Now()
	state.EndTime = &endTime
	state.ExitCode = &exitCode

	assert.Equal(t, "completed", state.Status)
	assert.NotNil(t, state.EndTime)
	assert.NotNil(t, state.ExitCode)
}

func TestJobResources(t *testing.T) {
	resources := JobResources{
		GPUs:      4,
		CPU:       32,
		MemoryMB:  131072,
		StorageGB: 200,
	}

	assert.Equal(t, int32(4), resources.GPUs)
	assert.Equal(t, int32(32), resources.CPU)
	assert.Equal(t, int32(131072), resources.MemoryMB)
	assert.Equal(t, int32(200), resources.StorageGB)

	// Zero values
	zeroResources := JobResources{}
	assert.Equal(t, int32(0), zeroResources.GPUs)
	assert.Equal(t, int32(0), zeroResources.CPU)
}

func TestConflictTypeDetection(t *testing.T) {
	resolver := NewConflictResolver()
	ctx := context.Background()
	now := time.Now()

	tests := []struct {
		name         string
		dbState      *JobState
		externalState *JobState
		expectedType string
	}{
		{
			name: "status conflict - pending vs running",
			dbState: &JobState{
				JobID:        "job-1",
				Status:       "pending",
				Priority:     100,
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-1",
				Status:       "running",
				Priority:     100,
				LastSyncTime: now,
			},
			expectedType: "status_mismatch",
		},
		{
			name: "priority conflict",
			dbState: &JobState{
				JobID:        "job-2",
				Status:       "pending",
				Priority:     50,
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-2",
				Status:       "pending",
				Priority:     150,
				LastSyncTime: now,
			},
			expectedType: "priority_mismatch",
		},
		{
			name: "node conflict",
			dbState: &JobState{
				JobID:        "job-3",
				Status:       "running",
				Nodes:        []string{"node-1", "node-2"},
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-3",
				Status:       "running",
				Nodes:        []string{"node-3", "node-4"},
				LastSyncTime: now,
			},
			expectedType: "node_mismatch",
		},
		{
			name: "resource conflict - GPUs",
			dbState: &JobState{
				JobID:     "job-4",
				Status:    "running",
				Resources: JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000},
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:     "job-4",
				Status:    "running",
				Resources: JobResources{GPUs: 8, CPU: 16, MemoryMB: 64000},
				LastSyncTime: now,
			},
			expectedType: "resource_mismatch",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conflict := resolver.DetectConflict(ctx, tt.dbState, tt.externalState)
			assert.NotNil(t, conflict)
			assert.Equal(t, tt.expectedType, conflict.ConflictType)
		})
	}
}

func TestStateSource_Comprehensive(t *testing.T) {
	now := time.Now()

	source := StateSource{
		Orchestrator: OrchestratorVolcano,
		Endpoint:     "https://volcano.example.com:443",
		Timestamp:    now,
		Version:      100,
	}

	assert.Equal(t, OrchestratorVolcano, source.Orchestrator)
	assert.Equal(t, "https://volcano.example.com:443", source.Endpoint)
	assert.Equal(t, now, source.Timestamp)
	assert.Equal(t, int64(100), source.Version)
}

func TestSyncResult_Comprehensive(t *testing.T) {
	result := &SyncResult{
		JobID:        "test-job-123",
		Success:      true,
		Direction:    SyncDirectionBidirectional,
		RecordsSynced: 5,
		Conflicts:    1,
		Errors:       []string{"warning: partial sync"},
		Duration:     2500 * time.Millisecond,
	}

	assert.Equal(t, "test-job-123", result.JobID)
	assert.True(t, result.Success)
	assert.Equal(t, SyncDirectionBidirectional, result.Direction)
	assert.Equal(t, 5, result.RecordsSynced)
	assert.Equal(t, 1, result.Conflicts)
	assert.Len(t, result.Errors, 1)
	assert.Equal(t, 2500*time.Millisecond, result.Duration)

	// Test failure result
	failureResult := &SyncResult{
		JobID:        "failed-job",
		Success:      false,
		Direction:    SyncDirectionPull,
		RecordsSynced: 0,
		Conflicts:    0,
		Errors:       []string{"error: connection failed", "error: timeout"},
		Duration:     100 * time.Millisecond,
	}

	assert.False(t, failureResult.Success)
	assert.Len(t, failureResult.Errors, 2)
}

func TestStateSyncController_MultipleOrchestrators(t *testing.T) {
	controller := NewStateSyncController()
	ctx := context.Background()

	// Register multiple orchestrators
	k8sClient := new(MockOrchestratorClientSync)
	k8sClient.On("ListJobs", mock.Anything).Return([]string{"k8s-job-1", "k8s-job-2"}, nil)
	k8sClient.On("PullState", mock.Anything, "k8s-job-1").Return(&JobState{JobID: "k8s-job-1", Status: "running"}, nil)
	k8sClient.On("PullState", mock.Anything, "k8s-job-2").Return(&JobState{JobID: "k8s-job-2", Status: "running"}, nil)
	k8sClient.On("PushState", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	k8sClient.On("GetStatus", mock.Anything).Return(nil)

	slurmClient := new(MockOrchestratorClientSync)
	slurmClient.On("ListJobs", mock.Anything).Return([]string{"slurm-job-1"}, nil)
	slurmClient.On("PullState", mock.Anything, "slurm-job-1").Return(&JobState{JobID: "slurm-job-1", Status: "pending"}, nil)
	slurmClient.On("PushState", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	slurmClient.On("GetStatus", mock.Anything).Return(nil)

	volcanoClient := new(MockOrchestratorClientSync)
	volcanoClient.On("ListJobs", mock.Anything).Return([]string{"volcano-job-1", "volcano-job-2", "volcano-job-3"}, nil)
	volcanoClient.On("PullState", mock.Anything, mock.Anything).Return(&JobState{JobID: "volcano-job", Status: "running"}, nil)
	volcanoClient.On("PushState", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	volcanoClient.On("GetStatus", mock.Anything).Return(nil)

	controller.RegisterOrchestrator(OrchestratorKubernetes, k8sClient)
	controller.RegisterOrchestrator(OrchestratorSlurm, slurmClient)
	controller.RegisterOrchestrator(OrchestratorVolcano, volcanoClient)

	stats := controller.GetSyncStats(ctx)
	assert.Equal(t, 3, stats.ActiveJobs)

	// Trigger reconciliation
	err := controller.TriggerReconciliation(ctx)
	assert.NoError(t, err)

	k8sClient.AssertExpectations(t)
	slurmClient.AssertExpectations(t)
	volcanoClient.AssertExpectations(t)
}
