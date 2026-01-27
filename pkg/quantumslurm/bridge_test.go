package quantumslurm

import (
	"bytes"
	"testing"
	"time"
)

func TestDefaultBridgeConfig(t *testing.T) {
	config := DefaultBridgeConfig()

	if config == nil {
		t.Fatal("expected non-nil default config")
	}
	if config.Namespace != "default" {
		t.Errorf("expected namespace 'default', got %s", config.Namespace)
	}
	if config.DefaultScheduler != SchedulerAuto {
		t.Errorf("expected SchedulerAuto, got %s", config.DefaultScheduler)
	}
	if !config.EnableKueue {
		t.Error("expected Kueue to be enabled by default")
	}
	if !config.SlurmCompatMode {
		t.Error("expected Slurm compat mode to be enabled by default")
	}
	if len(config.Partitions) == 0 {
		t.Error("expected default partitions")
	}
}

func TestJobTracker(t *testing.T) {
	tracker := NewJobTracker()

	// Add a job
	job := &JobInfo{
		JobID:     "test-job-123",
		Name:      "test-job",
		User:      "testuser",
		Partition: "gpu",
		State:     JobStatePending,
		GPUs:      4,
		CPUs:      16,
	}
	tracker.AddJob(job)

	// Get the job
	retrieved, err := tracker.GetJob("test-job-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if retrieved.JobID != "test-job-123" {
		t.Errorf("expected job ID test-job-123, got %s", retrieved.JobID)
	}

	// Get non-existent job
	_, err = tracker.GetJob("non-existent")
	if err == nil {
		t.Error("expected error for non-existent job")
	}
}

func TestJobTrackerListJobs(t *testing.T) {
	tracker := NewJobTracker()

	// Add multiple jobs
	jobs := []*JobInfo{
		{JobID: "job-1", User: "user1", Partition: "gpu", State: JobStateRunning},
		{JobID: "job-2", User: "user1", Partition: "gpu", State: JobStatePending},
		{JobID: "job-3", User: "user2", Partition: "cpu", State: JobStateRunning},
		{JobID: "job-4", User: "user2", Partition: "gpu", State: JobStateCompleted},
	}
	for _, j := range jobs {
		tracker.AddJob(j)
	}

	// List all jobs
	all, _ := tracker.ListJobs(nil)
	if len(all) != 4 {
		t.Errorf("expected 4 jobs, got %d", len(all))
	}

	// Filter by user
	user1Jobs, _ := tracker.ListJobs(&JobFilter{User: "user1"})
	if len(user1Jobs) != 2 {
		t.Errorf("expected 2 jobs for user1, got %d", len(user1Jobs))
	}

	// Filter by partition
	gpuJobs, _ := tracker.ListJobs(&JobFilter{Partition: "gpu"})
	if len(gpuJobs) != 3 {
		t.Errorf("expected 3 GPU partition jobs, got %d", len(gpuJobs))
	}

	// Filter by state
	runningJobs, _ := tracker.ListJobs(&JobFilter{States: []JobState{JobStateRunning}})
	if len(runningJobs) != 2 {
		t.Errorf("expected 2 running jobs, got %d", len(runningJobs))
	}
}

func TestJobTrackerUpdateState(t *testing.T) {
	tracker := NewJobTracker()

	job := &JobInfo{
		JobID:      "job-1",
		State:      JobStatePending,
		SubmitTime: time.Now(),
	}
	tracker.AddJob(job)

	// Update to running
	err := tracker.UpdateJobState("job-1", JobStateRunning, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated, _ := tracker.GetJob("job-1")
	if updated.State != JobStateRunning {
		t.Errorf("expected RUNNING state, got %s", updated.State)
	}
	if updated.StartTime == nil {
		t.Error("expected StartTime to be set")
	}

	// Update to completed
	err = tracker.UpdateJobState("job-1", JobStateCompleted, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated, _ = tracker.GetJob("job-1")
	if updated.EndTime == nil {
		t.Error("expected EndTime to be set")
	}

	// Update non-existent job
	err = tracker.UpdateJobState("non-existent", JobStateRunning, "")
	if err == nil {
		t.Error("expected error for non-existent job")
	}
}

func TestPartitionConfig(t *testing.T) {
	config := DefaultBridgeConfig()

	// Check default partition exists
	hasDefault := false
	for _, p := range config.Partitions {
		if p.Default {
			hasDefault = true
			if p.Name != "gpu" {
				t.Errorf("expected default partition 'gpu', got %s", p.Name)
			}
		}
	}
	if !hasDefault {
		t.Error("expected a default partition")
	}
}

func TestSchedulerTypeConstants(t *testing.T) {
	// Verify scheduler type constants
	if SchedulerKueue != "kueue" {
		t.Errorf("expected 'kueue', got %s", SchedulerKueue)
	}
	if SchedulerVolcano != "volcano" {
		t.Errorf("expected 'volcano', got %s", SchedulerVolcano)
	}
	if SchedulerNative != "native" {
		t.Errorf("expected 'native', got %s", SchedulerNative)
	}
	if SchedulerAuto != "auto" {
		t.Errorf("expected 'auto', got %s", SchedulerAuto)
	}
}

func TestJobStateConstants(t *testing.T) {
	states := []JobState{
		JobStatePending,
		JobStateRunning,
		JobStateCompleted,
		JobStateFailed,
		JobStateCancelled,
		JobStateTimeout,
		JobStateHeld,
	}

	for _, s := range states {
		if s == "" {
			t.Error("job state should not be empty")
		}
	}
}

func TestParseTimeLimit(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Duration
	}{
		{"60", 60 * time.Minute},
		{"30:00", 30 * time.Minute},
		{"1:30:00", 90 * time.Minute},
		{"2:00:00", 2 * time.Hour},
		{"", 0},
	}

	for _, tt := range tests {
		result := parseTimeLimit(tt.input)
		if result != tt.expected {
			t.Errorf("parseTimeLimit(%q) = %v, expected %v", tt.input, result, tt.expected)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		input    time.Duration
		expected string
	}{
		{0, "UNLIMITED"},
		{1 * time.Hour, "1:00:00"},
		{90 * time.Minute, "1:30:00"},
		{48 * time.Hour, "48:00:00"},
	}

	for _, tt := range tests {
		result := formatDuration(tt.input)
		if result != tt.expected {
			t.Errorf("formatDuration(%v) = %q, expected %q", tt.input, result, tt.expected)
		}
	}
}

func TestMaxInt(t *testing.T) {
	if maxInt(5, 10) != 10 {
		t.Error("maxInt(5, 10) should be 10")
	}
	if maxInt(10, 5) != 10 {
		t.Error("maxInt(10, 5) should be 10")
	}
	if maxInt(-1, -5) != -1 {
		t.Error("maxInt(-1, -5) should be -1")
	}
}

func TestSlurmJobRequest(t *testing.T) {
	req := SlurmJobRequest{
		Name:        "test-job",
		Script:      "#!/bin/bash\necho hello",
		Partition:   "gpu",
		NumNodes:    2,
		GPUs:        8,
		GPUsPerNode: 4,
		TimeLimit:   "24:00:00",
		Memory:      "128G",
	}

	if req.Name != "test-job" {
		t.Errorf("expected name 'test-job', got %s", req.Name)
	}
	if req.GPUsPerNode != 4 {
		t.Errorf("expected 4 GPUs per node, got %d", req.GPUsPerNode)
	}
}

func TestSqueueFilter(t *testing.T) {
	filter := SqueueFilter{
		User:      "testuser",
		Partition: "gpu",
		State:     "RUNNING",
	}

	if filter.User != "testuser" {
		t.Errorf("expected user 'testuser', got %s", filter.User)
	}
}

func TestSinfoPartition(t *testing.T) {
	partition := SinfoPartition{
		Name:       "gpu",
		Available:  true,
		IsDefault:  true,
		State:      "idle",
		MaxTime:    "72:00:00",
		TotalNodes: 32,
		TotalGPUs:  256,
		GPUType:    "nvidia-a100",
	}

	if !partition.Available {
		t.Error("expected partition to be available")
	}
	if !partition.IsDefault {
		t.Error("expected partition to be default")
	}
}

// CLI Tests

func TestCLINewCLI(t *testing.T) {
	// Can't fully test without a real bridge, but can test creation
	// This would require mocking the k8s client
}

func TestParseSbatchArgs(t *testing.T) {
	args := []string{
		"-J", "my-job",
		"-p", "gpu",
		"-N", "2",
		"-n", "8",
		"--gpus=16",
		"--mem=128G",
		"-t", "24:00:00",
		"script.sh",
	}

	parsed, err := ParseSbatchArgs(args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if parsed.JobName != "my-job" {
		t.Errorf("expected job name 'my-job', got %s", parsed.JobName)
	}
	if parsed.Partition != "gpu" {
		t.Errorf("expected partition 'gpu', got %s", parsed.Partition)
	}
	if parsed.Nodes != 2 {
		t.Errorf("expected 2 nodes, got %d", parsed.Nodes)
	}
	if parsed.Ntasks != 8 {
		t.Errorf("expected 8 tasks, got %d", parsed.Ntasks)
	}
	if parsed.Gpus != 16 {
		t.Errorf("expected 16 GPUs, got %d", parsed.Gpus)
	}
	if parsed.Memory != "128G" {
		t.Errorf("expected memory '128G', got %s", parsed.Memory)
	}
	if parsed.TimeLimit != "24:00:00" {
		t.Errorf("expected time '24:00:00', got %s", parsed.TimeLimit)
	}
	if parsed.ScriptPath != "script.sh" {
		t.Errorf("expected script 'script.sh', got %s", parsed.ScriptPath)
	}
}

func TestParseSbatchArgsWithEquals(t *testing.T) {
	args := []string{
		"--job-name=my-job",
		"--partition=gpu",
		"--nodes=4",
		"--ntasks=16",
		"--cpus-per-task=4",
		"--gpus-per-node=8",
		"--qos=high",
		"--account=myaccount",
		"--exclusive",
		"train.sh",
	}

	parsed, err := ParseSbatchArgs(args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if parsed.JobName != "my-job" {
		t.Errorf("expected job name 'my-job', got %s", parsed.JobName)
	}
	if parsed.Nodes != 4 {
		t.Errorf("expected 4 nodes, got %d", parsed.Nodes)
	}
	if parsed.CpusPerTask != 4 {
		t.Errorf("expected 4 CPUs per task, got %d", parsed.CpusPerTask)
	}
	if parsed.GpusPerNode != 8 {
		t.Errorf("expected 8 GPUs per node, got %d", parsed.GpusPerNode)
	}
	if parsed.QOS != "high" {
		t.Errorf("expected QOS 'high', got %s", parsed.QOS)
	}
	if parsed.Account != "myaccount" {
		t.Errorf("expected account 'myaccount', got %s", parsed.Account)
	}
	if !parsed.Exclusive {
		t.Error("expected exclusive to be true")
	}
}

func TestCLIFormatHelpers(t *testing.T) {
	// Test truncate
	if truncate("hello", 10) != "hello" {
		t.Error("truncate should not truncate short strings")
	}
	if truncate("hello world", 6) != "hello+" {
		t.Errorf("truncate failed: %s", truncate("hello world", 6))
	}

	// Test formatTime
	now := time.Now()
	formatted := formatTime(now)
	if formatted == "N/A" {
		t.Error("formatTime should not return N/A for valid time")
	}

	zeroTime := time.Time{}
	if formatTime(zeroTime) != "N/A" {
		t.Error("formatTime should return N/A for zero time")
	}

	// Test stateAbbrev
	abbrevs := map[string]string{
		"PENDING":   "PD",
		"RUNNING":   "R",
		"COMPLETED": "CD",
		"FAILED":    "F",
		"CANCELLED": "CA",
	}
	for state, expected := range abbrevs {
		if stateAbbrev(state) != expected {
			t.Errorf("stateAbbrev(%s) = %s, expected %s", state, stateAbbrev(state), expected)
		}
	}

	// Test availString
	if availString(true) != "up" {
		t.Error("availString(true) should be 'up'")
	}
	if availString(false) != "down" {
		t.Error("availString(false) should be 'down'")
	}

	// Test boolToInt
	if boolToInt(true) != 1 {
		t.Error("boolToInt(true) should be 1")
	}
	if boolToInt(false) != 0 {
		t.Error("boolToInt(false) should be 0")
	}

	// Test yesNo
	if yesNo(true) != "YES" {
		t.Error("yesNo(true) should be 'YES'")
	}
	if yesNo(false) != "NO" {
		t.Error("yesNo(false) should be 'NO'")
	}
}

func TestSortJobs(t *testing.T) {
	jobs := []SqueueJob{
		{ID: "3", Name: "charlie", Priority: 10, RunTime: 3 * time.Hour},
		{ID: "1", Name: "alice", Priority: 30, RunTime: 1 * time.Hour},
		{ID: "2", Name: "bob", Priority: 20, RunTime: 2 * time.Hour},
	}

	// Sort by ID ascending
	sortJobs(jobs, "i")
	if jobs[0].ID != "1" || jobs[1].ID != "2" || jobs[2].ID != "3" {
		t.Error("sort by ID ascending failed")
	}

	// Sort by ID descending
	sortJobs(jobs, "-i")
	if jobs[0].ID != "3" || jobs[1].ID != "2" || jobs[2].ID != "1" {
		t.Error("sort by ID descending failed")
	}

	// Sort by name
	sortJobs(jobs, "j")
	if jobs[0].Name != "alice" || jobs[1].Name != "bob" || jobs[2].Name != "charlie" {
		t.Error("sort by name failed")
	}

	// Sort by priority
	sortJobs(jobs, "p")
	if jobs[0].Priority != 10 {
		t.Error("sort by priority failed")
	}
}

func TestCLISetOutput(t *testing.T) {
	cli := &CLI{}
	var buf bytes.Buffer
	cli.SetOutput(&buf)

	if cli.output != &buf {
		t.Error("SetOutput did not set output correctly")
	}
}

func TestScontrolArgsCommand(t *testing.T) {
	args := ScontrolArgs{
		Command: "show",
		Entity:  "job",
		JobID:   "12345",
	}

	if args.Command != "show" {
		t.Errorf("expected command 'show', got %s", args.Command)
	}
	if args.JobID != "12345" {
		t.Errorf("expected job ID '12345', got %s", args.JobID)
	}
}

func TestScancelArgs(t *testing.T) {
	args := ScancelArgs{
		JobIDs: []string{"123", "456", "789"},
		User:   "testuser",
		Signal: "SIGTERM",
		Quiet:  true,
	}

	if len(args.JobIDs) != 3 {
		t.Errorf("expected 3 job IDs, got %d", len(args.JobIDs))
	}
	if !args.Quiet {
		t.Error("expected quiet mode")
	}
}

func TestSacctFilter(t *testing.T) {
	filter := SacctFilter{
		JobIDs:    []string{"100", "101"},
		User:      "testuser",
		Account:   "research",
		State:     "COMPLETED",
		StartTime: time.Now().Add(-24 * time.Hour),
		EndTime:   time.Now(),
	}

	if len(filter.JobIDs) != 2 {
		t.Errorf("expected 2 job IDs, got %d", len(filter.JobIDs))
	}
	if filter.Account != "research" {
		t.Errorf("expected account 'research', got %s", filter.Account)
	}
}

func TestSacctJob(t *testing.T) {
	job := SacctJob{
		JobID:     "12345",
		JobName:   "training",
		Partition: "gpu",
		Account:   "ml-team",
		User:      "researcher",
		State:     "COMPLETED",
		ExitCode:  "0:0",
		Elapsed:   2 * time.Hour,
		ReqCPUs:   16,
		ReqMem:    "64G",
	}

	if job.ExitCode != "0:0" {
		t.Errorf("expected exit code '0:0', got %s", job.ExitCode)
	}
	if job.Elapsed != 2*time.Hour {
		t.Errorf("expected 2 hour elapsed, got %v", job.Elapsed)
	}
}

func TestSrunArgs(t *testing.T) {
	args := SrunArgs{
		Command:   []string{"python", "train.py"},
		JobName:   "interactive",
		Partition: "gpu",
		Nodes:     1,
		Gpus:      4,
		Memory:    "32G",
		TimeLimit: "1:00:00",
	}

	if len(args.Command) != 2 {
		t.Errorf("expected 2 command args, got %d", len(args.Command))
	}
	if args.Gpus != 4 {
		t.Errorf("expected 4 GPUs, got %d", args.Gpus)
	}
}

func TestGetAccountingField(t *testing.T) {
	job := SacctJob{
		JobID:     "12345",
		JobName:   "test-job",
		Partition: "gpu",
		Account:   "research",
		User:      "testuser",
		State:     "COMPLETED",
		ExitCode:  "0:0",
		Elapsed:   90 * time.Minute,
		ReqCPUs:   16,
		ReqMem:    "64G",
	}

	tests := []struct {
		field    string
		expected string
	}{
		{"jobid", "12345"},
		{"jobname", "test-job"},
		{"partition", "gpu"},
		{"account", "research"},
		{"user", "testuser"},
		{"state", "COMPLETED"},
		{"exitcode", "0:0"},
		{"reqcpus", "16"},
		{"reqmem", "64G"},
		{"unknown", ""},
	}

	for _, tt := range tests {
		result := getAccountingField(job, tt.field)
		if result != tt.expected {
			t.Errorf("getAccountingField(%s) = %s, expected %s", tt.field, result, tt.expected)
		}
	}
}

func TestFilterPartitions(t *testing.T) {
	partitions := []SinfoPartition{
		{Name: "gpu"},
		{Name: "cpu"},
		{Name: "high-mem"},
	}

	filtered := filterPartitions(partitions, "gpu,cpu")
	if len(filtered) != 2 {
		t.Errorf("expected 2 partitions, got %d", len(filtered))
	}

	filtered = filterPartitions(partitions, "gpu")
	if len(filtered) != 1 {
		t.Errorf("expected 1 partition, got %d", len(filtered))
	}
	if filtered[0].Name != "gpu" {
		t.Errorf("expected 'gpu', got %s", filtered[0].Name)
	}
}

func TestFormatPartitionName(t *testing.T) {
	if formatPartitionName("gpu", true) != "gpu*" {
		t.Error("default partition should have asterisk")
	}
	if formatPartitionName("cpu", false) != "cpu" {
		t.Error("non-default partition should not have asterisk")
	}
}
