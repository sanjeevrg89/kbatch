// Package meta provides unit tests for scheduler backends
package meta

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestVolcanoBackendSubmit tests job submission to Volcano
func TestVolcanoBackendSubmit(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		job         *JobSpec
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid job submission",
			job: &JobSpec{
				Name:      "test-job",
				Namespace: "default",
				GPUCount:  4,
				CPUCount:  16,
				MemoryMB:  64000,
				Image:     "pytorch/pytorch:2.0.0",
				Command:   []string{"python", "train.py"},
			},
			expectError: false,
		},
		{
			name: "job with min resources",
			job: &JobSpec{
				Name:      "min-job",
				Namespace: "default",
				GPUCount:  1,
				CPUCount:  2,
				MemoryMB:  4000,
				Image:     "ubuntu:22.04",
				Command:   []string{"sleep", "10"},
			},
			expectError: false,
		},
		{
			name: "job without name should fail",
			job: &JobSpec{
				Namespace: "default",
				GPUCount:  4,
				CPUCount:  16,
				MemoryMB:  64000,
			},
			expectError: true,
			errorMsg:    "job name is required",
		},
		{
			name: "job without namespace should fail",
			job: &JobSpec{
				Name:     "test-job",
				GPUCount: 4,
				CPUCount: 16,
				MemoryMB: 64000,
			},
			expectError: true,
			errorMsg:    "namespace is required",
		},
		{
			name: "job with zero GPUs should use CPU mode",
			job: &JobSpec{
				Name:      "cpu-job",
				Namespace: "default",
				GPUCount:  0,
				CPUCount:  4,
				MemoryMB:  8000,
				Image:     "python:3.11",
				Command:   []string{"python", "script.py"},
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create a mock Volcano backend
			backend := NewMockVolcanoBackend()

			// Submit the job
			jobID, err := backend.Submit(ctx, tt.job)

			if tt.expectError {
				assert.Error(t, err)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg)
				}
				assert.Empty(t, jobID)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, jobID)
				assert.Contains(t, jobID, tt.job.Name)
			}
		})
	}
}

// TestKueueBackendSubmit tests job submission to Kueue
func TestKueueBackendSubmit(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		job         *JobSpec
		expectError bool
		setup       func(*MockKueueBackend)
	}{
		{
			name: "valid workload submission",
			job: &JobSpec{
				Name:      "test-workload",
				Namespace: "default",
				GPUCount:  8,
				CPUCount:  32,
				MemoryMB:  128000,
				Image:     "nvidia/cuda:12.0",
				Command:   []string{"./binary"},
			},
			expectError: false,
		},
		{
			name: "workload with cluster queue",
			job: &JobSpec{
				Name:         "queued-workload",
				Namespace:    "ml-workloads",
				GPUCount:     16,
				CPUCount:     64,
				MemoryMB:     256000,
				Image:        "pytorch/pytorch:2.1",
				Command:      []string{"python", "train.py"},
				ClusterQueue: "high-priority-queue",
			},
			expectError: false,
		},
		{
			name: "workload exceeding quota should be admitted but pending",
			job: &JobSpec{
				Name:      "large-workload",
				Namespace: "default",
				GPUCount:  1000, // Exceeds typical quota
				CPUCount:  4000,
				MemoryMB:  16000000,
				Image:     "ubuntu:22.04",
				Command:   []string{"sleep", "1"},
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend := NewMockKueueBackend()
			if tt.setup != nil {
				tt.setup(backend)
			}

			jobID, err := backend.Submit(ctx, tt.job)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, jobID)
			}
		})
	}
}

// TestSlurmBackendSubmit tests job submission to Slurm
func TestSlurmBackendSubmit(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		job         *JobSpec
		expectError bool
		setup       func(*MockSlurmBackend)
	}{
		{
			name: "valid slurm job",
			job: &JobSpec{
				Name:      "slurm-test",
				GPUCount:  4,
				CPUCount:  16,
				MemoryMB:  64000,
				Command:   []string{"srun", "python", "train.py"},
				WorkingDir: "/home/user/project",
			},
			expectError: false,
		},
		{
			name: "slurm job with partition",
			job: &JobSpec{
				Name:      "partition-job",
				GPUCount:  8,
				CPUCount:  32,
				MemoryMB:  128000,
				Partition: "gpu",
				Command:   []string{"./training_binary"},
			},
			expectError: false,
		},
		{
			name: "slurm job with time limit",
			job: &JobSpec{
				Name:       "timed-job",
				GPUCount:   2,
				CPUCount:   8,
				MemoryMB:   32000,
				TimeLimit:  2 * time.Hour,
				Command:    []string{"python", "script.py"},
			},
			expectError: false,
		},
		{
			name: "slurm job with exclusive access",
			job: &JobSpec{
				Name:       "exclusive-job",
				GPUCount:   4,
				CPUCount:   16,
				MemoryMB:   64000,
				Exclusive:  true,
				Command:    []string{"mpirun", "-np", "4", "./app"},
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend := NewMockSlurmBackend()
			if tt.setup != nil {
				tt.setup(backend)
			}

			jobID, err := backend.Submit(ctx, tt.job)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, jobID)
			}
		})
	}
}

// TestMultiSchedulerRouting tests routing jobs to appropriate schedulers
func TestMultiSchedulerRouting(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name            string
		job             *JobSpec
		expectedBackend string
		reason          string
	}{
		{
			name: "small GPU job goes to Volcano",
			job: &JobSpec{
				Name:      "small-gpu",
				Namespace: "default",
				GPUCount:  4,
				CPUCount:  16,
				MemoryMB:  32000,
				Image:     "pytorch/pytorch:2.0",
				Command:   []string{"python", "train.py"},
			},
			expectedBackend: "volcano",
			reason:          "Volcano handles small GPU jobs efficiently",
		},
		{
			name: "large batch job goes to Slurm",
			job: &JobSpec{
				Name:       "large-batch",
				GPUCount:   64,
				CPUCount:   256,
				MemoryMB:   512000,
				Command:    []string{"python", "train.py"},
				WorkingDir: "/shared/fs/jobs",
			},
			expectedBackend: "slurm",
			reason:          "Slurm handles large scale jobs",
		},
		{
			name: "kueue-managed workload",
			job: &JobSpec{
				Name:         "kueue-job",
				Namespace:    "ml-workloads",
				GPUCount:     8,
				CPUCount:     32,
				MemoryMB:     64000,
				Image:        "python:3.11",
				Command:      []string{"python", "train.py"},
				ClusterQueue: "ml-queue",
			},
			expectedBackend: "kueue",
			reason:          "Explicit cluster queue specifies Kueue",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := NewSchedulerRouter()
			backend := router.SelectBackend(ctx, tt.job)

			assert.Equal(t, tt.expectedBackend, backend.Name(),
				"Expected %s, got %s. Reason: %s", tt.expectedBackend, backend.Name(), tt.reason)
		})
	}
}

// TestJobStatusTracking tests status tracking across schedulers
func TestJobStatusTracking(t *testing.T) {
	ctx := context.Background()

	t.Run("Volcano job status transition", func(t *testing.T) {
		backend := NewMockVolcanoBackend()
		job := &JobSpec{
			Name:      "status-test",
			Namespace: "default",
			GPUCount:  2,
			CPUCount:  8,
			MemoryMB:  16000,
		}

		// Submit job
		jobID, err := backend.Submit(ctx, job)
		require.NoError(t, err)

		// Check initial status
		status, err := backend.GetStatus(ctx, jobID)
		require.NoError(t, err)
		assert.Equal(t, "Pending", status)

		// Simulate job starting
		backend.SetJobRunning(jobID)
		status, err = backend.GetStatus(ctx, jobID)
		require.NoError(t, err)
		assert.Equal(t, "Running", status)

		// Simulate job completion
		backend.SetJobCompleted(jobID, 0)
		status, err = backend.GetStatus(ctx, jobID)
		require.NoError(t, err)
		assert.Equal(t, "Succeeded", status)
	})

	t.Run("Slurm job status transition", func(t *testing.T) {
		backend := NewMockSlurmBackend()
		job := &JobSpec{
			Name:      "slurm-status",
			GPUCount:  4,
			CPUCount:  16,
			MemoryMB:  32000,
			Command:   []string{"python", "train.py"},
		}

		jobID, err := backend.Submit(ctx, job)
		require.NoError(t, err)

		// Initial status
		status, err := backend.GetStatus(ctx, jobID)
		require.NoError(t, err)
		assert.Equal(t, "PENDING", status)

		// Running
		backend.SetJobState(jobID, "RUNNING")
		status, err = backend.GetStatus(ctx, jobID)
		require.NoError(t, err)
		assert.Equal(t, "RUNNING", status)

		// Completed
		backend.SetJobState(jobID, "COMPLETED")
		status, err = backend.GetStatus(ctx, jobID)
		require.NoError(t, err)
		assert.Equal(t, "COMPLETED", status)
	})
}

// TestJobCancellation tests cancelling jobs across schedulers
func TestJobCancellation(t *testing.T) {
	ctx := context.Background()

	backends := []struct {
		name    string
		backend Backend
		job     *JobSpec
	}{
		{
			name:    "Volcano",
			backend: NewMockVolcanoBackend(),
			job: &JobSpec{
				Name:      "cancel-volcano",
				Namespace: "default",
				GPUCount:  2,
				CPUCount:  8,
				MemoryMB:  16000,
				Image:     "python:3.11",
				Command:   []string{"sleep", "1000"},
			},
		},
		{
			name:    "Slurm",
			backend: NewMockSlurmBackend(),
			job: &JobSpec{
				Name:      "cancel-slurm",
				GPUCount:  4,
				CPUCount:  16,
				MemoryMB:  32000,
				Command:   []string{"sleep", "1000"},
			},
		},
	}

	for _, bb := range backends {
		t.Run(bb.name, func(t *testing.T) {
			// Submit job
			jobID, err := bb.backend.Submit(ctx, bb.job)
			require.NoError(t, err)

			// Verify job is running
			status, err := bb.backend.GetStatus(ctx, jobID)
			require.NoError(t, err)
			assert.NotEqual(t, "Cancelled", status)
			assert.NotEqual(t, "CANCELLED", status)

			// Cancel job
			err = bb.backend.Cancel(ctx, jobID)
			require.NoError(t, err)

			// Verify cancellation (different schedulers use different case)
			status, err = bb.backend.GetStatus(ctx, jobID)
			require.NoError(t, err)
			assert.True(t, status == "Cancelled" || status == "CANCELLED",
				"Expected cancelled status, got: %s", status)
		})
	}
}

// TestConcurrentJobSubmission tests concurrent job submission
func TestConcurrentJobSubmission(t *testing.T) {
	ctx := context.Background()

	t.Run("concurrent submissions to Volcano", func(t *testing.T) {
		backend := NewMockVolcanoBackend()
		jobs := make([]*JobSpec, 10)

		for i := 0; i < 10; i++ {
			jobs[i] = &JobSpec{
				Name:      fmt.Sprintf("concurrent-job-%d", i),
				Namespace: "default",
				GPUCount:  2,
				CPUCount:  8,
				MemoryMB:  16000,
				Image:     "python:3.11",
				Command:   []string{"python", "train.py"},
			}
		}

		// Submit all jobs concurrently
		results := make(chan string, 10)
		for _, job := range jobs {
			go func(j *JobSpec) {
				jobID, err := backend.Submit(ctx, j)
				assert.NoError(t, err)
				results <- jobID
			}(job)
		}

		// Collect results
		jobIDs := make([]string, 0, 10)
		for i := 0; i < 10; i++ {
			jobIDs = append(jobIDs, <-results)
		}

		// Verify all jobs were submitted
		assert.Len(t, jobIDs, 10)
		for _, jobID := range jobIDs {
			assert.NotEmpty(t, jobID)
		}
	})
}

// TestResourceValidation tests resource validation
func TestResourceValidation(t *testing.T) {
	tests := []struct {
		name        string
		gpuCount    int
		cpuCount    int
		memoryMB    int64
		expectError bool
	}{
		{"valid resources", 4, 16, 32000, false},
		{"zero GPUs allowed", 0, 4, 8000, false},
		{"negative GPUs invalid", -1, 16, 32000, true},
		{"zero CPU invalid", 4, 0, 32000, true},
		{"zero memory invalid", 4, 16, 0, true},
		{"excessive GPUs allowed", 256, 1024, 4000000, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := &JobSpec{
				Name:     "resource-test",
				GPUCount: tt.gpuCount,
				CPUCount: tt.cpuCount,
				MemoryMB: tt.memoryMB,
			}

			err := job.Validate()
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestPriorityScheduling tests priority-based scheduling
func TestPriorityScheduling(t *testing.T) {
	ctx := context.Background()

	backend := NewMockKueueBackend()

	// Submit jobs with different priorities
	jobs := []*JobSpec{
		{
			Name:      "low-priority",
			Namespace: "default",
			GPUCount:  4,
			Priority:  100,
		},
		{
			Name:      "high-priority",
			Namespace: "default",
			GPUCount:  4,
			Priority:  1000,
		},
		{
			Name:      "medium-priority",
			Namespace: "default",
			GPUCount:  4,
			Priority:  500,
		},
	}

	for _, job := range jobs {
		_, err := backend.Submit(ctx, job)
		require.NoError(t, err)
	}

	// Get queue status and verify priority ordering
	queueStatus := backend.GetQueueStatus(ctx)

	// High priority job should be admitted first
	assert.Contains(t, queueStatus.Admitted[0], "high-priority")
}

// TestFailoverTests tests scheduler failover scenarios
func TestFailoverTests(t *testing.T) {
	ctx := context.Background()

	t.Run("Volcano unavailable, fallback to Slurm", func(t *testing.T) {
		router := NewSchedulerRouter()

		job := &JobSpec{
			Name:      "failover-test",
			Namespace: "default",
			GPUCount:  4,
			CPUCount:  16,
			MemoryMB:  32000,
		}

		// Primary scheduler unavailable
		router.SetBackendAvailable("volcano", false)

		// Should route to fallback
		backend := router.SelectBackend(ctx, job)
		assert.NotEqual(t, "volcano", backend.Name())
	})

	t.Run("all schedulers unavailable", func(t *testing.T) {
		router := NewSchedulerRouter()

		job := &JobSpec{
			Name:      "no-scheduler",
			Namespace: "default",
			GPUCount:  4,
		}

		// Mark all as unavailable
		router.SetBackendAvailable("volcano", false)
		router.SetBackendAvailable("kueue", false)
		router.SetBackendAvailable("slurm", false)

		// Should return error
		backend := router.SelectBackend(ctx, job)
		assert.Nil(t, backend)
	})
}

// Mock implementations for testing

// JobSpec represents a job specification
type JobSpec struct {
	Name         string
	Namespace    string
	GPUCount     int
	CPUCount     int
	MemoryMB     int64
	Image        string
	Command      []string
	WorkingDir   string
	Partition    string
	TimeLimit    time.Duration
	Exclusive    bool
	ClusterQueue string
	Priority     int32
}

// Validate validates the job specification
func (j *JobSpec) Validate() error {
	if j.Name == "" {
		return fmt.Errorf("job name is required")
	}
	if j.CPUCount <= 0 {
		return fmt.Errorf("CPU count must be positive")
	}
	if j.MemoryMB <= 0 {
		return fmt.Errorf("memory must be positive")
	}
	if j.GPUCount < 0 {
		return fmt.Errorf("GPU count cannot be negative")
	}
	return nil
}

// Backend is the interface for scheduler backends
type Backend interface {
	Name() string
	Submit(ctx context.Context, job *JobSpec) (string, error)
	GetStatus(ctx context.Context, jobID string) (string, error)
	Cancel(ctx context.Context, jobID string) error
}

// Mock implementations

type MockVolcanoBackend struct {
	mu   sync.Mutex
	jobs map[string]string
}

func NewMockVolcanoBackend() *MockVolcanoBackend {
	return &MockVolcanoBackend{
		jobs: make(map[string]string),
	}
}

func (m *MockVolcanoBackend) Name() string { return "volcano" }

func (m *MockVolcanoBackend) Submit(ctx context.Context, job *JobSpec) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := job.Validate(); err != nil {
		return "", err
	}
	if job.Namespace == "" {
		return "", fmt.Errorf("namespace is required")
	}
	jobID := job.Name + "-" + "12345"
	m.jobs[jobID] = "Pending"
	return jobID, nil
}

func (m *MockVolcanoBackend) GetStatus(ctx context.Context, jobID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	status, ok := m.jobs[jobID]
	if !ok {
		return "", fmt.Errorf("job not found")
	}
	return status, nil
}

func (m *MockVolcanoBackend) Cancel(ctx context.Context, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.jobs[jobID]; !ok {
		return fmt.Errorf("job not found")
	}
	m.jobs[jobID] = "Cancelled"
	return nil
}

func (m *MockVolcanoBackend) SetJobRunning(jobID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jobs[jobID] = "Running"
}

func (m *MockVolcanoBackend) SetJobCompleted(jobID string, exitCode int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if exitCode == 0 {
		m.jobs[jobID] = "Succeeded"
	} else {
		m.jobs[jobID] = "Failed"
	}
}

type MockKueueBackend struct {
	mu         sync.Mutex
	jobs       map[string]string
	queue      []string
	admitted   []string
	priorities map[string]int32
}

func NewMockKueueBackend() *MockKueueBackend {
	return &MockKueueBackend{
		jobs:       make(map[string]string),
		queue:      make([]string, 0),
		admitted:   make([]string, 0),
		priorities: make(map[string]int32),
	}
}

func (m *MockKueueBackend) Name() string { return "kueue" }

func (m *MockKueueBackend) Submit(ctx context.Context, job *JobSpec) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	jobID := job.Name + "-" + "abcde"
	m.jobs[jobID] = "Pending"
	m.priorities[jobID] = job.Priority

	// Add to queue
	m.queue = append(m.queue, jobID)

	// Sort queue by priority (descending)
	m.sortQueue()

	// Simulate immediate admission for testing (highest priority first)
	if len(m.queue) > 0 {
		highestPriority := m.queue[0]
		// Only add if not already admitted
		alreadyAdmitted := false
		for _, admitted := range m.admitted {
			if admitted == highestPriority {
				alreadyAdmitted = true
				break
			}
		}
		if !alreadyAdmitted {
			m.admitted = append([]string{highestPriority}, m.admitted...)
			m.jobs[highestPriority] = "Admitted"
		}
	}
	return jobID, nil
}

func (m *MockKueueBackend) sortQueue() {
	// Simple bubble sort by priority (descending)
	for i := 0; i < len(m.queue); i++ {
		for j := i + 1; j < len(m.queue); j++ {
			if m.priorities[m.queue[i]] < m.priorities[m.queue[j]] {
				m.queue[i], m.queue[j] = m.queue[j], m.queue[i]
			}
		}
	}
}

func (m *MockKueueBackend) GetStatus(ctx context.Context, jobID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	status, ok := m.jobs[jobID]
	if !ok {
		return "", fmt.Errorf("job not found")
	}
	return status, nil
}

func (m *MockKueueBackend) Cancel(ctx context.Context, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.jobs[jobID]; !ok {
		return fmt.Errorf("job not found")
	}
	m.jobs[jobID] = "Cancelled"
	return nil
}

func (m *MockKueueBackend) GetQueueStatus(ctx context.Context) *QueueStatus {
	m.mu.Lock()
	defer m.mu.Unlock()

	return &QueueStatus{
		Queue:    m.queue,
		Admitted: m.admitted,
	}
}

type QueueStatus struct {
	Queue    []string
	Admitted []string
}

type MockSlurmBackend struct {
	mu   sync.Mutex
	jobs map[string]string
}

func NewMockSlurmBackend() *MockSlurmBackend {
	return &MockSlurmBackend{
		jobs: make(map[string]string),
	}
}

func (m *MockSlurmBackend) Name() string { return "slurm" }

func (m *MockSlurmBackend) Submit(ctx context.Context, job *JobSpec) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	jobID := fmt.Sprintf("%d", len(m.jobs)+12345)
	m.jobs[jobID] = "PENDING"
	return jobID, nil
}

func (m *MockSlurmBackend) GetStatus(ctx context.Context, jobID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	status, ok := m.jobs[jobID]
	if !ok {
		return "", fmt.Errorf("job not found")
	}
	return status, nil
}

func (m *MockSlurmBackend) Cancel(ctx context.Context, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.jobs[jobID]; !ok {
		return fmt.Errorf("job not found")
	}
	m.jobs[jobID] = "CANCELLED"
	return nil
}

func (m *MockSlurmBackend) SetJobState(jobID, state string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jobs[jobID] = state
}

type SchedulerRouter struct {
	backends map[string]bool
}

func NewSchedulerRouter() *SchedulerRouter {
	return &SchedulerRouter{
		backends: map[string]bool{
			"volcano": true,
			"kueue":   true,
			"slurm":   true,
		},
	}
}

func (r *SchedulerRouter) SelectBackend(ctx context.Context, job *JobSpec) Backend {
	// Simple routing logic for testing
	if job.ClusterQueue != "" && r.backends["kueue"] {
		return &MockKueueBackend{}
	}
	if job.GPUCount >= 32 && r.backends["slurm"] {
		return &MockSlurmBackend{}
	}
	if r.backends["volcano"] {
		return &MockVolcanoBackend{}
	}
	if r.backends["kueue"] {
		return &MockKueueBackend{}
	}
	if r.backends["slurm"] {
		return &MockSlurmBackend{}
	}
	// No backends available
	return nil
}

func (r *SchedulerRouter) SetBackendAvailable(name string, available bool) {
	r.backends[name] = available
}
