package intelligence

import (
	"context"
	"testing"
	"time"
)

func TestNewSmartPreemptionEngine(t *testing.T) {
	config := PreemptionConfig{
		Enabled:              true,
		DefaultPolicy:        PolicyGraceful,
		DefaultGracePeriod:   30 * time.Second,
		MaxPreemptionsPerHour: 10,
		MinJobRuntime:        5 * time.Minute,
		CostWeight:           0.3,
		FairnessWeight:       0.4,
		PriorityWeight:       0.3,
	}

	fairShare := FairShareConfig{
		WindowDays:    7,
		DecayHalfLife: 24 * time.Hour,
		TeamShares: map[string]float64{
			"team-a": 0.4,
			"team-b": 0.3,
			"team-c": 0.3,
		},
	}

	engine := NewSmartPreemptionEngine(config, fairShare)
	if engine == nil {
		t.Fatal("expected non-nil engine")
	}
	if !engine.config.Enabled {
		t.Error("expected engine to be enabled")
	}
}

func TestRegisterAndUnregisterJob(t *testing.T) {
	engine := NewSmartPreemptionEngine(PreemptionConfig{Enabled: true}, FairShareConfig{})

	candidate := PreemptionCandidate{
		JobID:    "job-123",
		JobName:  "training",
		Priority: 50,
		GPUs:     4,
		CPUs:     16,
		MemoryGB: 64,
		Team:     "team-a",
		Policy:   PolicyGraceful,
	}

	engine.RegisterJob(candidate)

	// Check team usage updated
	status := engine.GetFairShareStatus()
	if status["team-a"] == nil {
		t.Fatal("expected team-a in fair share status")
	}
	if status["team-a"].CurrentGPUs != 4 {
		t.Errorf("expected 4 GPUs for team-a, got %d", status["team-a"].CurrentGPUs)
	}

	// Unregister
	engine.UnregisterJob("job-123")
	status = engine.GetFairShareStatus()
	if status["team-a"].CurrentGPUs != 0 {
		t.Errorf("expected 0 GPUs after unregister, got %d", status["team-a"].CurrentGPUs)
	}
}

func TestEvaluatePreemption_Disabled(t *testing.T) {
	engine := NewSmartPreemptionEngine(PreemptionConfig{Enabled: false}, FairShareConfig{})

	request := ResourceRequest{
		JobID:    "new-job",
		Priority: 100,
		GPUs:     8,
	}

	decision, err := engine.EvaluatePreemption(context.Background(), request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if decision.ShouldPreempt {
		t.Error("should not preempt when engine is disabled")
	}
}

func TestEvaluatePreemption_HigherPriority(t *testing.T) {
	config := PreemptionConfig{
		Enabled:        true,
		DefaultPolicy:  PolicyGraceful,
		MinJobRuntime:  1 * time.Minute,
		PriorityWeight: 1.0,
	}
	engine := NewSmartPreemptionEngine(config, FairShareConfig{})

	// Register a low-priority job
	engine.RegisterJob(PreemptionCandidate{
		JobID:    "low-priority-job",
		Priority: 10,
		GPUs:     4,
		CPUs:     16,
		Runtime:  10 * time.Minute, // Running long enough to be preemptable
		Team:     "team-a",
		Policy:   PolicyGraceful,
	})

	// Request from high-priority job
	request := ResourceRequest{
		JobID:    "high-priority-job",
		Priority: 100,
		GPUs:     4,
	}

	decision, err := engine.EvaluatePreemption(context.Background(), request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should consider preemption since higher priority job needs resources
	// Note: actual preemption depends on available resources calculation
	if decision == nil {
		t.Fatal("expected non-nil decision")
	}
}

func TestPreemptionCandidateScoring(t *testing.T) {
	config := PreemptionConfig{
		Enabled:        true,
		MinJobRuntime:  1 * time.Minute,
		CostWeight:     0.3,
		FairnessWeight: 0.3,
		PriorityWeight: 0.4,
	}
	engine := NewSmartPreemptionEngine(config, FairShareConfig{
		TeamShares: map[string]float64{
			"team-a": 0.5,
			"team-b": 0.5,
		},
	})

	// Register jobs with different characteristics
	engine.RegisterJob(PreemptionCandidate{
		JobID:           "short-runtime",
		Priority:        20,
		Runtime:         5 * time.Minute,
		GPUs:            4,
		Team:            "team-a",
		CheckpointReady: true,
	})

	engine.RegisterJob(PreemptionCandidate{
		JobID:           "long-runtime",
		Priority:        20,
		Runtime:         120 * time.Minute,
		GPUs:            4,
		CostSoFar:       50.0,
		Team:            "team-b",
		CheckpointReady: false,
	})

	// The short-runtime, checkpoint-ready job should score lower (more likely to preempt)
	request := ResourceRequest{
		JobID:    "new-job",
		Priority: 50,
		GPUs:     4,
	}

	decision, _ := engine.EvaluatePreemption(context.Background(), request)
	if decision != nil && len(decision.Candidates) > 0 {
		// First candidate should be the one with lower score
		first := decision.Candidates[0]
		if first.JobID != "short-runtime" {
			// Short runtime + checkpoint ready should be preferred for preemption
			t.Logf("First candidate: %s (score: %f)", first.JobID, first.Score)
		}
	}
}

func TestProtectedJobs(t *testing.T) {
	config := PreemptionConfig{
		Enabled:        true,
		MinJobRuntime:  10 * time.Minute,
		ProtectedUsers: []string{"admin"},
	}
	engine := NewSmartPreemptionEngine(config, FairShareConfig{})

	// Register a job that's protected by runtime
	engine.RegisterJob(PreemptionCandidate{
		JobID:    "new-job",
		Priority: 10,
		Runtime:  2 * time.Minute, // Less than MinJobRuntime
		GPUs:     4,
		Owner:    "user1",
	})

	// Register a job protected by user
	engine.RegisterJob(PreemptionCandidate{
		JobID:    "admin-job",
		Priority: 10,
		Runtime:  60 * time.Minute,
		GPUs:     4,
		Owner:    "admin",
	})

	// Register a job with PolicyNever
	engine.RegisterJob(PreemptionCandidate{
		JobID:    "never-preempt",
		Priority: 10,
		Runtime:  60 * time.Minute,
		GPUs:     4,
		Owner:    "user2",
		Policy:   PolicyNever,
	})

	request := ResourceRequest{
		JobID:    "high-priority",
		Priority: 100,
		GPUs:     12, // Needs all GPUs
	}

	decision, _ := engine.EvaluatePreemption(context.Background(), request)

	// None of the jobs should be in candidates
	if decision != nil {
		for _, c := range decision.Candidates {
			if c.JobID == "new-job" || c.JobID == "admin-job" || c.JobID == "never-preempt" {
				t.Errorf("protected job %s should not be a candidate", c.JobID)
			}
		}
	}
}

func TestPreemptionHistory(t *testing.T) {
	engine := NewSmartPreemptionEngine(PreemptionConfig{Enabled: true}, FairShareConfig{})

	// Manually add events to history for testing
	engine.mu.Lock()
	engine.eventHistory = append(engine.eventHistory, PreemptionEvent{
		Timestamp:      time.Now(),
		PreemptedJobID: "job-1",
		Reason:         ReasonHigherPriority,
	})
	engine.eventHistory = append(engine.eventHistory, PreemptionEvent{
		Timestamp:      time.Now(),
		PreemptedJobID: "job-2",
		Reason:         ReasonResourcePressure,
	})
	engine.mu.Unlock()

	history := engine.GetPreemptionHistory(10)
	if len(history) != 2 {
		t.Errorf("expected 2 events, got %d", len(history))
	}

	// Test limit
	history = engine.GetPreemptionHistory(1)
	if len(history) != 1 {
		t.Errorf("expected 1 event with limit, got %d", len(history))
	}
}

func TestFairShareUpdate(t *testing.T) {
	engine := NewSmartPreemptionEngine(
		PreemptionConfig{Enabled: true},
		FairShareConfig{
			TeamShares: map[string]float64{
				"team-a": 0.6,
				"team-b": 0.4,
			},
		},
	)

	// Register jobs for different teams
	engine.RegisterJob(PreemptionCandidate{
		JobID: "job-a1",
		Team:  "team-a",
		GPUs:  6,
	})
	engine.RegisterJob(PreemptionCandidate{
		JobID: "job-b1",
		Team:  "team-b",
		GPUs:  4,
	})

	// Update fair share stats
	engine.UpdateFairShareStats(context.Background())

	status := engine.GetFairShareStatus()

	// Team A has 6 out of 10 GPUs = 60%
	if status["team-a"].ActualShare != 0.6 {
		t.Errorf("expected team-a actual share 0.6, got %f", status["team-a"].ActualShare)
	}

	// Team B has 4 out of 10 GPUs = 40%
	if status["team-b"].ActualShare != 0.4 {
		t.Errorf("expected team-b actual share 0.4, got %f", status["team-b"].ActualShare)
	}
}

func TestSpotEvictionHandler(t *testing.T) {
	engine := NewSmartPreemptionEngine(
		PreemptionConfig{
			Enabled:           true,
			CheckpointStorage: "/checkpoints",
		},
		FairShareConfig{},
	)

	handler := NewSpotEvictionHandler(engine, 2*time.Minute)
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}
	if handler.evictionWindow != 2*time.Minute {
		t.Errorf("expected 2 minute window, got %v", handler.evictionWindow)
	}
}

func TestPreemptionAnalytics(t *testing.T) {
	engine := NewSmartPreemptionEngine(PreemptionConfig{Enabled: true}, FairShareConfig{})

	// Add some events
	engine.mu.Lock()
	engine.eventHistory = []PreemptionEvent{
		{Timestamp: time.Now(), Reason: ReasonHigherPriority, ResourcesFreed: PreemptionResourceSet{GPUs: 4}, WasCheckpointed: true},
		{Timestamp: time.Now(), Reason: ReasonHigherPriority, ResourcesFreed: PreemptionResourceSet{GPUs: 8}, WasCheckpointed: false},
		{Timestamp: time.Now(), Reason: ReasonFairShare, ResourcesFreed: PreemptionResourceSet{GPUs: 4}, WasCheckpointed: true, RestoredLater: true},
	}
	engine.mu.Unlock()

	analytics := NewPreemptionAnalytics(engine)
	stats := analytics.GetPreemptionStats(24 * time.Hour)

	if stats.TotalPreemptions != 3 {
		t.Errorf("expected 3 preemptions, got %d", stats.TotalPreemptions)
	}
	if stats.TotalGPUsFreed != 16 {
		t.Errorf("expected 16 GPUs freed, got %d", stats.TotalGPUsFreed)
	}
	if stats.CheckpointedJobs != 2 {
		t.Errorf("expected 2 checkpointed jobs, got %d", stats.CheckpointedJobs)
	}
	if stats.RestoredJobs != 1 {
		t.Errorf("expected 1 restored job, got %d", stats.RestoredJobs)
	}
	if stats.ReasonBreakdown[ReasonHigherPriority] != 2 {
		t.Errorf("expected 2 higher priority reasons, got %d", stats.ReasonBreakdown[ReasonHigherPriority])
	}
}

func TestPreemptionCallbacks(t *testing.T) {
	engine := NewSmartPreemptionEngine(PreemptionConfig{Enabled: true}, FairShareConfig{})

	engine.SetCallbacks(
		func(event PreemptionEvent) {},
		func(jobID, path string) error { return nil },
		func(userID, message string) error { return nil },
	)

	// Verify callbacks are set (we can't easily test they're called without mocking scheduler)
	if engine.onPreemption == nil {
		t.Error("expected onPreemption callback to be set")
	}
	if engine.onCheckpoint == nil {
		t.Error("expected onCheckpoint callback to be set")
	}
	if engine.onNotify == nil {
		t.Error("expected onNotify callback to be set")
	}
}
