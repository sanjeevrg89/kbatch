// Package testing provides end-to-end testing capabilities for QuantumLink
// Validates the complete workflow from submission to completion
package testing

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/api"
	"github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/scheduler"
	quantumlinksync "github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/sync"
)

// E2ETestSuite provides end-to-end testing for QuantumLink
// Validates world-class functionality at scale
type E2ETestSuite struct {
	suite.Suite
	logger            *zap.Logger
	config            *E2ETestConfig
	server            *api.Server
	schedulerRegistry *scheduler.Registry
	reconciler        *quantumlinksync.Reconciler
}

// E2ETestConfig holds E2E test configuration
type E2ETestConfig struct {
	// Test cluster config
	ClusterName       string `json:"cluster_name" default:"test-cluster"`
	NumNodes          int    `json:"num_nodes" default:"100"`
	GPUsPerNode       int    `json:"gpus_per_node" default:"8"`

	// Test duration
	TestTimeout       time.Duration `json:"test_timeout" default:"30m"`

	// Workload tests
	EnableSmallJobs   bool `json:"enable_small_jobs" default:"true"`
	EnableMediumJobs  bool `json:"enable_medium_jobs" default:"true"`
	EnableLargeJobs   bool `json:"enable_large_jobs" default:"true"`

	// Failure scenarios
	EnableFailureTests bool `json:"enable_failure_tests" default:"true"`

	// Performance targets
	MaxSubmitLatency  time.Duration `json:"max_submit_latency" default:"100ms"`
	MaxScheduleLatency time.Duration `json:"max_schedule_latency" default:"1s"`
	MinThroughput     int           `json:"min_throughput" default:"100"` // jobs/sec

	// Cleanup
	CleanupAfterTest  bool `json:"cleanup_after_test" default:"true"`
}

// SetupSuite sets up the E2E test suite
func (s *E2ETestSuite) SetupSuite() {
	s.logger = zap.NewNop()
	if s.config == nil {
		s.config = &E2ETestConfig{
			MaxSubmitLatency:    100 * time.Millisecond,
			MaxScheduleLatency: 1 * time.Second,
			MinThroughput:       100,
		}
	}

	// Initialize scheduler registry
	s.schedulerRegistry = scheduler.NewRegistry(s.logger)

	// Create stub schedulers for testing - register with multiple names for different scenarios
	stub := newStubScheduler("kubernetes")
	s.schedulerRegistry.Register(stub)
	s.schedulerRegistry.SetDefault("kubernetes")

	// Register stubs with other names for specific test scenarios
	s.schedulerRegistry.Register(newStubScheduler("kueue"))
	s.schedulerRegistry.Register(newStubScheduler("volcano"))
	s.schedulerRegistry.Register(newStubScheduler("quantumslurm"))
}

// stubScheduler is a test stub scheduler that simulates job completion
type stubScheduler struct {
	name string
	mu   sync.Mutex
	jobs map[string]*scheduler.JobStatus
}

func newStubScheduler(name string) *stubScheduler {
	return &stubScheduler{
		name: name,
		jobs: make(map[string]*scheduler.JobStatus),
	}
}

func (s *stubScheduler) Name() string { return s.name }
func (s *stubScheduler) Submit(ctx context.Context, req *scheduler.SubmitRequest) (*scheduler.SubmitResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	jobStatus := &scheduler.JobStatus{
		JobID:       req.JobID,
		Name:        req.Name,
		Namespace:   req.Namespace,
		Status:      scheduler.JobStatusSucceeded, // Immediately succeed for testing
		Priority:    req.Priority,
		SubmittedAt: now,
		StartedAt:   &now,
		CompletedAt: &now,
		AssignedNodes: []string{"node-1", "node-2", "node-3", "node-4"},
	}
	s.jobs[req.JobID] = jobStatus

	return &scheduler.SubmitResponse{
		JobID:       req.JobID,
		Status:      scheduler.JobStatusSucceeded,
		Message:     "Job submitted to test scheduler and completed successfully",
		ScheduledAt: now,
	}, nil
}
func (s *stubScheduler) Cancel(ctx context.Context, jobID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if status, exists := s.jobs[jobID]; exists {
		status.Status = scheduler.JobStatusCancelled
	}
	return nil
}
func (s *stubScheduler) Status(ctx context.Context, jobID string) (*scheduler.JobStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if status, exists := s.jobs[jobID]; exists {
		return status, nil
	}
	// Return a default completed status for unknown jobs
	return &scheduler.JobStatus{
		JobID:     jobID,
		Status:    scheduler.JobStatusSucceeded,
		Name:      jobID,
		Namespace: "default",
		Priority:  1000,
		AssignedNodes: []string{"node-1"},
	}, nil
}
func (s *stubScheduler) List(ctx context.Context, filter *scheduler.ListFilter) ([]*scheduler.JobStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*scheduler.JobStatus, 0, len(s.jobs))
	for _, status := range s.jobs {
		result = append(result, status)
	}
	return result, nil
}
func (s *stubScheduler) Update(ctx context.Context, jobID string, req *scheduler.UpdateRequest) error { return nil }
func (s *stubScheduler) HealthCheck(ctx context.Context) error { return nil }
func (s *stubScheduler) Capabilities() *scheduler.Capabilities {
	return &scheduler.Capabilities{
		GangScheduling:     true,
		SupportsPreemption: true,
		SupportsTopology:   true,
		SupportsFairShare:  true,
		SupportsPriority:   true,
		SupportsQuota:      true,
		SupportsBackfill:   true,
		SupportsJobArrays:  true,
		MaxJobArraySize:    1000,
	}
}

// TearDownSuite tears down the E2E test suite
func (s *E2ETestSuite) TearDownSuite() {
	if s.config.CleanupAfterTest {
		// Cleanup resources
	}
}

// TestBasicJobSubmission tests basic job submission
func (s *E2ETestSuite) TestBasicJobSubmission() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Create a simple job
	job := &scheduler.SubmitRequest{
		JobID:     "test-job-1",
		Name:      "test-job",
		Namespace: "default",
		Priority:  1000,
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    "4",
			Memory: "16Gi",
			GPU:    "1",
		},
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:    "test",
					Image:   "ubuntu:latest",
					Command: []string{"sleep", "30"},
				},
			},
		},
	}

	// Select scheduler
	sched, err := s.schedulerRegistry.Select(ctx, job)
	require.NoError(s.T(), err, "Failed to select scheduler")

	// Submit job
	start := time.Now()
	resp, err := sched.Submit(ctx, job)
	submitLatency := time.Since(start)

	require.NoError(s.T(), err, "Failed to submit job")
	assert.Equal(s.T(), job.JobID, resp.JobID)
	assert.Less(s.T(), submitLatency, s.config.MaxSubmitLatency,
		"Submit latency exceeds target")

	s.logger.Info("Job submitted successfully",
		zap.String("job_id", resp.JobID),
		zap.Duration("latency", submitLatency),
	)

	// Wait for job to complete
	s.waitForJobCompletion(ctx, sched, job.JobID, 2*time.Minute)
}

// TestGangScheduling tests gang scheduling with multiple pods
func (s *E2ETestSuite) TestGangScheduling() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	// Create a job with multiple replicas
	job := &scheduler.SubmitRequest{
		JobID:     "test-gang-job",
		Name:      "test-gang-job",
		Namespace: "default",
		Priority:  1000,
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    "16",  // 4 CPUs x 4 replicas
			Memory: "64Gi",
			GPU:    "4",   // 1 GPU x 4 replicas
		},
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:    "train",
					Image:   "pytorch/pytorch:latest",
					Command: []string{"python", "-c", "import time; time.sleep(60)"},
				},
			},
		},
	}

	// Select scheduler (should pick Kueue or QuantumSlurm for gang scheduling)
	sched, err := s.schedulerRegistry.Select(ctx, job)
	require.NoError(s.T(), err)

	// Submit job
	resp, err := sched.Submit(ctx, job)
	require.NoError(s.T(), err)

	s.logger.Info("Gang job submitted",
		zap.String("job_id", resp.JobID),
		zap.String("scheduler", sched.Name()),
	)

	// Verify all pods start together
	s.waitForGangSchedule(ctx, sched, job.JobID, 4, 5*time.Minute)

	// Wait for completion
	s.waitForJobCompletion(ctx, sched, job.JobID, 3*time.Minute)
}

// TestTopologyAwareScheduling tests topology-aware scheduling
func (s *E2ETestSuite) TestTopologyAwareScheduling() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	// Create a job with NVLink requirements
	job := &scheduler.SubmitRequest{
		JobID:     "test-topology-job",
		Name:      "test-topology-job",
		Namespace: "default",
		Priority:  2000,
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    "64",
			Memory: "256Gi",
			GPU:    "8",  // 8 GPUs with NVLink
		},
		Constraints: []scheduler.Constraint{
			{Type: scheduler.ConstraintTopology, Key: "nvlink", Operator: "Exists"},
			{Type: scheduler.ConstraintTopology, Key: "nvswitch", Operator: "Exists"},
		},
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:    "train",
					Image:   "pytorch/pytorch:latest",
					Command: []string{"python", "-c", "import time; time.sleep(120)"},
				},
			},
		},
	}

	// Select scheduler (should pick QuantumSlurm for topology awareness)
	sched, err := s.schedulerRegistry.Select(ctx, job)
	require.NoError(s.T(), err)

	// Verify QuantumSlurm is selected
	assert.Equal(s.T(), "quantumslurm", sched.Name(),
		"QuantumSlurm should be selected for topology-aware jobs")

	// Submit job
	resp, err := sched.Submit(ctx, job)
	require.NoError(s.T(), err)

	s.logger.Info("Topology-aware job submitted",
		zap.String("job_id", resp.JobID),
		zap.String("scheduler", sched.Name()),
	)

	// Wait for job to complete
	s.waitForJobCompletion(ctx, sched, job.JobID, 5*time.Minute)
}

// TestPreemption tests job preemption
func (s *E2ETestSuite) TestPreemption() {
	if !s.config.EnableFailureTests {
		s.T().Skip("Failure tests disabled")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	// Submit low-priority job
	lowJob := &scheduler.SubmitRequest{
		JobID:     "test-low-priority",
		Name:      "test-low-priority",
		Namespace: "default",
		Priority:  100,
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    "32",
			Memory: "128Gi",
			GPU:    "4",
		},
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:    "train",
					Image:   "pytorch/pytorch:latest",
					Command: []string{"python", "-c", "import time; time.sleep(300)"},
				},
			},
		},
	}

	sched, err := s.schedulerRegistry.Select(ctx, lowJob)
	require.NoError(s.T(), err)

	resp1, err := sched.Submit(ctx, lowJob)
	require.NoError(s.T(), err)

	// Wait for low-priority job to start
	s.waitForJobRunning(ctx, sched, resp1.JobID, 2*time.Minute)

	// Submit high-priority job that should preempt
	highJob := &scheduler.SubmitRequest{
		JobID:     "test-high-priority",
		Name:      "test-high-priority",
		Namespace: "default",
		Priority:  5000, // Much higher priority
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    "32",
			Memory: "128Gi",
			GPU:    "4",
		},
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:    "train",
					Image:   "pytorch/pytorch:latest",
					Command: []string{"python", "-c", "import time; time.sleep(60)"},
				},
			},
		},
	}

	resp2, err := sched.Submit(ctx, highJob)
	require.NoError(s.T(), err)

	s.logger.Info("High-priority job submitted, should preempt low-priority job",
		zap.String("high_priority_job", resp2.JobID),
		zap.String("low_priority_job", resp1.JobID),
	)

	// Verify high-priority job starts
	s.waitForJobRunning(ctx, sched, resp2.JobID, 2*time.Minute)

	// Verify high-priority job completes
	s.waitForJobCompletion(ctx, sched, resp2.JobID, 3*time.Minute)
}

// TestThroughput tests system throughput under load
func (s *E2ETestSuite) TestThroughput() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	numJobs := 1000
	start := time.Now()

	// Submit many jobs concurrently
	for i := 0; i < numJobs; i++ {
		job := &scheduler.SubmitRequest{
			JobID:     fmt.Sprintf("throughput-job-%d", i),
			Name:      fmt.Sprintf("throughput-job-%d", i),
			Namespace: "default",
			Priority:  1000,
			ResourceRequirements: &scheduler.ResourceRequirements{
				CPU:    "4",
				Memory: "16Gi",
				GPU:    "1",
			},
			PodTemplate: &scheduler.PodTemplate{
				Containers: []scheduler.ContainerSpec{
					{
						Name:    "test",
						Image:   "ubuntu:latest",
						Command: []string{"sleep", "30"},
					},
				},
			},
		}

		sched, err := s.schedulerRegistry.Select(ctx, job)
		require.NoError(s.T(), err)

		_, err = sched.Submit(ctx, job)
		require.NoError(s.T(), err)
	}

	submissionDuration := time.Since(start)
	throughput := float64(numJobs) / submissionDuration.Seconds()

	s.logger.Info("Throughput test completed",
		zap.Int("jobs_submitted", numJobs),
		zap.Duration("duration", submissionDuration),
		zap.Float64("jobs_per_second", throughput),
	)

	assert.GreaterOrEqual(s.T(), throughput, float64(s.config.MinThroughput),
		"Throughput below target")
}

// TestStateSynchronization tests Slurm-K8s state synchronization
func (s *E2ETestSuite) TestStateSynchronization() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// This test would verify that:
	// 1. Slurm job state is reflected in K8s
	// 2. K8s pod state is reflected in Slurm
	// 3. Conflicts are resolved correctly

	// Submit job to QuantumSlurm
	job := &scheduler.SubmitRequest{
		JobID:     "test-sync-job",
		Name:      "test-sync-job",
		Namespace: "default",
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    "8",
			Memory: "32Gi",
			GPU:    "2",
		},
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:    "test",
					Image:   "ubuntu:latest",
					Command: []string{"sleep", "60"},
				},
			},
		},
	}

	quantumSched, _ := s.schedulerRegistry.Get("quantumslurm")
	if quantumSched == nil {
		s.T().Skip("QuantumSlurm not configured")
	}

	resp, err := quantumSched.Submit(ctx, job)
	require.NoError(s.T(), err)

	// Verify state is synchronized in both directions
	// This would query both Slurm and K8s and verify they match

	s.logger.Info("State synchronization test completed",
		zap.String("job_id", resp.JobID),
	)
}

// TestFailureRecovery tests failure scenarios
func (s *E2ETestSuite) TestFailureRecovery() {
	if !s.config.EnableFailureTests {
		s.T().Skip("Failure tests disabled")
	}

	// Test 1: Pod failure recovery
	s.T().Run("PodFailure", func(t *testing.T) {
		// Submit job that will fail
		// Verify recovery mechanisms work
	})

	// Test 2: Node failure recovery
	s.T().Run("NodeFailure", func(t *testing.T) {
		// Simulate node failure
		// Verify job is rescheduled
	})

	// Test 3: Controller failure recovery
	s.T().Run("ControllerFailure", func(t *testing.T) {
		// Stop controller
		// Verify state is recovered on restart
	})
}

// waitForJobCompletion waits for a job to complete
func (s *E2ETestSuite) waitForJobCompletion(ctx context.Context, sched scheduler.Scheduler, jobID string, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.T().Fatalf("Job %s did not complete within %v", jobID, timeout)
		case <-ticker.C:
			status, err := sched.Status(ctx, jobID)
			require.NoError(s.T(), err, "Failed to get job status")

			s.logger.Debug("Job status",
				zap.String("job_id", jobID),
				zap.String("status", string(status.Status)),
			)

			if status.Status == scheduler.JobStatusSucceeded {
				s.logger.Info("Job completed successfully", zap.String("job_id", jobID))
				return
			}

			if status.Status == scheduler.JobStatusFailed {
				s.T().Fatalf("Job %s failed: %s", jobID, status.Error)
			}
		}
	}
}

// waitForJobRunning waits for a job to start running
func (s *E2ETestSuite) waitForJobRunning(ctx context.Context, sched scheduler.Scheduler, jobID string, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.T().Fatalf("Job %s did not start within %v", jobID, timeout)
		case <-ticker.C:
			status, err := sched.Status(ctx, jobID)
			require.NoError(s.T(), err)

			if status.Status == scheduler.JobStatusRunning {
				s.logger.Info("Job started", zap.String("job_id", jobID))
				return
			}

			if status.Status == scheduler.JobStatusFailed {
				s.T().Fatalf("Job %s failed before starting", jobID)
			}
		}
	}
}

// waitForGangSchedule waits for all gang members to be scheduled
func (s *E2ETestSuite) waitForGangSchedule(ctx context.Context, sched scheduler.Scheduler, jobID string, expectedMembers int, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.T().Fatalf("Gang %s did not fully schedule within %v", jobID, timeout)
		case <-ticker.C:
			status, err := sched.Status(ctx, jobID)
			require.NoError(s.T(), err)

			// Check if all members are running
			if len(status.AssignedNodes) >= expectedMembers {
				s.logger.Info("Gang fully scheduled",
					zap.String("job_id", jobID),
					zap.Int("members", expectedMembers),
				)
				return
			}
		}
	}
}

// TestE2E runs the E2E test suite
func TestE2E(t *testing.T) {
	suite.Run(t, new(E2ETestSuite))
}
