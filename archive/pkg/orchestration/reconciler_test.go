//go:build ignore

package orchestration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewConflictResolver(t *testing.T) {
	resolver := NewConflictResolver()
	assert.NotNil(t, resolver)
	assert.Equal(t, StrategyMostRecent, resolver.strategy)
	assert.NotNil(t, resolver.manual)
}

func TestConflictResolver_SetStrategy(t *testing.T) {
	resolver := NewConflictResolver()

	strategies := []ConflictResolutionStrategy{
		StrategySourceOfTruth,
		StrategyDatabase,
		StrategyMostRecent,
		StrategyHighestVersion,
		StrategyManual,
	}

	for _, strategy := range strategies {
		resolver.SetStrategy(strategy)
		assert.Equal(t, strategy, resolver.strategy)
	}
}

func TestConflictResolver_DetectConflict(t *testing.T) {
	resolver := NewConflictResolver()
	ctx := context.Background()

	now := time.Now()

	tests := []struct {
		name           string
		dbState        *JobState
		externalState  *JobState
		expectConflict bool
		conflictType   string
	}{
		{
			name: "no conflict - matching states",
			dbState: &JobState{
				JobID:         "job-1",
				Status:        "running",
				Priority:      100,
				Resources:     JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000},
				LastSyncTime:  now,
			},
			externalState: &JobState{
				JobID:         "job-1",
				Status:        "running",
				Priority:      100,
				Resources:     JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000},
				LastSyncTime:  now,
			},
			expectConflict: false,
		},
		{
			name: "status mismatch",
			dbState: &JobState{
				JobID:        "job-2",
				Status:       "running",
				Priority:     100,
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-2",
				Status:       "completed",
				Priority:     100,
				LastSyncTime: now,
			},
			expectConflict: true,
			conflictType:   "status_mismatch",
		},
		{
			name: "priority mismatch",
			dbState: &JobState{
				JobID:        "job-3",
				Status:       "pending",
				Priority:     100,
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-3",
				Status:       "pending",
				Priority:     200,
				LastSyncTime: now,
			},
			expectConflict: true,
			conflictType:   "priority_mismatch",
		},
		{
			name: "node mismatch",
			dbState: &JobState{
				JobID:        "job-4",
				Status:       "running",
				Nodes:        []string{"node-1", "node-2"},
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-4",
				Status:       "running",
				Nodes:        []string{"node-3", "node-4"},
				LastSyncTime: now,
			},
			expectConflict: true,
			conflictType:   "node_mismatch",
		},
		{
			name: "resource mismatch - GPU",
			dbState: &JobState{
				JobID:        "job-5",
				Status:       "running",
				Resources:    JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000},
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-5",
				Status:       "running",
				Resources:    JobResources{GPUs: 8, CPU: 16, MemoryMB: 64000},
				LastSyncTime: now,
			},
			expectConflict: true,
			conflictType:   "resource_mismatch",
		},
		{
			name: "resource mismatch - CPU",
			dbState: &JobState{
				JobID:        "job-6",
				Status:       "running",
				Resources:    JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000},
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-6",
				Status:       "running",
				Resources:    JobResources{GPUs: 4, CPU: 32, MemoryMB: 64000},
				LastSyncTime: now,
			},
			expectConflict: true,
			conflictType:   "resource_mismatch",
		},
		{
			name: "resource mismatch - Memory",
			dbState: &JobState{
				JobID:        "job-7",
				Status:       "running",
				Resources:    JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000},
				LastSyncTime: now,
			},
			externalState: &JobState{
				JobID:        "job-7",
				Status:       "running",
				Resources:    JobResources{GPUs: 4, CPU: 16, MemoryMB: 128000},
				LastSyncTime: now,
			},
			expectConflict: true,
			conflictType:   "resource_mismatch",
		},
		{
			name:           "nil states",
			dbState:        nil,
			externalState:  nil,
			expectConflict: false,
		},
		{
			name: "one nil state",
			dbState: &JobState{
				JobID:        "job-8",
				Status:       "running",
				LastSyncTime: now,
			},
			externalState:  nil,
			expectConflict: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conflict := resolver.DetectConflict(ctx, tt.dbState, tt.externalState)

			if tt.expectConflict {
				assert.NotNil(t, conflict)
				assert.Equal(t, tt.conflictType, conflict.ConflictType)
			} else {
				assert.Nil(t, conflict)
			}
		})
	}
}

func TestConflictResolver_ResolveConflict(t *testing.T) {
	ctx := context.Background()
	now := time.Now()

	tests := []struct {
		name            string
		strategy        ConflictResolutionStrategy
		dbState         *JobState
		externalState   *JobState
		expectError     bool
		verifyFunc      func(*testing.T, *JobState, error)
	}{
		{
			name:     "source of truth strategy",
			strategy: StrategySourceOfTruth,
			dbState: &JobState{
				JobID:        "job-1",
				Status:       "running",
				LastSyncTime: now.Add(-1 * time.Hour),
				Version:      1,
			},
			externalState: &JobState{
				JobID:        "job-1",
				Status:       "completed",
				LastSyncTime: now,
				Version:      2,
			},
			expectError: false,
			verifyFunc: func(t *testing.T, resolved *JobState, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "completed", resolved.Status)
				assert.Equal(t, 3, int(resolved.Version)) // Version is incremented after resolution
			},
		},
		{
			name:     "database strategy",
			strategy: StrategyDatabase,
			dbState: &JobState{
				JobID:        "job-2",
				Status:       "running",
				LastSyncTime: now.Add(-1 * time.Hour),
				Version:      1,
			},
			externalState: &JobState{
				JobID:        "job-2",
				Status:       "completed",
				LastSyncTime: now,
				Version:      2,
			},
			expectError: false,
			verifyFunc: func(t *testing.T, resolved *JobState, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "running", resolved.Status)
				assert.Equal(t, 2, int(resolved.Version))
			},
		},
		{
			name:     "most recent strategy - external wins",
			strategy: StrategyMostRecent,
			dbState: &JobState{
				JobID:        "job-3",
				Status:       "running",
				LastSyncTime: now.Add(-1 * time.Hour),
				Version:      1,
			},
			externalState: &JobState{
				JobID:        "job-3",
				Status:       "completed",
				LastSyncTime: now,
				Version:      1,
			},
			expectError: false,
			verifyFunc: func(t *testing.T, resolved *JobState, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "completed", resolved.Status)
			},
		},
		{
			name:     "most recent strategy - db wins",
			strategy: StrategyMostRecent,
			dbState: &JobState{
				JobID:        "job-4",
				Status:       "running",
				LastSyncTime: now,
				Version:      1,
			},
			externalState: &JobState{
				JobID:        "job-4",
				Status:       "completed",
				LastSyncTime: now.Add(-1 * time.Hour),
				Version:      1,
			},
			expectError: false,
			verifyFunc: func(t *testing.T, resolved *JobState, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "running", resolved.Status)
			},
		},
		{
			name:     "highest version strategy - external wins",
			strategy: StrategyHighestVersion,
			dbState: &JobState{
				JobID:        "job-5",
				Status:       "running",
				LastSyncTime: now,
				Version:      1,
			},
			externalState: &JobState{
				JobID:        "job-5",
				Status:       "completed",
				LastSyncTime: now,
				Version:      5,
			},
			expectError: false,
			verifyFunc: func(t *testing.T, resolved *JobState, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "completed", resolved.Status)
				assert.Equal(t, 6, int(resolved.Version))
			},
		},
		{
			name:     "highest version strategy - db wins",
			strategy: StrategyHighestVersion,
			dbState: &JobState{
				JobID:        "job-6",
				Status:       "running",
				LastSyncTime: now,
				Version:      10,
			},
			externalState: &JobState{
				JobID:        "job-6",
				Status:       "completed",
				LastSyncTime: now,
				Version:      5,
			},
			expectError: false,
			verifyFunc: func(t *testing.T, resolved *JobState, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "running", resolved.Status)
				assert.Equal(t, 11, int(resolved.Version))
			},
		},
		{
			name:     "manual strategy",
			strategy: StrategyManual,
			dbState: &JobState{
				JobID:        "job-7",
				Status:       "running",
				LastSyncTime: now,
				Version:      1,
			},
			externalState: &JobState{
				JobID:        "job-7",
				Status:       "completed",
				LastSyncTime: now,
				Version:      2,
			},
			expectError: true,
			verifyFunc: func(t *testing.T, resolved *JobState, err error) {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), "manual resolution")
				assert.Nil(t, resolved)
			},
		},
		{
			name:     "no conflict - returns db state",
			strategy: StrategyMostRecent,
			dbState: &JobState{
				JobID:        "job-8",
				Status:       "running",
				LastSyncTime: now,
				Version:      1,
			},
			externalState: &JobState{
				JobID:        "job-8",
				Status:       "running",
				LastSyncTime: now,
				Version:      1,
			},
			expectError: false,
			verifyFunc: func(t *testing.T, resolved *JobState, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "running", resolved.Status)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := NewConflictResolver()
			resolver.SetStrategy(tt.strategy)

			resolved, err := resolver.ResolveConflict(ctx, tt.dbState, tt.externalState)
			if tt.verifyFunc != nil {
				tt.verifyFunc(t, resolved, err)
			}
		})
	}
}

func TestConflictResolver_GetPendingManualConflicts(t *testing.T) {
	resolver := NewConflictResolver()
	ctx := context.Background()
	now := time.Now()

	// Initially no conflicts
	conflicts := resolver.GetPendingManualConflicts()
	assert.Empty(t, conflicts)

	// Set manual strategy and create some conflicts
	resolver.SetStrategy(StrategyManual)

	_, _ = resolver.ResolveConflict(ctx,
		&JobState{JobID: "job-1", Status: "running", LastSyncTime: now, Version: 1},
		&JobState{JobID: "job-1", Status: "completed", LastSyncTime: now, Version: 2},
	)

	_, _ = resolver.ResolveConflict(ctx,
		&JobState{JobID: "job-2", Status: "pending", LastSyncTime: now, Version: 1},
		&JobState{JobID: "job-2", Status: "running", LastSyncTime: now, Version: 2},
	)

	conflicts = resolver.GetPendingManualConflicts()
	assert.Len(t, conflicts, 2)
	assert.Equal(t, "job-1", conflicts[0].JobID)
	assert.Equal(t, "job-2", conflicts[1].JobID)
}

func TestConflictResolver_ResolveManually(t *testing.T) {
	resolver := NewConflictResolver()
	ctx := context.Background()
	now := time.Now()

	// Create a manual conflict
	resolver.SetStrategy(StrategyManual)
	_, _ = resolver.ResolveConflict(ctx,
		&JobState{JobID: "job-1", Status: "running", LastSyncTime: now, Version: 1},
		&JobState{JobID: "job-1", Status: "completed", LastSyncTime: now, Version: 2},
	)

	// Verify conflict exists
	conflicts := resolver.GetPendingManualConflicts()
	assert.Len(t, conflicts, 1)

	// Resolve manually
	chosenState := &JobState{JobID: "job-1", Status: "completed", LastSyncTime: now, Version: 2}
	err := resolver.ResolveManually("job-1", chosenState)
	assert.NoError(t, err)

	// Verify conflict is removed
	conflicts = resolver.GetPendingManualConflicts()
	assert.Len(t, conflicts, 0)
}

func TestConflictResolver_ResolveManually_Errors(t *testing.T) {
	resolver := NewConflictResolver()
	now := time.Now()

	tests := []struct {
		name        string
		jobID       string
		chosenState *JobState
		expectError bool
	}{
		{
			name:        "no pending conflict",
			jobID:       "non-existent",
			chosenState: &JobState{JobID: "non-existent", Status: "running", LastSyncTime: now},
			expectError: true,
		},
		{
			name:        "mismatched job ID",
			jobID:       "job-1",
			chosenState: &JobState{JobID: "different-job", Status: "running", LastSyncTime: now},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := resolver.ResolveManually(tt.jobID, tt.chosenState)
			if tt.expectError {
				assert.Error(t, err)
			}
		})
	}
}

func TestStringSlicesEqual(t *testing.T) {
	tests := []struct {
		name     string
		a        []string
		b        []string
		expected bool
	}{
		{
			name:     "equal slices",
			a:        []string{"a", "b", "c"},
			b:        []string{"a", "b", "c"},
			expected: true,
		},
		{
			name:     "different length",
			a:        []string{"a", "b"},
			b:        []string{"a", "b", "c"},
			expected: false,
		},
		{
			name:     "different elements",
			a:        []string{"a", "b", "c"},
			b:        []string{"a", "b", "d"},
			expected: false,
		},
		{
			name:     "empty slices",
			a:        []string{},
			b:        []string{},
			expected: true,
		},
		{
			name:     "nil slices",
			a:        nil,
			b:        nil,
			expected: true, // Both have length 0
		},
		{
			name:     "different order",
			a:        []string{"a", "b", "c"},
			b:        []string{"c", "b", "a"},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := stringSlicesEqual(tt.a, tt.b)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestNewStateReconciler(t *testing.T) {
	reconciler := NewStateReconciler()
	assert.NotNil(t, reconciler)
	assert.Equal(t, 5*time.Minute, reconciler.reconciliationInterval)
	assert.Equal(t, 1*time.Hour, reconciler.maxReconciliationAge)
}

func TestStateReconciler_ReconcileAll(t *testing.T) {
	reconciler := NewStateReconciler()
	ctx := context.Background()

	mockClient := new(MockOrchestratorClientSync)
	mockClient.On("GetStatus", ctx).Return(nil)

	orchestrators := map[OrchestratorType]OrchestratorClient{
		OrchestratorKubernetes: mockClient,
		OrchestratorSlurm:     mockClient,
	}

	err := reconciler.ReconcileAll(ctx, nil, orchestrators)
	assert.NoError(t, err)
	mockClient.AssertExpectations(t)
}

func TestStateReconciler_ReconcileAll_WithError(t *testing.T) {
	reconciler := NewStateReconciler()
	ctx := context.Background()

	mockClient := new(MockOrchestratorClientSync)
	mockClient.On("GetStatus", ctx).Return(assert.AnError)

	orchestrators := map[OrchestratorType]OrchestratorClient{
		OrchestratorKubernetes: mockClient,
	}

	err := reconciler.ReconcileAll(ctx, nil, orchestrators)
	assert.NoError(t, err) // ReconcileAll doesn't return errors, just logs them
	mockClient.AssertExpectations(t)
}

func TestStateReconciler_ReconcileJob(t *testing.T) {
	reconciler := NewStateReconciler()
	ctx := context.Background()

	err := reconciler.ReconcileJob(ctx, nil, nil, nil)
	assert.NoError(t, err)
}

func TestStateReconciler_ReconcileJobState(t *testing.T) {
	reconciler := NewStateReconciler()
	ctx := context.Background()

	err := reconciler.ReconcileJobState(ctx, "test-job", nil, nil)
	assert.NoError(t, err)
}

func TestStateReconciler_StatesMatch(t *testing.T) {
	reconciler := NewStateReconciler()

	exitCode := int32(0)

	tests := []struct {
		name          string
		dbState       *JobState
		externalState *JobState
		expected      bool
	}{
		{
			name: "matching running states",
			dbState: &JobState{
				Status: "running",
			},
			externalState: &JobState{
				Status: "running",
			},
			expected: true,
		},
		{
			name: "matching completed states with exit codes",
			dbState: &JobState{
				Status:   "completed",
				ExitCode: &exitCode,
			},
			externalState: &JobState{
				Status:   "completed",
				ExitCode: &exitCode,
			},
			expected: true,
		},
		{
			name: "matching failed states with exit codes",
			dbState: &JobState{
				Status:   "failed",
				ExitCode: func() *int32 { i := int32(1); return &i }(),
			},
			externalState: &JobState{
				Status:   "failed",
				ExitCode: func() *int32 { i := int32(1); return &i }(),
			},
			expected: true,
		},
		{
			name: "status mismatch",
			dbState: &JobState{
				Status: "running",
			},
			externalState: &JobState{
				Status: "completed",
			},
			expected: false,
		},
		{
			name: "completed without exit code mismatch",
			dbState: &JobState{
				Status:   "completed",
				ExitCode: &exitCode,
			},
			externalState: &JobState{
				Status:   "completed",
				ExitCode: nil,
			},
			expected: false,
		},
		{
			name: "completed with different exit codes",
			dbState: &JobState{
				Status:   "completed",
				ExitCode: func() *int32 { i := int32(0); return &i }(),
			},
			externalState: &JobState{
				Status:   "completed",
				ExitCode: func() *int32 { i := int32(1); return &i }(),
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := reconciler.statesMatch(tt.dbState, tt.externalState)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestStateReconciler_SetReconciliationInterval(t *testing.T) {
	reconciler := NewStateReconciler()

	interval := 10 * time.Minute
	reconciler.SetReconciliationInterval(interval)
	assert.Equal(t, interval, reconciler.reconciliationInterval)
}

func TestStateReconciler_SetMaxReconciliationAge(t *testing.T) {
	reconciler := NewStateReconciler()

	age := 2 * time.Hour
	reconciler.SetMaxReconciliationAge(age)
	assert.Equal(t, age, reconciler.maxReconciliationAge)
}

func TestJobState(t *testing.T) {
	now := time.Now()
	exitCode := int32(0)

	state := &JobState{
		JobID:            "test-job",
		Name:             "Test Job",
		Orchestrator:     OrchestratorKubernetes,
		ExternalID:       "ext-123",
		Status:           "running",
		DesiredStatus:    "completed",
		Priority:         100,
		Resources:        JobResources{GPUs: 4, CPU: 16, MemoryMB: 64000, StorageGB: 100},
		Nodes:            []string{"node-1", "node-2"},
		StartTime:        &now,
		EndTime:          nil,
		ExitCode:         &exitCode,
		Error:            "",
		Metadata:         map[string]string{"key": "value"},
		LastSyncTime:     now,
		LastSyncSource:   "kubernetes",
		Version:          1,
		ConflictDetected: false,
	}

	assert.Equal(t, "test-job", state.JobID)
	assert.Equal(t, OrchestratorKubernetes, state.Orchestrator)
	assert.Equal(t, "running", state.Status)
	assert.Equal(t, int32(4), state.Resources.GPUs)
	assert.Len(t, state.Nodes, 2)
	assert.NotNil(t, state.Metadata)
}

func TestOrchestratorType(t *testing.T) {
	types := []OrchestratorType{
		OrchestratorKubernetes,
		OrchestratorSlurm,
		OrchestratorVolcano,
		OrchestratorKueue,
		OrchestratorCoreWeave,
	}

	for _, ot := range types {
		assert.NotEmpty(t, string(ot))
	}
}

func TestSyncDirection(t *testing.T) {
	directions := []SyncDirection{
		SyncDirectionPull,
		SyncDirectionPush,
		SyncDirectionBidirectional,
	}

	for _, d := range directions {
		assert.NotEmpty(t, string(d))
	}
}

func TestStateSource(t *testing.T) {
	now := time.Now()

	source := StateSource{
		Orchestrator: OrchestratorKubernetes,
		Endpoint:     "https://k8s.example.com",
		Timestamp:    now,
		Version:      1,
	}

	assert.Equal(t, OrchestratorKubernetes, source.Orchestrator)
	assert.Equal(t, "https://k8s.example.com", source.Endpoint)
}

func TestSyncResult(t *testing.T) {
	result := &SyncResult{
		JobID:        "job-1",
		Success:      true,
		Direction:    SyncDirectionPull,
		RecordsSynced: 10,
		Conflicts:    2,
		Errors:       []string{"error1", "error2"},
		Duration:     5 * time.Second,
	}

	assert.Equal(t, "job-1", result.JobID)
	assert.True(t, result.Success)
	assert.Len(t, result.Errors, 2)
	assert.Equal(t, 2, result.Conflicts)
}
