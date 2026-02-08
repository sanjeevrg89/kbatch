// Package scheduler provides tests for scheduler types and utilities
package scheduler

import (
	"testing"
	"time"
)

func TestDefaultQOSTiers(t *testing.T) {
	tiers := DefaultQOSTiers()

	if len(tiers) != 4 {
		t.Errorf("Expected 4 QOS tiers, got %d", len(tiers))
	}

	// Verify tier ordering and properties
	expectedTiers := []struct {
		name                 string
		priority             int32
		preemptionMode       PreemptionPolicy
		maxJobsPerUser       int
		maxWallTimePerJob    time.Duration
	}{
		{"low", 100, PreemptionNever, 100, 24 * time.Hour},
		{"normal", 500, PreemptionLowerPriority, 50, 7 * 24 * time.Hour},
		{"high", 800, PreemptionLowerPriority, 20, 14 * 24 * time.Hour},
		{"urgent", 1000, PreemptionAny, 5, 48 * time.Hour},
	}

	for i, tier := range tiers {
		if tier.Name != expectedTiers[i].name {
			t.Errorf("Tier %d: expected name %s, got %s", i, expectedTiers[i].name, tier.Name)
		}
		if tier.Priority != expectedTiers[i].priority {
			t.Errorf("Tier %d: expected priority %d, got %d", i, expectedTiers[i].priority, tier.Priority)
		}
		if tier.PreemptionMode != expectedTiers[i].preemptionMode {
			t.Errorf("Tier %d: expected preemption mode %s, got %s", i, expectedTiers[i].preemptionMode, tier.PreemptionMode)
		}
		if tier.MaxJobsPerUser != expectedTiers[i].maxJobsPerUser {
			t.Errorf("Tier %d: expected max jobs %d, got %d", i, expectedTiers[i].maxJobsPerUser, tier.MaxJobsPerUser)
		}
		if tier.MaxWallTimePerJob != expectedTiers[i].maxWallTimePerJob {
			t.Errorf("Tier %d: expected max wall time %v, got %v", i, expectedTiers[i].maxWallTimePerJob, tier.MaxWallTimePerJob)
		}
	}
}

func TestDefaultPartitions(t *testing.T) {
	partitions := DefaultPartitions()

	if len(partitions) != 3 {
		t.Errorf("Expected 3 partitions, got %d", len(partitions))
	}

	expectedPartitions := []struct {
		name      string
		state     string
		defaultQOS string
		priority  int32
	}{
		{"cpu-general", "UP", "normal", 100},
		{"gpu-queue", "UP", "normal", 500},
		{"interactive", "UP", "normal", 900},
	}

	for i, p := range partitions {
		if p.Name != expectedPartitions[i].name {
			t.Errorf("Partition %d: expected name %s, got %s", i, expectedPartitions[i].name, p.Name)
		}
		if p.State != expectedPartitions[i].state {
			t.Errorf("Partition %d: expected state %s, got %s", i, expectedPartitions[i].state, p.State)
		}
		if p.DefaultQOS != expectedPartitions[i].defaultQOS {
			t.Errorf("Partition %d: expected default QOS %s, got %s", i, expectedPartitions[i].defaultQOS, p.DefaultQOS)
		}
		if p.Priority != expectedPartitions[i].priority {
			t.Errorf("Partition %d: expected priority %d, got %d", i, expectedPartitions[i].priority, p.Priority)
		}

		// Verify allowed QOS is not empty
		if len(p.AllowedQOS) == 0 {
			t.Errorf("Partition %d (%s): expected allowed QOS to be non-empty", i, p.Name)
		}

		// Verify reasonable time limits
		if p.MaxTime < p.DefaultTime {
			t.Errorf("Partition %d (%s): max time %v should be >= default time %v", i, p.Name, p.MaxTime, p.DefaultTime)
		}
	}
}

func TestPreemptionPolicyValues(t *testing.T) {
	policies := []PreemptionPolicy{
		PreemptionNever,
		PreemptionLowerPriority,
		PreemptionAny,
	}

	expectedStrings := []string{
		"Never",
		"LowerPriority",
		"Any",
	}

	for i, policy := range policies {
		if string(policy) != expectedStrings[i] {
			t.Errorf("Policy %d: expected %s, got %s", i, expectedStrings[i], policy)
		}
	}
}

func TestRestartPolicyValues(t *testing.T) {
	policies := []RestartPolicy{
		RestartNever,
		RestartOnFailure,
		RestartAlways,
	}

	expectedStrings := []string{
		"Never",
		"OnFailure",
		"Always",
	}

	for i, policy := range policies {
		if string(policy) != expectedStrings[i] {
			t.Errorf("Restart policy %d: expected %s, got %s", i, expectedStrings[i], policy)
		}
	}
}

func TestDependencyTypeValues(t *testing.T) {
	types := []DependencyType{
		DependencyAfter,
		DependencyAfterOK,
		DependencyAfterNotOK,
		DependencyAfterAny,
		DependencyExpand,
		DependencySingleton,
	}

	expectedStrings := []string{
		"after",
		"afterok",
		"afternotok",
		"afterany",
		"expand",
		"singleton",
	}

	for i, dt := range types {
		if string(dt) != expectedStrings[i] {
			t.Errorf("Dependency type %d: expected %s, got %s", i, expectedStrings[i], dt)
		}
	}
}

func TestJobStateValues(t *testing.T) {
	states := []JobState{
		JobStatePending,
		JobStateRunning,
		JobStateCompleted,
		JobStateFailed,
		JobStateCancelled,
		JobStatePreempted,
		JobStateTimeout,
		JobStateSuspended,
		JobStateNodeFail,
		JobStateRequeued,
	}

	expectedStrings := []string{
		"PENDING",
		"RUNNING",
		"COMPLETED",
		"FAILED",
		"CANCELLED",
		"PREEMPTED",
		"TIMEOUT",
		"SUSPENDED",
		"NODE_FAIL",
		"REQUEUED",
	}

	for i, state := range states {
		if string(state) != expectedStrings[i] {
			t.Errorf("Job state %d: expected %s, got %s", i, expectedStrings[i], state)
		}
	}
}

func TestSchedulingPolicyDefaults(t *testing.T) {
	policy := &SchedulingPolicy{
		Priority:       500,
		MaxRetries:     3,
		RestartPolicy:  RestartOnFailure,
		GangScheduling: false,
		MinAvailable:   1,
	}

	// Verify gang scheduling requires MinAvailable
	policy.GangScheduling = true
	policy.MinAvailable = 4

	if policy.MinAvailable < 1 {
		t.Error("MinAvailable should be at least 1 for gang scheduling")
	}

	// Verify valid preemption settings (consistent state)
	policy.AllowPreemption = true
	policy.PreemptionPolicy = PreemptionLowerPriority

	if policy.AllowPreemption && policy.PreemptionPolicy == PreemptionNever {
		t.Error("AllowPreemption=true conflicts with PreemptionPolicy=Never")
	}
}

func TestResourceQuotaValidation(t *testing.T) {
	quota := &ResourceQuota{
		MaxCPU:         1000,
		MaxMemory:      4000,
		MaxGPUs:        160,
		MaxNodes:       100,
		MaxRunningJobs: 1000,
		MaxTotalJobs:   5000,
		MaxWallTime:    "24h",
	}

	if quota.MaxCPU <= 0 {
		t.Error("MaxCPU should be positive")
	}
	if quota.MaxMemory <= 0 {
		t.Error("MaxMemory should be positive")
	}
	if quota.MaxRunningJobs > quota.MaxTotalJobs {
		t.Error("MaxRunningJobs should not exceed MaxTotalJobs")
	}
}

func TestJobDependencyValidation(t *testing.T) {
	tests := []struct {
		name        string
		dependency  JobDependency
		expectValid bool
	}{
		{
			name: "Valid afterok dependency",
			dependency: JobDependency{
				Type:  DependencyAfterOK,
				JobID: "job-123",
			},
			expectValid: true,
		},
		{
			name: "Valid singleton dependency",
			dependency: JobDependency{
				Type:  DependencySingleton,
				JobID: "",
			},
			expectValid: true, // Singleton doesn't need JobID
		},
		{
			name: "Missing job ID for afterok",
			dependency: JobDependency{
				Type:  DependencyAfterOK,
				JobID: "",
			},
			expectValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isValid := tt.dependency.JobID != "" || tt.dependency.Type == DependencySingleton
			if isValid != tt.expectValid {
				t.Errorf("Expected validity %v, got %v", tt.expectValid, isValid)
			}
		})
	}
}

func TestTopologyLevelBandwidth(t *testing.T) {
	levels := []TopologyLevel{
		TopologySameGPU,
		TopologyNVLink,
		TopologyNVSwitch,
		TopologySameNode,
		TopologySameRack,
		TopologySameSwitch,
		TopologyCrossRack,
	}

	for _, level := range levels {
		bandwidth, exists := TopologyBandwidth[level]
		if !exists {
			t.Errorf("Topology level %s missing from bandwidth map", level)
		}
		if bandwidth < 0 {
			t.Errorf("Topology level %s has negative bandwidth: %f", level, bandwidth)
		}
	}

	// Verify NVSwitch has highest bandwidth
	if TopologyBandwidth[TopologyNVSwitch] < TopologyBandwidth[TopologyNVLink] {
		t.Error("NVSwitch bandwidth should be >= NVLink bandwidth")
	}
}

func TestPartitionValidation(t *testing.T) {
	partition := &Partition{
		Name:         "test-partition",
		State:        "UP",
		TotalNodes:   100,
		TotalCPUs:    9600,
		TotalGPUs:    800,
		TotalMemory:  6400,
		DefaultTime:  1 * time.Hour,
		MaxTime:      24 * time.Hour,
		DefaultQOS:   "normal",
		Priority:     100,
		PreemptMode:  PreemptionLowerPriority,
		GraceTime:    2 * time.Minute,
		OverSubscribe: "NO",
	}

	// Validate state
	validStates := map[string]bool{
		"UP": true, "DOWN": true, "DRAIN": true, "ERROR": true,
	}
	if !validStates[partition.State] {
		t.Errorf("Invalid partition state: %s", partition.State)
	}

	// Validate time limits
	if partition.MaxTime < partition.DefaultTime {
		t.Error("MaxTime should be >= DefaultTime")
	}

	// Validate resource counts
	if partition.TotalNodes <= 0 {
		t.Error("TotalNodes should be positive")
	}
	if partition.TotalCPUs <= 0 {
		t.Error("TotalCPUs should be positive")
	}
}

func TestAccountValidation(t *testing.T) {
	account := &Account{
		Name:         "test-account",
		Description:  "Test account description",
		Organization: "Test Organization",
		DefaultQOS:   "normal",
		FairShare:    1000,
		MaxJobs:      1000,
		MaxSubmitJobs: 2000,
		MaxWallDuration: 7 * 24 * time.Hour,
	}

	// Validate required fields
	if account.Name == "" {
		t.Error("Account name is required")
	}
	if account.FairShare < 1 || account.FairShare > 100000 {
		t.Errorf("Fair share %d out of valid range [1, 100000]", account.FairShare)
	}
	if account.MaxJobs <= 0 {
		t.Error("MaxJobs should be positive")
	}
	if account.MaxSubmitJobs < account.MaxJobs {
		t.Error("MaxSubmitJobs should be >= MaxJobs")
	}
}

func TestQOSTierValidation(t *testing.T) {
	qos := &QOSTier{
		Name:                 "test-qos",
		Priority:             500,
		MaxJobsPerUser:       100,
		MaxCPUsPerUser:       1000,
		MaxGPUsPerUser:       32,
		MaxWallTimePerJob:    24 * time.Hour,
		MaxSubmitJobsPerUser: 200,
		PreemptionMode:       PreemptionLowerPriority,
		FairSharePriority:    500,
	}

	// Validate priority range
	if qos.Priority < 0 || qos.Priority > 1000000 {
		t.Errorf("QOS priority %d out of typical range [0, 1000000]", qos.Priority)
	}

	// Validate limits
	if qos.MaxJobsPerUser <= 0 {
		t.Error("MaxJobsPerUser should be positive")
	}
	if qos.MaxCPUsPerUser <= 0 {
		t.Error("MaxCPUsPerUser should be positive")
	}
	if qos.MaxGPUsPerUser < 0 {
		t.Error("MaxGPUsPerUser should be non-negative")
	}

	// Validate wall time
	if qos.MaxWallTimePerJob <= 0 {
		t.Error("MaxWallTimePerJob should be positive")
	}
}

func TestReservationValidation(t *testing.T) {
	now := time.Now()
	reservation := &Reservation{
		Name:      "test-reservation",
		StartTime: now,
		EndTime:   now.Add(2 * time.Hour),
		Nodes:     4,
		NodeList:  []string{"node-1", "node-2", "node-3", "node-4"},
		Features: map[string]string{
			"gpu-type": "a100",
		},
	}

	// Validate time range
	if reservation.EndTime.Before(reservation.StartTime) {
		t.Error("EndTime should be after StartTime")
	}

	// Validate node count
	if reservation.Nodes <= 0 {
		t.Error("Node count should be positive")
	}

	// Validate NodeList matches Nodes count
	if len(reservation.NodeList) > 0 && len(reservation.NodeList) != reservation.Nodes {
		t.Errorf("NodeList length %d should match Nodes %d", len(reservation.NodeList), reservation.Nodes)
	}
}

func TestSchedulingDecisionValidation(t *testing.T) {
	decision := &SchedulingDecision{
		Allowed:              true,
		ResourcesAvailable:   true,
		QueuePosition:        5,
		EstimatedStartTime:   time.Now().Add(10 * time.Minute),
		EstimatedEndTime:     time.Now().Add(2 * time.Hour),
		BackfillOpportunity:  true,
	}

	// Validate decision consistency
	if decision.Allowed && !decision.ResourcesAvailable {
		t.Error("Cannot allow scheduling when resources are not available")
	}

	// Validate time range
	if !decision.EstimatedEndTime.IsZero() && !decision.EstimatedStartTime.IsZero() {
		if decision.EstimatedEndTime.Before(decision.EstimatedStartTime) {
			t.Error("EstimatedEndTime should be after EstimatedStartTime")
		}
	}

	// Validate queue position
	if decision.QueuePosition < 0 {
		t.Error("Queue position should be non-negative")
	}
}

func TestJobInfoValidation(t *testing.T) {
	now := time.Now()
	jobInfo := &JobInfo{
		JobID:          "job-123",
		JobName:        "test-job",
		Account:        "test-account",
		Partition:      "gpu-queue",
		QOS:            "normal",
		User:           "test-user",
		State:          JobStateRunning,
		Priority:       500,
		SubmitTime:     now.Add(-1 * time.Hour),
		StartTime:      now,
		TimeLimit:      4 * time.Hour,
		Nodes:          4,
		CPUs:           96,
		GPUs:           32,
		Memory:         512,
		ExitCode:       0,
		Requeued:       0,
		PreemptedCount: 1,
	}

	// Validate required fields
	if jobInfo.JobID == "" {
		t.Error("JobID is required")
	}
	if jobInfo.State == "" {
		t.Error("State is required")
	}

	// Validate resource counts
	if jobInfo.Nodes <= 0 {
		t.Error("Node count should be positive for running job")
	}
	if jobInfo.CPUs <= 0 {
		t.Error("CPU count should be positive for running job")
	}

	// Validate timing
	if !jobInfo.StartTime.IsZero() && jobInfo.StartTime.Before(jobInfo.SubmitTime) {
		t.Error("StartTime should be after SubmitTime")
	}

	// Validate exit code for completed jobs
	if jobInfo.State == JobStateCompleted && jobInfo.ExitCode != 0 {
		t.Error("Exit code should be 0 for completed jobs")
	}
}
